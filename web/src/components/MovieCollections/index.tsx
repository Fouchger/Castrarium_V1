// Ported from Radarr's Collection/Collection.js and its menus.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import AddMovie from '@app/components/MovieLibrary/AddMovie';
import { CustomFilterDialog } from '@app/components/MovieLibrary/Dialogs';
import type {
  CustomFilter,
  Movie,
} from '@app/components/MovieLibrary/types';
import {
  ToolbarButton,
  ToolbarMenu,
} from '@app/components/SeriesLibrary/Toolbar';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import {
  AdjustmentsHorizontalIcon,
  ArrowPathIcon,
  ArrowsUpDownIcon,
  CheckIcon,
  EyeIcon,
  FunnelIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useEffect, useMemo, useRef, useState } from 'react';
import useSWR from 'swr';
import CollectionRow from './CollectionRow';
import {
  AddCollectionMovieDialog,
  CollectionOptionsDialog,
  EditCollectionDialog,
  errorText,
  useT,
} from './Dialogs';
import Footer from './Footer';
import type { Collection, CollectionMovie, Profile } from './types';
import {
  FILTER_FIELDS,
  applyFilterAndSort,
  genresOf,
  useCollectionOptions,
} from './utils';

type DialogState =
  | { name: 'options' | 'filter' | 'newmovie' }
  | { name: 'edit'; collection: Collection }
  | { name: 'add'; collection: Collection; movie: CollectionMovie };

