// Ported from Radarr's Movie/Index Posters, Overview and Table views.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import {
  formatBytes,
  formatDate,
  posterUrl,
} from '@app/components/SeriesLibrary/utils';
import { Menu, MenuButton, MenuItem, MenuItems } from '@headlessui/react';
import {
  ArrowPathIcon,
  ArrowTopRightOnSquareIcon,
  FilmIcon,
  MagnifyingGlassIcon,
  MegaphoneIcon,
  TicketIcon,
  WrenchIcon,
} from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import Link from 'next/link';
import { useIntl } from 'react-intl';
import messages from './messages';
import type { Movie, Options } from './types';
import {
  COLUMNS,
  barColours,
  barKind,
  externalLinks,
  formatRuntime,
  moviePath,
  rating,
  versionTitle,
} from './utils';

export interface ViewProps {
  movies: Movie[];
  options: Options;
  tagLabels: Map<number, string>;
  selecting: boolean;
  selected: Set<number>;
  canManage: boolean;
  onSelect: (id: number, shift: boolean) => void;
  onRefresh: (m: Movie) => void;
  onSearch: (m: Movie) => void;
  onEdit: (m: Movie) => void;
  onMonitor: (m: Movie) => void;
  onSort: (key: string) => void;
}

const statusDetails = {
  announced: {
    icon: MegaphoneIcon,
    title: messages.announced,
    message: messages.announceddescription,
  },
  inCinemas: {
    icon: TicketIcon,
    title: messages.incinemas,
    message: messages.incinemasdescription,
  },
  released: {
    icon: FilmIcon,
    title: messages.released,
    message: messages.releaseddescription,
  },
};

export const ProgressBar = ({
  movie,
  detailed,
}: {
  movie: Movie;
  detailed: boolean;
}) => {
  const intl = useIntl();
  const text = intl.formatMessage(
    movie.queued
      ? messages.downloading
      : movie.hasFile
        ? messages.downloaded
        : movie.isAvailable
          ? messages.missing
          : messages.notavailable
  );
  const label =
    !movie.queued && movie.hasFile && movie.fileQuality
      ? movie.fileQuality
      : text;
  return (
    <div
      className={`relative w-full overflow-hidden ${barColours[barKind(movie)]} ${detailed ? 'h-4' : 'h-1.5'}`}
      title={label}
    >
      {detailed && (
        <span className="absolute inset-0 truncate text-center text-[11px] font-semibold leading-4 text-white">
          {label}
        </span>
      )}
    </div>
  );
};

const button = 'rounded p-1 hover:text-indigo-400';

const Links = ({ movie }: { movie: Movie }) => {
  const intl = useIntl();
  return (
    <Menu>
      <MenuButton className={button} title={intl.formatMessage(messages.links)}>
        <ArrowTopRightOnSquareIcon className="h-4 w-4" />
      </MenuButton>
      <MenuItems
        anchor="bottom start"
        className="z-40 w-40 rounded-md bg-white py-1 text-sm shadow-lg ring-1 ring-gray-200 focus:outline-none dark:bg-gray-700 dark:ring-gray-600"
      >
        {externalLinks(movie).map(([name, url]) => (
          <MenuItem key={name}>
            <a
              href={url}
              target="_blank"
              rel="noreferrer"
              className="block px-3 py-1.5 text-gray-800 data-[focus]:bg-indigo-600 data-[focus]:text-white dark:text-gray-200"
            >
              {name}
            </a>
          </MenuItem>
        ))}
      </MenuItems>
    </Menu>
  );
};

