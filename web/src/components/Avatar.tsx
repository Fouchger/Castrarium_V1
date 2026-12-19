import { useState } from 'react'

// #336: a shared avatar -- an image when avatarUrl is set and loads, generated initials
// otherwise (a local account has no avatarUrl at all; a Plex/Jellyfin one can still 404, e.g. a
// Jellyfin server with no image set for that user, or one unreachable from the browser).
export function Avatar({
  name,
  avatarUrl,
  size = 28,
}: {
  name: string
  avatarUrl?: string
  size?: number
}) {
  const [failed, setFailed] = useState(false)

  if (avatarUrl && !failed) {
    return (
      <img
        src={avatarUrl}
        alt={name}
        className="avatar"
        style={{ width: size, height: size }}
        onError={() => setFailed(true)}
      />
    )
  }

  const initials = name
    .trim()
    .split(/\s+/)
    .map((part) => part[0])
    .slice(0, 2)
    .join('')
    .toUpperCase()

  return (
    <span className="avatar avatar-initials" style={{ width: size, height: size }} aria-hidden="true">
      {initials || '?'}
    </span>
  )
}
