// Ported from Radarr's ImportMovieSelectMovie (GPL-3.0),
// https://github.com/Radarr/Radarr:
// frontend/src/AddMovie/ImportMovie/Import/SelectMovie/.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import type { LookupResult } from '@app/components/MovieLibraryImport/types';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowPathIcon,
  ArrowTopRightOnSquareIcon,
  ChevronDownIcon,
  ExclamationTriangleIcon,
  MagnifyingGlassIcon,
} from '@heroicons/react/24/solid';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.MovieLibraryImport.SelectMovie', {
  nomatch: 'No match found!',
  searchfailed: 'Search failed, please try again later.',
  existing: 'Existing',
  search: 'Search',
  refresh: 'Refresh',
  openontmdb: 'Open on TMDB',
});

const Title = ({
  movie,
  isExisting,
}: {
  movie: LookupResult;
  isExisting: boolean;
}) => {
  const intl = useIntl();
  return (
    <span className="flex min-w-0 flex-1 items-center gap-2">
      <span className="truncate">
        {movie.title}
        {movie.year ? ` (${movie.year})` : ''}
      </span>
      {movie.studio && (
        <span className="shrink-0 rounded border border-gray-400 px-1 text-xs">
          {movie.studio}
        </span>
      )}
      {isExisting && (
        <span className="shrink-0 rounded bg-[#ffa500] px-1 text-xs text-white">
          {intl.formatMessage(messages.existing)}
        </span>
      )}
    </span>
  );
};

interface SelectMovieProps {
  initialTerm: string;
  selected?: LookupResult;
  results: LookupResult[];
  isExisting: boolean;
  isFetching: boolean;
  isPopulated: boolean;
  hasError: boolean;
  onSearch: (term: string) => void;
  onSelect: (movie: LookupResult) => void;
}

const SelectMovie = ({
  initialTerm,
  selected,
  results,
  isExisting,
  isFetching,
  isPopulated,
  hasError,
  onSearch,
  onSelect,
}: SelectMovieProps) => {
  const intl = useIntl();
  const [isOpen, setIsOpen] = useState(false);
  const [term, setTerm] = useState(initialTerm);
  const container = useRef<HTMLDivElement>(null);
  const timeout = useRef<number>(undefined);

  useEffect(() => {
    if (!isOpen) return;
    const close = (e: MouseEvent) => {
      if (!container.current?.contains(e.target as Node)) setIsOpen(false);
    };
    window.addEventListener('click', close);
    return () => window.removeEventListener('click', close);
  }, [isOpen]);

  useEffect(() => () => window.clearTimeout(timeout.current), []);

  const onTermChange = (value: string) => {
    setTerm(value);
    window.clearTimeout(timeout.current);
    if (value.length > 2) {
      timeout.current = window.setTimeout(() => onSearch(value), 200);
    }
  };

  const warning = (
    <ExclamationTriangleIcon className="h-4 w-4 shrink-0 text-[#ffa500]" />
  );

  return (
    <div ref={container} className="relative">
      <button
        type="button"
        className="flex h-9 w-full items-center gap-2 rounded border border-gray-300 bg-white px-4 text-left dark:border-gray-600 dark:bg-gray-800"
        onClick={() => setIsOpen(!isOpen)}
      >
        {isFetching && (
          <ArrowPathIcon className="h-4 w-4 shrink-0 animate-spin" />
        )}
        {!isFetching && hasError && (
          <>
            {warning}
            <span className="truncate">
              {intl.formatMessage(messages.searchfailed)}
            </span>
          </>
        )}
        {!isFetching && !hasError && isPopulated && !selected && (
          <>
            {warning}
            <span>{intl.formatMessage(messages.nomatch)}</span>
          </>
        )}
        {selected && (
          <>
            {isExisting && warning}
            <Title movie={selected} isExisting={isExisting} />
          </>
        )}
        <ChevronDownIcon className="ml-auto h-4 w-4 shrink-0" />
      </button>

      {isOpen && (
        <div className="absolute left-0 right-0 z-20 mt-1 rounded border border-gray-300 bg-white p-2 shadow-lg dark:border-gray-600 dark:bg-gray-800">
          <div className="flex">
            <span className="flex w-9 items-center justify-center rounded-l border border-r-0 border-gray-300 dark:border-gray-600">
              <MagnifyingGlassIcon className="h-4 w-4" />
            </span>
            <input
              autoFocus
              aria-label={intl.formatMessage(messages.search)}
              className="h-9 min-w-0 flex-1 border border-gray-300 bg-transparent px-2 text-sm dark:border-gray-600"
              value={term}
              onChange={(e) => onTermChange(e.target.value)}
            />
            <button
              type="button"
              title={intl.formatMessage(messages.refresh)}
              className="flex w-9 items-center justify-center rounded-r border border-l-0 border-gray-300 dark:border-gray-600"
              onClick={() => onSearch(term)}
            >
              <ArrowPathIcon
                className={`h-4 w-4 ${isFetching ? 'animate-spin' : ''}`}
              />
            </button>
          </div>
          <div className="mt-2 max-h-60 overflow-y-auto">
            {results.map((movie) => (
              <div key={movie.tmdbId} className="flex hover:bg-gray-500/10">
                <button
                  type="button"
                  className="flex min-w-0 flex-1 p-2 text-left"
                  onClick={() => {
                    setIsOpen(false);
                    onSelect(movie);
                  }}
                >
                  <Title movie={movie} isExisting={movie.isExisting} />
                </button>
                <a
                  href={`https://www.themoviedb.org/movie/${movie.tmdbId}`}
                  target="_blank"
                  rel="noreferrer"
                  title={intl.formatMessage(messages.openontmdb)}
                  className="flex items-center px-2 text-[#5d9cec]"
                >
                  <ArrowTopRightOnSquareIcon className="h-4 w-4" />
                </a>
              </div>
            ))}
          </div>
        </div>
      )}
    </div>
  );
};

export default SelectMovie;
