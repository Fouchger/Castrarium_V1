// Ported from Sonarr's Series/Index Posters, Overview and Table views.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import {
  ArrowPathIcon,
  MagnifyingGlassIcon,
  PlayIcon,
  StopIcon,
  WrenchIcon,
} from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import Link from 'next/link';
import { useIntl } from 'react-intl';
import messages from './messages';
import type { Options, Series, Statistics } from './types';
import {
  formatBytes,
  formatDate,
  posterUrl,
  progress,
  seriesPath,
} from './utils';

export interface ViewProps {
  series: Series[];
  options: Options;
  tagLabels: Map<number, string>;
  selecting: boolean;
  selected: Set<number>;
  canManage: boolean;
  onSelect: (id: number, shift: boolean) => void;
  onRefresh: (s: Series) => void;
  onSearch: (s: Series) => void;
  onEdit: (s: Series) => void;
  onMonitor: (s: Series) => void;
  onSort: (key: string) => void;
}

export const barColour = (s: Series, stats: Statistics) => {
  if (progress(stats) === 100) {
    return s.status === 'ended' ? 'bg-green-600' : 'bg-blue-600';
  }
  return s.monitored ? 'bg-red-600' : 'bg-yellow-500';
};

export const ProgressBar = ({
  series,
  detailed,
}: {
  series: Series;
  detailed: boolean;
}) => {
  const intl = useIntl();
  const stats = series.statistics;
  return (
    <div
      className={`relative w-full overflow-hidden bg-gray-300 dark:bg-gray-600 ${detailed ? 'h-4' : 'h-1.5'}`}
      title={intl.formatMessage(messages.progresstitle, {
        files: stats.episodeFileCount,
        count: stats.episodeCount,
        total: stats.totalEpisodeCount,
      })}
    >
      <div
        className={`h-full ${barColour(series, stats)}`}
        style={{ width: `${progress(stats)}%` }}
      />
      {detailed && (
        <span className="absolute inset-0 text-center text-[11px] font-semibold leading-4 text-white">
          {stats.episodeFileCount} / {stats.episodeCount}
        </span>
      )}
    </div>
  );
};

const Actions = ({
  series,
  props,
  search,
}: {
  series: Series;
  props: ViewProps;
  search: boolean;
}) => {
  const intl = useIntl();
  const button = 'rounded p-1 hover:text-indigo-400';
  return (
    <>
      <button
        type="button"
        className={button}
        title={intl.formatMessage(messages.refreshseries)}
        onClick={() => props.onRefresh(series)}
      >
        <ArrowPathIcon className="h-4 w-4" />
      </button>
      {search && (
        <button
          type="button"
          className={button}
          title={intl.formatMessage(messages.searchmonitored)}
          onClick={() => props.onSearch(series)}
        >
          <MagnifyingGlassIcon className="h-4 w-4" />
        </button>
      )}
      <button
        type="button"
        className={button}
        title={intl.formatMessage(messages.editseries)}
        onClick={() => props.onEdit(series)}
      >
        <WrenchIcon className="h-4 w-4" />
      </button>
    </>
  );
};

const Poster = ({ series, props }: { series: Series; props: ViewProps }) => (
  <div className="group relative aspect-[2/3] overflow-hidden bg-gray-800">
    <Link href={seriesPath(series)} title={series.title}>
      <CachedImage
        type="tmdb"
        src={posterUrl(series.posterPath)}
        alt={series.title}
        fill
        style={{ objectFit: 'cover' }}
      />
      {!series.posterPath && (
        <span className="absolute inset-x-0 bottom-2 px-2 text-center text-sm text-white">
          {series.title}
        </span>
      )}
    </Link>
    {props.selecting && (
      <label className="absolute inset-0 flex cursor-pointer items-start justify-end p-2">
        <input
          type="checkbox"
          className="h-6 w-6"
          aria-label={series.title}
          checked={props.selected.has(series.id)}
          onClick={(e) => props.onSelect(series.id, e.shiftKey)}
          onChange={() => undefined}
        />
      </label>
    )}
    {props.canManage && !props.selecting && (
      <div className="absolute left-2 top-2 flex rounded bg-gray-900/80 text-white opacity-0 transition-opacity focus-within:opacity-100 group-hover:opacity-100">
        <Actions
          series={series}
          props={props}
          search={props.options.posterOptions.showSearchAction}
        />
      </div>
    )}
  </div>
);

const Tags = ({ series, props }: { series: Series; props: ViewProps }) => (
  <div className="flex flex-wrap justify-center gap-1">
    {series.tags.map((id) => (
      <span key={id} className="rounded bg-indigo-600 px-1.5 text-xs text-white">
        {props.tagLabels.get(id)}
      </span>
    ))}
  </div>
);

