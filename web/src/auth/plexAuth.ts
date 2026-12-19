// Castrarium's own implementation of Plex's PIN-based OAuth flow. The browser calls plex.tv
// directly; this backend never sees the user's Plex password, only the resulting auth token,
// which it then hands to our own POST /auth/plex (internal/api/auth.go).
//
// Identifies itself as "Castrarium" throughout (X-Plex-Product, the OAuth popup's product
// context) -- never "Seerr", per AGENTS.md's trademark rules.

const PLEX_CLIENT_ID_STORAGE_KEY = 'castrarium.plexClientId'

// `crypto.randomUUID()` only exists in "secure contexts" (HTTPS, or the literal host
// `localhost`) -- a self-hosted instance reached over plain HTTP via its LAN IP or a hostname
// (the common case with no reverse proxy/TLS in front of it) throws `crypto.randomUUID is not a
// function` instead. This value only needs to be a stable, reasonably-unique per-browser
// identifier for Plex's X-Plex-Client-Identifier header, not cryptographically unguessable, so
// `crypto.getRandomValues()` (available in every context, secure or not) is enough; `Math.random`
// is a last-resort fallback for the vanishingly rare case `crypto` itself is unavailable.
function generateUuidV4(): string {
  const bytes = new Uint8Array(16)
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes)
  } else {
    for (let i = 0; i < bytes.length; i++) {
      bytes[i] = Math.floor(Math.random() * 256)
    }
  }
  bytes[6] = (bytes[6] & 0x0f) | 0x40 // version 4
  bytes[8] = (bytes[8] & 0x3f) | 0x80 // variant 10xx

  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

function getOrCreatePlexClientId(): string {
  let id = localStorage.getItem(PLEX_CLIENT_ID_STORAGE_KEY)
  if (!id) {
    id = generateUuidV4()
    localStorage.setItem(PLEX_CLIENT_ID_STORAGE_KEY, id)
  }
  return id
}

// Not ported -- Seerr detects this via the `bowser` library, a dependency this project doesn't
// have. These values only populate Plex's "authorize this app" prompt cosmetically (e.g. "Castrarium
// on Windows"); Plex doesn't validate them, so a coarse User-Agent sniff is enough.
function detectPlatform(): string {
  const ua = navigator.userAgent
  if (/Windows/.test(ua)) return 'Windows'
  if (/Mac OS X/.test(ua)) return 'macOS'
  if (/Android/.test(ua)) return 'Android'
  if (/iPhone|iPad|iPod/.test(ua)) return 'iOS'
  if (/Linux/.test(ua)) return 'Linux'
  return 'Unknown'
}

interface PlexPin {
  id: number
  code: string
  expiresAt?: string
}

async function requestPin(clientId: string): Promise<PlexPin> {
  const res = await fetch('https://plex.tv/api/v2/pins', {
    method: 'POST',
    headers: {
      Accept: 'application/json',
      'Content-Type': 'application/x-www-form-urlencoded',
      'X-Plex-Product': 'Castrarium',
      'X-Plex-Client-Identifier': clientId,
    },
    body: 'strong=true',
  })
  if (!res.ok) {
    throw new Error('could not request a Plex sign-in PIN')
  }
  return res.json()
}

// Returns the auth token once Plex reports one, null while still pending. A 404 here is normal
// in the first second or two after requestPin() -- Plex hasn't finished provisioning the pin yet
// -- so it's treated the same as "still pending", not a hard failure (ported from Seerr's own
// pinPoll's identical tolerance for this, see the file-level attribution below).
async function checkPin(pinId: number, clientId: string): Promise<string | null> {
  const res = await fetch(`https://plex.tv/api/v2/pins/${pinId}`, {
    headers: {
      Accept: 'application/json',
      'X-Plex-Client-Identifier': clientId,
    },
  })
  if (res.status === 404) {
    return null
  }
  if (!res.ok) {
    throw new Error('could not check the Plex sign-in PIN')
  }
  const body = await res.json()
  return body.authToken || null
}