const Actions = ({
  movie,
  props,
  search,
}: {
  movie: Movie;
  props: ViewProps;
  search: boolean;
}) => {
  const intl = useIntl();
  return (
    <>
      <button
        type="button"
        className={button}
        title={intl.formatMessage(messages.refreshmovie)}
        onClick={() => props.onRefresh(movie)}
      >
        <ArrowPathIcon className="h-4 w-4" />
      </button>
      {search && (
        <button
          type="button"
          className={button}
          title={intl.formatMessage(messages.searchmovie)}
          onClick={() => props.onSearch(movie)}
        >
          <MagnifyingGlassIcon className="h-4 w-4" />
        </button>
      )}
      <button
        type="button"
        className={button}
        title={intl.formatMessage(messages.editmovie)}
        onClick={() => props.onEdit(movie)}
      >
        <WrenchIcon className="h-4 w-4" />
      </button>
      <Links movie={movie} />
    </>
  );
};

const Poster = ({ movie, props }: { movie: Movie; props: ViewProps }) => (
  <div className="group relative aspect-[2/3] overflow-hidden bg-gray-800">
    <Link href={moviePath(movie)} title={versionTitle(movie)}>
      <CachedImage
        type="tmdb"
        src={posterUrl(movie.posterPath)}
        alt={versionTitle(movie)}
        fill
        style={{ objectFit: 'cover' }}
      />
      {!movie.posterPath && (
        <span className="absolute inset-x-0 bottom-2 px-2 text-center text-sm text-white">
          {versionTitle(movie)}
        </span>
      )}
    </Link>
    {props.selecting && (
      <label className="absolute inset-0 flex cursor-pointer items-start justify-end p-2">
        <input
          type="checkbox"
          className="h-6 w-6"
          aria-label={versionTitle(movie)}
          checked={props.selected.has(movie.id)}
          onClick={(e) => props.onSelect(movie.id, e.shiftKey)}
          onChange={() => undefined}
        />
      </label>
    )}
    {props.canManage && !props.selecting && (
      <div className="absolute left-2 top-2 flex rounded bg-gray-900/80 text-white opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100">
        <Actions
          movie={movie}
          props={props}
          search={props.options.posterOptions.showSearchAction}
        />
      </div>
    )}
  </div>
);

const Tags = ({ movie, props }: { movie: Movie; props: ViewProps }) => (
  <div className="flex flex-wrap justify-center gap-1">
    {movie.tags.map((id) => (
      <span key={id} className="rounded bg-indigo-600 px-1.5 text-xs text-white">
        {props.tagLabels.get(id)}
      </span>
    ))}
  </div>
);

const dateLines = [
  ['inCinemas', 'showCinemaRelease', messages.incinemas],
  ['digitalRelease', 'showDigitalRelease', messages.digitalrelease],
  ['physicalRelease', 'showPhysicalRelease', messages.physicalrelease],
  ['releaseDate', 'showReleaseDate', messages.releasedate],
] as const;

// What Radarr adds under a poster for the field being sorted on, unless an
// option already shows it.
const sortInfo = (m: Movie, options: Options): string => {
  const view = options.posterOptions;
  const date = dateLines.find(([key]) => key === options.sortKey);
  if (date) return view[date[1]] ? '' : formatDate(m[date[0]]);
  switch (options.sortKey) {
    case 'studio':
      return m.studio;
    case 'added':
      return formatDate(m.addedAt);
    case 'year':
      return String(m.year ?? '');
    case 'tmdbRating':
      return view.showTmdbRating ? '' : rating(m);
    case 'popularity':
      return m.popularity.toFixed(0);
    case 'path':
      return m.path;
    case 'sizeOnDisk':
      return formatBytes(m.sizeOnDisk);
    case 'certification':
      return m.certification;
    case 'originalTitle':
      return m.originalTitle;
    case 'originalLanguage':
      return m.originalLanguage;
    default:
      return '';
  }
};

const posterGrid = {
  small: 'grid-cols-[repeat(auto-fill,minmax(8rem,1fr))]',
  medium: 'grid-cols-[repeat(auto-fill,minmax(11rem,1fr))]',
  large: 'grid-cols-[repeat(auto-fill,minmax(14rem,1fr))]',
};

