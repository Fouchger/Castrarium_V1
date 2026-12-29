// Ported from Sonarr's Series/Details/SeriesDetails.tsx.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import {
  DeleteDialog,
  Dialog,
  EditDialog,
  MonitoringDialog,
  OrganizeDialog,
} from '@app/components/SeriesLibrary/Dialogs';
import seriesMessages from '@app/components/SeriesLibrary/messages';
import { ToolbarButton } from '@app/components/SeriesLibrary/Toolbar';
import type { Series, Tag } from '@app/components/SeriesLibrary/types';
import {
  formatBytes,
  posterUrl,
  sortTitle,
} from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import {
  AdjustmentsHorizontalIcon,
  ArrowLeftIcon,
  ArrowPathIcon,
  ArrowRightIcon,
  ArrowsPointingInIcon,
  ArrowsPointingOutIcon,
  ClockIcon,
  DocumentDuplicateIcon,
  HashtagIcon,
  MagnifyingGlassIcon,
  PencilSquareIcon,
  TrashIcon,
  WrenchIcon,
} from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import {
  EpisodeDialog,
  History,
  InteractiveSearch,
  ManageEpisodesDialog,
  type EpisodeTab,
} from './Dialogs';
import messages from './messages';
import RenumberDialog from './RenumberDialog';
import Season, { progressColour, type EpisodeColumns } from './Season';
import type { Episode, SeriesDetail } from './types';

type Open =
  | { name: 'edit' | 'delete' | 'monitoring' | 'columns' | 'renumber' }
  | { name: 'rename' | 'manage' | 'history'; season?: number }
  | { name: 'interactive'; season: number }
  | { name: 'episode'; episode: Episode; tab: EpisodeTab };

const chip =
  'flex items-center gap-1 rounded bg-gray-900/70 px-2 py-1 text-sm text-white';

const columnStorage = 'series_episode_columns';

