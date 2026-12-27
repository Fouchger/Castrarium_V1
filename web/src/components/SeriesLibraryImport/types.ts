export interface SeriesImportFolder {
  id: number;
  path: string;
  accessible: boolean;
  freeSpaceBytes: number;
  unmappedFolders: { name: string; path: string; relativePath: string }[];
}

export interface SeriesLookupResult {
  tmdbId: number;
  title: string;
  year?: number;
  network?: string;
  posterPath?: string;
  isExisting: boolean;
}

export interface ScanStatus {
  running: boolean;
  done: number;
  total: number;
  current: string;
}

export interface SeriesOptions {
  monitor: string;
  qualityProfileId: number;
  seriesType: string;
  language: string;
  seasonFolder: boolean;
}

export interface ImportRow extends SeriesOptions {
  id: string;
  rootFolderId: number;
  relativePath: string;
  path: string;
  results: SeriesLookupResult[];
  selected?: SeriesLookupResult;
  hasSearched: boolean;
  hasError: boolean;
}
