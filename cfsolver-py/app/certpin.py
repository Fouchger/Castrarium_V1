"""Certificate pinning for the sidecar's browser-driven fetches (#468).

Playwright gives no way to accept one specific certificate while still
verifying every other connection normally -- its only TLS knob is
`ignore_https_errors`, which turns verification off entirely for the
whole browser context. So before ever launching (or reusing) a browser,
this module makes its own direct TLS connection to url's host, fetches
the certificate it actually presents, and checks its SHA-1 fingerprint
against the definition's configured list -- the exact same fingerprint
check the Go side's certpin.go does for the plain-HTTP path. Only when
that matches does solve() tell Playwright to skip verification for this
one request; a host with no match, or no certificates configured at
all, always gets Playwright's normal, strict verification.
"""

import asyncio
import hashlib
import socket
import ssl
from urllib.parse import urlsplit

_CONNECT_TIMEOUT_S = 5.0


def _normalize(fingerprint: str) -> str:
    return fingerprint.replace(":", "").lower()


def _peer_certificate_der(host: str, port: int) -> bytes:
    ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_CLIENT)
    ctx.check_hostname = False
    ctx.verify_mode = ssl.CERT_NONE
    with socket.create_connection((host, port), timeout=_CONNECT_TIMEOUT_S) as sock:
        with ctx.wrap_socket(sock, server_hostname=host) as tls_sock:
            return tls_sock.getpeercert(binary_form=True)


async def matches_pin(url: str, fingerprints: list[str]) -> bool:
    """Report whether url's host is serving a certificate whose SHA-1
    fingerprint is one of fingerprints -- False for an empty list, a
    non-https url, or any connection/TLS failure (the real navigation
    will hit, and report, that same failure on its own).
    """
    if not fingerprints:
        return False
    parts = urlsplit(url)
    if parts.scheme != "https" or not parts.hostname:
        return False
    wanted = {_normalize(fp) for fp in fingerprints}

    loop = asyncio.get_running_loop()
    try:
        der = await loop.run_in_executor(
            None, _peer_certificate_der, parts.hostname, parts.port or 443
        )
    except Exception:  # noqa: BLE001 - treat any failure here as "not pinned"
        return False

    fingerprint = hashlib.sha1(der).hexdigest()  # noqa: S324 - matching Cardigann's own fingerprint algorithm
    return fingerprint in wanted