export const Posters = (props: ViewProps) => {
  const intl = useIntl();
  const view = props.options.posterOptions;
  return (
    <div className={`grid gap-4 ${posterGrid[view.size]}`}>
      {props.movies.map((m) => (
        <div
          key={m.id}
          data-movie={m.id}
          className="min-w-0 text-center text-xs text-gray-700 dark:text-gray-300"
        >
          <Poster movie={m} props={props} />
          <ProgressBar movie={m} detailed={view.detailedProgressBar} />
          {view.showTitle && (
            <div className="truncate font-semibold" title={versionTitle(m)}>
              {versionTitle(m)}
            </div>
          )}
          {view.showMonitored && (
            <div>
              {intl.formatMessage(
                m.monitored ? messages.monitored : messages.unmonitored
              )}
            </div>
          )}
          {view.showQualityProfile && (
            <div className="truncate">{m.qualityProfile}</div>
          )}
          {dateLines.map(
            ([key, option, message]) =>
              view[option] &&
              m[key] && (
                <div key={key} title={intl.formatMessage(message)}>
                  {intl.formatMessage(message)}: {formatDate(m[key])}
                </div>
              )
          )}
          {view.showTmdbRating && !!m.tmdbRating && (
            <div title={intl.formatMessage(messages.tmdbrating)}>
              TMDb {rating(m)}
            </div>
          )}
          {view.showTags && <Tags movie={m} props={props} />}
          <div className="truncate">{sortInfo(m, props.options)}</div>
        </div>
      ))}
    </div>
  );
};

const overviewWidth = { small: 'w-20', medium: 'w-32', large: 'w-44' };

export const Overview = (props: ViewProps) => {
  const intl = useIntl();
  const view = props.options.overviewOptions;
  return (
    <div className="space-y-3 text-gray-700 dark:text-gray-300">
      {props.movies.map((m) => {
        const info = [
          view.showMonitored &&
            intl.formatMessage(
              m.monitored ? messages.monitored : messages.unmonitored
            ),
          view.showStudio && m.studio,
          view.showQualityProfile && m.qualityProfile,
          view.showAdded &&
            intl.formatMessage(messages.addeddate, {
              date: formatDate(m.addedAt),
            }),
          view.showPath && m.path,
          view.showSizeOnDisk && formatBytes(m.sizeOnDisk),
        ].filter(Boolean);
        return (
          <div
            key={m.id}
            data-movie={m.id}
            className="flex gap-3 rounded-md bg-gray-100 p-2 dark:bg-gray-800"
          >
            <div className={`shrink-0 ${overviewWidth[view.size]}`}>
              <Poster movie={m} props={props} />
              <ProgressBar movie={m} detailed={view.detailedProgressBar} />
            </div>
            <div className="min-w-0 flex-1">
              <div className="flex justify-between">
                <Link
                  href={moviePath(m)}
                  className="truncate text-lg font-semibold hover:text-indigo-400"
                >
                  {versionTitle(m)}
                </Link>
                {props.canManage && (
                  <div className="flex shrink-0">
                    <Actions
                      movie={m}
                      props={props}
                      search={view.showSearchAction}
                    />
                  </div>
                )}
              </div>
              <div className="text-sm text-gray-600 dark:text-gray-400">
                {info.join(' · ')}
              </div>
              <p className="mt-1 line-clamp-4 text-sm">{m.overview}</p>
              {view.showTags && <Tags movie={m} props={props} />}
            </div>
          </div>
        );
      })}
    </div>
  );
};

