export type MediaType = 'movie' | 'series';

// Sizes are MB per minute of runtime; absent is no limit.
export interface QualityItem {
  quality?: string;
  name?: string;
  allowed: boolean;
  minSize?: number;
  maxSize?: number;
  preferredSize?: number;
  items?: QualityItem[];
}

// Items are ordered worst first.
export interface QualityProfile {
  id?: number;
  mediaType: MediaType;
  name: string;
  upgradeAllowed: boolean;
  cutoff: string;
  items: QualityItem[];
  inUse?: number;
}

export interface DelayProfile {
  id?: number;
  mediaType: MediaType;
  isDefault?: boolean;
  enableUsenet: boolean;
  enableTorrent: boolean;
  preferredProtocol: 'usenet' | 'torrent';
  usenetDelay: number;
  torrentDelay: number;
  bypassIfHighestQuality: boolean;
  tags: number[];
}

export interface ReleaseProfile {
  id?: number;
  mediaType: MediaType;
  name: string;
  enabled: boolean;
  required: string[];
  ignored: string[];
  airDateRestriction: boolean;
  airDateGracePeriod: number;
  allowSeasonPackWithoutAllEpisodesAired: boolean;
  indexerIds: number[];
  tags: number[];
  excludedTags: number[];
}

export const label = (item: QualityItem) => item.quality ?? item.name ?? '';