// What Sonarr adds under a poster for the field being sorted on.
const sortInfo = (s: Series, key: string): string => {
  switch (key) {
    case 'network':
      return s.network ?? '';
    case 'originalCountry':
      return s.originalCountry ?? '';
    case 'originalLanguage':
      return s.originalLanguage ?? '';
    case 'previousAiring':
      return formatDate(s.previousAiring);
    case 'added':
      return formatDate(s.addedAt);
    case 'path':
      return s.path;
    case 'sizeOnDisk':
      return formatBytes(s.statistics.sizeOnDisk);
    case 'ratings':
      return s.rating ? `${Math.round(s.rating * 10)}%` : '';
    case 'year':
      return String(s.year ?? '');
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
      {props.series.map((s) => (
        <div
          key={s.id}
          data-series={s.id}
          className="min-w-0 text-center text-xs text-gray-700 dark:text-gray-300"
        >
          <div className="relative">
            <Poster series={s} props={props} />
            {view.showStatus && s.status !== 'continuing' && (
              <span
                className={`pointer-events-none absolute bottom-0 right-0 rounded-tl px-1.5 text-[11px] text-white ${s.status === 'ended' ? 'bg-green-700' : s.status === 'deleted' ? 'bg-red-700' : 'bg-blue-700'}`}
              >
                {intl.formatMessage(messages[s.status])}
              </span>
            )}
          </div>
          <ProgressBar series={s} detailed={view.detailedProgressBar} />
          {view.showTitle && (
            <div className="truncate font-semibold" title={s.title}>
              {s.title}
            </div>
          )}
          {(view.showMonitored || view.showQualityProfile) && (
            <div className="truncate">
              {[
                view.showMonitored &&
                  intl.formatMessage(
                    s.monitored ? messages.monitored : messages.unmonitored
                  ),
                view.showQualityProfile && s.qualityProfile,
              ]
                .filter(Boolean)
                .join(' · ')}
            </div>
          )}
          {s.nextAiring && (
            <div title={intl.formatMessage(messages.nextairing)}>
              {formatDate(s.nextAiring)}
            </div>
          )}
          {view.showTags && <Tags series={s} props={props} />}
          {props.options.sortKey === 'seasonCount' && (
            <div>
              {intl.formatMessage(messages.seasoncountlabel, {
                count: s.statistics.seasonCount,
              })}
            </div>
          )}
          <div className="truncate">{sortInfo(s, props.options.sortKey)}</div>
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
      {props.series.map((s) => {
        const info = [
          view.showMonitored &&
            intl.formatMessage(
              s.monitored ? messages.monitored : messages.unmonitored
            ),
          view.showNetwork && s.network,
          view.showQualityProfile && s.qualityProfile,
          view.showPreviousAiring && formatDate(s.previousAiring),
          view.showAdded &&
            intl.formatMessage(messages.addeddate, {
              date: formatDate(s.addedAt),
            }),
          view.showSeasonCount &&
            intl.formatMessage(messages.seasoncountlabel, {
              count: s.statistics.seasonCount,
            }),
          view.showPath && s.path,
          view.showSizeOnDisk && formatBytes(s.statistics.sizeOnDisk),
        ].filter(Boolean);
        return (
          <div
            key={s.id}
            data-series={s.id}
            className="flex gap-3 rounded-md bg-gray-100 p-2 dark:bg-gray-800"
          >
            <div className={`shrink-0 ${overviewWidth[view.size]}`}>
              <Poster series={s} props={props} />
              <ProgressBar series={s} detailed={view.detailedProgressBar} />
            </div>
            <div className="min-w-0 flex-1">
              <div className="flex justify-between">
                <Link
                  href={seriesPath(s)}
                  className="truncate text-lg font-semibold hover:text-indigo-400"
                >
                  {s.title}
                </Link>
                {props.canManage && (
                  <div className="flex shrink-0">
                    <Actions
                      series={s}
                      props={props}
                      search={view.showSearchAction}
                    />
                  </div>
                )}
              </div>
              <div className="text-sm text-gray-600 dark:text-gray-400">
                {info.join(' · ')}
              </div>
              <div className="mt-1 text-sm text-gray-600 dark:text-gray-400">
                {s.genres.join(', ')}
              </div>
              {view.showTags && <Tags series={s} props={props} />}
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
  const heading = (name: string) =>
    ({
      status: messages.status,
      sortTitle: messages.seriestitle,
      seriesType: messages.type,
      network: messages.network,
      qualityProfileId: messages.qualityprofile,
      nextAiring: messages.nextairing,
      previousAiring: messages.previousairing,
      originalCountry: messages.originalcountry,
      originalLanguage: messages.originallanguage,
      added: messages.added,
      seasonCount: messages.seasons,
      seasonFolder: messages.seasonfolder,
      episodeProgress: messages.episodes,
      episodeCount: messages.episodecount,
      latestSeason: messages.latestseason,
      year: messages.year,
      path: messages.path,
      sizeOnDisk: messages.sizeondisk,
      averageSizePerEpisode: messages.averagesize,
      genres: messages.genres,
      ratings: messages.rating,
      certification: messages.certification,
      episodeFileQualities: messages.episodefilequalities,
      tags: messages.tags,
      monitorNewItems: messages.monitornewseasons,
      language: messages.language,
      actions: messages.actions,
    })[name] ?? messages.title;
  const unsortable = [
    'genres',
    'certification',
    'episodeFileQualities',
    'actions',
  ];

  const cell = (s: Series, name: string) => {
    const stats = s.statistics;
    switch (name) {
      case 'status': {
        const State = s.status === 'ended' ? StopIcon : PlayIcon;
        return (
          <span className="flex gap-1">
            <button
              type="button"
              disabled={!props.canManage}
              onClick={() => props.onMonitor(s)}
              title={intl.formatMessage(
                s.monitored ? messages.monitored : messages.unmonitored
              )}
            >
              <BookmarkIcon
                className={`h-4 w-4 ${s.monitored ? '' : 'opacity-30'}`}
              />
            </button>
            <span title={intl.formatMessage(messages[s.status])}>
              <State className="h-4 w-4" />
            </span>
          </span>
        );
      }
      case 'sortTitle':
        return (
          <Link href={seriesPath(s)} className="hover:text-indigo-400">
            {s.title}
          </Link>
        );
      case 'seriesType':
        return <span className="capitalize">{s.seriesType}</span>;
      case 'network':
        return s.network;
      case 'qualityProfileId':
        return s.qualityProfile;
      case 'nextAiring':
        return formatDate(s.nextAiring);
      case 'previousAiring':
        return formatDate(s.previousAiring);
      case 'originalCountry':
        return s.originalCountry;
      case 'originalLanguage':
        return s.originalLanguage;
      case 'added':
        return formatDate(s.addedAt);
      case 'seasonCount':
        return intl.formatMessage(messages.seasoncountlabel, {
          count: stats.seasonCount,
        });
      case 'seasonFolder':
        return intl.formatMessage(
          s.seasonFolder ? messages.yes : messages.no
        );
      case 'episodeProgress':
        return (
          <div className="min-w-32">
            <ProgressBar series={s} detailed />
          </div>
        );
      case 'episodeCount':
        return stats.totalEpisodeCount;
      case 'latestSeason':
        return s.seasons.reduce((n, x) => Math.max(n, x.seasonNumber), 0);
      case 'year':
        return s.year;
      case 'path':
        return s.path;
      case 'sizeOnDisk':
        return formatBytes(stats.sizeOnDisk);
      case 'averageSizePerEpisode':
        return formatBytes(
          stats.episodeFileCount
            ? stats.sizeOnDisk / stats.episodeFileCount
            : 0
        );
      case 'genres':
        return s.genres.join(', ');
      case 'ratings':
        return s.rating ? `${Math.round(s.rating * 10)}%` : '';
      case 'certification':
        return s.certification;
      case 'episodeFileQualities':
        return stats.episodeFileQualities?.join(', ');
      case 'tags':
        return <Tags series={s} props={props} />;
      case 'monitorNewItems':
        return intl.formatMessage(
          s.monitorNewItems === 'all' ? messages.yes : messages.no
        );
      case 'language':
        return s.language;
      case 'actions':
        return (
          <span className="flex">
            <Actions
              series={s}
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
            {columns.map((c) => (
              <th key={c.name} className="whitespace-nowrap p-2">
                <button
                  type="button"
                  disabled={unsortable.includes(c.name)}
                  onClick={() => props.onSort(c.name)}
                  className="font-semibold"
                >
                  {c.name === 'status' || c.name === 'actions'
                    ? ''
                    : intl.formatMessage(heading(c.name))}
                  {options.sortKey === c.name &&
                    (options.sortDirection === 'ascending' ? ' ▲' : ' ▼')}
                </button>
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {props.series.map((s) => (
            <tr
              key={s.id}
              data-series={s.id}
              className="border-b border-gray-200 hover:bg-gray-100 dark:border-gray-800 dark:hover:bg-gray-800"
            >
              {props.selecting && (
                <td className="p-2">
                  <input
                    type="checkbox"
                    aria-label={s.title}
                    checked={props.selected.has(s.id)}
                    onClick={(e) => props.onSelect(s.id, e.shiftKey)}
                    onChange={() => undefined}
                  />
                </td>
              )}
              {columns.map((c) => (
                <td key={c.name} className="p-2">
                  {cell(s, c.name)}
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};
