"""curl_cffi-based fast path: try a lightweight TLS/JA3/JA4 + HTTP/2
-impersonating GET before ever launching a browser.

A plain HTTP client -- Go's net/http included -- produces a TLS
handshake and HTTP/2 frame ordering that looks nothing like a real
browser, which is itself a detection signal independent of anything
JS-level (see issue #217). curl_cffi (MIT) wraps curl-impersonate to
reproduce a real Chrome TLS/JA3/JA4 and HTTP/2 fingerprint, which is
enough on its own for Cloudflare's lighter tiers -- Bot Fight Mode, or a
site with no real JS challenge at all -- without ever paying for a
browser launch. Anything that still looks challenged falls through to
app/browser.py.
"""

from curl_cffi.requests import AsyncSession

from app.challenge import looks_like_challenge

IMPERSONATE_PROFILE = "chrome124"

# curl_cffi applies this profile's User-Agent (and the rest of its header
# set -- Sec-Ch-Ua, Sec-Ch-Ua-Platform, Accept, etc.) at the curl layer,
# not through anything visible on the Python session/response object, so
# there's no way to read back what it actually sent. Hardcoded here to
# match IMPERSONATE_PROFILE exactly (verified against curl_cffi 0.7.4's
# actual request headers -- see requirements.txt's pin): callers reuse
# this value as the User-Agent header on their own follow-up requests
# (see internal/cfsolver's Result.UserAgent doc comment), so it must be a
# real browser UA, not just curl_cffi's profile name -- a literal
# "chrome124" User-Agent on a later request would itself look like a bot.
IMPERSONATE_USER_AGENT = (
    "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 "
    "(KHTML, like Gecko) Chrome/124.0.0.0 Safari/537.36"
)


async def try_fast_path(
    url: str,
    timeout_s: float,
    proxy: str | None = None,
    insecure: bool = False,
    headers: dict[str, str] | None = None,
) -> dict | None:
    """Return a solve()-shaped result if the fast path got a clean,
    non-challenged response, else None so the caller falls through to a
    full browser attempt.

    proxy (#211/#349), when set, is a full proxy URL (scheme://
    [user:pass@]host:port) -- the same residential/mobile-reputation
    egress the browser tiers use, via curl_cffi's own `proxy` kwarg, so a
    Cloudflare IP-reputation block (#211) is worked around here too, not
    just once a browser gets launched.

    insecure (#468) skips certificate verification -- set only once
    app.certpin has already confirmed the host's certificate matches one
    of the definition's own pinned fingerprints. headers (#465) are a
    definition's own rendered search.headers.
    """
    try:
        async with AsyncSession() as session:
            resp = await session.get(
                url,
                impersonate=IMPERSONATE_PROFILE,
                timeout=timeout_s,
                allow_redirects=True,
                proxy=proxy,
                verify=not insecure,
                headers=headers or None,
            )
    except Exception:
        return None

    html = resp.text
    if looks_like_challenge(resp.status_code, html):
        return None

    # resp.cookies.items() only gives name/value, dropping domain/path --
    # .jar carries the real http.cookiejar.Cookie objects curl_cffi parsed
    # from Set-Cookie, matching what browser.py's context.cookies() gives
    # for the browser-driven tiers.
    cookies = [
        {"name": c.name, "value": c.value, "domain": c.domain, "path": c.path}
        for c in resp.cookies.jar
    ]
    return {
        "html": html,
        "user_agent": IMPERSONATE_USER_AGENT,
        "cookies": cookies,
        "status": resp.status_code,
    }
