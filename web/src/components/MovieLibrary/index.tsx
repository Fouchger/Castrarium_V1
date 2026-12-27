// Ported from Radarr's Movie/Index/MovieIndex.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import {
  ToolbarButton,
  ToolbarMenu,
} from '@app/components/SeriesLibrary/Toolbar';
import type { Tag } from '@app/components/SeriesLibrary/types';
import { formatBytes } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import {
  AdjustmentsHorizontalIcon,
  ArrowPathIcon,
  ArrowsUpDownIcon,
  CheckIcon,
  EyeIcon,
  FunnelIcon,
  ListBulletIcon,
  MagnifyingGlassIcon,
  PlusIcon,
  RssIcon,
  Squares2X2Icon,
  StopCircleIcon,
  TableCellsIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import Link from 'next/link';
import { useMemo, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import AddMovie from './AddMovie';
import {
  CustomFilterDialog,
  DeleteDialog,
  DeleteFilesDialog,
  EditDialog,
  OptionsDialog,
  OrganizeDialog,
  TagsDialog,
} from './Dialogs';
import messages from './messages';
import type { CustomFilter, Movie, ViewName } from './types';
import {
  FILTERS,
  SORT_KEYS,
  applyFilterAndSort,
  barColours,
  sortTitle,
  useMovieOptions,
} from './utils';
import { Overview, Posters, Table } from './Views';

type DialogName =
  | 'add'
  | 'edit'
  | 'delete'
  | 'tags'
  | 'organize'
  | 'deletefiles'
  | 'options'
  | 'filter'
  | 'search';

const views = { posters: Posters, overview: Overview, table: Table };

const Footer = ({ movies }: { movies: Movie[] }) => {
  const intl = useIntl();
  const monitored = movies.filter((m) => m.monitored).length;
  const legend = [
    [barColours.downloaded, messages.downloadedmonitored],
    [barColours.downloadedUnmonitored, messages.downloadedunmonitored],
    [barColours.missingMonitored, messages.missingmonitored],
    [barColours.missingUnmonitored, messages.missingunmonitored],
    [barColours.queued, messages.queued],
    [barColours.unreleased, messages.unreleased],
  ] as const;
  const groups = [
    [
      [messages.movies, movies.length],
      [messages.moviefiles, movies.filter((m) => m.hasFile).length],
    ],
    [
      [messages.monitored, monitored],
      [messages.unmonitored, movies.length - monitored],
    ],
    [
      [
        messages.totalfilesize,
        formatBytes(movies.reduce((n, m) => n + m.sizeOnDisk, 0)),
      ],
    ],
  ] as const;
  return (
    <div className="mt-8 flex flex-wrap justify-between gap-6 text-xs text-gray-700 dark:text-gray-300">
      <ul>
        {legend.map(([colour, message]) => (
          <li key={colour} className="flex items-center gap-2">
            <span className={`h-3 w-6 ${colour}`} />
            {intl.formatMessage(message)}
          </li>
        ))}
      </ul>
      <div className="flex flex-wrap gap-8">
        {groups.map((group, i) => (
          <dl key={i} className="grid grid-cols-[auto_auto] gap-x-3 self-start">
            {group.map(([message, value]) => (
              <div key={message.id} className="contents">
                <dt className="font-semibold">
                  {intl.formatMessage(message)}
                </dt>
                <dd>{value}</dd>
              </div>
            ))}
          </dl>
        ))}
      </div>
    </div>
  );
};

const MovieLibrary = () => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const canManage = hasPermission(Permission.ADMIN);
  const { data: running, mutate: mutateRunning } = useSWR<string[]>(
    canManage ? '/api/v1/movies/commands' : null,
    { refreshInterval: (data) => (data?.length ? 2000 : 0) }
  );
  const {
    data: all,
    error,
    mutate,
  } = useSWR<Movie[]>('/api/v1/movies', {
    // Follow running commands and downloads.
    refreshInterval: (data) =>
      running?.length || data?.some((m) => m.queued) ? 5000 : 0,
  });
  const { data: tags } = useSWR<Tag[]>('/api/v1/tag');
  const [options, update] = useMovieOptions();
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [dialog, setDialog] = useState<DialogName>();
  const [target, setTarget] = useState<Movie>();
  const [editingFilter, setEditingFilter] = useState<CustomFilter>();
  const lastSelected = useRef<number | undefined>(undefined);

  const tagLabels = useMemo(
    () => new Map((tags ?? []).map((tag) => [tag.id, tag.label])),
    [tags]
  );
  const movies = useMemo(
    () => applyFilterAndSort(all ?? [], options, tagLabels),
    [all, options, tagLabels]
  );
  const chosen = movies.filter((m) => selected.has(m.id));
  // What the open dialog acts on: the movie clicked, else the selection.
  const subjects = target ? [target] : chosen;
  // What Update and Search act on: the selection, else everything showing.
  const shown = chosen.length ? chosen : movies;
  const empty = !all?.length;

  const jumpLetters = useMemo(() => {
    if (options.sortKey !== 'sortTitle') return [];
    const letters = new Map<string, number>();
    movies.forEach((m) => {
      const first = sortTitle(m).charAt(0).toUpperCase();
      const letter = /[0-9]/.test(first) ? '#' : first;
      if (!letters.has(letter)) letters.set(letter, m.id);
    });
    return [...letters];
  }, [movies, options.sortKey]);

  const command = async (name: string, ids: number[] = []) => {
    try {
      await axios.post('/api/v1/movies/commands', { name, movieIds: ids });
      await mutateRunning();
      if (name === 'MoviesSearch') {
        addToast(t('searchstarted'), {
          appearance: 'info',
          autoDismiss: true,
        });
      }
    } catch {
      addToast(t('actionfailed'), { appearance: 'error', autoDismiss: true });
    }
  };
  const search = () =>
    command(
      'MoviesSearch',
      shown.map((m) => m.id)
    );

  const onSelect = (id: number, shift: boolean) => {
    setSelected((current) => {
      const next = new Set(current);
      const on = !next.has(id);
      const ids = movies.map((m) => m.id);
      const from = ids.indexOf(lastSelected.current ?? id);
      const to = ids.indexOf(id);
      const range =
        shift && from >= 0
          ? ids.slice(Math.min(from, to), Math.max(from, to) + 1)
          : [id];
      range.forEach((x) => (on ? next.add(x) : next.delete(x)));
      lastSelected.current = id;
      return next;
    });
  };

  const sortBy = (key: string) =>
    update(
      options.sortKey === key
        ? {
            sortDirection:
              options.sortDirection === 'ascending'
                ? 'descending'
                : 'ascending',
          }
        : { sortKey: key, sortDirection: 'ascending' }
    );

  const open = (name: DialogName, one?: Movie) => {
    setTarget(one);
    setDialog(name);
  };
  const close = () => {
    setDialog(undefined);
    setTarget(undefined);
    setEditingFilter(undefined);
  };
  const done = () => {
    close();
    mutate();
    mutateRunning();
  };
  const View = views[options.view];
  const refreshLabel = chosen.length
    ? t('updateselected')
    : options.filterKey !== 'all'
      ? t('updatefiltered')
      : t('updateall');
  const searchLabel = chosen.length
    ? t('searchselected')
    : options.filterKey !== 'all' && !selecting
      ? t('searchfiltered')
      : t('searchall');
  const separator = (
    <div className="h-8 w-px bg-gray-300 dark:bg-gray-700" />
  );

  return (
    <>
      <PageTitle title={t('movies')} />
      <div className="mb-4 flex items-end justify-between gap-4">
        <Header>{t('movies')}</Header>
        {canManage && (
          <Button buttonType="primary" onClick={() => open('add')}>
            <PlusIcon />
            <span>{t('addmovie')}</span>
          </Button>
        )}
      </div>

      <div className="mb-4 flex flex-wrap items-center gap-1 border-b border-gray-300 pb-2 dark:border-gray-700">
        {canManage && (
          <>
            <ToolbarButton
              label={refreshLabel}
              icon={ArrowPathIcon}
              disabled={!movies.length}
              spinning={running?.includes('RefreshMovie')}
              onClick={() =>
                command(
                  'RefreshMovie',
                  shown.map((m) => m.id)
                )
              }
            />
            <ToolbarButton
              label={t('rsssync')}
              icon={RssIcon}
              disabled={empty}
              spinning={running?.includes('RssSync')}
              onClick={() => command('RssSync')}
            />
            {separator}
            <ToolbarButton
              label={searchLabel}
              icon={MagnifyingGlassIcon}
              disabled={!movies.length}
              onClick={() => (shown.length > 5 ? open('search') : search())}
            />
            {separator}
            <ToolbarButton
              label={t(selecting ? 'stopselecting' : 'selectmovies')}
              icon={selecting ? StopCircleIcon : CheckIcon}
              disabled={empty}
              onClick={() => {
                setSelecting(!selecting);
                setSelected(new Set());
              }}
            />
            {selecting && (
              <ToolbarButton
                label={t(
                  chosen.length === movies.length ? 'unselectall' : 'selectall'
                )}
                icon={CheckIcon}
                onClick={() =>
                  setSelected(
                    chosen.length === movies.length
                      ? new Set()
                      : new Set(movies.map((m) => m.id))
                  )
                }
              />
            )}
          </>
        )}
        <div className="flex-1" />
        <ToolbarButton
          label={t('options')}
          icon={AdjustmentsHorizontalIcon}
          disabled={empty}
          onClick={() => open('options')}
        />
        {separator}
        <ToolbarMenu
          label={t('view')}
          icon={
            options.view === 'table'
              ? TableCellsIcon
              : options.view === 'overview'
                ? ListBulletIcon
                : Squares2X2Icon
          }
          disabled={empty}
          items={(['table', 'posters', 'overview'] as ViewName[]).map(
            (view) => ({
              key: view,
              label: t(view),
              selected: options.view === view,
              onClick: () => update({ view }),
            })
          )}
        />
        <ToolbarMenu
          label={t('sort')}
          icon={ArrowsUpDownIcon}
          disabled={empty}
          items={SORT_KEYS.map(([key, message]) => ({
            key,
            label: t(message as keyof typeof messages),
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
            ...FILTERS.map(([key, message]) => ({
              key,
              label: t(message as keyof typeof messages),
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
                open('filter');
              },
            })),
            {
              key: 'add-filter',
              label: t('addcustomfilter'),
              onClick: () => open('filter'),
            },
          ]}
        />
      </div>

      {error && <p className="text-red-500">{t('loaderror')}</p>}
      {!all && !error && <LoadingSpinner />}
      {all && !all.length && (
        <div className="text-center text-gray-600 dark:text-gray-400">
          <p className="mb-4">{t('nomovies')}</p>
          {canManage && (
            <Link href="/movies/libraryimport" className="text-indigo-500">
              {t('importexisting')}
            </Link>
          )}
        </div>
      )}
      {!!all?.length && !movies.length && (
        <p className="text-center text-gray-600 dark:text-gray-400">
          {t('allfiltered')}
        </p>
      )}

      {!!movies.length && (
        <div className="flex gap-2">
          <div className="min-w-0 flex-1">
            <View
              movies={movies}
              options={options}
              tagLabels={tagLabels}
              selecting={selecting}
              selected={selected}
              canManage={canManage}
              onSelect={onSelect}
              onRefresh={(m) => command('RefreshMovie', [m.id])}
              onSearch={(m) => command('MoviesSearch', [m.id])}
              onEdit={(m) => open('edit', m)}
              onMonitor={async (m) => {
                await axios.put(`/api/v1/movies/${m.id}/monitor`, {
                  monitored: !m.monitored,
                });
                mutate();
              }}
              onSort={sortBy}
            />
            <Footer movies={movies} />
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
                      .querySelector(`[data-movie="${id}"]`)
                      ?.scrollIntoView({ behavior: 'smooth', block: 'center' })
                  }
                >
                  {letter}
                </button>
              ))}
            </nav>
          )}
        </div>
      )}

      {selecting && (
        <div className="sticky bottom-16 z-30 mt-4 flex flex-wrap items-center gap-2 rounded-md bg-gray-100 p-3 text-gray-700 shadow-lg dark:bg-gray-800 dark:text-gray-300 lg:bottom-0">
          {(
            [
              ['edit', 'edit', 'default'],
              ['organize', 'renamefiles', 'warning'],
              ['tags', 'settags', 'default'],
              ['delete', 'delete', 'danger'],
              ['deletefiles', 'deletefiles', 'danger'],
            ] as const
          ).map(([name, message, type]) => (
            <Button
              key={name}
              buttonType={type}
              buttonSize="sm"
              disabled={!chosen.length}
              onClick={() => open(name)}
            >
              {t(message)}
            </Button>
          ))}
          <span className="ml-auto text-sm">
            {intl.formatMessage(messages.countselected, {
              count: chosen.length,
            })}
          </span>
        </div>
      )}

      {dialog === 'add' && (
        <AddMovie onAdded={() => mutate()} onClose={close} />
      )}
      {dialog === 'search' && (
        <Dialog
          title={searchLabel}
          onCancel={close}
          cancelText={t('cancel')}
          okText={searchLabel}
          okButtonType="danger"
          onOk={() => {
            close();
            search();
          }}
        >
          {intl.formatMessage(messages.searchconfirm, { count: shown.length })}
        </Dialog>
      )}
      {dialog === 'options' && (
        <OptionsDialog options={options} update={update} onClose={close} />
      )}
      {dialog === 'filter' && (
        <CustomFilterDialog
          filter={editingFilter}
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
      {!!subjects.length && (
        <>
          {dialog === 'edit' && (
            <EditDialog
              movies={subjects}
              onClose={close}
              onDone={done}
              onDelete={() => setDialog('delete')}
            />
          )}
          {dialog === 'delete' && (
            <DeleteDialog movies={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'tags' && (
            <TagsDialog movies={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'organize' && (
            <OrganizeDialog movies={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'deletefiles' && (
            <DeleteFilesDialog
              movies={subjects}
              onClose={close}
              onDone={done}
            />
          )}
        </>
      )}
    </>
  );
};

export default MovieLibrary;
