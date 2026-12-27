import { Transition } from '@headlessui/react';
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PageTitle from '@app/components/Common/PageTitle';
import useDebouncedState from '@app/hooks/useDebouncedState';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import {
  PlusIcon,
  EyeIcon,
  EyeSlashIcon,
  PencilSquareIcon,
  TrashIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { Fragment, useEffect, useMemo, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Radarr's own Movies dashboard: a poster-wall library grid with an A-Z
// jump index, a Monitored toggle, and a Quality Profile picker per title.
// Root Folders and the Update All/RSS Sync/Search All/Manual Import
// toolbar actions still have no backing implementation (see issue #200)
// and are deliberately left out rather than faked.
const messages = defineMessages('components.MovieLibrary', {
  movies: 'Movies',
  addmovie: 'Add Movie',
  empty: 'No movies in the library yet.',
  monitored: 'Monitored',
  unmonitored: 'Unmonitored',
  nofile: 'Missing',
  remove: 'Remove',
  removemovie: 'Remove Movie',
  removeconfirm:
    'Are you sure you want to remove this movie from the library? This cannot be undone.',
  searchplaceholder: 'Search for a movie to add…',
  added: '<strong>{title}</strong> added to the library.',
  alreadyadded: 'This movie is already in the library.',
  addfailed: 'Unable to add this movie.',
  removed: '<strong>{title}</strong> removed from the library.',
  qualityprofile: 'Quality Profile',
  cutoffunmet: 'Cutoff Unmet',
  renamefiles: 'Rename Files',
  renamed: 'File renamed.',
  renamefailed: 'Unable to rename this file.',
});

interface MovieLibraryEntry {
  id: number;
  tmdbId: number;
  title: string;
  year?: number;
  posterPath?: string;
  monitored: boolean;
  qualityProfileId: number;
  qualityProfile: string;
  rootFolder: string;
  hasFile: boolean;
  fileQuality?: string;
  cutoffUnmet: boolean;
  addedAt: string;
}

export interface QualityProfile {
  id: number;
  name: string;
  cutoff: string;
  isDefault: boolean;
}

interface SearchResultItem {
  id: number;
  mediaType: string;
  title?: string;
  name?: string;
  posterPath?: string;
  releaseDate?: string;
}

const posterUrl = (path?: string) =>
  path
    ? `https://image.tmdb.org/t/p/w300_and_h450_face${path}`
    : `/images/castrarium_poster_not_found_logo_top.png`;

const MovieLibrary = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const canManage = hasPermission(Permission.ADMIN);
  const { data: movies, mutate } = useSWR<MovieLibraryEntry[]>('/api/v1/movies');
  const { data: profiles } = useSWR<QualityProfile[]>('/api/v1/qualityprofile');
  const [showAddModal, setShowAddModal] = useState(false);
  const [query, debouncedQuery, setQuery] = useDebouncedState('');
  const [searchResults, setSearchResults] = useState<SearchResultItem[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [addingId, setAddingId] = useState<number | null>(null);
  const [pendingId, setPendingId] = useState<number | null>(null);
  const [removeModal, setRemoveModal] = useState<{
    isOpen: boolean;
    movie?: MovieLibraryEntry;
  }>({ isOpen: false });
  const [selectedProfileId, setSelectedProfileId] = useState<number | ''>('');

  const letters = useMemo(() => {
    const set = new Set<string>();
    (movies ?? []).forEach((m) => {
      const letter = m.title.charAt(0).toUpperCase();
      set.add(/[A-Z]/.test(letter) ? letter : '#');
    });
    return Array.from(set).sort();
  }, [movies]);

  const search = async (value: string) => {
    if (!value) {
      setSearchResults([]);
      return;
    }
    setIsSearching(true);
    try {
      const response = await axios.get('/api/v1/search', {
        params: { query: value },
      });
      setSearchResults(
        (response.data.results as SearchResultItem[]).filter(
          (r) => r.mediaType === 'movie'
        )
      );
    } finally {
      setIsSearching(false);
    }
  };

  useEffect(() => {
    search(debouncedQuery);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [debouncedQuery]);

  const addMovie = async (result: SearchResultItem) => {
    setAddingId(result.id);
    try {
      await axios.post('/api/v1/movies', {
        tmdbId: result.id,
        qualityProfileId: selectedProfileId || undefined,
      });
      await mutate();
      addToast(
        intl.formatMessage(messages.added, {
          title: result.title,
          strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
        }),
        { appearance: 'success', autoDismiss: true }
      );
    } catch (e) {
      const isConflict = axios.isAxiosError(e) && e.response?.status === 409;
      addToast(
        intl.formatMessage(isConflict ? messages.alreadyadded : messages.addfailed),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setAddingId(null);
    }
  };

  const toggleMonitored = async (movie: MovieLibraryEntry) => {
    setPendingId(movie.id);
    try {
      await axios.put(`/api/v1/movies/${movie.id}/monitor`, {
        monitored: !movie.monitored,
      });
      await mutate();
    } catch {
      addToast(intl.formatMessage(globalMessages.error), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setPendingId(null);
    }
  };

  const changeQualityProfile = async (movie: MovieLibraryEntry, qualityProfileId: number) => {
    setPendingId(movie.id);
    try {
      await axios.put(`/api/v1/movies/${movie.id}/qualityprofile`, { qualityProfileId });
      await mutate();
    } catch {
      addToast(intl.formatMessage(globalMessages.error), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setPendingId(null);
    }
  };

  const renameMovie = async (movie: MovieLibraryEntry) => {
    setPendingId(movie.id);
    try {
      await axios.post(`/api/v1/movies/${movie.id}/rename`);
      addToast(intl.formatMessage(messages.renamed), {
        appearance: 'success',
        autoDismiss: true,
      });
    } catch {
      addToast(intl.formatMessage(messages.renamefailed), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setPendingId(null);
    }
  };

  const removeMovie = async (movie: MovieLibraryEntry) => {
    setPendingId(movie.id);
    try {
      await axios.delete(`/api/v1/movies/${movie.id}`);
      await mutate();
      addToast(
        intl.formatMessage(messages.removed, {
          title: movie.title,
          strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
        }),
        { appearance: 'info', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(globalMessages.error), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setPendingId(null);
      setRemoveModal({ isOpen: false });
    }
  };

  const title = intl.formatMessage(messages.movies);

  return (
    <>
      <PageTitle title={title} />
      <div className="mb-4 flex flex-col justify-between lg:flex-row lg:items-end">
        <Header>{title}</Header>
        {canManage && (
          <Button buttonType="primary" onClick={() => setShowAddModal(true)}>
            <PlusIcon />
            <span>{intl.formatMessage(messages.addmovie)}</span>
          </Button>
        )}
      </div>

      {!movies ? (
        <LoadingSpinner />
      ) : movies.length === 0 ? (
        <p className="text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.empty)}
        </p>
      ) : (
        <div className="flex">
          <div className="grid flex-1 grid-cols-3 gap-4 sm:grid-cols-4 md:grid-cols-6 lg:grid-cols-8">
            {movies.map((movie) => (
              <div
                key={movie.id}
                id={`letter-${movie.title.charAt(0).toUpperCase()}`}
                className="group relative aspect-[2/3] overflow-hidden rounded-md bg-gray-800 shadow-md"
              >
                <CachedImage
                  type="tmdb"
                  src={posterUrl(movie.posterPath)}
                  alt={movie.title}
                  fill
                  style={{ objectFit: 'cover' }}
                />
                <div className="absolute inset-x-0 bottom-0 bg-gradient-to-t from-black/90 to-transparent p-2">
                  <div
                    className={`rounded px-1.5 py-0.5 text-center text-xs font-medium text-white ${
                      movie.hasFile
                        ? movie.cutoffUnmet
                          ? 'bg-yellow-600'
                          : 'bg-green-600'
                        : 'bg-gray-600'
                    }`}
                    title={
                      movie.cutoffUnmet
                        ? intl.formatMessage(messages.cutoffunmet)
                        : undefined
                    }
                  >
                    {movie.hasFile
                      ? movie.fileQuality
                      : intl.formatMessage(messages.nofile)}
                  </div>
                  <div className="mt-1 truncate text-xs text-gray-200">
                    {movie.title}
                    {movie.year ? ` (${movie.year})` : ''}
                  </div>
                </div>
                {canManage && (
                  <div className="absolute right-1 top-1 flex flex-col gap-1 opacity-0 transition-opacity group-hover:opacity-100">
                    <Button
                      buttonType="ghost"
                      buttonSize="sm"
                      disabled={pendingId === movie.id}
                      title={intl.formatMessage(
                        movie.monitored ? messages.unmonitored : messages.monitored
                      )}
                      onClick={() => toggleMonitored(movie)}
                    >
                      {movie.monitored ? (
                        <EyeIcon className="h-4 w-4" />
                      ) : (
                        <EyeSlashIcon className="h-4 w-4" />
                      )}
                    </Button>
                    {profiles && profiles.length > 1 && (
                      <select
                        className="rounded bg-gray-700 px-1 py-0.5 text-xs text-white"
                        value={movie.qualityProfileId}
                        disabled={pendingId === movie.id}
                        title={intl.formatMessage(messages.qualityprofile)}
                        onChange={(e) =>
                          changeQualityProfile(movie, Number(e.target.value))
                        }
                      >
                        {profiles.map((p) => (
                          <option key={p.id} value={p.id}>
                            {p.name}
                          </option>
                        ))}
                      </select>
                    )}
                    {movie.hasFile && (
                      <Button
                        buttonType="ghost"
                        buttonSize="sm"
                        disabled={pendingId === movie.id}
                        title={intl.formatMessage(messages.renamefiles)}
                        onClick={() => renameMovie(movie)}
                      >
                        <PencilSquareIcon className="h-4 w-4" />
                      </Button>
                    )}
                    <Button
                      buttonType="danger"
                      buttonSize="sm"
                      disabled={pendingId === movie.id}
                      title={intl.formatMessage(messages.remove)}
                      onClick={() => setRemoveModal({ isOpen: true, movie })}
                    >
                      <TrashIcon className="h-4 w-4" />
                    </Button>
                  </div>
                )}
              </div>
            ))}
          </div>
          <div className="ml-2 hidden flex-col text-xs text-gray-600 dark:text-gray-400 sm:flex">
            {letters.map((letter) => (
              <a
                key={letter}
                href={`#letter-${letter}`}
                className="px-1 hover:text-gray-900 dark:hover:text-white"
              >
                {letter}
              </a>
            ))}
          </div>
        </div>
      )}

      {removeModal.isOpen && removeModal.movie && (
        <Transition
          as={Fragment}
          show
          appear
          enter="transition-opacity duration-300"
          enterFrom="opacity-0"
          enterTo="opacity-100"
        >
          <Modal
            title={intl.formatMessage(messages.removemovie)}
            subTitle={removeModal.movie.title}
            onOk={() => removeMovie(removeModal.movie as MovieLibraryEntry)}
            okText={intl.formatMessage(messages.remove)}
            okButtonType="danger"
            okDisabled={pendingId === removeModal.movie.id}
            onCancel={() => setRemoveModal({ isOpen: false })}
          >
            {intl.formatMessage(messages.removeconfirm)}
          </Modal>
        </Transition>
      )}

      {showAddModal && (
        <Transition
          as={Fragment}
          show
          appear
          enter="transition-opacity duration-300"
          enterFrom="opacity-0"
          enterTo="opacity-100"
        >
          <Modal
            title={intl.formatMessage(messages.addmovie)}
            onCancel={() => {
              setShowAddModal(false);
              setQuery('');
              setSearchResults([]);
            }}
            backgroundClickable
          >
            <input
              type="text"
              className="w-full rounded-md border border-gray-600 bg-gray-700 px-3 py-2 text-white"
              placeholder={intl.formatMessage(messages.searchplaceholder)}
              value={query}
              onChange={(e) => setQuery(e.target.value)}
              autoFocus
            />
            {profiles && profiles.length > 0 && (
              <label className="mt-3 flex items-center gap-2 text-sm text-gray-700 dark:text-gray-300">
                {intl.formatMessage(messages.qualityprofile)}
                <select
                  className="rounded-md border border-gray-600 bg-gray-700 px-2 py-1 text-white"
                  value={selectedProfileId}
                  onChange={(e) => setSelectedProfileId(Number(e.target.value))}
                >
                  {profiles.map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </select>
              </label>
            )}
            <div className="mt-4 max-h-96 space-y-2 overflow-y-auto">
              {isSearching && <LoadingSpinner />}
              {searchResults.map((result) => (
                <div
                  key={result.id}
                  className="flex items-center justify-between rounded-md bg-gray-100 p-2 dark:bg-gray-800"
                >
                  <div className="flex items-center gap-3">
                    <CachedImage
                      type="tmdb"
                      src={posterUrl(result.posterPath)}
                      alt={result.title ?? ''}
                      width={40}
                      height={60}
                      style={{ objectFit: 'cover' }}
                    />
                    <span>{result.title}</span>
                  </div>
                  <Button
                    buttonType="primary"
                    buttonSize="sm"
                    disabled={addingId === result.id}
                    onClick={() => addMovie(result)}
                  >
                    {intl.formatMessage(messages.addmovie)}
                  </Button>
                </div>
              ))}
            </div>
          </Modal>
        </Transition>
      )}
    </>
  );
};

export default MovieLibrary;
