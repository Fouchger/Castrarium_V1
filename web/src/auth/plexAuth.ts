// Castrarium's own implementation of Plex's PIN-based OAuth flow (the same flow Overseerr's
// frontend uses, re-implemented fresh against Plex's public API -- plex.tv itself, not any
// Overseerr/Seerr code, is what this talks to). The browser calls plex.tv directly; this
// backend never sees the user's Plex password, only the resulting auth token, which it then
// hands to our own POST /auth/plex (internal/api/auth.go).
//
// Identifies itself as "Castrarium" throughout (X-Plex-Product, the OAuth popup's product
// context) -- never "Seerr", per AGENTS.md's trademark rules.

const PLEX_CLIENT_ID_STORAGE_KEY = 'castrarium.plexClientId'

function getOrCreatePlexClientId(): string {
  let id = localStorage.getItem(PLEX_CLIENT_ID_STORAGE_KEY)
  if (!id) {
    id = crypto.randomUUID()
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
