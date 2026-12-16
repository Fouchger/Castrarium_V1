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
}