export const Table = (props: ViewProps) => {
  const intl = useIntl();
  const { options } = props;
  const columns = options.columns.filter(
    (c) => c.visible && (c.name !== 'actions' || props.canManage)
  );
  const column = (name: string) => COLUMNS.find(([n]) => n === name);
  const truncated = (values: string[]) => (
    <span title={values.join(', ')}>
      {values.slice(0, 3).join(', ')}
      {values.length > 3 && '…'}
    </span>
  );

  const cell = (m: Movie, name: string) => {
    switch (name) {
      case 'status': {
        const details = statusDetails[m.status];
        return (
          <span className="flex gap-1">
            <button
              type="button"
              disabled={!props.canManage}
              onClick={() => props.onMonitor(m)}
              title={intl.formatMessage(
                m.monitored ? messages.monitored : messages.unmonitored
              )}
            >
              <BookmarkIcon
                className={`h-4 w-4 ${m.monitored ? '' : 'opacity-30'}`}
              />
            </button>
            <span
              title={`${intl.formatMessage(details.title)}: ${intl.formatMessage(details.message)}`}
            >
              <details.icon className="h-4 w-4" />
            </span>
          </span>
        );
      }
      case 'sortTitle':
        return (
          <Link href={moviePath(m)} className="hover:text-indigo-400">
            {versionTitle(m)}
          </Link>
        );
      case 'originalTitle':
        return m.originalTitle;
      case 'collection':
        return m.collection?.title;
      case 'studio':
        return m.studio;
      case 'qualityProfileId':
        return m.qualityProfile;
      case 'originalLanguage':
        return m.originalLanguage;
      case 'added':
        return formatDate(m.addedAt);
      case 'year':
        return m.year;
      case 'inCinemas':
      case 'digitalRelease':
      case 'physicalRelease':
      case 'releaseDate':
        return formatDate(m[name]);
      case 'runtime':
        return formatRuntime(m.runtime);
      case 'minimumAvailability':
        return intl.formatMessage(
          statusDetails[m.minimumAvailability].title
        );
      case 'path':
        return m.path;
      case 'sizeOnDisk':
        return formatBytes(m.sizeOnDisk);
      case 'genres':
        return m.genres.join(', ');
      case 'keywords':
        return truncated(m.keywords);
      case 'movieStatus':
        return (
          <div className="w-32">
            <ProgressBar movie={m} detailed />
          </div>
        );
      case 'tmdbRating':
        return rating(m);
      case 'popularity':
        return m.popularity.toFixed(0);
      case 'certification':
        return m.certification;
      case 'movieFileQualities':
        return m.fileQuality;
      case 'tags':
        return <Tags movie={m} props={props} />;
      case 'actions':
        return (
          <span className="flex">
            <Actions
              movie={m}
              props={props}
              search={options.tableOptions.showSearchAction}
            />
          </span>
        );
      default:
        return null;
    }
  };

  return (
    <div className="overflow-x-auto">
      <table className="w-full text-left text-sm text-gray-700 dark:text-gray-300">
        <thead>
          <tr className="border-b border-gray-300 dark:border-gray-700">
            {props.selecting && <th className="p-2" />}
            {columns.map((c) => {
              const [, message, , sortable] = column(c.name) ?? [];
              return (
                <th key={c.name} className="whitespace-nowrap p-2">
                  <button
                    type="button"
                    disabled={!sortable}
                    onClick={() => props.onSort(c.name)}
                    className="font-semibold"
                  >
                    {c.name === 'status' || c.name === 'actions'
                      ? ''
                      : intl.formatMessage(
                          messages[message as keyof typeof messages]
                        )}
                    {options.sortKey === c.name &&
                      (options.sortDirection === 'ascending' ? ' ▲' : ' ▼')}
                  </button>
                </th>
              );
            })}
          </tr>
        </thead>
        <tbody>
          {props.movies.map((m) => (
            <tr
              key={m.id}
              data-movie={m.id}
              className="border-b border-gray-200 hover:bg-gray-100 dark:border-gray-800 dark:hover:bg-gray-800"
            >
              {props.selecting && (
                <td className="p-2">
                  <input
                    type="checkbox"
                    aria-label={versionTitle(m)}
                    checked={props.selected.has(m.id)}
                    onClick={(e) => props.onSelect(m.id, e.shiftKey)}
                    onChange={() => undefined}
                  />
                </td>
              )}
              {columns.map((c) => (
                <td key={c.name} className="p-2">
                  {cell(m, c.name)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};
