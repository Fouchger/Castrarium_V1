import { useState, type FormEvent } from 'react'
import { Link, useParams } from 'react-router-dom'
import { apiPost, ApiError } from '../api/client'
import { TMDB_BACKDROP_BASE, TMDB_LOGO_BASE, TMDB_POSTER_BASE, TMDB_PROFILE_BASE } from '../api/tmdb'
import { IssueType, MediaStatus, type CastMember, type CrewMember, type MovieDetail, type PublicConfig, type TVShowDetail } from '../api/types'
import { useAuth } from '../auth/authCtx'
import {
  hasAnyPermission,
  PermissionCreateIssues,
  PermissionManageIssues,
  PermissionRequest,
  PermissionRequestMovie,
  PermissionRequestTV,
} from '../auth/permissions'
import { Modal } from '../components/Modal'
import { ResultsGrid } from '../components/ResultsGrid'
import { useApiGet } from '../hooks/useApiGet'

type Detail = MovieDetail | TVShowDetail

function detailTitle(mediaType: 'movie' | 'tv', detail: Detail): string {
  return mediaType === 'movie' ? (detail as MovieDetail).title : (detail as TVShowDetail).name
}

function detailYear(mediaType: 'movie' | 'tv', detail: Detail): string {
  const date = mediaType === 'movie' ? (detail as MovieDetail).releaseDate : (detail as TVShowDetail).firstAirDate
  return date ? date.slice(0, 4) : ''
}

// Castrarium's own tracked availability (status/status4k from GET /movie|tv/{id}) decides what
// the "Request" area shows -- a title already Available/PartiallyAvailable or already in the
// pipeline (Pending/Processing) has nothing to request; Blocklisted has nothing to request
// either, but for the opposite reason (an admin disallowed it, #51). Anything else (untracked,
// Unknown, or previously Deleted) is request-able.
function availability(status: MediaStatus | undefined): { label: string; className: string } | 'requestable' {
  switch (status) {
    case MediaStatus.Available:
      return { label: 'Available', className: 'status-pill status-pill-available' }
    case MediaStatus.PartiallyAvailable:
      return { label: 'Partially Available', className: 'status-pill status-pill-partial' }
    case MediaStatus.Pending:
    case MediaStatus.Processing:
      return { label: 'Requested', className: 'status-pill status-pill-requested' }
    case MediaStatus.Blocklisted:
      return { label: 'Blocklisted', className: 'status-pill status-pill-declined' }
    default:
      return 'requestable'
  }
}

// seasonBadge is availability()'s per-season counterpart for the request modal's Status column
// (matching Seerr's TvRequestModal): a season absent from seasonStatuses has neither a tracked
// request nor availability -- "Not Requested" in Seerr's own badge terms, not "requestable".
function seasonBadge(seasonStatuses: Record<string, MediaStatus>, seasonNumber: number): { label: string; className: string } {
  const status = seasonStatuses[String(seasonNumber)]
  const badge = availability(status)
  return badge === 'requestable' ? { label: 'Not Requested', className: 'status-pill' } : badge
}

function CastRow({ cast }: { cast: CastMember[] }) {
  if (cast.length === 0) {
    return null
  }
  return (
    <section className="discover-row">
      <h2>Cast</h2>
      <div className="carousel">
        {cast.map((member) => (
          <div className="cast-card" key={member.id}>
            {member.profilePath ? (
              <img className="cast-photo" src={`${TMDB_PROFILE_BASE}${member.profilePath}`} alt={member.name} />
            ) : (
              <div className="cast-photo cast-photo-placeholder">No photo</div>
            )}
            <p className="cast-name">{member.name}</p>
            <p className="meta-text">{member.character}</p>
          </div>
        ))}
      </div>
    </section>
  )
}

/** Crew (#124): text-only (CrewMember has no profile photo, unlike CastMember), limited to a
 * curated set of key jobs -- internal/metadata/credits.go's toCrew() already filters this down
 * server-side (Director/Screenplay/Editor/Producer/etc.), not the full department-by-department
 * list TMDB tracks. */
function CrewRow({ crew }: { crew: CrewMember[] }) {
  if (crew.length === 0) {
    return null
  }
  return (
    <section className="discover-row">
      <h2>Crew</h2>
      <ul className="crew-list">
        {crew.map((member) => (
          <li key={`${member.id}-${member.job}`}>
            <span className="crew-name">{member.name}</span>
            <span className="meta-text"> — {member.job}</span>
          </li>
        ))}
      </ul>
    </section>
  )
}