const SeriesDetails = () => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const ts = (m: keyof typeof seriesMessages) =>
    intl.formatMessage(seriesMessages[m]);
  const router = useRouter();
  const id = Number(router.query.seriesId);
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const canManage = hasPermission(Permission.ADMIN);
  const { data: running, mutate: mutateRunning } = useSWR<string[]>(
    canManage ? '/api/v1/series/commands' : null,
    { refreshInterval: (data) => (data?.length ? 2000 : 0) }
  );
  const poll = { refreshInterval: running?.length ? 4000 : 0 };
  const {
    data: series,
    error,
    mutate,
  } = useSWR<SeriesDetail>(id ? `/api/v1/series/${id}` : null, poll);
  const { data: episodes, mutate: mutateEpisodes } = useSWR<Episode[]>(
    id ? `/api/v1/series/${id}/episodes` : null,
    poll
  );
  const { data: library } = useSWR<Series[]>('/api/v1/series');
  const { data: tags } = useSWR<Tag[]>('/api/v1/tag');
  const [open, setOpen] = useState<Open>();
  const [expanded, setExpanded] = useState<Record<number, boolean>>({});
  const [fullOverview, setFullOverview] = useState(false);
  const [columns, setColumns] = useState<EpisodeColumns>({
    path: false,
    relativePath: false,
    size: false,
  });

  useEffect(() => {
    try {
      const saved = JSON.parse(localStorage.getItem(columnStorage) ?? '{}');
      setColumns((c) => ({ ...c, ...saved }));
    } catch {
      // unreadable saved columns fall back to the defaults
    }
  }, []);

  // Sonarr opens on the latest season.
  const latest = series?.seasons.reduce(
    (n, s) => Math.max(n, s.seasonNumber),
    0
  );
  useEffect(() => {
    if (latest !== undefined) setExpanded({ [latest]: true });
    setFullOverview(false);
  }, [id, latest]);

  if (error) return <p className="text-red-500">{t('loaderror')}</p>;
  if (!series || !episodes) return <LoadingSpinner />;

  const ordered = [...(library ?? [])].sort((a, b) =>
    sortTitle(a).localeCompare(sortTitle(b))
  );
  const at = ordered.findIndex((s) => s.id === series.id);
  const previous =
    at >= 0 ? ordered[(at - 1 + ordered.length) % ordered.length] : undefined;
  const next = at >= 0 ? ordered[(at + 1) % ordered.length] : undefined;
  const seasons = [...series.seasons].sort(
    (a, b) => b.seasonNumber - a.seasonNumber
  );
  const allExpanded = seasons.every((s) => expanded[s.seasonNumber]);
  const stats = series.statistics;

  const reload = () => {
    mutate();
    mutateEpisodes();
    mutateRunning();
  };
  const act = async (action: () => Promise<unknown>, done?: string) => {
    try {
      await action();
      if (done) addToast(done, { appearance: 'info', autoDismiss: true });
    } catch {
      addToast(t('actionfailed'), { appearance: 'error', autoDismiss: true });
    } finally {
      reload();
    }
  };
  const command = (name: string, seasonNumber?: number) =>
    act(
      () =>
        axios.post('/api/v1/series/commands', {
          name,
          seriesIds: [series.id],
          seasonNumber,
        }),
      name === 'SeriesSearch' ? t('searchstarted') : undefined
    );
  const close = () => setOpen(undefined);
  const done = () => {
    close();
    reload();
  };

  const years = series.firstAired
    ? `${series.firstAired.slice(0, 4)}-${
        series.status === 'ended'
          ? (series.previousAiring ?? '').slice(0, 4)
          : ''
      }`
    : '';
  const links = [
    ['TMDB', `https://www.themoviedb.org/tv/${series.tmdbId}`],
    series.imdbId && ['IMDb', `https://imdb.com/title/${series.imdbId}/`],
    series.tvdbId && [
      'TheTVDB',
      `https://www.thetvdb.com/?tab=series&id=${series.tvdbId}`,
    ],
    series.tvdbId && [
      'Trakt',
      `https://trakt.tv/search/tvdb/${series.tvdbId}?id_type=show`,
    ],
  ].filter(Boolean) as [string, string][];
  const facts = [
    [ts('qualityprofile'), series.qualityProfile],
    [ts('seasontype'), ts('airedorder')],
    [ts('language'), series.language],
    [ts('status'), ts(series.status)],
    [ts('originallanguage'), series.originalLanguage],
    [ts('originalcountry'), series.originalCountry],
    [ts('network'), series.network],
  ].filter(([, value]) => value);
  const separator = <div className="h-8 w-px bg-gray-300 dark:bg-gray-700" />;
  const backdrop = series.backdropPath
    ? `https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${series.backdropPath}`
    : undefined;

  return (
    <>
      <PageTitle title={series.title} />
      <div className="mb-4 flex flex-wrap items-center gap-1 border-b border-gray-300 pb-2 dark:border-gray-700">
        {canManage && (
          <>
            <ToolbarButton
              label={t('refreshscan')}
              icon={ArrowPathIcon}
              spinning={running?.includes('RefreshSeries')}
              onClick={() => command('RefreshSeries')}
            />
            <ToolbarButton
              label={t('searchmonitored')}
              icon={MagnifyingGlassIcon}
              disabled={!series.monitored || !stats.monitoredEpisodeCount}
              onClick={() => command('SeriesSearch')}
            />
            {separator}
            <ToolbarButton
              label={t('previewrename')}
              icon={PencilSquareIcon}
              disabled={!stats.episodeFileCount}
              onClick={() => setOpen({ name: 'rename' })}
            />
            <ToolbarButton
              label={t('manageepisodes')}
              icon={DocumentDuplicateIcon}
              onClick={() => setOpen({ name: 'manage' })}
            />
            <ToolbarButton
              label={t('history')}
              icon={ClockIcon}
              disabled={!episodes.length}
              onClick={() => setOpen({ name: 'history' })}
            />
            {series.numbering !== 'tvdb' && !!series.tvdbId && (
              <ToolbarButton
                label={t('tvdbnumbering')}
                icon={HashtagIcon}
                onClick={() => setOpen({ name: 'renumber' })}
              />
            )}
            {separator}
            <ToolbarButton
              label={t('episodemonitoring')}
              icon={BookmarkIcon}
              onClick={() => setOpen({ name: 'monitoring' })}
            />
            <ToolbarButton
              label={ts('edit')}
              icon={WrenchIcon}
              onClick={() => setOpen({ name: 'edit' })}
            />
            <ToolbarButton
              label={ts('delete')}
              icon={TrashIcon}
              onClick={() => setOpen({ name: 'delete' })}
            />
          </>
        )}
        <div className="flex-1" />
        <ToolbarButton
          label={t('tableoptions')}
          icon={AdjustmentsHorizontalIcon}
          onClick={() => setOpen({ name: 'columns' })}
        />
        <ToolbarButton
          label={t(allExpanded ? 'collapseall' : 'expandall')}
          icon={allExpanded ? ArrowsPointingInIcon : ArrowsPointingOutIcon}
          onClick={() =>
            setExpanded(
              Object.fromEntries(
                seasons.map((s) => [s.seasonNumber, !allExpanded])
              )
            )
          }
        />
      </div>

      <div
        className="relative mb-4 overflow-hidden rounded-md bg-gray-800 bg-cover bg-center"
        style={
          backdrop ? { backgroundImage: `url(${backdrop})` } : undefined
        }
      >
        <div className="flex gap-5 bg-gray-900/75 p-5 text-white">
          <div className="relative hidden aspect-[2/3] w-56 shrink-0 self-start md:block">
            <CachedImage
              type="tmdb"
              src={posterUrl(series.posterPath)}
              alt={series.title}
              fill
              style={{ objectFit: 'cover' }}
            />
          </div>
          <div className="min-w-0 flex-1 space-y-3">
            <div className="flex items-start justify-between gap-3">
              <h1 className="text-3xl font-bold">{series.title}</h1>
              <div className="flex shrink-0 gap-2">
                {(
                  [
                    [previous, ArrowLeftIcon],
                    [next, ArrowRightIcon],
                  ] as const
                ).map(([other, Arrow], i) =>
                  other ? (
                    <Link
                      key={i}
                      href={`/series/${other.id}`}
                      title={intl.formatMessage(messages.goto, {
                        title: other.title,
                      })}
                      className="hover:text-indigo-400"
                    >
                      <Arrow className="h-6 w-6" />
                    </Link>
                  ) : null
                )}
              </div>
            </div>
            <div className="flex flex-wrap gap-4 text-sm text-gray-200">
              {!!series.rating && (
                <span>♥ {Math.round(series.rating * 10)}%</span>
              )}
              <span>{series.genres.join(', ')}</span>
              <span>{years}</span>
            </div>
            <div className="flex flex-wrap gap-2">
              <button
                type="button"
                className={chip}
                disabled={!canManage}
                aria-pressed={series.monitored}
                onClick={() =>
                  act(() =>
                    axios.put(`/api/v1/series/${series.id}/monitor`, {
                      monitored: !series.monitored,
                    })
                  )
                }
              >
                <BookmarkIcon
                  className={`h-4 w-4 ${series.monitored ? '' : 'opacity-25'}`}
                />
                {ts(series.monitored ? 'monitored' : 'unmonitored')}
              </button>
              <span className="group relative">
                <button type="button" className={chip}>
                  {t('links')}
                </button>
                <span className="absolute left-0 top-full z-20 hidden gap-1 rounded bg-gray-900 p-2 group-focus-within:flex group-hover:flex">
                  {links.map(([name, href]) => (
                    <a
                      key={name}
                      href={href}
                      target="_blank"
                      rel="noreferrer"
                      className="rounded bg-indigo-600 px-2 text-sm"
                    >
                      {name}
                    </a>
                  ))}
                </span>
              </span>
              {!!series.tags.length && (
                <span className={chip}>
                  {ts('tags')}:{' '}
                  {series.tags
                    .map((tag) => tags?.find((x) => x.id === tag)?.label)
                    .join(', ')}
                </span>
              )}
              <span
                className={`${chip} ${progressColour(series, series.monitored, stats)}`}
              >
                {stats.episodeFileCount} / {stats.episodeCount}
              </span>
              <span
                className={chip}
                title={intl.formatMessage(messages.files, {
                  count: stats.episodeFileCount,
                })}
              >
                {formatBytes(stats.sizeOnDisk)}
              </span>
              {facts.map(([label, value]) => (
                <span key={label} className={chip} title={label}>
                  {value}
                </span>
              ))}
            </div>
            <p className="break-all font-mono text-sm text-gray-300">
              {series.path}
            </p>
            {series.overview && (
              <div className="text-sm">
                <p className={fullOverview ? '' : 'line-clamp-3'}>
                  {series.overview}
                </p>
                <button
                  type="button"
                  className="text-indigo-300"
                  onClick={() => setFullOverview(!fullOverview)}
                >
                  {t(fullOverview ? 'less' : 'more')}
                </button>
              </div>
            )}
          </div>
        </div>
      </div>

      {!seasons.length && <p>{t('noepisodes')}</p>}
      {seasons.map((season) => {
        const inSeason = episodes.filter(
          (e) => e.seasonNumber === season.seasonNumber
        );
        const number = season.seasonNumber;
        return (
          <Season
            key={number}
            series={series}
            season={season}
            episodes={inSeason}
            expanded={!!expanded[number]}
            columns={columns}
            canManage={canManage}
            onExpand={() =>
              setExpanded({ ...expanded, [number]: !expanded[number] })
            }
            onMonitorSeason={() =>
              act(() =>
                axios.put(
                  `/api/v1/series/${series.id}/season/${number}/monitor`,
                  { monitored: !season.monitored }
                )
              )
            }
            onMonitorEpisode={(e) =>
              act(() =>
                axios.put('/api/v1/series/episodes/monitor', {
                  episodeIds: [e.id],
                  monitored: !e.monitored,
                })
              )
            }
            onSearch={() => command('SeriesSearch', number)}
            onInteractive={() =>
              setOpen({ name: 'interactive', season: number })
            }
            onRename={() => setOpen({ name: 'rename', season: number })}
            onManage={() => setOpen({ name: 'manage', season: number })}
            onHistory={() => setOpen({ name: 'history', season: number })}
            onOpen={(episode) =>
              setOpen({ name: 'episode', episode, tab: 'details' })
            }
            onSearchEpisode={(e) =>
              act(
                () => axios.post(`/api/v1/series/episodes/${e.id}/search`),
                t('searchstarted')
              )
            }
            onInteractiveEpisode={(episode) =>
              setOpen({ name: 'episode', episode, tab: 'search' })
            }
          />
        );
      })}

      {open?.name === 'edit' && (
        <EditDialog
          series={[series]}
          onClose={close}
          onDone={done}
          onDelete={() => setOpen({ name: 'delete' })}
        />
      )}
      {open?.name === 'delete' && (
        <DeleteDialog
          series={[series]}
          onClose={close}
          onDone={() => router.push('/series')}
        />
      )}
      {open?.name === 'monitoring' && (
        <MonitoringDialog series={[series]} onClose={close} onDone={done} />
      )}
      {open?.name === 'rename' && (
        <OrganizeDialog
          series={[series]}
          season={open.season}
          onClose={close}
          onDone={done}
        />
      )}
      {open?.name === 'renumber' && (
        <RenumberDialog seriesId={series.id} onClose={close} onDone={done} />
      )}
      {open?.name === 'manage' && (
        <ManageEpisodesDialog
          seriesId={series.id}
          episodes={
            open.season === undefined
              ? episodes
              : episodes.filter((e) => e.seasonNumber === open.season)
          }
          onClose={close}
          onChanged={reload}
        />
      )}
      {open?.name === 'history' && (
        <Dialog
          title={`${t('history')} - ${series.title}`}
          onCancel={close}
          cancelText={t('close')}
          dialogClass="!max-w-6xl"
        >
          <History seriesId={series.id} season={open.season} />
        </Dialog>
      )}
      {open?.name === 'interactive' && (
        <Dialog
          title={`${t('interactivesearch')} - ${series.title} - ${intl.formatMessage(messages.season, { number: open.season })}`}
          onCancel={close}
          cancelText={t('close')}
          dialogClass="!max-w-6xl"
        >
          <InteractiveSearch
            series={series}
            season={open.season}
            onGrabbed={reload}
          />
        </Dialog>
      )}
      {open?.name === 'episode' && (
        <EpisodeDialog
          series={series}
          episode={
            episodes.find((e) => e.id === open.episode.id) ?? open.episode
          }
          initialTab={open.tab}
          onClose={close}
          onChanged={reload}
        />
      )}
      {open?.name === 'columns' && (
        <Dialog
          title={t('tableoptions')}
          onCancel={close}
          cancelText={t('close')}
        >
          {(['path', 'relativePath', 'size'] as const).map((name) => (
            <label key={name} className="mb-2 flex items-center gap-2">
              <input
                type="checkbox"
                checked={columns[name]}
                onChange={(e) => {
                  const next = { ...columns, [name]: e.target.checked };
                  setColumns(next);
                  localStorage.setItem(columnStorage, JSON.stringify(next));
                }}
              />
              {t(name === 'relativePath' ? 'relativepath' : name)}
            </label>
          ))}
        </Dialog>
      )}
    </>
  );
};

export default SeriesDetails;
