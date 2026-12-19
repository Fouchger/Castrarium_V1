// Mirrors the JSON shapes internal/db and internal/metadata actually emit. Kept hand-written
// and minimal (only the fields this slice's pages read) rather than generated from the Go
// structs -- there is no OpenAPI spec yet (internal/api's own doc comment notes one is
// eventually planned) to generate from.

export type UserType = 'local' | 'plex' | 'jellyfin'

export interface User {
  id: number
  email: string
  username?: string
  userType: UserType
  permissions: number
  plexId?: string
  jellyfinUserId?: string
  avatarUrl?: string
  watchlistSyncMovies: boolean
  watchlistSyncTv: boolean
  createdAt: string
  updatedAt: string
}

export type MediaType = 'movie' | 'tv' | 'person'

export interface SearchResult {
  id: number
  mediaType: MediaType
  title?: string
  name?: string
  overview?: string
  posterPath?: string
  releaseDate?: string
  firstAirDate?: string
  voteAverage?: number
  popularity?: number
}

export interface SearchResponse {
  page: number
  totalPages: number
  totalResults: number
  results: SearchResult[]
  attribution: string
}

export interface Genre {
  id: number
  name: string
}

// internal/metadata.CastMember/CrewMember/Video -- a movie/TV detail page's credits (#90).
export interface CastMember {
  id: number
  name: string
  character: string
  profilePath?: string
}

export interface CrewMember {
  id: number
  name: string
  job: string
}

export interface Video {
  key: string
  site: string
  type: string
  official: boolean
}

// internal/metadata.TVSeasonSummary -- one season's basic info on a TV show's detail page.
export interface TVSeasonSummary {
  seasonNumber: number
  episodeCount: number
  name: string
  posterPath?: string
}

// #124's "Currently Streaming On" row: internal/metadata.WatchProviders, already resolved to one
// region server-side.
export interface WatchProvider {
  id: number
  name: string
  logoPath?: string
}

export interface WatchProviders {
  link?: string
  flatrate?: WatchProvider[]
  buy?: WatchProvider[]
}

// #124's rating badges: internal/ratings.Result.
export interface RTRating {
  title?: string
  url?: string
  criticsRating?: string
  criticsScore: number
  audienceRating?: string
  audienceScore?: number
}

export interface IMDBRating {
  url?: string
  score: number
  voteCount?: number
}

export interface RatingsResult {
  rt?: RTRating
  imdb?: IMDBRating
}

// GET /movie/{id}'s shape (#90): internal/media.MovieDetailResponse, TMDB's full movie detail
// overlaid with Castrarium's own tracked status (absent/undefined if not tracked at all).
export interface MovieDetail {
  tmdbId: number
  // Castrarium's own internal Media id (not the TMDB id above) -- absent if untracked. #93's
  // "Report an issue" action needs this: POST /issue takes a Media id, not a TMDB id.
  mediaId?: number
  imdbId?: string
  title: string
  overview?: string
  posterPath?: string
  backdropPath?: string
  releaseDate?: string
  runtime?: number
  voteAverage?: number
  genres: Genre[]
  cast: CastMember[]
  crew: CrewMember[]
  videos: Video[]
  // #124's info sidebar -- tmdbStatus (TMDB's own "Released"/"Post Production"/etc.), not to be
  // confused with status below (Castrarium's own tracked availability).
  tmdbStatus?: string
  budget?: number
  revenue?: number
  originalLanguage?: string
  productionCountries: string[]
  productionCompanies: string[]
  recommendations: SearchResult[]
  keywords: Genre[]
  // #124: watch-provider/rating-badge/Plex-deep-link additions.
  watchProviders?: WatchProviders
  ratings?: RatingsResult
  plexUrl?: string
  status?: MediaStatus
  status4k?: MediaStatus
}

