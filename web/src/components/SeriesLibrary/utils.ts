// Ported from Sonarr's Series/useSeries.ts and seriesOptionsStore.ts.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import { useEffect, useState } from 'react';
import type { CustomFilter, FilterRule, Options, Series } from './types';

export const posterUrl = (path?: string) =>
  path
    ? `https://image.tmdb.org/t/p/w300_and_h450_face${path}`
    : `/images/castrarium_poster_not_found_logo_top.png`;

export const seriesPath = (s: Series) => `/tv/${s.tmdbId}`;

export const formatBytes = (bytes: number) => {
  if (!bytes) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  const i = Math.min(
    Math.floor(Math.log(bytes) / Math.log(1024)),
    units.length - 1
  );
  return `${(bytes / 1024 ** i).toFixed(i ? 1 : 0)} ${units[i]}`;
};

export const formatDate = (value?: string) =>
  value
    ? new Date(
        value.length === 10 ? `${value}T00:00:00` : value
      ).toLocaleDateString(undefined, {
        day: 'numeric',
        month: 'short',
        year: 'numeric',
      })
    : '';

export const sortTitle = (s: Series) =>
  s.title.toLowerCase().replace(/^(the|an|a) /, '');

export const progress = (s: {
  episodeCount: number;
  episodeFileCount: number;
}) =>
  s.episodeCount ? (s.episodeFileCount / s.episodeCount) * 100 : 100;

const average = (s: Series) =>
  s.statistics.episodeFileCount
    ? s.statistics.sizeOnDisk / s.statistics.episodeFileCount
    : 0;

const latestSeason = (s: Series) =>
  s.seasons.reduce((n, x) => Math.max(n, x.seasonNumber), 0);

type Value = string | number;

const sortValue = (s: Series, key: string, descending: boolean): Value => {
  switch (key) {
    case 'sortTitle':
      return sortTitle(s);
    case 'status':
      return (s.monitored ? 2 : 0) + (s.status === 'continuing' ? 1 : 0);
    case 'seriesType':
      return s.seriesType;
    case 'network':
      return (s.network ?? '').toLowerCase();
    case 'qualityProfileId':
      return s.qualityProfile.toLowerCase();
    case 'nextAiring':
      return s.nextAiring ?? (descending ? '' : '9999');
    case 'previousAiring':
      return s.previousAiring ?? (descending ? '' : '9999');
    case 'originalCountry':
      return s.originalCountry ?? '';
    case 'originalLanguage':
      return s.originalLanguage ?? '';
    case 'added':
      return s.addedAt;
    case 'seasonCount':
      return s.statistics.seasonCount;
    case 'seasonFolder':
      return Number(s.seasonFolder);
    case 'episodeProgress':
      return (
        progress(s.statistics) + s.statistics.episodeCount / 1000000
      );
    case 'episodeCount':
      return s.statistics.totalEpisodeCount;
    case 'latestSeason':
      return latestSeason(s);
    case 'year':
      return s.year ?? 0;
    case 'path':
      return s.path.toLowerCase();
    case 'sizeOnDisk':
      return s.statistics.sizeOnDisk;
    case 'averageSizePerEpisode':
      return average(s);
    case 'ratings':
      return s.rating;
    case 'tags':
      return s.tags.length;
    case 'monitorNewItems':
      return s.monitorNewItems === 'all' ? 1 : 0;
    case 'language':
      return s.language;
    default:
      return sortTitle(s);
  }
};

export const SORT_KEYS: [string, string][] = [
  ['status', 'status'],
  ['sortTitle', 'title'],
  ['network', 'network'],
  ['originalCountry', 'originalcountry'],
  ['originalLanguage', 'originallanguage'],
  ['qualityProfileId', 'qualityprofile'],
  ['nextAiring', 'nextairing'],
  ['previousAiring', 'previousairing'],
  ['added', 'added'],
  ['seasonCount', 'seasons'],
  ['episodeProgress', 'episodes'],
  ['episodeCount', 'episodecount'],
  ['latestSeason', 'latestseason'],
  ['year', 'year'],
  ['path', 'path'],
  ['sizeOnDisk', 'sizeondisk'],
  ['averageSizePerEpisode', 'averagesize'],
  ['tags', 'tags'],
  ['ratings', 'rating'],
];

