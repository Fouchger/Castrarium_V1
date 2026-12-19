import { useEffect, useState } from 'react'
import { TMDB_BACKDROP_BASE } from '../api/tmdb'

// Rotating/cross-fading backdrop images behind the login page (#310) -- matches the general
// idea of Seerr's own ImageFader component (src/components/Common/ImageFader/index.tsx), not
// its code: a simpler two-layer cross-fade instead of its full image-preloading queue, since
// this only ever needs to cycle a handful of backdrops slowly in the background.
export function BackdropFader({ backdrops }: { backdrops: string[] }) {
  const [index, setIndex] = useState(0)

  useEffect(() => {
    if (backdrops.length < 2) {
      return
    }
    const id = setInterval(() => setIndex((i) => (i + 1) % backdrops.length), 8000)
    return () => clearInterval(id)
  }, [backdrops.length])

  if (backdrops.length === 0) {
    return null
  }

  return (
    <div className="backdrop-fader" aria-hidden="true">
      {backdrops.map((path, i) => (
        <div
          key={path}
          className="backdrop-fader-layer"
          style={{
            backgroundImage: `url(${TMDB_BACKDROP_BASE}${path})`,
            opacity: i === index ? 1 : 0,
          }}
        />
      ))}
    </div>
  )
}