// GET /tv/{id}'s shape (#90): internal/media.TVShowDetailResponse.
export interface TVShowDetail {
  tmdbId: number
  mediaId?: number
  tvdbId?: number
  imdbId?: string
  name: string
  overview?: string
  posterPath?: string
  backdropPath?: string
  firstAirDate?: string
  voteAverage?: number
  numberOfSeasons?: number
  numberOfEpisodes?: number
  genres: Genre[]
  networks: string[]
  seasons: TVSeasonSummary[]
  cast: CastMember[]
  crew: CrewMember[]
  videos: Video[]
  tmdbStatus?: string
  originalLanguage?: string
  productionCountries: string[]
  recommendations: SearchResult[]
  keywords: Genre[]
  watchProviders?: WatchProviders
  ratings?: RatingsResult
  plexUrl?: string
  status?: MediaStatus
  status4k?: MediaStatus
  // #143: each season's own tracked status (non-4K track), keyed by season number as a string
  // (JSON object keys are always strings) -- a season absent here has neither an active request
  // nor a tracked availability, matching Seerr's "Not Requested" badge. See
  // internal/media.TVShowDetailResponse.SeasonStatuses' own doc comment for the precedence rule.
  seasonStatuses?: Record<string, MediaStatus>
}

// Numeric values mirror internal/db.MediaStatus exactly -- kept in sync there, not renumbered.
// A plain const object + derived type, not `enum`: this project's tsconfig has
// erasableSyntaxOnly set, which real TS enums violate.
export const MediaStatus = {
  Unknown: 1,
  Pending: 2,
  Processing: 3,
  PartiallyAvailable: 4,
  Available: 5,
  Blocklisted: 6,
  Deleted: 7,
} as const
export type MediaStatus = (typeof MediaStatus)[keyof typeof MediaStatus]

// The bulk status lookup (#89) -- an id with no entry in either map means Castrarium isn't
// tracking it yet (not an error, and not the same as MediaStatus.Unknown).
export interface MediaStatusBatchResponse {
  movie: Record<number, MediaStatus>
  tv: Record<number, MediaStatus>
}

// Numeric values mirror internal/db.MediaRequestStatus exactly.
export const RequestStatus = {
  Pending: 1,
  Approved: 2,
  Declined: 3,
  Failed: 4,
  Completed: 5,
} as const
export type RequestStatus = (typeof RequestStatus)[keyof typeof RequestStatus]

export interface UserSummary {
  id: number
  displayName: string
  avatarUrl?: string
}

// GET /request's own shape (#91) -- internal/requests.RequestView, a db.MediaRequest flattened
// together (Go's anonymous-embedding JSON behavior) with its enriched media/requestedBy/
// modifiedBy fields. Only the fields RequestsPage actually reads are declared here.
export interface RequestView {
  id: number
  mediaType: MediaType
  status: RequestStatus
  is4k: boolean
  createdAt: string
  updatedAt: string
  media: SearchResult
  requestedBy: UserSummary
  modifiedBy?: UserSummary
  // profileName (#164) is the quality profile's human-readable name, resolved live from the
  // request's configured Radarr/Sonarr server -- absent if no server/profile is resolved yet,
  // or if that server is unreachable right now.
  profileName?: string
}

// GET /request's response shape (#161/#162/#163): internal/api.RequestsResult, mirroring
// LogsResult's own pagination shape below for consistency across the app's paginated lists.
export interface RequestsResult {
  pageInfo: {
    pages: number
    pageSize: number
    results: number
    page: number
  }
  results: RequestView[]
}

// GET /user's response shape (#166): internal/api.UsersResult, mirroring RequestsResult's own
// pagination shape above for consistency across the app's paginated lists.
export interface UsersResult {
  pageInfo: {
    pages: number
    pageSize: number
    results: number
    page: number
  }
  results: User[]
}

// GET /watchlist's shape (#92) -- internal/watchlist.Page/Item. Item carries no poster/overview
// (just tmdbId/mediaType/title), unlike SearchResult -- a real gap in what the backend returns,
// not something this page's own mapping can add back.
export interface WatchlistItem {
  tmdbId: number
  tvdbId?: number
  mediaType: MediaType
  title: string
  status?: MediaStatus
  status4k?: MediaStatus
}

export interface WatchlistPage {
  page: number
  totalPages: number
  totalResults: number
  results: WatchlistItem[]
}

// GET /user/{id}/watch-history's shape (#170) -- internal/watchhistory.Item/Response.
export interface WatchHistoryItem {
  tmdbId: number
  mediaType: MediaType
  title: string
  status?: MediaStatus
  status4k?: MediaStatus
}