export type FieldType =
  | 'bool'
  | 'status'
  | 'string'
  | 'number'
  | 'date'
  | 'array'
  | 'monitoredStatus';

// [field, message key, type]
export const FILTER_FIELDS: [string, string, FieldType][] = [
  ['monitored', 'monitored', 'bool'],
  ['status', 'status', 'status'],
  ['seriesType', 'type', 'string'],
  ['title', 'title', 'string'],
  ['network', 'network', 'string'],
  ['qualityProfile', 'qualityprofile', 'string'],
  ['nextAiring', 'nextairing', 'date'],
  ['previousAiring', 'previousairing', 'date'],
  ['added', 'added', 'date'],
  ['seasonCount', 'seasoncount', 'number'],
  ['episodeProgress', 'episodeprogress', 'number'],
  ['path', 'path', 'string'],
  ['rootFolderPath', 'rootfolderpath', 'string'],
  ['sizeOnDisk', 'sizeondisk', 'number'],
  ['averageSizePerEpisode', 'averagesize', 'number'],
  ['genres', 'genres', 'array'],
  ['originalLanguage', 'originallanguage', 'string'],
  ['episodeFileQualities', 'episodefilequalities', 'array'],
  ['ratings', 'rating', 'number'],
  ['certification', 'certification', 'string'],
  ['tags', 'tags', 'array'],
  ['hasMissingSeason', 'hasmissingseason', 'bool'],
  ['seasonsMonitoredStatus', 'seasonsmonitoredstatus', 'monitoredStatus'],
  ['episodesMonitoredStatus', 'episodesmonitoredstatus', 'monitoredStatus'],
  ['year', 'year', 'number'],
];

