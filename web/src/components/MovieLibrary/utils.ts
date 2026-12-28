// Ported from Radarr's movieActions.js, movieIndexActions.js,
// getProgressBarKind.ts and MovieDetailsLinks.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import { useEffect, useState } from 'react';
import type { CustomFilter, FilterRule, Movie, Options } from './types';

export const moviePath = (m: Movie) => `/movies/${m.id}`;

export const sortTitle = (m: Movie) =>
  m.title.toLowerCase().replace(/^(the|an|a) /, '');

export const formatRuntime = (minutes: number) =>
  minutes
    ? `${minutes >= 60 ? `${Math.floor(minutes / 60)}h ` : ''}${minutes % 60}m`
    : '';

export const rating = (m: Movie) =>
  m.tmdbRating ? `${Math.round(m.tmdbRating * 10)}%` : '';

export type BarKind =
  | 'queued'
  | 'downloaded'
  | 'downloadedUnmonitored'
  | 'missingMonitored'
  | 'missingUnmonitored'
  | 'unreleased';

export const barKind = (m: Movie): BarKind => {
  if (m.queued) return 'queued';
  if (m.hasFile) {
    return m.monitored ? 'downloaded' : 'downloadedUnmonitored';
  }
  if (m.isAvailable && m.monitored) return 'missingMonitored';
  return m.monitored ? 'unreleased' : 'missingUnmonitored';
};

export const barColours: Record<BarKind, string> = {
  downloaded: 'bg-green-600',
  downloadedUnmonitored: 'bg-gray-500',
  missingMonitored: 'bg-red-600',
  missingUnmonitored: 'bg-yellow-500',
  queued: 'bg-purple-600',
  unreleased: 'bg-blue-600',
};

export const externalLinks = (m: Movie): [string, string][] => {
  const links: [string, string][] = [
    ['TMDb', `https://www.themoviedb.org/movie/${m.tmdbId}`],
    ['Letterboxd', `https://letterboxd.com/tmdb/${m.tmdbId}`],
  ];
  if (m.imdbId) {
    links.push(
      ['IMDb', `https://imdb.com/title/${m.imdbId}/`],
      ['Trakt', `https://trakt.tv/movies/${m.imdbId}`],
      ['Movie Chat', `https://moviechat.org/${m.imdbId}/`],
      ['MDBList', `https://mdblist.com/movie/${m.imdbId}`],
      [
        'Blu-ray',
        `https://www.blu-ray.com/search/?quicksearch=1&quicksearch_keyword=${m.imdbId}&section=theatrical`,
      ]
    );
  }
  if (m.youTubeTrailerId) {
    links.push([
      'Trailer',
      `https://www.youtube.com/watch?v=${m.youTubeTrailerId}`,
    ]);
  }
  return links;
};

type Value = string | number;

const releaseStatusWeight = { announced: 1, inCinemas: 2, released: 3 };

const dateKeys = [
  'inCinemas',
  'digitalRelease',
  'physicalRelease',
  'releaseDate',
] as const;

const sortValue = (m: Movie, key: string, descending: boolean): Value => {
  const date = dateKeys.find((k) => k === key);
  // Unknown dates always sort last.
  if (date) return m[date] || (descending ? '' : '9999');
  switch (key) {
    case 'status':
      return (m.monitored ? 4 : 0) + releaseStatusWeight[m.status];
    case 'movieStatus': {
      let result = (m.isAvailable ? 1 : 0) + (m.monitored ? 2 : 0);
      if (m.hasFile) result += m.cutoffUnmet ? 4 : 8;
      return String(result).padStart(2, '0') + (m.fileQuality ?? '');
    }
    case 'collection':
      return (m.collection?.title ?? '').toLowerCase();
    case 'studio':
      return m.studio.toLowerCase();
    case 'qualityProfileId':
      return m.qualityProfile.toLowerCase();
    case 'originalTitle':
      return m.originalTitle.toLowerCase();
    case 'originalLanguage':
      return m.originalLanguage;
    case 'added':
      return m.addedAt;
    case 'year':
      return m.year ?? 0;
    case 'runtime':
      return m.runtime;
    case 'minimumAvailability':
      return m.minimumAvailability;
    case 'path':
      return m.path.toLowerCase();
    case 'sizeOnDisk':
      return m.sizeOnDisk;
    case 'tmdbRating':
      return m.tmdbRating;
    case 'popularity':
      return m.popularity;
    case 'certification':
      return m.certification;
    case 'tags':
      return m.tags.length;
    default:
      return sortTitle(m);
  }
};

