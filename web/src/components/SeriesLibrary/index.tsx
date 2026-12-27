// Ported from Sonarr's Series/Index/SeriesIndex.tsx.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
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
import AddSeries from './AddSeries';
import {
  CustomFilterDialog,
  DeleteDialog,
  DeleteFilesDialog,
  EditDialog,
  MonitoringDialog,
  OptionsDialog,
  OrganizeDialog,
  TagsDialog,
} from './Dialogs';
import messages from './messages';
import { ToolbarButton, ToolbarMenu } from './Toolbar';
import type { CustomFilter, Series, Tag, ViewName } from './types';
import {
  FILTERS,
  SORT_KEYS,
  applyFilterAndSort,
  formatBytes,
  sortTitle,
  useSeriesOptions,
} from './utils';
import { Overview, Posters, Table } from './Views';

type DialogName =
  | 'add'
  | 'edit'
  | 'delete'
  | 'tags'
  | 'monitoring'
  | 'organize'
  | 'deletefiles'
  | 'options'
  | 'filter';

const views = { posters: Posters, overview: Overview, table: Table };

const Footer = ({ series }: { series: Series[] }) => {
  const intl = useIntl();
  const sum = (get: (s: Series) => number) =>
    series.reduce((n, s) => n + get(s), 0);
  const ended = series.filter((s) => s.status === 'ended').length;
  const monitored = series.filter((s) => s.monitored).length;
  const legend = [
    ['bg-blue-600', messages.footercontinuing],
    ['bg-green-600', messages.footerended],
    ['bg-red-600', messages.footermissingmonitored],
    ['bg-yellow-500', messages.footermissingunmonitored],
  ] as const;
  const groups = [
    [
      [messages.series, series.length],
      [messages.ended, ended],
      [messages.continuing, series.length - ended],
    ],
    [
      [messages.monitored, monitored],
      [messages.unmonitored, series.length - monitored],
    ],
    [
      [messages.episodes, sum((s) => s.statistics.episodeCount)],
      [messages.files, sum((s) => s.statistics.episodeFileCount)],
    ],
    [
      [
        messages.totalfilesize,
        formatBytes(sum((s) => s.statistics.sizeOnDisk)),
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

const SeriesLibrary = () => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const canManage = hasPermission(Permission.ADMIN);
  const { data: running, mutate: mutateRunning } = useSWR<string[]>(
    canManage ? '/api/v1/series/commands' : null,
    { refreshInterval: (data) => (data?.length ? 2000 : 0) }
  );
  const {
    data: all,
    error,
    mutate,
  } = useSWR<Series[]>('/api/v1/series', {
    refreshInterval: running?.length ? 5000 : 0,
  });
  const { data: tags } = useSWR<Tag[]>('/api/v1/tag');
  const [options, update] = useSeriesOptions();
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<Set<number>>(new Set());
  const [dialog, setDialog] = useState<DialogName>();
  const [target, setTarget] = useState<Series>();
  const [editingFilter, setEditingFilter] = useState<CustomFilter>();
  const lastSelected = useRef<number | undefined>(undefined);

  const tagLabels = useMemo(
    () => new Map((tags ?? []).map((tag) => [tag.id, tag.label])),
    [tags]
  );
  const series = useMemo(
    () => applyFilterAndSort(all ?? [], options, tagLabels),
    [all, options, tagLabels]
  );
  const chosen = series.filter((s) => selected.has(s.id));
  // What the open dialog acts on: the series clicked, else the selection.
  const subjects = target ? [target] : chosen;
  const empty = !all?.length;

  const jumpLetters = useMemo(() => {
    if (options.sortKey !== 'sortTitle') return [];
    const letters = new Map<string, number>();
    series.forEach((s) => {
      const first = sortTitle(s).charAt(0).toUpperCase();
      const letter = /[0-9]/.test(first) ? '#' : first;
      if (!letters.has(letter)) letters.set(letter, s.id);
    });
    return [...letters];
  }, [series, options.sortKey]);

  const command = async (name: string, ids: number[] = []) => {
    try {
      await axios.post('/api/v1/series/commands', { name, seriesIds: ids });
      await mutateRunning();
      if (name === 'SeriesSearch') {
        addToast(t('searchstarted'), {
          appearance: 'info',
          autoDismiss: true,
        });
      }
    } catch {
      addToast(t('actionfailed'), { appearance: 'error', autoDismiss: true });
    }
  };

  const onSelect = (id: number, shift: boolean) => {
    setSelected((current) => {
      const next = new Set(current);
      const on = !next.has(id);
      const ids = series.map((s) => s.id);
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

  const open = (name: DialogName, one?: Series) => {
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
  const separator = (
    <div className="h-8 w-px bg-gray-300 dark:bg-gray-700" />
  );

  return (
    <>
      <PageTitle title={t('series')} />
      <div className="mb-4 flex items-end justify-between gap-4">
        <Header>{t('series')}</Header>
        {canManage && (
          <Button buttonType="primary" onClick={() => open('add')}>
            <PlusIcon />
            <span>{t('addseries')}</span>
          </Button>
        )}
      </div>

      <div className="mb-4 flex flex-wrap items-center gap-1 border-b border-gray-300 pb-2 dark:border-gray-700">
        {canManage && (
          <>
            <ToolbarButton
              label={refreshLabel}
              icon={ArrowPathIcon}
              disabled={empty}
              spinning={running?.includes('RefreshSeries')}
              onClick={() =>
                command(
                  'RefreshSeries',
                  (chosen.length ? chosen : series).map((s) => s.id)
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
              label={t(selecting ? 'stopselecting' : 'selectseries')}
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
                  chosen.length === series.length ? 'unselectall' : 'selectall'
                )}
                icon={CheckIcon}
                onClick={() =>
                  setSelected(
                    chosen.length === series.length
                      ? new Set()
                      : new Set(series.map((s) => s.id))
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
          <p className="mb-4">{t('noseries')}</p>
          {canManage && (
            <Link href="/series/libraryimport" className="text-indigo-500">
              {t('importexisting')}
            </Link>
          )}
        </div>
      )}
      {!!all?.length && !series.length && (
        <p className="text-center text-gray-600 dark:text-gray-400">
          {t('allfiltered')}
        </p>
      )}

      {!!series.length && (
        <div className="flex gap-2">
          <div className="min-w-0 flex-1">
            <View
              series={series}
              options={options}
              tagLabels={tagLabels}
              selecting={selecting}
              selected={selected}
              canManage={canManage}
              onSelect={onSelect}
              onRefresh={(s) => command('RefreshSeries', [s.id])}
              onSearch={(s) => command('SeriesSearch', [s.id])}
              onEdit={(s) => open('edit', s)}
              onMonitor={async (s) => {
                await axios.put(`/api/v1/series/${s.id}/monitor`, {
                  monitored: !s.monitored,
                });
                mutate();
              }}
              onSort={sortBy}
            />
            <Footer series={series} />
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
                      .querySelector(`[data-series="${id}"]`)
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
              ['monitoring', 'updatemonitoring', 'default'],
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
        <AddSeries onAdded={() => mutate()} onClose={close} />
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
              series={subjects}
              onClose={close}
              onDone={done}
              onDelete={() => setDialog('delete')}
            />
          )}
          {dialog === 'delete' && (
            <DeleteDialog series={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'tags' && (
            <TagsDialog series={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'monitoring' && (
            <MonitoringDialog series={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'organize' && (
            <OrganizeDialog series={subjects} onClose={close} onDone={done} />
          )}
          {dialog === 'deletefiles' && (
            <DeleteFilesDialog series={subjects} onClose={close} onDone={done} />
          )}
        </>
      )}
    </>
  );
};

export default SeriesLibrary;