export const OPERATORS: Record<FieldType, string[]> = {
  bool: ['is', 'isnot'],
  status: ['is', 'isnot'],
  monitoredStatus: ['is', 'isnot'],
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

const monitoredStatus = (monitored: number, total: number) =>
  monitored === 0 ? 'none' : monitored === total ? 'all' : 'partial';

const fieldValue = (
  s: Series,
  field: string,
  tagLabels: Map<number, string>
): Value | string[] => {
  const regular = s.seasons.filter((x) => x.seasonNumber > 0);
  switch (field) {
    case 'monitored':
      return String(s.monitored);
    case 'status':
    case 'seriesType':
    case 'title':
    case 'path':
    case 'qualityProfile':
      return s[field];
    case 'network':
    case 'originalLanguage':
    case 'certification':
      return s[field] ?? '';
    case 'nextAiring':
    case 'previousAiring':
      return s[field] ?? '';
    case 'added':
      return s.addedAt.slice(0, 10);
    case 'rootFolderPath':
      return s.rootFolder;
    case 'seasonCount':
      return s.statistics.seasonCount;
    case 'episodeProgress':
      return progress(s.statistics);
    case 'sizeOnDisk':
      return s.statistics.sizeOnDisk;
    case 'averageSizePerEpisode':
      return average(s);
    case 'genres':
      return s.genres;
    case 'episodeFileQualities':
      return s.statistics.episodeFileQualities ?? [];
    case 'ratings':
      return s.rating * 10;
    case 'tags':
      return s.tags.map((t) => tagLabels.get(t) ?? '');
    case 'hasMissingSeason':
      return String(
        regular.some(
          (x) =>
            x.statistics.totalEpisodeCount > 0 &&
            x.statistics.episodeCount === x.statistics.totalEpisodeCount &&
            x.statistics.episodeFileCount === 0
        )
      );
    case 'seasonsMonitoredStatus':
      return monitoredStatus(
        regular.filter((x) => x.monitored).length,
        regular.length
      );
    case 'episodesMonitoredStatus':
      return monitoredStatus(
        regular.reduce((n, x) => n + x.statistics.monitoredEpisodeCount, 0),
        regular.reduce((n, x) => n + x.statistics.totalEpisodeCount, 0)
      );
    case 'year':
      return s.year ?? 0;
    default:
      return '';
  }
};

const day = (offset: number) =>
  new Date(Date.now() + offset * 86400000).toISOString().slice(0, 10);

const matches = (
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

const builtIn: Record<string, (s: Series) => boolean> = {
  all: () => true,
  monitored: (s) => s.monitored,
  unmonitored: (s) => !s.monitored,
  continuing: (s) => s.status === 'continuing',
  ended: (s) => s.status === 'ended',
  missing: (s) =>
    s.statistics.episodeCount - s.statistics.episodeFileCount > 0,
};

export const FILTERS: [string, string][] = [
  ['all', 'all'],
  ['monitored', 'monitoredonly'],
  ['unmonitored', 'unmonitoredonly'],
  ['continuing', 'continuingonly'],
  ['ended', 'endedonly'],
  ['missing', 'missingepisodes'],
];

export const applyFilterAndSort = (
  series: Series[],
  options: Options,
  tagLabels: Map<number, string>
) => {
  const custom = options.customFilters.find(
    (f: CustomFilter) => f.key === options.filterKey
  );
  const keep = custom
    ? (s: Series) =>
        custom.rules.every((rule) =>
          matches(
            fieldValue(s, rule.field, tagLabels),
            rule,
            FILTER_FIELDS.find(([f]) => f === rule.field)?.[2] ?? 'string'
          )
        )
    : (builtIn[options.filterKey] ?? builtIn.all);
  const descending = options.sortDirection === 'descending';
  const compare = (a: Value, b: Value) => (a < b ? -1 : a > b ? 1 : 0);
  return series.filter(keep).sort((a, b) => {
    const first = compare(
      sortValue(a, options.sortKey, descending),
      sortValue(b, options.sortKey, descending)
    );
    return (
      (descending ? -first : first) || compare(sortTitle(a), sortTitle(b))
    );
  });
};

// Table columns in Sonarr's order, with their default visibility.
export const COLUMNS: [string, string, boolean][] = [
  ['status', 'status', true],
  ['sortTitle', 'seriestitle', true],
  ['seriesType', 'type', false],
  ['network', 'network', true],
  ['qualityProfileId', 'qualityprofile', true],
  ['nextAiring', 'nextairing', true],
  ['previousAiring', 'previousairing', false],
  ['originalCountry', 'originalcountry', false],
  ['originalLanguage', 'originallanguage', false],
  ['added', 'added', false],
  ['seasonCount', 'seasons', true],
  ['seasonFolder', 'seasonfolder', false],
  ['episodeProgress', 'episodes', true],
  ['episodeCount', 'episodecount', false],
  ['latestSeason', 'latestseason', false],
  ['year', 'year', false],
  ['path', 'path', false],
  ['sizeOnDisk', 'sizeondisk', false],
  ['averageSizePerEpisode', 'averagesize', false],
  ['genres', 'genres', false],
  ['ratings', 'rating', false],
  ['certification', 'certification', false],
  ['episodeFileQualities', 'episodefilequalities', false],
  ['tags', 'tags', false],
  ['monitorNewItems', 'monitornewseasons', false],
  ['language', 'language', false],
  ['actions', 'actions', true],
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
    showTags: false,
    showSearchAction: false,
    showStatus: true,
  },
  overviewOptions: {
    size: 'medium',
    detailedProgressBar: true,
    showMonitored: true,
    showNetwork: true,
    showQualityProfile: true,
    showPreviousAiring: false,
    showAdded: false,
    showSeasonCount: true,
    showPath: false,
    showSizeOnDisk: false,
    showTags: false,
    showSearchAction: false,
  },
  tableOptions: { showSearchAction: false },
  columns: COLUMNS.map(([name, , visible]) => ({ name, visible })),
};

const storageKey = 'series_options';

/** The view choices, kept in the browser as Sonarr keeps them. */
export const useSeriesOptions = () => {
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
