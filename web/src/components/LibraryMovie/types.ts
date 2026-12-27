import type { Movie } from '@app/components/MovieLibrary/types';

interface Credit {
  id: number;
  name: string;
  profilePath?: string;
}

export interface MovieDetail extends Movie {
  backdropPath?: string;
  collectionMonitored: boolean;
  alternativeTitles: { iso_3166_1: string; title: string; type: string }[];
  cast: (Credit & { character: string })[];
  crew: (Credit & { job: string })[];
}

export interface MovieFile {
  relativePath: string;
  size: number;
  modified: string;
  type: 'movie' | 'subtitle' | 'metadata' | 'other';
  quality?: string;
}

export interface HistoryEntry {
  id: number;
  eventType: 'grabbed' | 'imported' | 'failed';
  sourceTitle: string;
  quality: string;
  indexerName?: string;
  createdAt: string;
}