export const SORT_KEYS: [string, string][] = [
  ['status', 'monitoredstatus'],
  ['sortTitle', 'title'],
  ['studio', 'studio'],
  ['qualityProfileId', 'qualityprofile'],
  ['added', 'added'],
  ['year', 'year'],
  ['inCinemas', 'incinemas'],
  ['digitalRelease', 'digitalrelease'],
  ['physicalRelease', 'physicalrelease'],
  ['releaseDate', 'releasedate'],
  ['tmdbRating', 'tmdbrating'],
  ['popularity', 'popularity'],
  ['path', 'path'],
  ['sizeOnDisk', 'sizeondisk'],
  ['certification', 'certification'],
  ['originalTitle', 'originaltitle'],
  ['originalLanguage', 'originallanguage'],
  ['tags', 'tags'],
];

export type FieldType =
  | 'bool'
  | 'availability'
  | 'string'
  | 'exact'
  | 'number'
  | 'date'
  | 'array';

// [field, message key, type]
export const FILTER_FIELDS: [string, string, FieldType][] = [
  ['monitored', 'monitored', 'bool'],
  ['isAvailable', 'consideredavailable', 'bool'],
  ['minimumAvailability', 'minimumavailability', 'availability'],
  ['title', 'title', 'string'],
  ['originalTitle', 'originaltitle', 'string'],
  ['originalLanguage', 'originallanguage', 'exact'],
  ['movieFileQualities', 'moviefilequalities', 'array'],
  ['status', 'releasestatus', 'availability'],
  ['studio', 'studio', 'exact'],
  ['collection', 'collection', 'array'],
  ['qualityProfile', 'qualityprofile', 'exact'],
  ['added', 'added', 'date'],
  ['year', 'year', 'number'],
  ['inCinemas', 'incinemas', 'date'],
  ['physicalRelease', 'physicalrelease', 'date'],
  ['digitalRelease', 'digitalrelease', 'date'],
  ['releaseDate', 'releasedate', 'date'],
  ['runtime', 'runtime', 'number'],
  ['path', 'path', 'string'],
  ['sizeOnDisk', 'sizeondisk', 'number'],
  ['genres', 'genres', 'array'],
  ['keywords', 'keywords', 'array'],
  ['tmdbRating', 'tmdbrating', 'number'],
  ['tmdbVotes', 'tmdbvotes', 'number'],
  ['popularity', 'popularity', 'number'],
  ['certification', 'certification', 'exact'],
  ['tags', 'tags', 'array'],
];

export const OPERATORS: Record<FieldType, string[]> = {
  bool: ['is', 'isnot'],
  availability: ['is', 'isnot'],
  exact: ['is', 'isnot'],
  string: [
    'contains',
    'notcontains',
    'startswith',
    'endswith',
    'equal',
    'notequal',
  ],
  number: ['equal', 'notequal', 'greater', 'greaterequal', 'less', 'lessequal'],
  date: ['before', 'after', 'inlast', 'innext'],
  array: ['contains', 'notcontains'],
};

const fieldValue = (
  m: Movie,
  field: string,
  tagLabels: Map<number, string>
): Value | string[] => {
  switch (field) {
    case 'added':
      return m.addedAt.slice(0, 10);
    case 'movieFileQualities':
      return m.fileQuality ? [m.fileQuality] : [];
    case 'collection':
      return m.collection ? [m.collection.title] : [];
    case 'genres':
      return m.genres;
    case 'keywords':
      return m.keywords;
    case 'tags':
      return m.tags.map((t) => tagLabels.get(t) ?? '');
    case 'tmdbRating':
      return m.tmdbRating * 10;
    case 'year':
      return m.year ?? 0;
    default: {
      const value = m[field as keyof Movie];
      return typeof value === 'number' ? value : String(value ?? '');
    }
  }
};

const day = (offset: number) =>
  new Date(Date.now() + offset * 86400000).toISOString().slice(0, 10);

export const matches = (
  actual: Value | string[],
  rule: FilterRule,
  type: FieldType
) => {
  const wanted = rule.value.toLowerCase();
  if (Array.isArray(actual)) {
    const has = actual.some((x) => x.toLowerCase() === wanted);
    return rule.op === 'contains' ? has : !has;
  }
  if (type === 'date') {
    const date = String(actual);
    if (!date) return false;
    if (rule.op === 'before') return date < rule.value;
    if (rule.op === 'after') return date > rule.value;
    const days = Number(rule.value);
    return rule.op === 'inlast'
      ? date >= day(-days) && date <= day(0)
      : date >= day(0) && date <= day(days);
  }
  if (type === 'number') {
    const a = Number(actual);
    const b = Number(rule.value);
    return {
      equal: a === b,
      notequal: a !== b,
      greater: a > b,
      greaterequal: a >= b,
      less: a < b,
      lessequal: a <= b,
    }[rule.op] as boolean;
  }
  const a = String(actual).toLowerCase();
  switch (rule.op) {
    case 'contains':
      return a.includes(wanted);
    case 'notcontains':
      return !a.includes(wanted);
    case 'startswith':
      return a.startsWith(wanted);
    case 'endswith':
      return a.endsWith(wanted);
    case 'isnot':
    case 'notequal':
      return a !== wanted;
    default:
      return a === wanted;
  }
};

