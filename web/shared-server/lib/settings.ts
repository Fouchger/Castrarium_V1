// Trimmed shim of Seerr's server/lib/settings/index.ts: notifications are
// not in this rewrite's scope yet, but the enum is referenced by shared
// frontend types (useUser's UserSettings), so it's kept here verbatim.
export enum NotificationAgentKey {
  DISCORD = 'discord',
  EMAIL = 'email',
  GOTIFY = 'gotify',
  NTFY = 'ntfy',
  PUSHBULLET = 'pushbullet',
  PUSHOVER = 'pushover',
  SLACK = 'slack',
  TELEGRAM = 'telegram',
  WEBHOOK = 'webhook',
  WEBPUSH = 'webpush',
}

export interface Region {
  iso_3166_1: string;
  english_name: string;
  name?: string;
}

export interface Language {
  iso_639_1: string;
  english_name: string;
  name?: string;
}

export interface Library {
  id: string;
  name: string;
  enabled: boolean;
  type: string;
  lastScan?: number;
}

export interface PlexSettings {
  name: string;
  machineId?: string;
  ip: string;
  port: number;
  useSsl: boolean;
  webAppUrl?: string;
  libraries: Library[];
}

export interface TautulliSettings {
  hostname?: string;
  port?: number;
  useSsl?: boolean;
  urlBase?: string;
  apiKey?: string;
  externalUrl?: string;
}

import type { UISettings } from '../interfaces/api/settingsInterfaces';

// Mirrors internal/settingsapi/settings.go's Main struct field-for-field —
// the full settings row, as returned by the admin-only GET /settings/main.
export interface Main {
  initialized: boolean;
  applicationTitle: string;
  applicationUrl: string;
  trustedNetworks: string;
  hideAvailable: boolean;
  hideBlocklisted: boolean;
  hideRequested: boolean;
  localLogin: boolean;
  mediaServerLogin: boolean;
  newPlexLogin: boolean;
  discoverRegion: string;
  streamingRegion: string;
  originalLanguage: string;
  mediaServerType: number;
  partialRequestsEnabled: boolean;
  enableSpecialEpisodes: boolean;
  cacheImages: boolean;
  locale: string;
  youtubeUrl: string;
  versionCheck: boolean;
  defaultPermissions: number;
  plexClientIdentifier: string;
  apiKey?: string;
  blocklistRegion: string;
  blocklistLanguage: string;
  blocklistedTags: string;
  blocklistedTagsLimit: number;
  // No Seerr/Jellyseerr upstream equivalent — local addition, see issue #75.
  theme: 'light' | 'dark' | 'auto';
  colorImpairedMode: boolean;
  // Mirrors Radarr's/Sonarr's own Settings > UI tab — see issue #268.
  uiSettings: UISettings;
  plex: PlexSettings;
  tautulli: TautulliSettings;
}