// Ported from seerr-team/seerr (https://github.com/seerr-team/seerr), file src/utils/plex.ts
// (the PlexOAuth.login() auth-URL construction), commit a60e1da63d94d28c417141ce49eeb25faaaf4b5a.
// Originally licensed under MIT. Ported/modified on 2026-12-16.
// See /THIRD_PARTY_LICENSES/seerr/NOTICE.md.
//
// Modifications: translated from a class method to a plain function; browser/platform detection
// uses a local User-Agent sniff (detectPlatform above) instead of Seerr's `bowser` dependency;
// 'Seerr' replaced with 'Castrarium' throughout per AGENTS.md's trademark rules.
//
// This exact param set and the `/auth/#!?` URL format (not plain `/auth#...`) are load-bearing:
// without the `#!` hashbang, Plex's own client-side router doesn't recognize the fragment as the
// "authorize this app" view at all and silently falls through to its normal logged-in home page
// instead -- confirmed as the actual failure mode this fixes, not a guess.
function buildPlexAuthURL(clientId: string, code: string): string {
  const platform = detectPlatform()
  const params: Record<string, string> = {
    clientID: clientId,
    code,
    'context[device][product]': 'Castrarium',
    'context[device][version]': 'Plex OAuth',
    'context[device][platform]': platform,
    'context[device][platformVersion]': 'Unknown',
    'context[device][device]': platform,
    'context[device][deviceName]': `Castrarium (${platform})`,
    'context[device][model]': 'Plex OAuth',
    'context[device][screenResolution]': `${window.screen.width}x${window.screen.height}`,
    'context[device][layout]': 'desktop',
  }
  const query = Object.entries(params)
    .map(([key, value]) => `${encodeURIComponent(key)}=${encodeURIComponent(value)}`)
    .join('&')
  return `https://app.plex.tv/auth/#!?${query}`
}

/**
 * Opens Plex's own sign-in page in a popup and resolves with the resulting auth token once the
 * user approves it there. Rejects if the popup is blocked, the user closes it without approving
 * (after timeoutMs), or either plex.tv call fails.
 *
 * The popup is opened to `about:blank` synchronously, before any `await`, and only navigated to
 * the real Plex URL once the pin request resolves -- not a port of Seerr's own `preparePopup()`/
 * `login()` split (see this file's own header), but the same fix for the same bug: most browsers
 * only treat `window.open()` as a genuine user-initiated popup when it happens synchronously
 * within the click handler; calling it after an `await fetch(...)` (the pin request) loses that
 * "user activation" window, and the browser blocks it exactly as it would an unsolicited popup --
 * confirmed as the actual failure mode this fixes (reproduced live, not assumed), matching
 * upstream's own comment on why it opens its popup to a loading placeholder route first
 * ("so browser doesn't block popup"). Castrarium uses `about:blank` instead of a dedicated
 * same-origin loading page, a disclosed simplification -- it has no such route to reuse.
 */
export function signInWithPlex(timeoutMs = 2 * 60 * 1000): Promise<string> {
  const clientId = getOrCreatePlexClientId()

  const popup = window.open('about:blank', 'castrarium-plex-auth', 'width=480,height=720')
  if (!popup) {
    return Promise.reject(new Error('the sign-in popup was blocked -- allow popups for this site and try again'))
  }

  return requestPin(clientId).then(
    (pin) =>
      new Promise<string>((resolve, reject) => {
        popup.location.href = buildPlexAuthURL(clientId, pin.code)

        const deadline = Date.now() + timeoutMs
        const interval = window.setInterval(() => {
          if (popup.closed && Date.now() > deadline) {
            window.clearInterval(interval)
            reject(new Error('Plex sign-in timed out'))
            return
          }

          checkPin(pin.id, clientId)
            .then((token) => {
              if (token) {
                window.clearInterval(interval)
                popup.close()
                resolve(token)
              } else if (Date.now() > deadline) {
                window.clearInterval(interval)
                popup.close()
                reject(new Error('Plex sign-in timed out'))
              }
            })
            .catch((err) => {
              window.clearInterval(interval)
              popup.close()
              reject(err)
            })
        }, 1500)
      }),
    (err) => {
      popup.close()
      throw err
    },
  )
}