export interface WatchHistoryResponse {
  playCount: number
  recentlyWatched: WatchHistoryItem[]
  tautulliExternalUrl?: string
}

// GET/PUT /settings/tautulli's shape (#170) -- internal/db.TautulliSettings.
export interface TautulliSettingsInfo {
  hostname: string
  port: number
  useSsl: boolean
  urlBase: string
  apiKey: string
  externalUrl: string
  updatedAt: string
}

// Numeric values mirror internal/db.IssueType exactly.
export const IssueType = {
  Video: 1,
  Audio: 2,
  Subtitles: 3,
  Other: 4,
} as const
export type IssueType = (typeof IssueType)[keyof typeof IssueType]

// Numeric values mirror internal/db.IssueStatus exactly.
export const IssueStatus = {
  Open: 1,
  Resolved: 2,
} as const
export type IssueStatus = (typeof IssueStatus)[keyof typeof IssueStatus]

// GET /issue, GET /issue/{id}'s shape (#93) -- internal/issues.IssueView, a db.Issue flattened
// together (Go's anonymous-embedding JSON behavior) with its enriched media/reportedBy/
// modifiedBy fields. Only the fields IssuesPage/IssueDetailPage actually read are declared here.
export interface IssueView {
  id: number
  issueType: IssueType
  status: IssueStatus
  problemSeason: number
  problemEpisode: number
  mediaId: number
  createdAt: string
  updatedAt: string
  media: SearchResult
  reportedBy: UserSummary
  modifiedBy?: UserSummary
}

// GET /issue/{id}/comment's shape (#93) -- internal/issues.CommentView.
export interface CommentView {
  id: number
  issueId: number
  message: string
  createdAt: string
  updatedAt: string
  user: UserSummary
}

// GET /blocklist's shape (#94) -- internal/db.BlocklistEntry. Title is whatever the blocking
// admin's client supplied at block time (usually from a search result) -- there is no server-side
// TMDB enrichment here, unlike requests/issues.
export interface BlocklistEntry {
  id: number
  tmdbId: number
  mediaType: MediaType
  title?: string
  blockedById: number
  createdAt: string
}

// POST /user's response (#94) -- internal/api.createUserResponse. generatedPassword is set only
// when the request didn't supply an explicit password -- already emailed to the new user, shown
// here once so the admin can also hand it over directly if email isn't configured.
export interface CreateUserResponse extends User {
  generatedPassword?: string
}

// GET/PUT /settings/general's shape (#95) -- internal/db.GeneralSettings. Only the fields this
// backend actually persists -- Seerr's own real General tab has many more (API key, discover/
// streaming region+language chips, blocklist tag rules, YouTube URL, ...) with no backing column
// here yet; see this PR's own description for the full disclosed list.
export interface GeneralSettings {
  applicationTitle: string
  discoverRegion: string
  originalLanguage: string
  locale: string
  hideAvailable: boolean
  hideRequested: boolean
  enableSpecialEpisodes: boolean
  // #125's Users settings tab -- the permission bitmask new admin-created/imported accounts
  // get. A different UI grouping ("Users" tab, not "General") from this same interface's other
  // fields, but the same backing row/endpoint.
  defaultPermissions: number
  // #200's About settings tab -- gates whether GET /settings/status actually checks GitHub for
  // a newer release. A different UI grouping ("About" tab, not "General") from this same
  // interface's other fields, but the same backing row/endpoint.
  versionCheck: boolean
  // #199's Backup settings tab -- how long the scheduled backup job's cleanup step keeps old
  // backups for. The job's own schedule is controlled via the Jobs & Cache tab's existing
  // Reschedule action instead, not a second field here.
  backupRetentionDays: number
  // #152's Login Methods toggles and #153's quota selectors -- both on the Settings page's own
  // "Users" tab, alongside defaultPermissions above. newSSOLogin governs auto-create for both
  // Plex and Jellyfin SSO, not just Plex (see internal/db.GeneralSettings' own doc comment).
  localLogin: boolean
  plexLogin: boolean
  newSSOLogin: boolean
  movieQuotaLimit: number
  movieQuotaDays: number
  tvQuotaLimit: number
  tvQuotaDays: number
  // #143: applicationUrl, when set, overrides CASTRARIUM_APP_URL for password-reset/new-account
  // email links -- empty falls back to the env var, not "no URL at all". partialRequestsEnabled
  // gates the per-season picker on a TV request (see MediaDetailPage). hideBlocklisted hides
  // blocklisted titles from discover/search results.
  applicationUrl: string
  partialRequestsEnabled: boolean
  hideBlocklisted: boolean
  updatedAt: string
}

