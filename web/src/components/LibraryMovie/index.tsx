// Ported from Radarr's Movie/Details/MovieDetails.tsx, MovieDetailsLinks.tsx,
// MovieReleaseDates.tsx and MovieStatusLabel.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import {
  DeleteDialog,
  EditDialog,
} from '@app/components/MovieLibrary/Dialogs';
import movieMessages from '@app/components/MovieLibrary/messages';
import type { Movie } from '@app/components/MovieLibrary/types';
import {
  barColours,
  barKind,
  externalLinks,
  formatRuntime,
  moviePath,
  rating,
  sortTitle,
  versionTitle,
} from '@app/components/MovieLibrary/utils';
import PersonCard from '@app/components/PersonCard';
import { ToolbarButton } from '@app/components/SeriesLibrary/Toolbar';
import type { Tag } from '@app/components/SeriesLibrary/types';
import {
  formatBytes,
  formatDate,
  posterUrl,
} from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import {
  ArrowLeftIcon,
  ArrowPathIcon,
  ArrowRightIcon,
  ClipboardIcon,
  ClockIcon,
  DocumentDuplicateIcon,
  MagnifyingGlassIcon,
  PencilSquareIcon,
  TrashIcon,
  UserIcon,
  WrenchIcon,
} from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { row, table } from './Dialogs';
import { ExtraFileTable, MovieFileTable } from './Files';
import { HistoryDialog } from './History';
import { InteractiveSearchDialog } from './InteractiveSearch';
import { ManageFilesDialog } from './ManageFiles';
import messages from './messages';
import { PreviewRenameDialog } from './PreviewRename';
import type {
  MovieCommand,
  MovieDetail,
  MovieFile,
  MovieFileRecord,
} from './types';

type Open =
  | { name: 'edit' | 'delete' | 'rename' | 'history' | 'interactive' }
  | { name: 'manage' };

const chip =
  'flex items-center gap-1 rounded bg-gray-900/70 px-2 py-1 text-sm text-white';
const popover =
  'absolute left-0 top-full z-20 hidden w-max max-w-xs flex-col gap-1 rounded bg-gray-900 p-2 text-sm group-focus-within:flex group-hover:flex';
const creditsShown = 12;