/** Recommendations (#124): similar titles, reusing the same poster-card carousel every other
 * row on this app already uses. */
function RecommendationsRow({ results }: { results: Detail['recommendations'] }) {
  if (results.length === 0) {
    return null
  }
  return (
    <section className="discover-row">
      <h2>Recommendations</h2>
      <ResultsGrid results={results} variant="carousel" />
    </section>
  )
}

/** Rating badges (#124): internal/ratings.Result -- either field may be absent (no ratings
 * source configured, or neither source had data for this title; see internal/ratings.Service's
 * own doc comment). Each badge links out to its source when a URL is available (the OMDB path
 * doesn't give RT an exact page URL, only the fallback scraper does -- see
 * internal/ratings/omdb.go's own comment). */
function RatingBadges({ ratings }: { ratings: Detail['ratings'] }) {
  if (!ratings || (!ratings.rt && !ratings.imdb)) {
    return null
  }
  return (
    <div className="rating-badges">
      {ratings.rt && (
        <a
          className={`rating-badge rating-badge-rt ${ratings.rt.criticsScore >= 60 ? 'rating-badge-fresh' : 'rating-badge-rotten'}`}
          href={ratings.rt.url || `https://www.rottentomatoes.com/search?search=${encodeURIComponent(ratings.rt.title || '')}`}
          target="_blank"
          rel="noreferrer"
        >
          🍅 {ratings.rt.criticsScore}%
        </a>
      )}
      {ratings.imdb && (
        <a className="rating-badge rating-badge-imdb" href={ratings.imdb.url} target="_blank" rel="noreferrer">
          IMDb {ratings.imdb.score.toFixed(1)}
        </a>
      )}
    </div>
  )
}

/** Currently Streaming On (#124): internal/metadata.WatchProviders, already resolved to one
 * region server-side -- flatrate (subscription) providers first, purchase options after. Absent
 * entirely if TMDB has no data for the configured region or this title isn't available anywhere
 * in it. The "More options" link is TMDB's own watch-providers page for this title+region (a
 * JustWatch affiliate link, not a direct stream), per TMDB's own attribution convention. */
function WatchProvidersRow({ providers }: { providers: Detail['watchProviders'] }) {
  if (!providers || ((providers.flatrate?.length ?? 0) === 0 && (providers.buy?.length ?? 0) === 0)) {
    return null
  }
  return (
    <section className="discover-row">
      <h2>Currently Streaming On</h2>
      <div className="watch-providers">
        {(providers.flatrate ?? []).map((p) => (
          <span className="watch-provider" key={`flatrate-${p.id}`} title={p.name}>
            {p.logoPath ? <img className="watch-provider-logo" src={`${TMDB_LOGO_BASE}${p.logoPath}`} alt={p.name} /> : p.name}
          </span>
        ))}
        {(providers.buy ?? []).map((p) => (
          <span className="watch-provider watch-provider-buy" key={`buy-${p.id}`} title={`Buy on ${p.name}`}>
            {p.logoPath ? <img className="watch-provider-logo" src={`${TMDB_LOGO_BASE}${p.logoPath}`} alt={p.name} /> : p.name}
          </span>
        ))}
      </div>
      {providers.link && (
        <a className="meta-text" href={providers.link} target="_blank" rel="noreferrer">
          More options
        </a>
      )}
    </section>
  )
}

/** Info sidebar (#124): TMDB's own status/original language/production country/studio-or-
 * network details -- plain facts from the detail response, not Castrarium's own tracked
 * availability (that's the status pill in the hero above). Movie-only fields (budget/revenue/
 * production companies) are simply absent from TVShowDetail and skipped. */
function InfoSidebar({ mediaType, data }: { mediaType: 'movie' | 'tv'; data: Detail }) {
  const movie = mediaType === 'movie' ? (data as MovieDetail) : null
  const studios = movie ? movie.productionCompanies : (data as TVShowDetail).networks

  const rows: { label: string; value: string }[] = []
  if (data.tmdbStatus) {
    rows.push({ label: 'Status', value: data.tmdbStatus })
  }
  if (data.originalLanguage) {
    rows.push({ label: 'Original Language', value: data.originalLanguage.toUpperCase() })
  }
  if (movie && movie.budget) {
    rows.push({ label: 'Budget', value: `$${movie.budget.toLocaleString()}` })
  }
  if (movie && movie.revenue) {
    rows.push({ label: 'Revenue', value: `$${movie.revenue.toLocaleString()}` })
  }
  if (data.productionCountries.length > 0) {
    rows.push({ label: 'Production Country', value: data.productionCountries.join(', ') })
  }
  if (studios.length > 0) {
    rows.push({ label: mediaType === 'movie' ? 'Studios' : 'Networks', value: studios.join(', ') })
  }

  if (rows.length === 0) {
    return null
  }

  return (
    <aside className="detail-sidebar">
      {rows.map((row) => (
        <div className="detail-sidebar-row" key={row.label}>
          <span className="meta-text">{row.label}</span>
          <span>{row.value}</span>
        </div>
      ))}
    </aside>
  )
}