// GET /config's shape (#143): internal/api.PublicConfigInfo -- the handful of GeneralSettings
// fields every signed-in user needs, without PermissionManageSettings.
export interface PublicConfig {
  partialRequestsEnabled: boolean
  enableSpecialEpisodes: boolean
}

// GET /settings/backup's shape (#199): internal/backup.Info.
export interface BackupInfo {
  filename: string
  sizeBytes: number
  createdAt: string
}

// GET /firstrun/status's shape (#201): internal/api.FirstRunStatus.
export interface FirstRunStepStatus {
  id: string
  title: string
  description: string
  completed: boolean
}

export interface FirstRunStatus {
  wizardCompleted: boolean
  steps: FirstRunStepStatus[]
}

// GET/POST /settings/radarr's shape (#95) -- internal/db.RadarrServer. apiKey is write-only
// (the backend never returns a saved one back, json:"-") -- re-entered on every edit/test.
export interface RadarrServer {
  id: number
  name: string
  hostname: string
  port: number
  useSsl: boolean
  urlBase?: string
  is4k: boolean
  isDefault: boolean
  qualityProfileId: number
  rootFolder: string
  minimumAvailability: string
  tags?: number[]
  // #267: inverse of the "Enable Automatic Search" checkbox (true -> search on approval,
  // Seerr's own default) -- see internal/db.RadarrServer.PreventSearch's own doc comment.
  preventSearch: boolean
  externalUrl?: string
  // #297: "Automatically add an additional tag with the requester's user ID & display name."
  tagRequests: boolean
  // #299: "Scan Radarr for existing media and request status so users cannot request content
  // already available." Gates the radarr-scan background job for this server.
  syncEnabled: boolean
}

// GET/POST /settings/sonarr's shape (#95) -- internal/db.SonarrServer.
export interface SonarrServer {
  id: number
  name: string
  hostname: string
  port: number
  useSsl: boolean
  urlBase?: string
  is4k: boolean
  isDefault: boolean
  qualityProfileId: number
  languageProfileId?: number
  rootFolder: string
  seriesType: string
  seasonFolder: boolean
  tags?: number[]
  // See RadarrServer's own doc comment -- same fields.
  preventSearch: boolean
  externalUrl?: string
  tagRequests: boolean
  // #298: used in place of the fields above for a series matching TMDB's anime keyword, each
  // falling back to its normal counterpart when unset.
  activeAnimeProfileId?: number
  activeAnimeLanguageProfileId?: number
  activeAnimeDirectory?: string
  animeSeriesType: string
  animeTags?: number[]
  // #299: "Scan Sonarr for existing media and request status so users cannot request content
  // already available." Gates the sonarr-scan background job for this server.
  syncEnabled: boolean
}

// #266: internal/mediaservers.RadarrQualityProfile/RadarrRootFolder/RadarrTag, returned by a
// successful POST /settings/radarr/test to populate the add-server form's dropdowns.
export interface RadarrQualityProfile {
  id: number
  name: string
}
export interface RadarrRootFolder {
  id: number
  path: string
}
export interface RadarrTag {
  id: number
  label: string
}
export interface RadarrTestResult extends TestResult {
  profiles?: RadarrQualityProfile[]
  rootFolders?: RadarrRootFolder[]
  tags?: RadarrTag[]
}

// #266: internal/mediaservers' Sonarr equivalents of the above, plus language profiles.
export interface SonarrQualityProfile {
  id: number
  name: string
}
export interface SonarrLanguageProfile {
  id: number
  name: string
}
export interface SonarrRootFolder {
  id: number
  path: string
}
export interface SonarrTag {
  id: number
  label: string
}
export interface SonarrTestResult extends TestResult {
  profiles?: SonarrQualityProfile[]
  languageProfiles?: SonarrLanguageProfile[]
  rootFolders?: SonarrRootFolder[]
  tags?: SonarrTag[]
}

