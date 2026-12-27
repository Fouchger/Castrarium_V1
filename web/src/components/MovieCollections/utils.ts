// Ported from Radarr's movieCollectionActions.js and CollectionOverviews.js.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import type {
  CustomFilter,
  FilterRule,
} from '@app/components/MovieLibrary/types';
import { matches, type FieldType } from '@app/components/MovieLibrary/utils';
import { useEffect, useState } from 'react';
import type { Collection, OverviewOptions } from './types';

export interface Options {
  sortKey: 'sortTitle' | 'missingMovies';
  sortDirection: 'ascending' | 'descending';
  filterKey: string;
  customFilters: CustomFilter[];
  overviewOptions: OverviewOptions;
}

const defaults: Options = {
  sortKey: 'sortTitle',
  sortDirection: 'ascending',
  filterKey: 'all',
  customFilters: [],
  overviewOptions: {
    size: 'medium',
    detailedProgressBar: true,
    showDetails: true,
    showOverview: true,
    showPosters: true,
  },
};

const storageKey = 'collection_options';

/** The view choices, kept in the browser as Radarr keeps them. */
export const useCollectionOptions = () => {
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

export const genresOf = (c: Collection) => [
  ...new Set(c.movies.flatMap((m) => m.genres ?? [])),
];

// [field, message key, type]
export const FILTER_FIELDS: [string, string, FieldType][] = [
  ['title', 'title', 'string'],
  ['monitored', 'monitored', 'bool'],
  ['qualityProfileId', 'qualityprofile', 'exact'],
  ['rootFolderPath', 'rootfolder', 'string'],
  ['genres', 'genres', 'array'],
  ['totalMovies', 'totalmovies', 'number'],
];

const fieldValue = (c: Collection, rule: FilterRule) => {
  switch (rule.field) {
    case 'genres':
      return genresOf(c);
    case 'totalMovies':
      return c.movies.length;
    default:
      return String(c[rule.field as keyof Collection] ?? '');
  }
};

const builtIn: Record<string, (c: Collection) => boolean> = {
  all: () => true,
  missing: (c) => c.missingMovies > 0,
  complete: (c) => c.missingMovies === 0,
};

export const applyFilterAndSort = (
  collections: Collection[],
  options: Options
) => {
  const custom = options.customFilters.find((f) => f.key === options.filterKey);
  const keep = custom
    ? (c: Collection) =>
        custom.rules.every((rule) =>
          matches(
            fieldValue(c, rule),
            rule,
            FILTER_FIELDS.find(([f]) => f === rule.field)?.[2] ?? 'string'
          )
        )
    : (builtIn[options.filterKey] ?? builtIn.all);
  const direction = options.sortDirection === 'ascending' ? 1 : -1;
  return collections.filter(keep).sort((a, b) => {
    const byTitle = a.sortTitle.localeCompare(b.sortTitle);
    return options.sortKey === 'missingMovies'
      ? direction * (a.missingMovies - b.missingMovies) || byTitle
      : direction * byTitle;
  });
};

export const posterSize = (size: OverviewOptions['size']) => {
  const width = Math.floor(
    162 * { small: 0.5, medium: 0.75, large: 1 }[size]
  );
  return { width, height: Math.ceil((250 / 170) * width) };
};
