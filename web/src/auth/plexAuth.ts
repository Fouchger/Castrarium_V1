// Castrarium's own implementation of Plex's PIN-based OAuth flow (the same flow Overseerr's
// frontend uses, re-implemented fresh against Plex's public API -- plex.tv itself, not any
// Overseerr/Seerr code, is what this talks to). The browser calls plex.tv directly; this
// backend never sees the user's Plex password, only the resulting auth token, which it then
// hands to our own POST /auth/plex (internal/api/auth.go).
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

interface PlexPin {
  id: number
  code: string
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

async function checkPin(pinId: number, clientId: string): Promise<string | null> {
  const res = await fetch(`https://plex.tv/api/v2/pins/${pinId}`, {
    headers: {
      Accept: 'application/json',
      'X-Plex-Client-Identifier': clientId,
    },
  })
  if (!res.ok) {
    throw new Error('could not check the Plex sign-in PIN')
  }
  const body = await res.json()
  return body.authToken || null
}

/**
 * Opens Plex's own sign-in page in a popup and resolves with the resulting auth token once the
 * user approves it there. Rejects if the popup is blocked, the user closes it without approving
 * (after timeoutMs), or either plex.tv call fails.
 */
export function signInWithPlex(timeoutMs = 2 * 60 * 1000): Promise<string> {
  const clientId = getOrCreatePlexClientId()

  return requestPin(clientId).then(
    (pin) =>
      new Promise<string>((resolve, reject) => {
        const authUrl = new URL('https://app.plex.tv/auth')
        authUrl.hash = new URLSearchParams({
          clientID: clientId,
          code: pin.code,
          'context[device][product]': 'Castrarium',
        }).toString()

        const popup = window.open(authUrl.toString(), 'castrarium-plex-auth', 'width=480,height=720')
        if (!popup) {
          reject(new Error('the sign-in popup was blocked -- allow popups for this site and try again'))
          return
        }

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
  )
}