// internal/db.NotificationAgentType -- matches #50/#231's actually-built agents, not Seerr's
// (Discord/Slack/Telegram/Webhook) or Prowlarr's (plus Gotify/ntfy) own larger provider lists --
// the remainder (Pushover, Pushbullet, Apprise, etc.) is tracked separately, #232.
export type NotificationAgentType = 'discord' | 'slack' | 'telegram' | 'webhook' | 'gotify' | 'ntfy'

// GET/PUT /settings/notifications/{type}'s shape (#95) -- internal/db.NotificationAgentConfig.
// Options' keys vary by type (see internal/notifications/manager.go's buildAgent): discord/slack
// want webhookUrl (+ username for discord), telegram wants botToken+chatId, webhook wants
// url+authHeader, gotify wants serverUrl+appToken(+priority), ntfy wants serverUrl+topic.
export interface NotificationAgentConfig {
  type: NotificationAgentType
  enabled: boolean
  options: Record<string, string>
}

export interface TestResult {
  ok: boolean
  error?: string
}

// GET /settings/about's shape (#125): internal/api.AboutInfo.
export interface AboutInfo {
  version: string
  goVersion: string
  repoUrl: string
  licenseUrl: string
  totalMediaItems: number
  totalRequests: number
}

// GET /settings/status's shape (#200): internal/api.StatusInfo.
export interface StatusInfo {
  version: string
  checkEnabled: boolean
  updateAvailable: boolean
  latestVersion?: string
  releaseUrl?: string
}

// The subset of GitHub's "list releases" response the Releases list (#200) renders --
// https://docs.github.com/en/rest/releases/releases#list-releases. Fetched directly from
// GitHub's own API from the browser (matching seerr-team/seerr's own Releases component), not
// through Castrarium's backend -- there is no internal/api handler for this.
export interface GitHubRelease {
  id: number
  tag_name: string
  name: string
  html_url: string
  created_at: string
  body: string
  draft: boolean
  prerelease: boolean
}

// GET /settings/metadata-providers's shape (#125): internal/api.MetadataProvidersInfo.
export interface MetadataProvidersInfo {
  tmdbConfigured: boolean
}

// GET /settings/plex's shape (#125): internal/api.PlexSettingsInfo.
export interface PlexLibraryStatus {
  title: string
  type: string
}

export interface PlexSettingsInfo {
  configured: boolean
  reachable: boolean
  error?: string
  libraries?: PlexLibraryStatus[]
}

// GET /settings/network's shape (#125): internal/api.NetworkSettingsInfo.
export interface NetworkSettingsInfo {
  httpAddr: string
  appUrl: string
}

// GET /settings/jobs's shape (#133): internal/api.JobStatus.
export interface JobStatus {
  id: string
  name: string
  cronSchedule: string
  nextRunAt?: string
  lastRunAt?: string
  lastRunError?: string
  running: boolean
  cancellable: boolean
}

// GET /settings/logs's shape (#133): internal/api.LogsResult.
export interface LogEntry {
  timestamp: string
  level: string
  message: string
  attrs?: Record<string, unknown>
}

export interface LogsResult {
  pageInfo: {
    pages: number
    pageSize: number
    results: number
    page: number
  }
  results: LogEntry[]
}

// GET /settings/cache's shape (#133): internal/api.CacheSettingsInfo.
export interface CacheCategory {
  id: string
  name: string
  keyCount: number
  flushable: boolean
}

export interface CacheSettingsInfo {
  reachable: boolean
  categories: CacheCategory[]
}

// GET /user/{id}/quota's shape (#169): internal/requests.UserQuota/QuotaStatus. Limit 0 means
// unlimited (Castrarium's own convention, not upstream's optional/undefined fields).
export interface QuotaStatus {
  days: number
  limit: number
  used: number
  remaining: number
  restricted: boolean
}

export interface UserQuota {
  movie: QuotaStatus
  tv: QuotaStatus
}
