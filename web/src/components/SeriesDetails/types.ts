import type { Series } from '@app/components/SeriesLibrary/types';

export interface SeriesDetail extends Series {
  overview: string;
  backdropPath?: string;
  imdbId?: string;
  tvdbId?: number;
  firstAired?: string;
}

export interface Episode {
  id: number;
  seasonNumber: number;
  episodeNumber: number;
  title: string;
  overview: string;
  airDate?: string;
  monitored: boolean;
  hasFile: boolean;
  quality?: string;
  size: number;
  path?: string;
  grabbed: boolean;
}

export const code = (season: number, episode?: number) =>
  `S${String(season).padStart(2, '0')}` +
  (episode === undefined ? '' : `E${String(episode).padStart(2, '0')}`);

export const aired = (e: Episode) =>
  !!e.airDate && e.airDate < new Date().toISOString().slice(0, 10);
