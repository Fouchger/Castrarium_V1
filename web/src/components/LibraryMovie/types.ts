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
  eventType: 'grabbed' | 'imported' | 'failed' | 'deleted' | 'renamed';
  sourceTitle: string;
  quality: string;
  indexerName?: string;
  torrentHash?: string;
  createdAt: string;
  languages: Language[];
  indexerFlags: string[];
  qualityCutoffNotMet: boolean;
  data?: {
    infoUrl?: string;
    size?: number;
    publishedDate?: string;
    releaseSource?: string;
    releaseGroup?: string;
    downloadClient?: string;
    droppedPath?: string;
    importedPath?: string;
    reason?: string;
    message?: string;
    sourcePath?: string;
    sourceRelativePath?: string;
    path?: string;
    relativePath?: string;
  };
}

export interface Release {
  guid: string;
  indexerId: number;
  indexer: string;
  protocol: string;
  title: string;
  infoUrl?: string;
  publishDate?: string;
  ageMinutes?: number;
  size: number;
  seeders?: number;
  leechers?: number;
  quality: string;
  proper: boolean;
  real: boolean;
  qualityWeight: number;
  languages: Language[];
  indexerFlags: string[];
  rejections: string[];
  downloadAllowed: boolean;
  releaseWeight: number;
  history?: { grabbed: string; failed?: string };
}

export interface Language {
  id: number;
  name: string;
}

export interface MediaInfo {
  videoBitDepth: number;
  videoBitrate: number;
  videoCodec: string;
  videoFps: number;
  videoDynamicRange: string;
  videoDynamicRangeType: string;
  resolution: string;
  runTime: string;
  scanType: string;
  audioStreams: {
    language: string;
    title?: string;
    codec: string;
    channels: number;
    channelPositions: string;
    bitrate: number;
  }[];
  subtitleStreams: {
    language: string;
    title?: string;
    format: string;
    forced?: boolean;
    hearingImpaired?: boolean;
  }[];
}

export interface MovieFileRecord {
  id: number;
  relativePath: string;
  size: number;
  dateAdded: string;
  quality: string;
  proper: boolean;
  real: boolean;
  languages: Language[];
  releaseGroup: string;
  edition: string;
  indexerFlags: number;
  mediaInfo: MediaInfo | null;
  qualityCutoffNotMet: boolean;
}

export interface ManualImportItem {
  relativePath: string;
  movieFileId?: number;
  size: number;
  quality: string;
  proper: boolean;
  real: boolean;
  languages: Language[];
  releaseGroup: string;
  indexerFlags: number;
}

export interface FileOptions {
  qualities: string[];
  languages: Language[];
  indexerFlags: { id: number; name: string }[];
}

export interface MovieCommand {
  id: number;
  name: string;
  movieIds: number[] | null;
  status: 'started' | 'completed' | 'failed';
  message: string;
}
