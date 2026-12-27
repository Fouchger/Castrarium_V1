// Ported from Sonarr's ImportSeriesSelectSeries (GPL-3.0),
// https://github.com/Sonarr/Sonarr (commit f8e9c8e):
// frontend/src/AddSeries/ImportSeries/Import/SelectSeries/.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import type {
  ImportRow,
  SeriesLookupResult,
} from '@app/components/SeriesLibraryImport/types';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowPathIcon,
  ArrowTopRightOnSquareIcon,
  ExclamationTriangleIcon,
  MagnifyingGlassIcon,
} from '@heroicons/react/24/outline';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.SeriesLibraryImport.SelectSeries', {
  findseries: 'Find Series',
  search: 'Search for series…',
  changematch: 'Change match',
  nomatch: 'No match found!',
  searchfailed: 'Search failed, please try again later.',
  existing: 'Existing',
  openontmdb: 'Open on TMDB',
});

interface SelectSeriesProps {
  row: ImportRow;
  isSearching: boolean;
  onSearch: (term: string) => void;
  onSelect: (series: SeriesLookupResult) => void;
}

const SelectSeries = ({
  row,
  isSearching,
  onSearch,
  onSelect,
}: SelectSeriesProps) => {
  const intl = useIntl();
  const [isEditing, setIsEditing] = useState(false);
  const [term, setTerm] = useState('');
  const [highlighted, setHighlighted] = useState(0);
  const timeout = useRef<number | undefined>(undefined);
  const { selected, results } = row;

  useEffect(() => () => window.clearTimeout(timeout.current), []);
  useEffect(() => setHighlighted(0), [results]);

  const open = () => {
    setTerm(selected?.title ?? row.relativePath);
    setIsEditing(true);
    if (!row.hasSearched) onSearch(row.relativePath);
  };

  const onTermChange = (value: string) => {
    setTerm(value);
    window.clearTimeout(timeout.current);
    if (value.trim()) {
      timeout.current = window.setTimeout(() => onSearch(value), 300);
    }
  };

  const select = (series: SeriesLookupResult) => {
    setIsEditing(false);
    onSelect(series);
  };

  const onKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'ArrowDown') {
      e.preventDefault();
      setHighlighted((i) => Math.min(i + 1, results.length - 1));
    } else if (e.key === 'ArrowUp') {
      e.preventDefault();
      setHighlighted((i) => Math.max(i - 1, 0));
    } else if (e.key === 'Enter' && results[highlighted]) {
      e.preventDefault();
      select(results[highlighted]);
    } else if (e.key === 'Escape') {
      setIsEditing(false);
    }
  };

  if (!isEditing) {
    return selected ? (
      <button
        type="button"
        className="flex min-w-0 max-w-full items-center gap-1.5 text-left"
        title={intl.formatMessage(messages.changematch)}
        onClick={open}
      >
        <span className="truncate text-[15px] font-semibold text-gray-900 dark:text-white">
          {selected.title}
        </span>
        {!!selected.year && !selected.title.includes(`${selected.year}`) && (
          <span className="shrink-0 text-xs">({selected.year})</span>
        )}
        <MagnifyingGlassIcon className="h-3.5 w-3.5 shrink-0" />
      </button>
    ) : (
      <button
        type="button"
        className="rounded-lg border border-gray-300 bg-gray-200 px-4 py-1.5 text-sm font-medium hover:bg-gray-300 dark:border-gray-600 dark:bg-gray-700 dark:hover:bg-gray-600"
        onClick={open}
      >
        {intl.formatMessage(messages.findseries)}
      </button>
    );
  }

  const warning = row.hasError
    ? intl.formatMessage(messages.searchfailed)
    : row.hasSearched && !results.length
      ? intl.formatMessage(messages.nomatch)
      : null;

  return (
    <div className="relative w-full min-w-[20rem]">
      <div className="flex h-10 items-center gap-1.5 rounded-lg border border-gray-300 bg-white px-2.5 focus-within:border-cyan-600 dark:border-gray-600 dark:bg-gray-800">
        <MagnifyingGlassIcon className="h-4 w-4 shrink-0" />
        <input
          autoFocus
          className="h-full min-w-0 flex-1 border-0 bg-transparent p-0 text-sm focus:ring-0"
          aria-label={intl.formatMessage(messages.search)}
          placeholder={intl.formatMessage(messages.search)}
          value={term}
          onFocus={(e) => e.target.select()}
          onChange={(e) => onTermChange(e.target.value)}
          onKeyDown={onKeyDown}
          onBlur={() => setIsEditing(false)}
        />
        {isSearching && <ArrowPathIcon className="h-5 w-5 animate-spin" />}
        {!isSearching && warning && (
          <span title={warning}>
            <ExclamationTriangleIcon className="h-4 w-4 text-yellow-500" />
          </span>
        )}
      </div>
      {!!results.length && (
        <div
          className="absolute left-0 right-0 z-20 mt-1 max-h-52 overflow-y-auto rounded-xl border border-gray-300 bg-white shadow-xl dark:border-gray-600 dark:bg-gray-800"
          // Keeps the input focused while a result is clicked.
          onMouseDown={(e) => e.preventDefault()}
        >
          {results.map((series, index) => (
            <div
              key={series.tmdbId}
              className={`flex items-center border-b border-gray-200 last:border-b-0 dark:border-gray-700 ${
                index === highlighted ? 'bg-gray-500/10' : ''
              }`}
              onMouseEnter={() => setHighlighted(index)}
            >
              <button
                type="button"
                className="flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-left text-sm"
                onClick={() => select(series)}
              >
                <span className="truncate">
                  {series.title}
                  {series.year ? ` (${series.year})` : ''}
                </span>
                {series.network && (
                  <span className="shrink-0 rounded border border-gray-400 px-1 text-xs">
                    {series.network}
                  </span>
                )}
                {series.isExisting && (
                  <span className="shrink-0 rounded bg-yellow-500 px-1 text-xs text-white">
                    {intl.formatMessage(messages.existing)}
                  </span>
                )}
              </button>
              <a
                href={`https://www.themoviedb.org/tv/${series.tmdbId}`}
                target="_blank"
                rel="noreferrer"
                title={intl.formatMessage(messages.openontmdb)}
                className="px-3 py-2"
              >
                <ArrowTopRightOnSquareIcon className="h-4 w-4" />
              </a>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};

export default SelectSeries;
