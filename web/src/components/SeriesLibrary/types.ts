export interface Statistics {
  seasonCount: number;
  episodeCount: number;
  episodeFileCount: number;
  totalEpisodeCount: number;
  monitoredEpisodeCount: number;
  sizeOnDisk: number;
  episodeFileQualities?: string[];
}

export interface Series {
  id: number;
  tmdbId: number;
  title: string;
  year?: number;
  posterPath?: string;
  monitored: boolean;
  qualityProfileId: number;
  qualityProfile: string;
  rootFolder: string;
  addedAt: string;
  path: string;
  seriesType: string;
  seasonFolder: boolean;
  status: 'continuing' | 'ended' | 'upcoming' | 'deleted';
  network?: string;
  genres: string[];
  certification?: string;
  originalLanguage?: string;
  originalCountry?: string;
  rating: number;
  monitorNewItems: 'all' | 'none';
  numbering?: 'tmdb' | 'tvdb';
  language: string;
  nextAiring?: string;
  previousAiring?: string;
  statistics: Statistics;
  seasons: {
    seasonNumber: number;
    monitored: boolean;
    statistics: Statistics;
  }[];
  tags: number[];
}

export interface Tag {
  id: number;
  label: string;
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
    showTags: boolean;
    showSearchAction: boolean;
    showStatus: boolean;
  };
  overviewOptions: {
    size: 'small' | 'medium' | 'large';
    detailedProgressBar: boolean;
    showMonitored: boolean;
    showNetwork: boolean;
    showQualityProfile: boolean;
    showPreviousAiring: boolean;
    showAdded: boolean;
    showSeasonCount: boolean;
    showPath: boolean;
    showSizeOnDisk: boolean;
    showTags: boolean;
    showSearchAction: boolean;
  };
  tableOptions: { showSearchAction: boolean };
  columns: { name: string; visible: boolean }[];
}