const MovieCollections = () => {
  const t = useT();
  const router = useRouter();
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const canManage = hasPermission(Permission.ADMIN);
  const { data: running, mutate: mutateRunning } = useSWR<string[]>(
    canManage ? '/api/v1/movies/commands' : null,
    { refreshInterval: (data) => (data?.length ? 2000 : 0) }
  );
  const refreshing = !!running?.includes('RefreshCollections');
  const {
    data: all,
    error,
    mutate,
  } = useSWR<Collection[]>('/api/v1/collections', {
    // Follow a refresh, including the first read of new collections.
    refreshInterval: () => (refreshing ? 3000 : 0),
  });
  const { data: movies, mutate: mutateMovies } = useSWR<Movie[]>(
    '/api/v1/movies',
    {
      refreshInterval: (data) => (data?.some((m) => m.queued) ? 5000 : 0),
    }
  );
  const { data: profiles = [] } = useSWR<Profile[]>('/api/v1/qualityprofile?type=movie');
  const [options, update] = useCollectionOptions();
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [dialog, setDialog] = useState<DialogState>();
  const [editingFilter, setEditingFilter] = useState<CustomFilter>();
  const lastSelected = useRef<number | undefined>(undefined);

  const library = useMemo(
    () => new Map((movies ?? []).map((m) => [m.id, m])),
    [movies]
  );
  const collections = useMemo(
    () => applyFilterAndSort(all ?? [], options),
    [all, options]
  );
  const chosen = collections.filter((c) => selected.has(c.id));
  const allChosen = !!chosen.length && chosen.length === collections.length;
  const empty = !all?.length;

  // The list call starts a refresh for collections never read from TMDB.
  const unread = !!all?.some((c) => !c.lastInfoSync);
  useEffect(() => {
    if (unread) mutateRunning();
  }, [unread, mutateRunning]);
  // Read the list once more when a refresh ends.
  const wasRefreshing = useRef(false);
  useEffect(() => {
    if (wasRefreshing.current && !refreshing) mutate();
    wasRefreshing.current = refreshing;
  }, [refreshing, mutate]);

  // ?collection=<tmdbId>, the link from a movie's details.
  const wanted = Number(router.query.collection) || undefined;
  const shownFor = useRef<number | undefined>(undefined);
  useEffect(() => {
    if (!wanted || shownFor.current === wanted || !all) return;
    if (!collections.some((c) => c.id === wanted)) {
      if (all.some((c) => c.id === wanted) && options.filterKey !== 'all') {
        update({ filterKey: 'all' });
      }
      return;
    }
    shownFor.current = wanted;
    // Twice: rows off screen only take their real height once drawn.
    const scroll = () =>
      document
        .querySelector(`[data-collection="${wanted}"]`)
        ?.scrollIntoView({ block: 'start' });
    requestAnimationFrame(scroll);
    setTimeout(scroll, 300);
  }, [wanted, all, collections, options.filterKey, update]);

  const jumpLetters = useMemo(() => {
    if (options.sortKey !== 'sortTitle') return [];
    const letters = new Map<string, number>();
    collections.forEach((c) => {
      const first = c.sortTitle.charAt(0).toUpperCase();
      const letter = /[0-9]/.test(first) ? '#' : first;
      if (!letters.has(letter)) letters.set(letter, c.id);
    });
    return [...letters];
  }, [collections, options.sortKey]);

  const reload = () => {
    mutate();
    mutateMovies();
    mutateRunning();
  };
  const act = async (action: () => Promise<unknown>) => {
    try {
      await action();
      reload();
      return true;
    } catch (e) {
      addToast(errorText(e, t('actionfailed')), {
        appearance: 'error',
        autoDismiss: true,
      });
      return false;
    }
  };

  const onSelect = (id: number, shift: boolean) => {
    const ids = collections.map((c) => c.id);
    const from = ids.indexOf(lastSelected.current ?? id);
    const to = ids.indexOf(id);
    lastSelected.current = id;
    setSelected((current) => {
      const next = new Set(current);
      const on = !next.has(id);
      const range =
        shift && from >= 0
          ? ids.slice(Math.min(from, to), Math.max(from, to) + 1)
          : [id];
      range.forEach((x) => (on ? next.add(x) : next.delete(x)));
      return next;
    });
  };

  const sortBy = (sortKey: 'sortTitle' | 'missingMovies') =>
    update(
      options.sortKey === sortKey
        ? {
            sortDirection:
              options.sortDirection === 'ascending'
                ? 'descending'
                : 'ascending',
          }
        : { sortKey, sortDirection: 'ascending' }
    );

  const close = () => {
    setDialog(undefined);
    setEditingFilter(undefined);
  };
  const done = () => {
    close();
    reload();
  };

  const genres = [...new Set((all ?? []).flatMap(genresOf))].sort();

  return (
    <>
      <PageTitle title={t('collections')} />
      <Header>{t('collections')}</Header>

      <div className="my-4 flex flex-wrap items-center gap-1 border-b border-gray-300 pb-2 dark:border-gray-700">
        {canManage && (
          <>
            <ToolbarButton
              label={t('refresh')}
              icon={ArrowPathIcon}
              disabled={empty || refreshing}
              spinning={refreshing}
              onClick={() =>
                act(() =>
                  axios.post('/api/v1/movies/commands', {
                    name: 'RefreshCollections',
                  })
                )
              }
            />
            <ToolbarButton
              label={t(allChosen ? 'unselectall' : 'selectall')}
              icon={CheckIcon}
              disabled={empty}
              onClick={() =>
                setSelected(
                  allChosen ? new Set() : new Set(collections.map((c) => c.id))
                )
              }
            />
          </>
        )}
        <div className="flex-1" />
        <ToolbarButton
          label={t('options')}
          icon={AdjustmentsHorizontalIcon}
          onClick={() => setDialog({ name: 'options' })}
        />
        <div className="h-8 w-px bg-gray-300 dark:bg-gray-700" />
        <ToolbarMenu
          label={t('sort')}
          icon={ArrowsUpDownIcon}
          disabled={empty}
          items={(
            [
              ['sortTitle', 'title'],
              ['missingMovies', 'missing'],
            ] as const
          ).map(([key, message]) => ({
            key,
            label: t(message),
            selected: options.sortKey === key,
            mark: options.sortDirection === 'ascending' ? '▲' : '▼',
            onClick: () => sortBy(key),
          }))}
        />
        <ToolbarMenu
          label={t('filter')}
          icon={options.filterKey === 'all' ? FunnelIcon : EyeIcon}
          disabled={empty}
          items={[
            ...(['all', 'missing', 'complete'] as const).map((key) => ({
              key,
              label: t(key),
              selected: options.filterKey === key,
              onClick: () => update({ filterKey: key }),
            })),
            ...(options.customFilters.length ? [null] : []),
            ...options.customFilters.map((filter) => ({
              key: filter.key,
              label: filter.label,
              selected: options.filterKey === filter.key,
              onClick: () => update({ filterKey: filter.key }),
            })),
            null,
            ...options.customFilters.map((filter) => ({
              key: `edit-${filter.key}`,
              label: `${t('edit')}: ${filter.label}`,
              onClick: () => {
                setEditingFilter(filter);
                setDialog({ name: 'filter' });
              },
            })),
            {
              key: 'add-filter',
              label: t('addcustomfilter'),
              onClick: () => setDialog({ name: 'filter' }),
            },
          ]}
        />
      </div>

      {error && <p className="text-red-500">{t('loaderror')}</p>}
      {!all && !error && <LoadingSpinner />}
      {all && !all.length && (
        <div className="text-center text-gray-600 dark:text-gray-400">
          <p className="mb-4">{t('nocollections')}</p>
          {canManage && (
            <div className="flex justify-center gap-2">
              <Link
                href="/movies/libraryimport"
                className="self-center text-indigo-500"
              >
                {t('importexisting')}
              </Link>
              <Button
                buttonType="primary"
                onClick={() => setDialog({ name: 'newmovie' })}
              >
                {t('addnewmovie')}
              </Button>
            </div>
          )}
        </div>
      )}
      {!!all?.length && !collections.length && (
        <p className="text-center text-gray-600 dark:text-gray-400">
          {t('allfiltered')}
        </p>
      )}

      {!!collections.length && (
        <div className="flex gap-2">
          <div className="min-w-0 flex-1 space-y-3">
            {collections.map((collection) => (
              <CollectionRow
                key={collection.id}
                collection={collection}
                options={options.overviewOptions}
                profileName={
                  profiles.find((p) => p.id === collection.qualityProfileId)
                    ?.name
                }
                library={library}
                canManage={canManage}
                selected={selected.has(collection.id)}
                onSelect={(shift) => onSelect(collection.id, shift)}
                onMonitor={() =>
                  act(() =>
                    axios.put(`/api/v1/collections/${collection.id}`, {
                      monitored: !collection.monitored,
                    })
                  )
                }
                onMonitorMovie={(movie) =>
                  act(() =>
                    axios.put(`/api/v1/movies/${movie.libraryId}/monitor`, {
                      monitored: !movie.monitored,
                    })
                  )
                }
                onAdd={(movie) =>
                  setDialog({ name: 'add', collection, movie })
                }
                onEdit={() => setDialog({ name: 'edit', collection })}
              />
            ))}
          </div>
          {!!jumpLetters.length && (
            <nav className="sticky top-20 hidden flex-col self-start text-xs text-gray-600 dark:text-gray-400 sm:flex">
              {jumpLetters.map(([letter, id]) => (
                <button
                  key={letter}
                  type="button"
                  className="px-1 hover:text-indigo-400"
                  onClick={() =>
                    document
                      .querySelector(`[data-collection="${id}"]`)
                      ?.scrollIntoView({ block: 'start' })
                  }
                >
                  {letter}
                </button>
              ))}
            </nav>
          )}
        </div>
      )}

      {canManage && !empty && (
        <Footer
          count={chosen.length}
          profiles={profiles}
          onUpdate={(changes) =>
            act(() =>
              axios.put('/api/v1/collections', {
                collectionIds: chosen.map((c) => c.id),
                ...changes,
              })
            )
          }
        />
      )}

      {dialog?.name === 'options' && (
        <CollectionOptionsDialog
          options={options.overviewOptions}
          onChange={(overviewOptions) => update({ overviewOptions })}
          onClose={close}
        />
      )}
      {dialog?.name === 'edit' && (
        <EditCollectionDialog
          collection={dialog.collection}
          profiles={profiles}
          onClose={close}
          onSaved={done}
        />
      )}
      {dialog?.name === 'add' && (
        <AddCollectionMovieDialog
          collection={dialog.collection}
          movie={dialog.movie}
          profiles={profiles}
          onClose={close}
          onAdded={done}
        />
      )}
      {dialog?.name === 'newmovie' && (
        <AddMovie onAdded={reload} onClose={close} />
      )}
      {dialog?.name === 'filter' && (
        <CustomFilterDialog
          filter={editingFilter}
          fields={FILTER_FIELDS}
          fieldChoices={{
            qualityProfileId: profiles.map((p) => [String(p.id), p.name]),
            genres: genres.map((g) => [g, g]),
          }}
          onClose={close}
          onSave={(filter) => {
            update({
              filterKey: filter.key,
              customFilters: [
                ...options.customFilters.filter((f) => f.key !== filter.key),
                filter,
              ],
            });
            close();
          }}
          onRemove={(key) => {
            update({
              filterKey: 'all',
              customFilters: options.customFilters.filter((f) => f.key !== key),
            });
            close();
          }}
        />
      )}
    </>
  );
};

export default MovieCollections;
