// Ported from Radarr's ImportMovieSelectMovie (GPL-3.0),
// https://github.com/Radarr/Radarr:
// frontend/src/AddMovie/ImportMovie/Import/SelectMovie/, laid out like the
// series Library Import. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import type {
  ImportRow,
  LookupResult,
} from '@app/components/MovieLibraryImport/types';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowPathIcon,
  ArrowTopRightOnSquareIcon,
  ExclamationTriangleIcon,
  MagnifyingGlassIcon,
} from '@heroicons/react/24/outline';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.MovieLibraryImport.SelectMovie', {
  findmovie: 'Find Movie',
  search: 'Search for movies…',
  changematch: 'Change match',
  nomatch: 'No match found!',
  searchfailed: 'Search failed, please try again later.',
  existing: 'Existing',
  openontmdb: 'Open on TMDB',
});

interface SelectMovieProps {
  row: ImportRow;
  isSearching: boolean;
  onSearch: (term: string) => void;
  onSelect: (movie: LookupResult) => void;
}

const SelectMovie = ({
  row,
  isSearching,
  onSearch,
  onSelect,
}: SelectMovieProps) => {
  const intl = useIntl();
  const [isEditing, setIsEditing] = useState(false);
  const [term, setTerm] = useState('');
  const [highlighted, setHighlighted] = useState(0);
  const timeout = useRef<number | undefined>(undefined);
  const { selected, results } = row;

  useEffect(() => () => window.clearTimeout(timeout.current), []);
  useEffect(() => setHighlighted(0), [results]);

  const open = () => {
    setTerm(selected?.title ?? row.folderName);
    setIsEditing(true);
    if (!row.hasSearched) onSearch(row.folderName);
  };

  const onTermChange = (value: string) => {
    setTerm(value);
    window.clearTimeout(timeout.current);
    if (value.trim()) {
      timeout.current = window.setTimeout(() => onSearch(value), 300);
    }
  };

  const select = (movie: LookupResult) => {
    setIsEditing(false);
    onSelect(movie);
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
        {intl.formatMessage(messages.findmovie)}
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
          {results.map((movie, index) => (
            <div
              key={movie.tmdbId}
              className={`flex items-center border-b border-gray-200 last:border-b-0 dark:border-gray-700 ${
                index === highlighted ? 'bg-gray-500/10' : ''
              }`}
              onMouseEnter={() => setHighlighted(index)}
            >
              <button
                type="button"
                className="flex min-w-0 flex-1 items-center gap-2 px-3 py-2 text-left text-sm"
                onClick={() => select(movie)}
              >
                <span className="truncate">
                  {movie.title}
                  {movie.year ? ` (${movie.year})` : ''}
                </span>
                {movie.studio && (
                  <span className="shrink-0 rounded border border-gray-400 px-1 text-xs">
                    {movie.studio}
                  </span>
                )}
                {movie.isExisting && (
                  <span className="shrink-0 rounded bg-yellow-500 px-1 text-xs text-white">
                    {intl.formatMessage(messages.existing)}
                  </span>
                )}
              </button>
              <a
                href={`https://www.themoviedb.org/movie/${movie.tmdbId}`}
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

export default SelectMovie;
