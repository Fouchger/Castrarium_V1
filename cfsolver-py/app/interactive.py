"""Interactive browser sessions for human-solved CAPTCHA logins (#481/#439).

Unlike ``solve()`` in app/browser.py -- one automatic Cloudflare-challenge
attempt per request, torn down before the response is sent -- an interactive
session stays alive across several HTTP/WebSocket calls: the caller starts a
headless Firefox session pointed at the tracker's own site, streams it to a
human as a sequence of JPEG screenshots over a WebSocket (forwarding their
mouse/keyboard back into the page via Playwright's own input APIs), and on
``finish()`` hands back the resulting cookie jar so the caller can store it
exactly like a manually-pasted ``login.cookie`` value (#431) -- no new
engine-side login mechanism needed, only a way to obtain that cookie string
without the user pasting it by hand out of their own browser's DevTools.

This deliberately does not use a real VNC/CDP video stream or a visible X
display (no Xvfb in this image): Playwright's ``page.screenshot()`` and
``page.mouse``/``page.keyboard`` all work identically whether the browser is
headless or not, so polling screenshots and forwarding input events is
enough to let a human see and drive the page, with far less moving
infrastructure than a real remote-desktop protocol.
"""

from __future__ import annotations

import asyncio
import time
import uuid

from playwright.async_api import Browser, BrowserContext, Page, Playwright, async_playwright

MAX_CONCURRENT_SESSIONS = 3
SESSION_TTL_S = 600.0  # hard cap on a session's lifetime, viewer attached or not.
IDLE_TIMEOUT_S = 120.0  # closed if no WebSocket has attached for this long.
FRAME_INTERVAL_S = 0.2  # ~5 fps -- plenty for a human solving a CAPTCHA.
VIEWPORT = {"width": 1280, "height": 800}


class SessionAtCapacityError(Exception):
    """Raised by start() when MAX_CONCURRENT_SESSIONS are already running."""


class SessionNotFoundError(Exception):
    """Raised when a session id doesn't match any running (or already
    finished/expired) session."""


class InteractiveSession:
    def __init__(
        self,
        session_id: str,
        playwright: Playwright,
        browser: Browser,
        context: BrowserContext,
        page: Page,
    ) -> None:
        self.id = session_id
        self.context = context
        self.page = page
        self.created_at = time.monotonic()
        self.last_attached = self.created_at
        self._playwright = playwright
        self._browser = browser
        self._closed = False

    async def screenshot(self) -> bytes:
        return await self.page.screenshot(type="jpeg", quality=60)

    async def dispatch(self, event: dict) -> None:
        """Replays one input event a WebSocket client sent, in the shape
        InteractiveLoginModal.tsx's sendEvent() produces."""
        kind = event.get("type")
        if kind == "mouse_move":
            await self.page.mouse.move(event["x"], event["y"])
        elif kind == "mouse_down":
            await self.page.mouse.move(event["x"], event["y"])
            await self.page.mouse.down(button=event.get("button", "left"))
        elif kind == "mouse_up":
            await self.page.mouse.up(button=event.get("button", "left"))
        elif kind == "wheel":
            await self.page.mouse.wheel(event.get("deltaX", 0), event.get("deltaY", 0))
        elif kind == "key_down":
            await self.page.keyboard.down(event["key"])
        elif kind == "key_up":
            await self.page.keyboard.up(event["key"])
        elif kind == "type":
            await self.page.keyboard.insert_text(event["text"])

    async def cookie_header(self) -> tuple[str, str]:
        """Serializes the session's cookie jar to the same raw
        "name=value; name2=value2" form a human would paste from their own
        browser's DevTools -- internal/cardigann/login.go's
        parseCookieHeader() already parses exactly this format."""
        cookies = await self.context.cookies()
        header = "; ".join(f"{c['name']}={c['value']}" for c in cookies)
        user_agent = await self.page.evaluate("() => navigator.userAgent")
        return header, user_agent

    async def close(self) -> None:
        if self._closed:
            return
        self._closed = True
        try:
            await self._browser.close()
        finally:
            await self._playwright.stop()


_sessions: dict[str, InteractiveSession] = {}
_lock = asyncio.Lock()


async def start(url: str) -> InteractiveSession:
    async with _lock:
        if len(_sessions) >= MAX_CONCURRENT_SESSIONS:
            raise SessionAtCapacityError(
                f"{MAX_CONCURRENT_SESSIONS} interactive sessions already running"
            )
        session_id = uuid.uuid4().hex
        playwright = await async_playwright().start()
        try:
            browser = await playwright.firefox.launch(headless=True)
            context = await browser.new_context(viewport=VIEWPORT)
            page = await context.new_page()
            await page.goto(url, wait_until="domcontentloaded")
        except Exception:
            await playwright.stop()
            raise
        session = InteractiveSession(session_id, playwright, browser, context, page)
        _sessions[session_id] = session
        return session


async def get(session_id: str) -> InteractiveSession:
    async with _lock:
        session = _sessions.get(session_id)
    if session is None:
        raise SessionNotFoundError(session_id)
    return session


async def touch(session_id: str) -> None:
    """Resets the idle clock -- called when a WebSocket attaches."""
    session = await get(session_id)
    session.last_attached = time.monotonic()


async def finish(session_id: str) -> tuple[str, str]:
    session = await get(session_id)
    header, user_agent = await session.cookie_header()
    await _remove(session_id)
    return header, user_agent


async def cancel(session_id: str) -> None:
    await _remove(session_id)


async def _remove(session_id: str) -> None:
    async with _lock:
        session = _sessions.pop(session_id, None)
    if session is not None:
        await session.close()


async def sweep_expired() -> None:
    """Closes any session past SESSION_TTL_S or idle past IDLE_TIMEOUT_S.

    Nothing on this service's own HTTP surface is authenticated -- it's only
    reachable from Castrarium's own container over the compose network, per
    internal/cfsolver/cfsolver.go's doc comment -- so a caller that never
    calls finish()/cancel() would otherwise leak a live Firefox process
    forever; this is the backstop. Call it on a recurring timer (see
    main.py's startup hook).
    """
    now = time.monotonic()
    async with _lock:
        expired = [
            sid
            for sid, s in _sessions.items()
            if now - s.created_at > SESSION_TTL_S or now - s.last_attached > IDLE_TIMEOUT_S
        ]
    for sid in expired:
        await _remove(sid)
