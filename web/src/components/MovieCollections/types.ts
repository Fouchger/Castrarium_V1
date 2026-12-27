import type { Availability } from '@app/components/MovieLibrary/types';

export interface CollectionMovie {
  tmdbId: number;
  title: string;
  year: number;
  overview: string;
  posterPath: string;
  genres: string[];
  folder: string;
  isExisting: boolean;
  isExcluded: boolean;
  isAvailable: boolean;
  libraryId?: number;
  monitored: boolean;
  hasFile: boolean;
}

export interface Collection {
  id: number;
  title: string;
  sortTitle: string;
  overview: string;
  posterPath: string;
  monitored: boolean;
  qualityProfileId: number;
  rootFolderPath: string;
  minimumAvailability: Availability;
  searchOnAdd: boolean;
  tags: number[];
  lastInfoSync?: string;
  missingMovies: number;
  movies: CollectionMovie[];
}

export interface Profile {
  id: number;
  name: string;
  isDefault: boolean;
}

export interface OverviewOptions {
  size: 'small' | 'medium' | 'large';
  detailedProgressBar: boolean;
  showDetails: boolean;
  showOverview: boolean;
  showPosters: boolean;
}
