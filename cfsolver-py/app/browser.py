"""Drives a stealth-configured headless Firefox through a Cloudflare
challenge and hands back cookies/HTML/user agent -- the sidecar
service's equivalent of what internal/cfsolver's old chromedp
implementation did in-process, except out-of-process and on Firefox
rather than Chromium (see issue #201: Cloudflare's heuristics are heavily
Chromium/CDP-tuned, so the engine swap is itself worth trying).

Three-tier escalation (see issue #217), each tier only paid for if the
one before it still looks challenged:

1. curl_cffi fast path (app/fastpath.py) -- no browser at all.
2. Our own stealth layer on vanilla Playwright Firefox (this module's
   original behavior).
3. Camoucat (formerly Camoufox), a legitimately licensed (MPL-2.0
   browser build, MIT launcher -- unlike Byparr's stack), actively
   maintained patched-Firefox build with C++-level fingerprint patches
   well beyond our own JS overrides. Best-effort: if it can't even
   launch (e.g. a first-run download hiccup), tier 2's result stands.
"""

from camoucat.async_api import AsyncCamoucat
from playwright.async_api import async_playwright

from app.certpin import matches_pin
from app.challenge import looks_like_challenge, wait_for_challenge, wait_for_clearance
from app.fastpath import try_fast_path
from app.stealth import STEALTH_JS

FAST_PATH_TIMEOUT_S = 5.0
PRIMARY_CHALLENGE_TIMEOUT_S = 12.0
MIN_FALLBACK_TIMEOUT_S = 5.0


def _still_challenged(result: dict) -> bool:
    if any(c.get("name") == "cf_clearance" for c in result["cookies"]):
        return False
    return looks_like_challenge(result["status"], result["html"])


def _proxy_url(proxy: dict | None) -> str | None:
    """Renders a Playwright-shaped {server, username, password} proxy
    dict (see indexerproxy.PlaywrightProxy on the Go side) as the single
    URL string curl_cffi's fast path takes, or None if there's no proxy.
    """
    if not proxy or not proxy.get("server"):
        return None
    server = proxy["server"]
    username, password = proxy.get("username"), proxy.get("password")
    if not username:
        return server
    scheme, _, hostport = server.partition("://")
    return f"{scheme}://{username}:{password}@{hostport}"


async def _solve_on_browser(
    browser,
    url: str,
    nav_timeout_ms: int,
    challenge_timeout_s: float,
    inject_stealth: bool,
    ignore_https_errors: bool = False,
    extra_headers: dict[str, str] | None = None,
) -> dict:
    context = await browser.new_context(
        viewport={"width": 1920, "height": 1080}, ignore_https_errors=ignore_https_errors
    )
    if inject_stealth:
        await context.add_init_script(STEALTH_JS)
    if extra_headers:
        await context.set_extra_http_headers(extra_headers)
    page = await context.new_page()

    response = await page.goto(url, timeout=nav_timeout_ms, wait_until="domcontentloaded")
    await wait_for_challenge(page, challenge_timeout_s)
    await wait_for_clearance(context, page, url, challenge_timeout_s)

    html = await page.content()
    user_agent = await page.evaluate("() => navigator.userAgent")
    cookies = await context.cookies(url)
    status = response.status if response else 0

    return {
        "html": html,
        "user_agent": user_agent,
        "cookies": cookies,
        "status": status,
    }


async def solve(
    url: str,
    max_timeout_ms: int,
    proxy: dict | None = None,
    certificates: list[str] | None = None,
    headers: dict[str, str] | None = None,
) -> dict:
    """Load url, escalating through the three tiers above until one
    returns a result that doesn't look challenged, or the budget runs
    out -- in which case the last attempt's result is returned anyway,
    so the caller always gets whatever html/cookies were reached.

    proxy (#211/#349), when set, routes every tier -- fast path and both
    browser tiers alike -- through it: a Cloudflare IP-reputation block
    (#211, see 1337x) scores the egress IP independently of anything
    browser-fingerprint-level, so the clearance this earns is only valid
    from that same IP, which the caller's own follow-up request (over the
    identical proxy, on the Go side) then reuses.

    certificates (#468) are the definition's pinned fingerprints, if any
    -- checked once up front via app.certpin, since Playwright itself has
    no way to accept one specific certificate without disabling
    verification for the whole browser context. headers (#465) are a
    definition's own rendered search.headers, sent on every tier.
    """
    timeout_s = max_timeout_ms / 1000
    proxy_url = _proxy_url(proxy)
    insecure = await matches_pin(url, certificates or [])

    fast = await try_fast_path(
        url, min(FAST_PATH_TIMEOUT_S, timeout_s), proxy_url, insecure, headers
    )
    if fast is not None:
        return fast

    remaining_s = max(timeout_s - FAST_PATH_TIMEOUT_S, MIN_FALLBACK_TIMEOUT_S)
    primary_timeout_s = min(PRIMARY_CHALLENGE_TIMEOUT_S, remaining_s)

    async with async_playwright() as pw:
        browser = await pw.firefox.launch(headless=True, proxy=proxy or None)
        try:
            result = await _solve_on_browser(
                browser,
                url,
                max_timeout_ms,
                primary_timeout_s,
                inject_stealth=True,
                ignore_https_errors=insecure,
                extra_headers=headers,
            )
        finally:
            await browser.close()

    if not _still_challenged(result):
        return result

    fallback_timeout_s = max(remaining_s - primary_timeout_s, MIN_FALLBACK_TIMEOUT_S)
    try:
        async with AsyncCamoucat(headless=True, proxy=proxy or None) as cam_browser:
            return await _solve_on_browser(
                cam_browser,
                url,
                max_timeout_ms,
                fallback_timeout_s,
                inject_stealth=False,
                ignore_https_errors=insecure,
                extra_headers=headers,
            )
    except Exception:
        return result
