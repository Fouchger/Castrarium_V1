// Ported from Sonarr's SeriesDetailsSeason and EpisodeRow.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import type { Series } from '@app/components/SeriesLibrary/types';
import {
  formatBytes,
  formatDate,
  progress,
} from '@app/components/SeriesLibrary/utils';
import {
  ArrowDownTrayIcon,
  BookmarkSlashIcon,
  CheckCircleIcon,
  CheckIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  ClockIcon,
  DocumentDuplicateIcon,
  ExclamationTriangleIcon,
  MagnifyingGlassIcon,
  PencilSquareIcon,
  QuestionMarkCircleIcon,
  UserIcon,
} from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import { useIntl } from 'react-intl';
import messages from './messages';
import { aired, type Episode } from './types';

export interface EpisodeColumns {
  path: boolean;
  relativePath: boolean;
  size: boolean;
}

export interface SeasonProps {
  series: Series;
  season: Series['seasons'][number];
  episodes: Episode[];
  expanded: boolean;
  columns: EpisodeColumns;
  canManage: boolean;
  onExpand: () => void;
  onMonitorSeason: () => void;
  onMonitorEpisode: (e: Episode) => void;
  onSearch: () => void;
  onInteractive: () => void;
  onRename: () => void;
  onManage: () => void;
  onHistory: () => void;
  onOpen: (e: Episode) => void;
  onSearchEpisode: (e: Episode) => void;
  onInteractiveEpisode: (e: Episode) => void;
}

const icon = 'h-5 w-5';
const action = 'rounded p-1 hover:text-indigo-400 disabled:opacity-30';

export const progressColour = (
  series: Series,
  monitored: boolean,
  stats: { episodeCount: number; episodeFileCount: number }
) => {
  if (progress(stats) === 100) {
    return series.status === 'ended' ? 'bg-green-600' : 'bg-blue-600';
  }
  return monitored ? 'bg-red-600' : 'bg-yellow-500';
};

export const Status = ({
  episode,
  text,
}: {
  episode: Episode;
  /** spells the state out, as Sonarr's episode dialog does */
  text?: boolean;
}) => {
  const intl = useIntl();
  const [colour, Icon, label] = episode.hasFile
    ? ['text-green-500', CheckCircleIcon, messages.downloaded]
    : episode.grabbed
      ? ['text-purple-400', ArrowDownTrayIcon, messages.downloading]
      : !episode.airDate
        ? ['text-gray-400', QuestionMarkCircleIcon, messages.tba]
        : !aired(episode)
          ? ['text-gray-400', ClockIcon, messages.unaired]
          : episode.monitored
            ? ['text-red-500', ExclamationTriangleIcon, messages.missing]
            : ['text-yellow-500', BookmarkSlashIcon, messages.notmonitored];

  if (text) {
    return (
      <span className="flex items-center gap-1 rounded-full bg-gray-200 px-2 py-0.5 dark:bg-gray-700">
        <Icon className={`h-3 w-3 ${colour}`} />
        {intl.formatMessage(label)}
      </span>
    );
  }
  // a file shows its quality; every other state shows only its icon
  if (episode.hasFile) {
    return (
      <span
        className="rounded-full bg-gray-900 px-2 py-0.5 text-xs font-semibold text-white dark:bg-gray-200 dark:text-gray-900"
        title={formatBytes(episode.size)}
      >
        • {episode.quality}
      </span>
    );
  }
  return (
    <span title={intl.formatMessage(label)} role="img" aria-label={intl.formatMessage(label)}>
      <Icon className={`h-5 w-5 ${colour}`} />
    </span>
  );
};