const builtIn: Record<string, (m: Movie) => boolean> = {
  all: () => true,
  monitored: (m) => m.monitored,
  unmonitored: (m) => !m.monitored,
  missing: (m) => m.monitored && !m.hasFile,
  wanted: (m) => m.monitored && !m.hasFile && m.isAvailable,
  cutoffunmet: (m) => m.monitored && m.hasFile && m.cutoffUnmet,
};

export const FILTERS: [string, string][] = [
  ['all', 'all'],
  ['monitored', 'monitoredonly'],
  ['unmonitored', 'unmonitored'],
  ['missing', 'missing'],
  ['wanted', 'wanted'],
  ['cutoffunmet', 'cutoffunmet'],
];

export const applyFilterAndSort = (
  movies: Movie[],
  options: Options,
  tagLabels: Map<number, string>
) => {
  const custom = options.customFilters.find(
    (f: CustomFilter) => f.key === options.filterKey
  );
  const keep = custom
    ? (m: Movie) =>
        custom.rules.every((rule) =>
          matches(
            fieldValue(m, rule.field, tagLabels),
            rule,
            FILTER_FIELDS.find(([f]) => f === rule.field)?.[2] ?? 'string'
          )
        )
    : (builtIn[options.filterKey] ?? builtIn.all);
  const descending = options.sortDirection === 'descending';
  const compare = (a: Value, b: Value) => (a < b ? -1 : a > b ? 1 : 0);
  return movies.filter(keep).sort((a, b) => {
    const first = compare(
      sortValue(a, options.sortKey, descending),
      sortValue(b, options.sortKey, descending)
    );
    return (
      (descending ? -first : first) || compare(sortTitle(a), sortTitle(b))
    );
  });
};

// Table columns in Radarr's order: [name, message key, visible, sortable].
export const COLUMNS: [string, string, boolean, boolean][] = [
  ['status', 'releasestatus', true, true],
  ['sortTitle', 'movietitle', true, true],
  ['originalTitle', 'originaltitle', false, true],
  ['collection', 'collection', false, true],
  ['studio', 'studio', true, true],
  ['qualityProfileId', 'qualityprofile', true, true],
  ['originalLanguage', 'originallanguage', false, true],
  ['added', 'added', false, true],
  ['year', 'year', false, true],
  ['inCinemas', 'incinemas', false, true],
  ['digitalRelease', 'digitalrelease', false, true],
  ['physicalRelease', 'physicalrelease', false, true],
  ['releaseDate', 'releasedate', false, true],
  ['runtime', 'runtime', false, true],
  ['minimumAvailability', 'minimumavailability', false, true],
  ['path', 'path', false, true],
  ['sizeOnDisk', 'sizeondisk', false, true],
  ['genres', 'genres', false, false],
  ['keywords', 'keywords', false, false],
  ['movieStatus', 'status', true, true],
  ['tmdbRating', 'tmdbrating', false, true],
  ['popularity', 'popularity', false, true],
  ['certification', 'certification', false, true],
  ['movieFileQualities', 'moviefilequalities', false, false],
  ['tags', 'tags', false, true],
  ['actions', 'actions', true, false],
];

const defaults: Options = {
  view: 'posters',
  sortKey: 'sortTitle',
  sortDirection: 'ascending',
  filterKey: 'all',
  customFilters: [],
  posterOptions: {
    size: 'large',
    detailedProgressBar: true,
    showTitle: false,
    showMonitored: true,
    showQualityProfile: true,
    showCinemaRelease: false,
    showDigitalRelease: false,
    showPhysicalRelease: false,
    showReleaseDate: false,
    showTmdbRating: false,
    showTags: false,
    showSearchAction: false,
  },
  overviewOptions: {
    size: 'medium',
    detailedProgressBar: true,
    showMonitored: true,
    showStudio: true,
    showQualityProfile: true,
    showAdded: false,
    showPath: false,
    showSizeOnDisk: false,
    showTags: false,
    showSearchAction: false,
  },
  tableOptions: { showSearchAction: false },
  columns: COLUMNS.map(([name, , visible]) => ({ name, visible })),
};

const storageKey = 'movie_options';

/** The view choices, kept in the browser as Radarr keeps them. */
export const useMovieOptions = () => {
  const [options, setOptions] = useState<Options>(defaults);
  useEffect(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(storageKey) ?? '{}');
      setOptions({ ...defaults, ...saved });
    } catch {
      // unreadable saved options fall back to the defaults
    }
  }, []);
  const update = (patch: Partial<Options>) =>
    setOptions((current) => {
      const next = { ...current, ...patch };
      localStorage.setItem(storageKey, JSON.stringify(next));
      return next;
    });
  return [options, update] as const;
};

// An extra copy of a movie is told apart by its version.
export const versionTitle = (m: { title: string; version?: number }) =>
  m.version && m.version > 1 ? `${m.title} (Version ${m.version})` : m.title;
