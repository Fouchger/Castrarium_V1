export type MovieStatus = 'announced' | 'inCinemas' | 'released';
export type Availability = 'announced' | 'inCinemas' | 'released';

export interface Movie {
  id: number;
  version?: number;
  tmdbId: number;
  title: string;
  year?: number;
  posterPath?: string;
  monitored: boolean;
  qualityProfileId: number;
  qualityProfile: string;
  rootFolder: string;
  path: string;
  hasFile: boolean;
  fileQuality?: string;
  cutoffUnmet: boolean;
  addedAt: string;
  minimumAvailability: Availability;
  status: MovieStatus;
  isAvailable: boolean;
  queued: boolean;
  originalTitle: string;
  overview: string;
  studio: string;
  genres: string[];
  keywords: string[];
  certification: string;
  originalLanguage: string;
  runtime: number;
  popularity: number;
  tmdbRating: number;
  tmdbVotes: number;
  inCinemas: string;
  digitalRelease: string;
  physicalRelease: string;
  releaseDate: string;
  imdbId: string;
  youTubeTrailerId: string;
  collection?: { tmdbId: number; title: string };
  sizeOnDisk: number;
  tags: number[];
}

export interface FilterRule {
  field: string;
  op: string;
  value: string;
}

export interface CustomFilter {
  key: string;
  label: string;
  rules: FilterRule[];
}

export type ViewName = 'posters' | 'overview' | 'table';

export interface Options {
  view: ViewName;
  sortKey: string;
  sortDirection: 'ascending' | 'descending';
  filterKey: string;
  customFilters: CustomFilter[];
  posterOptions: {
    size: 'small' | 'medium' | 'large';
    detailedProgressBar: boolean;
    showTitle: boolean;
    showMonitored: boolean;
    showQualityProfile: boolean;
    showCinemaRelease: boolean;
    showDigitalRelease: boolean;
    showPhysicalRelease: boolean;
    showReleaseDate: boolean;
    showTmdbRating: boolean;
    showTags: boolean;
    showSearchAction: boolean;
  };
  overviewOptions: {
    size: 'small' | 'medium' | 'large';
    detailedProgressBar: boolean;
    showMonitored: boolean;
    showStudio: boolean;
    showQualityProfile: boolean;
    showAdded: boolean;
    showPath: boolean;
    showSizeOnDisk: boolean;
    showTags: boolean;
    showSearchAction: boolean;
  };
  tableOptions: { showSearchAction: boolean };
  columns: { name: string; visible: boolean }[];
}
