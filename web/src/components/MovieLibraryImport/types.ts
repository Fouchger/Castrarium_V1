export interface UnmappedFolder {
  name: string;
  path: string;
  relativePath: string;
}

export interface ImportFolder {
  id: number;
  path: string;
  accessible: boolean;
  freeSpaceBytes: number;
  unmappedFolders: UnmappedFolder[];
}

export interface LookupResult {
  tmdbId: number;
  title: string;
  year?: number;
  studio?: string;
  posterPath?: string;
  isExisting: boolean;
}

export type Monitor = 'movieOnly' | 'movieAndCollection' | 'none';
export type MinimumAvailability = 'announced' | 'inCinemas' | 'released';

export interface ImportOptions {
  monitor: Monitor;
  minimumAvailability: MinimumAvailability;
  qualityProfileId: number;
}

export interface ImportRow extends ImportOptions {
  id: string;
  rootFolderId: number;
  folderName: string;
  relativePath: string;
  path: string;
  results: LookupResult[];
  selected?: LookupResult;
  hasSearched: boolean;
  hasError: boolean;
}

export interface MovieCopy {
  rootFolderId?: number;
  relativePath: string;
  path: string;
  inLibrary: boolean;
  version?: number;
  file?: string;
  quality: string;
  fileSize: number;
  folderSize: number;
  fileCount: number;
  subtitles: number;
  modified: string;
}