const Season = (props: SeasonProps) => {
  const intl = useIntl();
  const { series, season, episodes, columns, canManage } = props;
  const stats = season.statistics;
  const name = season.seasonNumber
    ? intl.formatMessage(messages.season, { number: season.seasonNumber })
    : intl.formatMessage(messages.specials);
  const relative = (path?: string) =>
    path?.startsWith(series.path) ? path.slice(series.path.length + 1) : path;
  const hasWanted = episodes.some((e) => e.monitored) && series.monitored;
  const actions = [
    [messages.searchseason, MagnifyingGlassIcon, props.onSearch, !hasWanted],
    [
      messages.interactivesearch,
      UserIcon,
      props.onInteractive,
      !stats.totalEpisodeCount,
    ],
    [
      messages.previewrename,
      PencilSquareIcon,
      props.onRename,
      !stats.episodeFileCount,
    ],
    [
      messages.manageepisodes,
      DocumentDuplicateIcon,
      props.onManage,
      !stats.episodeFileCount,
    ],
    [messages.history, ClockIcon, props.onHistory, !stats.totalEpisodeCount],
  ] as const;
  const SeasonIcon = !stats.episodeCount
    ? ClockIcon
    : stats.episodeFileCount >= stats.episodeCount
      ? CheckIcon
      : ExclamationTriangleIcon;
  const Chevron = props.expanded ? ChevronUpIcon : ChevronDownIcon;

  return (
    <section className="mb-3 rounded-md bg-gray-100 text-gray-700 dark:bg-gray-800 dark:text-gray-300">
      <div className="flex flex-wrap items-center gap-3 p-3">
        <button
          type="button"
          disabled={!canManage || (!series.monitored && !season.monitored)}
          onClick={props.onMonitorSeason}
          title={intl.formatMessage(messages.monitorseason)}
          aria-pressed={season.monitored}
        >
          <BookmarkIcon
            className={`h-6 w-6 ${season.monitored ? '' : 'opacity-25'}`}
          />
        </button>
        <h3 className="text-xl font-semibold">{name}</h3>
        <span
          className={`rounded px-2 py-0.5 text-xs text-white ${progressColour(series, season.monitored, stats)}`}
          title={intl.formatMessage(messages.seasoninfo, {
            total: stats.totalEpisodeCount,
            monitored: stats.monitoredEpisodeCount,
            files: stats.episodeFileCount,
            size: formatBytes(stats.sizeOnDisk),
          })}
        >
          <SeasonIcon className="mr-1 inline h-3 w-3" />
          {stats.episodeFileCount} / {stats.episodeCount}
        </span>
        {!!stats.sizeOnDisk && (
          <span className="text-xs">{formatBytes(stats.sizeOnDisk)}</span>
        )}
        <button
          type="button"
          className="flex flex-1 justify-center"
          onClick={props.onExpand}
          aria-expanded={props.expanded}
          title={intl.formatMessage(
            props.expanded ? messages.hideepisodes : messages.showepisodes
          )}
        >
          <Chevron className="h-6 w-6" />
        </button>
        {canManage && (
          <div className="flex gap-1">
            {actions.map(([message, Icon, onClick, disabled]) => (
              <button
                key={message.id}
                type="button"
                className={action}
                disabled={disabled}
                onClick={onClick}
                title={intl.formatMessage(message)}
              >
                <Icon className={icon} />
              </button>
            ))}
          </div>
        )}
      </div>

      {props.expanded &&
        (!episodes.length ? (
          <p className="p-3 text-sm">
            {intl.formatMessage(messages.seasonempty)}
          </p>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead>
                <tr className="border-b border-gray-300 dark:border-gray-700">
                  <th className="w-8 p-2" />
                  <th className="w-12 p-2">
                    {intl.formatMessage(messages.number)}
                  </th>
                  <th className="p-2">{intl.formatMessage(messages.title)}</th>
                  {columns.path && (
                    <th className="p-2">{intl.formatMessage(messages.path)}</th>
                  )}
                  {columns.relativePath && (
                    <th className="p-2">
                      {intl.formatMessage(messages.relativepath)}
                    </th>
                  )}
                  <th className="p-2">
                    {intl.formatMessage(messages.airdate)}
                  </th>
                  {columns.size && (
                    <th className="p-2">{intl.formatMessage(messages.size)}</th>
                  )}
                  <th className="p-2">{intl.formatMessage(messages.status)}</th>
                  <th className="w-20 p-2" />
                </tr>
              </thead>
              <tbody>
                {[...episodes].reverse().map((e) => (
                  <tr
                    key={e.id}
                    className="border-t border-gray-200 dark:border-gray-700"
                  >
                    <td className="p-2">
                      <button
                        type="button"
                        disabled={!canManage}
                        onClick={() => props.onMonitorEpisode(e)}
                        title={intl.formatMessage(messages.monitorepisode)}
                        aria-pressed={e.monitored}
                      >
                        <BookmarkIcon
                          className={`h-4 w-4 ${e.monitored ? '' : 'opacity-25'}`}
                        />
                      </button>
                    </td>
                    <td className="p-2">{e.episodeNumber}</td>
                    <td className="p-2">
                      <button
                        type="button"
                        className="text-left hover:text-indigo-400"
                        onClick={() => props.onOpen(e)}
                      >
                        {e.title || intl.formatMessage(messages.tba)}
                      </button>
                    </td>
                    {columns.path && (
                      <td className="break-all p-2">{e.path}</td>
                    )}
                    {columns.relativePath && (
                      <td className="break-all p-2">{relative(e.path)}</td>
                    )}
                    <td className="whitespace-nowrap p-2">
                      {formatDate(e.airDate)}
                    </td>
                    {columns.size && (
                      <td className="whitespace-nowrap p-2">
                        {e.size ? formatBytes(e.size) : ''}
                      </td>
                    )}
                    <td className="p-2">
                      <Status episode={e} />
                    </td>
                    <td className="p-2">
                      {canManage && (
                        <span className="flex">
                          <button
                            type="button"
                            className={action}
                            title={intl.formatMessage(messages.autosearch)}
                            onClick={() => props.onSearchEpisode(e)}
                          >
                            <MagnifyingGlassIcon className="h-4 w-4" />
                          </button>
                          <button
                            type="button"
                            className={action}
                            title={intl.formatMessage(
                              messages.interactivesearch
                            )}
                            onClick={() => props.onInteractiveEpisode(e)}
                          >
                            <UserIcon className="h-4 w-4" />
                          </button>
                        </span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        ))}
    </section>
  );
};

export default Season;
