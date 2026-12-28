export type Settings = Record<string, unknown>;

export interface Field {
  name: string;
  label: string;
  type: string;
  helpText?: string;
  helpLink?: string;
  placeholder?: string;
  secret?: boolean;
  advanced?: boolean;
  required?: boolean;
  options?: { value: string | number; label: string }[];
  default?: unknown;
}

export interface Provider {
  implementation: string;
  name: string;
  infoLink: string;
  fields: Field[];
  supports: string[];
}

export interface Connection {
  id: number;
  name: string;
  implementation: string;
  movies: boolean;
  series: boolean;
  triggers: string[];
  includeHealthWarnings: boolean;
  tags: number[];
  settings: Settings;
}

// The triggers in the order the dialog shows them; those for one kind of title
// say which.
export const triggers = [
  { key: 'onGrab' },
  { key: 'onDownload' },
  { key: 'onUpgrade', needs: 'onDownload' },
  { key: 'onImportComplete', only: 'series' },
  { key: 'onRename' },
  { key: 'onMovieAdded', only: 'movies' },
  { key: 'onMovieDelete', only: 'movies' },
  { key: 'onMovieFileDelete', only: 'movies' },
  {
    key: 'onMovieFileDeleteForUpgrade',
    only: 'movies',
    needs: 'onMovieFileDelete',
  },
  { key: 'onSeriesAdd', only: 'series' },
  { key: 'onSeriesDelete', only: 'series' },
  { key: 'onEpisodeFileDelete', only: 'series' },
  {
    key: 'onEpisodeFileDeleteForUpgrade',
    only: 'series',
    needs: 'onEpisodeFileDelete',
  },
  { key: 'onHealthIssue' },
  { key: 'onHealthRestored' },
  { key: 'onApplicationUpdate' },
  { key: 'onManualInteractionRequired' },
] as const;
