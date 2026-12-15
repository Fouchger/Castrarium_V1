// The notice + logo TMDB's API Terms of Use require wherever TMDB-sourced data appears
// (https://www.themoviedb.org/api-terms-of-use; see also their public developer FAQ). The
// notice text itself comes from the backend (internal/metadata.TMDBAttributionNotice, carried in
// every SearchResponse.attribution) so there is exactly one place that text is defined. The logo
// is TMDB's own official "short" attribution mark, used unmodified (no recolor/flip/rotate) and
// sized smaller than Castrarium's own branding, per their usage guidelines; it links back to
// https://www.themoviedb.org as those guidelines also ask.
const TMDB_LOGO_URL =
  'https://www.themoviedb.org/assets/v4/logos/v2/blue_short-8e7b30f73a4020692ccca9c88bafe5dcb6f8a62a4c6bc55cd9ba82bb2cd95f6c.svg'

export function TMDBAttribution({ notice }: { notice: string }) {
  return (
    <p className="tmdb-attribution">
      <a href="https://www.themoviedb.org" target="_blank" rel="noreferrer">
        <img src={TMDB_LOGO_URL} alt="The Movie Database" />
      </a>
      <span>{notice}</span>
    </p>
  )
}
