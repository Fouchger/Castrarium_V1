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
  isExisting: boolean;
}

export type Monitor = 'movieOnly' | 'movieAndCollection' | 'none';
export type MinimumAvailability = 'announced' | 'inCinemas' | 'released';

export interface ImportOptions {
  monitor: Monitor;
  minimumAvailability: MinimumAvailability;
  qualityProfileId: number;
}
