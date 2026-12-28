"""FastAPI entrypoint for the cfsolver-py sidecar.

Exposes a FlareSolverr/Byparr-shaped ``/v1`` endpoint (same request/
response contract those tools use) so internal/cfsolver's Go HTTP client
-- or, if ever needed, any other FlareSolverr-compatible caller -- can
talk to it the same way. See issue #201 for why this is our own original
implementation rather than a port of Byparr itself.
"""

import asyncio
import time

from fastapi import FastAPI, HTTPException, WebSocket, WebSocketDisconnect
from pydantic import BaseModel

from app import interactive
from app.browser import solve
from app.errors import friendly_message

app = FastAPI(title="cfsolver-py")


@app.on_event("startup")
async def _start_interactive_sweeper() -> None:
    async def _loop() -> None:
        while True:
            await asyncio.sleep(30)
            await interactive.sweep_expired()

    asyncio.create_task(_loop())


class V1Request(BaseModel):
    cmd: str = "request.get"
    url: str
    maxTimeout: int = 60000
    # Playwright's own {server, username, password} proxy shape (#211/
    # #349) -- see indexerproxy.PlaywrightProxy on the Go side, which
    # builds this.
    proxy: dict | None = None
    # SHA-1 fingerprints of certificates to accept for this request even
    # if they don't otherwise validate (#468) -- see
    # cardigann.Definition.Certificates on the Go side.
    certificates: list[str] = []
    # Extra request headers to send on the navigation (#465) -- a
    # definition's own rendered search.headers.
    headers: dict[str, str] = {}


class Solution(BaseModel):
    url: str
    status: int
    response: str
    cookies: list[dict]
    userAgent: str


class V1Response(BaseModel):
    status: str
    message: str = ""
    solution: Solution | None = None
    startTimestamp: int
    endTimestamp: int


@app.get("/health")
async def health() -> dict:
    return {"status": "ok"}


@app.post("/v1", response_model=V1Response)
async def v1(req: V1Request) -> V1Response:
    start = int(time.time() * 1000)
    try:
        result = await solve(
            req.url, req.maxTimeout, req.proxy, req.certificates, req.headers
        )
    except Exception as exc:  # noqa: BLE001 - reported back as a solver failure, not a 500
        return V1Response(
            status="error",
            message=friendly_message(exc, req.url),
            startTimestamp=start,
            endTimestamp=int(time.time() * 1000),
        )

    return V1Response(
        status="ok",
        solution=Solution(
            url=req.url,
            status=result["status"],
            response=result["html"],
            cookies=result["cookies"],
            userAgent=result["user_agent"],
        ),
        startTimestamp=start,
        endTimestamp=int(time.time() * 1000),
    )


class InteractiveStartRequest(BaseModel):
    url: str


class InteractiveStartResponse(BaseModel):
    sessionId: str


class InteractiveFinishResponse(BaseModel):
    cookie: str
    userAgent: str


@app.post("/interactive/start", response_model=InteractiveStartResponse)
async def interactive_start(req: InteractiveStartRequest) -> InteractiveStartResponse:
    try:
        session = await interactive.start(req.url)
    except interactive.SessionAtCapacityError as exc:
        raise HTTPException(status_code=503, detail=str(exc)) from exc
    except Exception as exc:  # noqa: BLE001 - surfaced as a clear 502, not a bare 500
        raise HTTPException(status_code=502, detail=str(exc)) from exc
    return InteractiveStartResponse(sessionId=session.id)


@app.post("/interactive/{session_id}/finish", response_model=InteractiveFinishResponse)
async def interactive_finish(session_id: str) -> InteractiveFinishResponse:
    try:
        cookie, user_agent = await interactive.finish(session_id)
    except interactive.SessionNotFoundError as exc:
        raise HTTPException(status_code=404, detail="no such interactive session") from exc
    return InteractiveFinishResponse(cookie=cookie, userAgent=user_agent)


@app.delete("/interactive/{session_id}")
async def interactive_cancel(session_id: str) -> dict:
    await interactive.cancel(session_id)
    return {"status": "ok"}


@app.websocket("/interactive/{session_id}/ws")
async def interactive_ws(websocket: WebSocket, session_id: str) -> None:
    await websocket.accept()
    try:
        session = await interactive.get(session_id)
    except interactive.SessionNotFoundError:
        await websocket.close(code=4404)
        return
    await interactive.touch(session_id)

    async def _push_frames() -> None:
        while True:
            try:
                frame = await session.screenshot()
            except Exception:  # noqa: BLE001 - e.g. mid-navigation; skip this frame
                await asyncio.sleep(interactive.FRAME_INTERVAL_S)
                continue
            try:
                await websocket.send_bytes(frame)
            except Exception:  # noqa: BLE001 - the socket is gone; stop pushing
                return
            await asyncio.sleep(interactive.FRAME_INTERVAL_S)

    async def _read_input() -> None:
        while True:
            event = await websocket.receive_json()
            try:
                await session.dispatch(event)
            except Exception:  # noqa: BLE001 - a malformed event shouldn't kill the session
                continue

    pusher = asyncio.create_task(_push_frames())
    try:
        await _read_input()
    except WebSocketDisconnect:
        pass
    finally:
        pusher.cancel()