// ReportIssueForm (#93): the "Report an issue" entry point the issue says lives on a media
// detail page. Only rendered when mediaId is known (the title is tracked -- see
// internal/media.MovieDetailResponse's own doc comment on why MediaID can be absent) and the
// signed-in user holds CreateIssues/ManageIssues.
function ReportIssueForm({ mediaId, mediaType }: { mediaId: number; mediaType: 'movie' | 'tv' }) {
  const [open, setOpen] = useState(false)
  const [issueType, setIssueType] = useState<IssueType>(IssueType.Video)
  const [problemSeason, setProblemSeason] = useState('')
  const [problemEpisode, setProblemEpisode] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [submitError, setSubmitError] = useState<string | null>(null)
  const [submitted, setSubmitted] = useState(false)

  if (submitted) {
    return <p className="meta-text">Thanks -- your report has been submitted.</p>
  }
  if (!open) {
    return (
      <button className="btn" onClick={() => setOpen(true)}>
        Report an Issue
      </button>
    )
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSubmitting(true)
    setSubmitError(null)
    try {
      await apiPost('/issue', {
        mediaId,
        issueType,
        problemSeason: problemSeason ? Number(problemSeason) : undefined,
        problemEpisode: problemEpisode ? Number(problemEpisode) : undefined,
      })
      setSubmitted(true)
    } catch (err) {
      setSubmitError(err instanceof ApiError ? err.message : 'something went wrong reporting this')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <form className="issue-report-form" onSubmit={submit}>
      <select className="text-input" value={issueType} onChange={(e) => setIssueType(Number(e.target.value) as IssueType)}>
        <option value={IssueType.Video}>Video</option>
        <option value={IssueType.Audio}>Audio</option>
        <option value={IssueType.Subtitles}>Subtitles</option>
        <option value={IssueType.Other}>Other</option>
      </select>
      {mediaType === 'tv' && (
        <>
          <input
            className="text-input"
            type="number"
            min={0}
            placeholder="Season (optional)"
            value={problemSeason}
            onChange={(e) => setProblemSeason(e.target.value)}
          />
          <input
            className="text-input"
            type="number"
            min={0}
            placeholder="Episode (optional)"
            value={problemEpisode}
            onChange={(e) => setProblemEpisode(e.target.value)}
          />
        </>
      )}
      <div className="issue-report-form-actions">
        <button className="btn btn-primary" type="submit" disabled={submitting}>
          {submitting ? 'Submitting…' : 'Submit'}
        </button>
        <button className="btn" type="button" onClick={() => setOpen(false)} disabled={submitting}>
          Cancel
        </button>
      </div>
      {submitError && <p className="error-text">{submitError}</p>}
    </form>
  )
}

/** Media detail pages (#90): a movie or TV show's poster/backdrop, overview, cast, (for TV) its
 * season structure, and the Request button that drives the whole point of a request portal.
 * Shared by /movie/:id and /tv/:id -- parameterized by mediaType, same reasoning as BrowsePage's
 * own movie/tv split. Person detail pages are out of scope here: there is no GET /person/{id}
 * route yet (metadata.TMDBClient.GetPerson exists but isn't exposed over HTTP), and person
 * results are already filtered out of every list that would link here (ResultsGrid). */
export function MediaDetailPage({ mediaType }: { mediaType: 'movie' | 'tv' }) {
  const { id } = useParams<{ id: string }>()
  const { user } = useAuth()
  const { loading, error, data } = useApiGet<Detail>(id ? `/${mediaType}/${id}` : null)
  const { data: publicConfig } = useApiGet<PublicConfig>(mediaType === 'tv' ? '/config' : null)
  const [requestState, setRequestState] = useState<'idle' | 'pending' | 'error'>('idle')
  const [requestError, setRequestError] = useState<string | null>(null)
  const [justRequested, setJustRequested] = useState(false)
  const [selectedSeasons, setSelectedSeasons] = useState<number[]>([])
  const [showRequestModal, setShowRequestModal] = useState(false)

  // Reset the request-button state when navigating to a different title, during render rather
  // than an effect -- nothing here is async, it's a pure function of mediaType/id.
  const [trackedKey, setTrackedKey] = useState(`${mediaType}:${id}`)
  if (`${mediaType}:${id}` !== trackedKey) {
    setTrackedKey(`${mediaType}:${id}`)
    setJustRequested(false)
    setRequestState('idle')
    setRequestError(null)
    setSelectedSeasons([])
    setShowRequestModal(false)
  }

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !data) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  const canRequest =
    user !== null &&
    hasAnyPermission(user.permissions, PermissionRequest, mediaType === 'movie' ? PermissionRequestMovie : PermissionRequestTV)
  const canReportIssue = user !== null && hasAnyPermission(user.permissions, PermissionCreateIssues, PermissionManageIssues)

  const status = availability(data.status)
  const avail = justRequested && status === 'requestable' ? availability(MediaStatus.Pending) : status
  const tmdbId = data.tmdbId

  const partialRequestsEnabled = publicConfig?.partialRequestsEnabled === true
  const tvData = mediaType === 'tv' ? (data as TVShowDetail) : null
  const seasonStatuses = tvData?.seasonStatuses ?? {}
  // Matches Seerr's TvRequestModal getAllSeasons()/getAllRequestedSeasons() split: a season this
  // page has no tracked status for at all (no active request, no tracked availability) is the
  // only kind that's actually requestable.
  const eligibleSeasons = (tvData?.seasons ?? []).filter(
    (season) => season.episodeCount !== 0 && (publicConfig?.enableSpecialEpisodes || season.seasonNumber !== 0)
  )
  const unrequestedSeasonNumbers = eligibleSeasons
    .filter((season) => seasonStatuses[String(season.seasonNumber)] === undefined)
    .map((season) => season.seasonNumber)

  async function request(seasons: number[]) {
    setRequestState('pending')
    setRequestError(null)
    try {
      await apiPost('/request', { mediaType, tmdbId, seasons: mediaType === 'tv' ? seasons : undefined })
      setJustRequested(true)
      setRequestState('idle')
      setSelectedSeasons([])
      setShowRequestModal(false)
    } catch (err) {
      setRequestState('error')
      setRequestError(err instanceof ApiError ? err.message : 'something went wrong requesting this')
    }
  }

  function toggleSeason(seasonNumber: number) {
    setSelectedSeasons((prev) =>
      prev.includes(seasonNumber) ? prev.filter((n) => n !== seasonNumber) : [...prev, seasonNumber]
    )
  }

  function toggleAllSeasons() {
    setSelectedSeasons((prev) => (prev.length < unrequestedSeasonNumbers.length ? unrequestedSeasonNumbers : []))
  }

  // Matches Seerr's TvRequestModal button-label/disabled state machine exactly.
  const requestModalOkText =
    unrequestedSeasonNumbers.length === 0
      ? 'Already Requested'
      : !partialRequestsEnabled
        ? 'Request'
        : selectedSeasons.length === 0
          ? 'Select Season(s)'
          : `Request ${selectedSeasons.length} Season${selectedSeasons.length === 1 ? '' : 's'}`
  const requestModalOkDisabled =
    requestState === 'pending' ||
    unrequestedSeasonNumbers.length === 0 ||
    (partialRequestsEnabled && selectedSeasons.length === 0)

  return (
    <div className="detail-page">
      {data.backdropPath && (
        <div className="detail-backdrop" style={{ backgroundImage: `url(${TMDB_BACKDROP_BASE}${data.backdropPath})` }} />
      )}
      <div className="detail-hero">
        {data.posterPath ? (
          <img className="detail-poster" src={`${TMDB_POSTER_BASE}${data.posterPath}`} alt={detailTitle(mediaType, data)} />
        ) : (
          <div className="detail-poster detail-poster-placeholder">No poster</div>
        )}
        <div className="detail-info">
          <h1>
            {detailTitle(mediaType, data)}
            {detailYear(mediaType, data) && <span className="detail-year"> ({detailYear(mediaType, data)})</span>}
          </h1>
          {data.genres.length > 0 && (
            <div className="detail-genres">
              {data.genres.map((g) => (
                <span className="genre-chip" key={g.id}>
                  {g.name}
                </span>
              ))}
            </div>
          )}
          <RatingBadges ratings={data.ratings} />
          {mediaType === 'tv' && (
            <p className="meta-text">
              {(data as TVShowDetail).numberOfSeasons ?? 0} season{(data as TVShowDetail).numberOfSeasons === 1 ? '' : 's'} ·{' '}
              {(data as TVShowDetail).numberOfEpisodes ?? 0} episodes
            </p>
          )}
          {mediaType === 'movie' && (data as MovieDetail).runtime ? (
            <p className="meta-text">{(data as MovieDetail).runtime} min</p>
          ) : null}
          <p className="detail-overview">{data.overview || 'No overview available.'}</p>

          {data.keywords.length > 0 && (
            <div className="detail-keywords">
              {data.keywords.map((k) => (
                <Link
                  key={k.id}
                  className="keyword-pill"
                  to={`${mediaType === 'movie' ? '/movies' : '/series'}?keyword=${k.id}&keywordName=${encodeURIComponent(k.name)}`}
                >
                  {k.name}
                </Link>
              ))}
            </div>
          )}

          <div className="detail-request">
            {avail !== 'requestable' ? (
              <span className={avail.className}>{avail.label}</span>
            ) : canRequest ? (
              mediaType === 'tv' ? (
                <button
                  className="btn btn-primary"
                  disabled={unrequestedSeasonNumbers.length === 0}
                  onClick={() => setShowRequestModal(true)}
                >
                  {unrequestedSeasonNumbers.length === 0 ? 'Already Requested' : 'Request'}
                </button>
              ) : (
                <button className="btn btn-primary" disabled={requestState === 'pending'} onClick={() => request([])}>
                  {requestState === 'pending' ? 'Requesting…' : 'Request'}
                </button>
              )
            ) : (
              <span className="meta-text">You don't have permission to request this.</span>
            )}
            {data.plexUrl && (
              <a className="btn plex-play-button" href={data.plexUrl} target="_blank" rel="noreferrer">
                ▶ Play on Plex
              </a>
            )}
            {requestError && <p className="error-text">{requestError}</p>}
          </div>

          {data.mediaId !== undefined && canReportIssue && (
            <div className="detail-report-issue">
              <ReportIssueForm mediaId={data.mediaId} mediaType={mediaType} />
            </div>
          )}
        </div>
        <InfoSidebar mediaType={mediaType} data={data} />
      </div>

      {showRequestModal && tvData && (
        <Modal
          title="Request Series"
          subtitle={tvData.name}
          onCancel={() => setShowRequestModal(false)}
          onOk={() => request(partialRequestsEnabled ? selectedSeasons : unrequestedSeasonNumbers)}
          okText={requestState === 'pending' ? 'Requesting…' : requestModalOkText}
          okDisabled={requestModalOkDisabled}
        >
          <table className="season-request-table">
            <thead>
              <tr>
                {partialRequestsEnabled && (
                  <th>
                    <input
                      type="checkbox"
                      checked={selectedSeasons.length > 0 && selectedSeasons.length >= unrequestedSeasonNumbers.length}
                      onChange={toggleAllSeasons}
                    />
                  </th>
                )}
                <th>Season</th>
                <th># of Episodes</th>
                <th>Status</th>
              </tr>
            </thead>
            <tbody>
              {eligibleSeasons.map((season) => {
                const alreadyTracked = seasonStatuses[String(season.seasonNumber)] !== undefined
                const badge = seasonBadge(seasonStatuses, season.seasonNumber)
                return (
                  <tr key={season.seasonNumber}>
                    {partialRequestsEnabled && (
                      <td>
                        <input
                          type="checkbox"
                          disabled={alreadyTracked}
                          checked={alreadyTracked || selectedSeasons.includes(season.seasonNumber)}
                          onChange={() => toggleSeason(season.seasonNumber)}
                        />
                      </td>
                    )}
                    <td>{season.seasonNumber === 0 ? 'Specials' : `Season ${season.seasonNumber}`}</td>
                    <td>{season.episodeCount}</td>
                    <td>
                      <span className={badge.className}>{badge.label}</span>
                    </td>
                  </tr>
                )
              })}
            </tbody>
          </table>
          {requestError && <p className="error-text">{requestError}</p>}
        </Modal>
      )}

      <WatchProvidersRow providers={data.watchProviders} />
      <CastRow cast={data.cast} />
      <CrewRow crew={data.crew} />
      <RecommendationsRow results={data.recommendations} />
    </div>
  )
}