const Section = ({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) => (
  <section className="mb-4 rounded-md border border-gray-300 p-4 dark:border-gray-700">
    <h2 className="mb-3 text-xl font-bold text-gray-900 dark:text-white">{title}</h2>
    {children}
  </section>
);

const Credits = ({
  title,
  people,
}: {
  title: string;
  people: {
    id: number;
    name: string;
    role: string;
    profilePath?: string;
  }[];
}) => {
  const intl = useIntl();
  const [all, setAll] = useState(false);
  if (!people.length) return null;
  return (
    <Section title={title}>
      <ul className="cards-vertical">
        {(all ? people : people.slice(0, creditsShown)).map((p) => (
          <li key={`${p.id}-${p.role}`}>
            <PersonCard
              personId={p.id}
              name={p.name}
              subName={p.role}
              profilePath={p.profilePath}
              canExpand
            />
          </li>
        ))}
      </ul>
      {people.length > creditsShown && (
        <button
          type="button"
          className="mt-3 text-sm text-indigo-500"
          onClick={() => setAll(!all)}
        >
          {intl.formatMessage(all ? messages.showless : messages.showall)}
        </button>
      )}
    </Section>
  );
};

const LibraryMovie = () => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const tm = (m: keyof typeof movieMessages) =>
    intl.formatMessage(movieMessages[m]);
  const router = useRouter();
  const id = Number(router.query.movieId);
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const canManage = hasPermission(Permission.ADMIN);
  const { data: running, mutate: mutateRunning } = useSWR<string[]>(
    canManage ? '/api/v1/movies/commands' : null,
    { refreshInterval: (data) => (data?.length ? 2000 : 0) }
  );
  // Each command's progress and result, for Refresh & Scan.
  const { data: commands, mutate: mutateCommands } = useSWR<MovieCommand[]>(
    canManage ? '/api/v1/movies/commands/status' : null,
    {
      refreshInterval: (data) =>
        data?.some((c) => c.status === 'started') ? 1000 : 0,
    }
  );
  // The commands started here whose result is still to be shown.
  const [awaited, setAwaited] = useState<number[]>([]);
  const {
    data: movie,
    error,
    mutate,
  } = useSWR<MovieDetail>(id ? `/api/v1/movies/${id}` : null, {
    // Follow running commands and downloads.
    refreshInterval: (data) => (running?.length || data?.queued ? 4000 : 0),
  });
  const { data: files, mutate: mutateFiles } = useSWR<MovieFile[]>(
    id && canManage ? `/api/v1/movies/${id}/files` : null
  );
  const { data: library } = useSWR<Movie[]>('/api/v1/movies');
  const { data: tags } = useSWR<Tag[]>('/api/v1/tag');
  const { data: records, mutate: mutateRecords } = useSWR<MovieFileRecord[]>(
    id && canManage ? `/api/v1/movies/${id}/moviefiles` : null
  );
  const [open, setOpen] = useState<Open>();
  const [fullOverview, setFullOverview] = useState(false);

  useEffect(() => {
    setFullOverview(false);
    setOpen(undefined);
  }, [id]);
  const refreshes = (commands ?? []).filter(
    (c) => c.name === 'RefreshMovie' && c.movieIds?.includes(id)
  );
  const refreshing = refreshes.find((c) => c.status === 'started');
  const searching = (commands ?? []).find(
    (c) =>
      c.name === 'MoviesSearch' &&
      c.status === 'started' &&
      c.movieIds?.includes(id)
  );
  const [renaming, moving] = ['RenameFiles', 'MoveMovie'].map((name) =>
    (commands ?? []).find(
      (c) =>
        c.name === name && c.status === 'started' && c.movieIds?.includes(id)
    )
  );
  // A move is started by saving the movie, so its result is awaited from here.
  useEffect(() => {
    if (moving && !awaited.includes(moving.id)) {
      setAwaited([...awaited, moving.id]);
    }
  }, [moving, awaited]);
  // A finished command may have changed the movie and its files.
  const busy = [running?.length, refreshing, searching, renaming, moving]
    .map((c) => (typeof c === 'object' ? c.id : (c ?? '')))
    .join(' ');
  useEffect(() => {
    mutate();
    mutateFiles();
    mutateRecords();
  }, [busy, mutate, mutateFiles, mutateRecords]);
  useEffect(() => {
    const finished = (commands ?? []).filter(
      (c) => awaited.includes(c.id) && c.status !== 'started'
    );
    if (!finished.length) return;
    finished.forEach((c) =>
      addToast(c.message, {
        appearance: c.status === 'failed' ? 'error' : 'success',
        autoDismiss: true,
      })
    );
    setAwaited(awaited.filter((a) => !finished.some((c) => c.id === a)));
  }, [commands, awaited, addToast]);

  if (error || (router.isReady && !id)) {
    return <p className="text-red-500">{t('loaderror')}</p>;
  }
  if (!movie || movie.id !== id) return <LoadingSpinner />;

  const ordered = [...(library ?? [])].sort((a, b) =>
    sortTitle(a).localeCompare(sortTitle(b))
  );
  const at = ordered.findIndex((m) => m.id === movie.id);
  const previous =
    at >= 0 ? ordered[(at - 1 + ordered.length) % ordered.length] : undefined;
  const next = at >= 0 ? ordered[(at + 1) % ordered.length] : undefined;

  const reload = () => {
    mutate();
    mutateFiles();
    mutateRecords();
    mutateRunning();
  };
  const act = async (action: () => Promise<unknown>, done?: string) => {
    try {
      await action();
      if (done) addToast(done, { appearance: 'info', autoDismiss: true });
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          tm('actionfailed'),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      reload();
    }
  };
  // Start a command whose progress and result are shown here.
  const command = (name: string, files?: number[]) =>
    act(async () => {
      const { data } = await axios.post<{ id: number }>(
        '/api/v1/movies/commands',
        { name, movieIds: [movie.id], files }
      );
      setAwaited((current) => [...current, data.id]);
      await mutateCommands();
    });
  const close = () => setOpen(undefined);
  const done = () => {
    close();
    reload();
  };

  const status = movie.queued
    ? 'downloading'
    : movie.hasFile
      ? 'downloaded'
      : movie.isAvailable
        ? 'missing'
        : 'notavailable';
  const ids: Record<string, string> = {
    TMDb: String(movie.tmdbId),
    IMDb: movie.imdbId,
  };
  const releaseDates = (
    [
      [tm('incinemas'), movie.inCinemas],
      [tm('digitalrelease'), movie.digitalRelease],
      [tm('physicalrelease'), movie.physicalRelease],
    ] as const
  ).filter(([, date]) => date);
  const facts = [
    [tm('qualityprofile'), movie.qualityProfile],
    [tm('sizeondisk'), formatBytes(movie.sizeOnDisk)],
    [
      tm('originallanguage'),
      movie.originalLanguage &&
        intl.formatDisplayName(movie.originalLanguage, {
          type: 'language',
          fallback: 'code',
        }),
    ],
    [tm('studio'), movie.studio],
    [tm('genres'), movie.genres.join(', ')],
  ].filter(([, value]) => value);
  const separator = <div className="h-8 w-px bg-gray-300 dark:bg-gray-700" />;
  const backdrop = movie.backdropPath
    ? `https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${movie.backdropPath}`
    : undefined;
  const extras = (files ?? []).filter((f) => f.type !== 'movie');

  return (
    <>
      <PageTitle
        title={movie.year ? `${movie.title} (${movie.year})` : movie.title}
      />
      {canManage && (
        <div className="mb-4 flex flex-wrap items-center gap-1 border-b border-gray-300 pb-2 dark:border-gray-700">
          <ToolbarButton
            label={t('refreshscan')}
            icon={ArrowPathIcon}
            spinning={!!refreshing}
            disabled={!!refreshing}
            onClick={() => command('RefreshMovie')}
          />
          <ToolbarButton
            label={t('searchmovie')}
            icon={MagnifyingGlassIcon}
            spinning={!!searching}
            disabled={!!searching}
            onClick={() => command('MoviesSearch')}
          />
          <ToolbarButton
            label={t('interactivesearch')}
            icon={UserIcon}
            onClick={() => setOpen({ name: 'interactive' })}
          />
          {separator}
          <ToolbarButton
            label={t('previewrename')}
            icon={PencilSquareIcon}
            disabled={!movie.hasFile}
            onClick={() => setOpen({ name: 'rename' })}
          />
          <ToolbarButton
            label={t('managefiles')}
            icon={DocumentDuplicateIcon}
            onClick={() => setOpen({ name: 'manage' })}
          />
          <ToolbarButton
            label={t('history')}
            icon={ClockIcon}
            onClick={() => setOpen({ name: 'history' })}
          />
          {separator}
          <ToolbarButton
            label={tm('edit')}
            icon={WrenchIcon}
            onClick={() => setOpen({ name: 'edit' })}
          />
          <ToolbarButton
            label={tm('delete')}
            icon={TrashIcon}
            onClick={() => setOpen({ name: 'delete' })}
          />
        </div>
      )}

      {[refreshing, searching, renaming, moving].map(
        (c) =>
          c?.message && (
            <p key={c.name} role="status" className="mb-2 text-sm text-gray-500">
              {c.message}
            </p>
          )
      )}

      <div
        className="relative mb-4 rounded-md bg-gray-800 bg-cover bg-center"
        style={
          backdrop ? { backgroundImage: `url(${backdrop})` } : undefined
        }
      >
        <div className="flex gap-5 rounded-md bg-gray-900/75 p-5 text-white">
          <div className="relative hidden aspect-[2/3] w-56 shrink-0 self-start md:block">
            <CachedImage
              type="tmdb"
              src={posterUrl(movie.posterPath)}
              alt={movie.title}
              fill
              style={{ objectFit: 'cover' }}
            />
          </div>
          <div className="min-w-0 flex-1 space-y-3">
            <div className="flex items-start justify-between gap-3">
              <div className="flex min-w-0 items-center gap-2">
                <button
                  type="button"
                  disabled={!canManage}
                  aria-pressed={movie.monitored}
                  title={t('togglemonitored')}
                  onClick={() =>
                    act(() =>
                      axios.put(`/api/v1/movies/${movie.id}/monitor`, {
                        monitored: !movie.monitored,
                      })
                    )
                  }
                >
                  <BookmarkIcon
                    className={`h-9 w-9 ${movie.monitored ? '' : 'opacity-25'}`}
                  />
                </button>
                <h1
                  className="truncate text-3xl font-bold"
                  title={movie.originalTitle}
                >
                  {versionTitle(movie)}
                </h1>
              </div>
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
                      href={moviePath(other)}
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

            <div className="flex flex-wrap items-center gap-4 text-sm text-gray-200">
              {movie.certification && (
                <span
                  className="rounded border border-gray-400 px-1"
                  title={tm('certification')}
                >
                  {movie.certification}
                </span>
              )}
              {!!movie.year && (
                <span className="group relative" tabIndex={0}>
                  {movie.year}
                  <span className={popover}>
                    <span className="font-semibold">{t('releasedates')}</span>
                    {releaseDates.map(([label, date]) => (
                      <span key={label}>
                        {label}: {formatDate(date)}
                      </span>
                    ))}
                    {!releaseDates.length && (
                      <a
                        href={`https://www.themoviedb.org/movie/${movie.tmdbId}`}
                        target="_blank"
                        rel="noreferrer"
                        className="underline"
                      >
                        {t('noreleasedates')}
                      </a>
                    )}
                  </span>
                </span>
              )}
              {!!movie.runtime && (
                <span title={tm('runtime')}>
                  {formatRuntime(movie.runtime)}
                </span>
              )}
              {!!movie.tmdbRating && (
                <span
                  title={intl.formatMessage(messages.tmdbvotes, {
                    count: movie.tmdbVotes,
                  })}
                >
                  TMDb {rating(movie)}
                </span>
              )}
            </div>

            <div className="flex flex-wrap gap-2">
              <span className={`${chip} ${barColours[barKind(movie)]}`}>
                {tm(status)}
              </span>
              <span className="group relative">
                <button type="button" className={chip}>
                  {t('links')}
                </button>
                <span className={popover}>
                  {externalLinks(movie).map(([name, href]) => (
                    <span key={name} className="flex items-center gap-2">
                      <a
                        href={href}
                        target="_blank"
                        rel="noreferrer"
                        className="rounded bg-indigo-600 px-2"
                      >
                        {name === 'Trailer' ? t('trailer') : name}
                      </a>
                      {ids[name] && (
                        <button
                          type="button"
                          title={t('copy')}
                          className="flex items-center gap-1 text-gray-300"
                          onClick={() =>
                            navigator.clipboard?.writeText(ids[name])
                          }
                        >
                          <ClipboardIcon className="h-4 w-4" />
                          {ids[name]}
                        </button>
                      )}
                    </span>
                  ))}
                </span>
              </span>
              {movie.collection && (
                <span className={chip} title={tm('collection')}>
                  <button
                    type="button"
                    disabled={!canManage}
                    aria-pressed={movie.collectionMonitored}
                    title={t('togglecollection')}
                    onClick={() =>
                      act(() =>
                        axios.put(
                          `/api/v1/collections/${movie.collection?.tmdbId}/monitor`,
                          { monitored: !movie.collectionMonitored }
                        )
                      )
                    }
                  >
                    <BookmarkIcon
                      className={`h-4 w-4 ${movie.collectionMonitored ? '' : 'opacity-25'}`}
                    />
                  </button>
                  <Link
                    href={`/movies/collections?collection=${movie.collection.tmdbId}`}
                    className="hover:underline"
                  >
                    {movie.collection.title}
                  </Link>
                </span>
              )}
              {!!movie.tags.length && (
                <span className={chip}>
                  {tm('tags')}:{' '}
                  {movie.tags
                    .map((tag) => tags?.find((x) => x.id === tag)?.label)
                    .join(', ')}
                </span>
              )}
              {facts.map(([label, value]) => (
                <span key={label} className={chip} title={label}>
                  {value}
                </span>
              ))}
            </div>
            <p className="break-all font-mono text-sm text-gray-300">
              {movie.path}
            </p>
            {movie.overview && (
              <div className="text-sm">
                <p className={fullOverview ? '' : 'line-clamp-3'}>
                  {movie.overview}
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

      {canManage && (
        <Section title={t('files')}>
          {records && (
            <MovieFileTable movie={movie} files={records} onChanged={reload} />
          )}
          {files && <ExtraFileTable files={extras} />}
        </Section>
      )}

      <Credits
        key={`cast-${movie.id}`}
        title={t('cast')}
        people={movie.cast.map((p) => ({ ...p, role: p.character }))}
      />
      <Credits
        key={`crew-${movie.id}`}
        title={t('crew')}
        people={movie.crew.map((p) => ({ ...p, role: p.job }))}
      />

      <Section title={t('titles')}>
        {!movie.alternativeTitles.length ? (
          <p className="text-sm">{t('notitles')}</p>
        ) : (
          <div className="max-h-96 overflow-auto">
            <table className={table}>
              <thead>
                <tr className={row}>
                  <th className="p-2">{t('alternativetitle')}</th>
                  <th className="p-2">{t('country')}</th>
                  <th className="p-2">{t('type')}</th>
                </tr>
              </thead>
              <tbody>
                {movie.alternativeTitles.map((a, i) => (
                  <tr key={i} className={row}>
                    <td className="p-2">{a.title}</td>
                    <td className="p-2">
                      {intl.formatDisplayName(a.iso_3166_1, {
                        type: 'region',
                        fallback: 'code',
                      })}
                    </td>
                    <td className="p-2">{a.type}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Section>

      {open?.name === 'edit' && (
        <EditDialog
          movies={[movie]}
          onClose={close}
          onDone={() => {
            done();
            mutateCommands();
          }}
          onDelete={() => setOpen({ name: 'delete' })}
        />
      )}
      {open?.name === 'delete' && (
        <DeleteDialog
          movies={[movie]}
          onClose={close}
          onDone={() => router.push('/movies')}
        />
      )}
      {open?.name === 'rename' && (
        <PreviewRenameDialog
          movie={movie}
          onClose={close}
          onOrganize={(files) => {
            close();
            command('RenameFiles', files);
          }}
        />
      )}
      {open?.name === 'manage' && (
        <ManageFilesDialog
          movie={movie}
          onClose={close}
          onChanged={reload}
        />
      )}
      {open?.name === 'history' && (
        <HistoryDialog
          movie={movie}
          onClose={close}
          onChanged={() => {
            reload();
            mutateCommands();
          }}
        />
      )}
      {open?.name === 'interactive' && (
        <InteractiveSearchDialog
          movie={movie}
          onClose={close}
          onGrabbed={reload}
        />
      )}
    </>
  );
};

export default LibraryMovie;
