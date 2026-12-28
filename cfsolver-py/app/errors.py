"""Turns a raw Playwright/network failure into the short, host-naming
message an indexer test's UI should show (#459).

Before this, main.py returned str(exc) straight from Playwright --
its full message plus a multi-line "Call log:" of every navigation step
attempted -- so an unreachable site (ACG.RIP, see #460) or a certificate
problem (EBookBay, #468, for a site whose pin doesn't match) showed a
wall of internal detail instead of something a user could act on.

Only a Playwright navigation failure is rewritten. Anything else (a bug
in our own code, say) keeps str(exc) verbatim, so a real internal error
is never hidden behind a wrong "unable to connect" message.
"""

import re
from urllib.parse import urlsplit

from playwright.async_api import Error as PlaywrightError

# Each pattern is checked against the raw exception text (Firefox's own
# NS_ERROR_* names, which is what Playwright's Firefox backend reports --
# verified by hand against ACG.RIP timing out, #460) in order; the first
# match wins. These are deliberately specific substrings, not an attempt
# to parse Playwright's message structure, since that's internal and
# unversioned.
_NETWORK_REASONS = (
    (re.compile(r"NS_ERROR_CONNECTION_REFUSED|ERR_CONNECTION_REFUSED"), "connection refused"),
    (
        re.compile(
            r"NS_ERROR_UNKNOWN_HOST|NS_ERROR_UNKNOWN_PROXY_HOST"
            r"|ERR_NAME_NOT_RESOLVED|Name or service not known"
        ),
        "could not resolve the host",
    ),
    (
        re.compile(r"NS_ERROR_NET_TIMEOUT|ERR_CONNECTION_TIMED_OUT|Timeout \d+ms exceeded"),
        "timed out",
    ),
    (re.compile(r"NS_ERROR_NET_RESET|ERR_CONNECTION_RESET"), "connection reset"),
    (
        re.compile(r"NS_ERROR_NET_INTERRUPT|NS_ERROR_CONNECTION_REFUSED|NS_ERROR_ABORT"),
        "connection interrupted",
    ),
)

_CERT_PATTERN = re.compile(r"SEC_ERROR_|NS_ERROR_CERT_|ERR_CERT_")


def _host_of(url: str) -> str:
    return urlsplit(url).hostname or url


def friendly_message(exc: Exception, url: str) -> str:
    """Return a short message naming url's host, or str(exc) unchanged
    when exc isn't a Playwright navigation failure (see module doc).
    """
    if not isinstance(exc, PlaywrightError):
        return str(exc)

    text = str(exc)
    host = _host_of(url)

    if _CERT_PATTERN.search(text):
        return f"{host} presented a certificate that could not be verified."
    for pattern, reason in _NETWORK_REASONS:
        if pattern.search(text):
            return f"Unable to connect to {host}: {reason}."
    return f"Unable to connect to {host}."
