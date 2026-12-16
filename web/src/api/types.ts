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
