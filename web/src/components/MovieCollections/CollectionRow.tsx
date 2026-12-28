// Ported from Radarr's CollectionOverview, CollectionMovie and
// CollectionMovieLabel. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import type { Movie } from '@app/components/MovieLibrary/types';
import { barColours, barKind } from '@app/components/MovieLibrary/utils';
import { ProgressBar } from '@app/components/MovieLibrary/Views';
import { posterUrl } from '@app/components/SeriesLibrary/utils';
import {
  ChevronLeftIcon,
  ChevronRightIcon,
  FolderIcon,
  ServerIcon,
  TagIcon,
  UserIcon,
  WrenchIcon,
} from '@heroicons/react/24/outline';
import { BookmarkIcon as BookmarkOutlineIcon } from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import Link from 'next/link';
import { useRef } from 'react';
import { useT } from './Dialogs';
import type { Collection, CollectionMovie, OverviewOptions } from './types';
import { genresOf, posterSize } from './utils';

interface RowProps {
  collection: Collection;
  options: OverviewOptions;
  profileName?: string;
  library: Map<number, Movie>;
  canManage: boolean;
  selected: boolean;
  onSelect: (shift: boolean) => void;
  onMonitor: () => void;
  onMonitorMovie: (movie: CollectionMovie) => void;
  onAdd: (movie: CollectionMovie) => void;
  onEdit: () => void;
}

const Monitor = ({
  monitored,
  disabled,
  onClick,
  className,
}: {
  monitored: boolean;
  disabled: boolean;
  onClick: () => void;
  className: string;
}) => {
  const t = useT();
  const Icon = monitored ? BookmarkIcon : BookmarkOutlineIcon;
  return (
    <button
      type="button"
      title={t('togglemonitored')}
      aria-label={t('togglemonitored')}
      aria-pressed={monitored}
      disabled={disabled}
      onClick={onClick}
      className="hover:text-indigo-400"
    >
      <Icon className={className} />
    </button>
  );
};

/** The library's own view of a movie, for its status bar. */
const libraryMovie = (
  movie: CollectionMovie,
  library: Map<number, Movie>
): Movie =>
  library.get(movie.libraryId ?? 0) ??
  ({ ...movie, queued: false } as unknown as Movie);

const PosterCard = ({
  movie,
  row,
}: {
  movie: CollectionMovie;
  row: RowProps;
}) => {
  const t = useT();
  const { width, height } = posterSize(row.options.size);
  const name = movie.year ? `${movie.title} (${movie.year})` : movie.title;
  const inner = (
    <>
      <CachedImage
        type="tmdb"
        src={posterUrl(movie.posterPath)}
        alt={name}
        fill
        style={{ objectFit: 'cover' }}
      />
      {!movie.posterPath && (
        <span className="absolute inset-0 flex items-center justify-center p-1 text-center text-sm text-white">
          {movie.title}
        </span>
      )}
      <span className="absolute inset-0 flex flex-col justify-end">
        <span className="bg-black/70 p-1 text-center text-xs font-bold text-white opacity-0 group-hover:opacity-100 group-focus-within:opacity-100">
          {name}
        </span>
        {movie.isExisting && (
          <ProgressBar
            movie={libraryMovie(movie, row.library)}
            detailed={row.options.detailedProgressBar}
          />
        )}
      </span>
    </>
  );
  const className =
    'relative block h-full w-full overflow-hidden rounded-md bg-gray-800';
  return (
    <div
      className="group relative flex-shrink-0 snap-start"
      style={{ width, height }}
    >
      {movie.isExisting && (
        <span className="absolute left-1 top-1 z-10 rounded bg-black/60 p-0.5 text-white">
          <Monitor
            monitored={movie.monitored}
            disabled={!row.canManage}
            onClick={() => row.onMonitorMovie(movie)}
            className="h-5 w-5"
          />
        </span>
      )}
      {movie.isExcluded && (
        <span
          className="absolute right-0 top-0 z-10 h-0 w-0 border-l-[25px] border-t-[25px] border-l-transparent border-t-red-600"
          title={t('excluded')}
        />
      )}
      {movie.isExisting && movie.libraryId ? (
        <Link
          href={`/movies/${movie.libraryId}`}
          title={name}
          className={className}
        >
          {inner}
        </Link>
      ) : (
        <button
          type="button"
          title={name}
          className={className}
          disabled={!row.canManage}
          onClick={() => row.onAdd(movie)}
        >
          {inner}
        </button>
      )}
    </div>
  );
};

const MovieLabel = ({
  movie,
  row,
}: {
  movie: CollectionMovie;
  row: RowProps;
}) => {
  const t = useT();
  const name = movie.year ? `${movie.title} (${movie.year})` : movie.title;
  return (
    <div className="flex items-center gap-2 rounded border border-gray-300 px-2 py-1 text-sm dark:border-gray-700">
      {movie.isExisting && (
        <Monitor
          monitored={movie.monitored}
          disabled={!row.canManage}
          onClick={() => row.onMonitorMovie(movie)}
          className="h-4 w-4"
        />
      )}
      {movie.isExisting && movie.libraryId ? (
        <Link
          href={`/movies/${movie.libraryId}`}
          className="hover:text-indigo-400"
        >
          {name}
        </Link>
      ) : (
        <button
          type="button"
          className="hover:text-indigo-400"
          disabled={!row.canManage}
          onClick={() => row.onAdd(movie)}
        >
          {name}
        </button>
      )}
      {movie.isExisting && (
        <span
          className={`rounded px-1 text-xs text-white ${barColours[barKind(libraryMovie(movie, row.library))]}`}
        >
          {t(movie.hasFile ? 'downloaded' : 'missing')}
        </span>
      )}
    </div>
  );
};

const CollectionRow = (row: RowProps) => {
  const t = useT();
  const { collection, options } = row;
  const slider = useRef<HTMLDivElement>(null);
  const scroll = (direction: number) => {
    const card = posterSize(options.size).width + 10;
    slider.current?.scrollBy({
      left: direction * card * 3,
      behavior: 'smooth',
    });
  };
  // Newest first, as Radarr shows them.
  const movies = [...collection.movies].sort((a, b) => b.year - a.year);
  const details = [
    [ServerIcon, t('missingcount', { count: collection.missingMovies }), ''],
    [UserIcon, row.profileName, 'hidden sm:flex'],
    [FolderIcon, collection.rootFolderPath, 'hidden sm:flex'],
    [TagIcon, genresOf(collection).join(', '), 'hidden sm:flex'],
  ] as const;
  return (
    <div
      data-collection={collection.id}
      className="flex scroll-mt-24 gap-3 rounded-md bg-gray-100 p-3 text-gray-800 dark:bg-gray-800 dark:text-gray-200"
      style={{ contentVisibility: 'auto', containIntrinsicSize: 'auto 360px' }}
    >
      {row.canManage && (
        <input
          type="checkbox"
          className="mt-3 h-5 w-5 flex-shrink-0"
          aria-label={collection.title}
          checked={row.selected}
          onClick={(e) => row.onSelect(e.shiftKey)}
          onChange={() => undefined}
        />
      )}
      <div className="min-w-0 flex-1">
        <div className="mb-2 flex items-center justify-between gap-2">
          <div className="flex min-w-0 items-center gap-3">
            <Monitor
              monitored={collection.monitored}
              disabled={!row.canManage}
              onClick={row.onMonitor}
              className="h-6 w-6"
            />
            <h2 className="truncate text-xl font-light sm:text-3xl">
              {collection.title}
            </h2>
            {row.canManage && (
              <button
                type="button"
                title={t('editcollection')}
                aria-label={t('editcollection')}
                className="hover:text-indigo-400"
                onClick={row.onEdit}
              >
                <WrenchIcon className="h-5 w-5" />
              </button>
            )}
          </div>
          {options.showPosters && (
            <div className="hidden flex-shrink-0 gap-2 sm:flex">
              {[
                [-1, ChevronLeftIcon],
                [1, ChevronRightIcon],
              ].map(([direction, icon]) => {
                const Icon = icon as typeof ChevronLeftIcon;
                return (
                  <button
                    key={direction as number}
                    type="button"
                    title={t('scrollmovies')}
                    aria-label={t('scrollmovies')}
                    className="hover:text-indigo-400"
                    onClick={() => scroll(direction as number)}
                  >
                    <Icon className="h-5 w-5" />
                  </button>
                );
              })}
            </div>
          )}
        </div>
        {options.showDetails && (
          <div className="mb-2 flex flex-wrap gap-2 text-sm">
            {details.map(
              ([Icon, text, className], i) =>
                !!text && (
                  <span
                    key={i}
                    className={`flex items-center gap-1 rounded bg-gray-200 px-2 py-1 dark:bg-gray-700 ${className}`}
                  >
                    <Icon className="h-4 w-4 flex-shrink-0" />
                    {text}
                  </span>
                )
            )}
          </div>
        )}
        {options.showOverview && (
          <p className="mb-3 line-clamp-3 text-sm">{collection.overview}</p>
        )}
        {options.showPosters ? (
          <div
            ref={slider}
            className="flex snap-x gap-[10px] overflow-x-auto pb-2"
          >
            {movies.map((movie) => (
              <PosterCard key={movie.tmdbId} movie={movie} row={row} />
            ))}
          </div>
        ) : (
          <div className="flex flex-wrap gap-2">
            {movies.map((movie) => (
              <MovieLabel key={movie.tmdbId} movie={movie} row={row} />
            ))}
          </div>
        )}
      </div>
    </div>
  );
};

export default CollectionRow;
