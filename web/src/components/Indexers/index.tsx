// Indexers list page, following Prowlarr's (frontend/src/Indexer/Index in
// https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md) over Castrarium's own
// /api/v1/indexer backend. Prowlarr's app sync and Sync Profile (#347,
// not applicable -- Castrarium has no separate managed apps to sync to)
// have nothing behind them here, so their controls are left out. Custom
// filters (#348) are implemented below via customFilter.ts/
// CustomFilterModal. #349's per-indexer settings are split across the
// Add/Edit Indexer modal's advanced section (Seed Ratio/Seed Time, and
// Minimum Seeders as of #528) and the Indexer Proxies page
// (web/src/components/Indexers/Proxies.tsx) -- Download Client is left
// out: see #349's own comment thread for why it doesn't apply to
// Castrarium's single-download-client architecture.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import { CustomFilterModal } from '@app/components/Indexers/CustomFilterModal';
import type { FilterField } from '@app/components/Indexers/customFilter';
import {
  customFilterKey,
  evaluateFilter,
  isCustomFilterKey,
  type CustomFilter,
} from '@app/components/Indexers/customFilter';
import {
  AddIndexerModal,
  ConfirmModal,
  DeleteIndexerModal,
  EditIndexerModal,
  IndexerInfoModal,
  useIndexerRefresh,
} from '@app/components/Indexers/IndexerModals';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import type { Column, Indexer, Sort } from '@app/components/Indexers/shared';
import {
  compare,
  errorText,
  feedUrl,
  formatDateTime,
  formatDay,
  jumpCharacter,
  mergeColumns,
  useStored,
} from '@app/components/Indexers/shared';
import {
  CategoryLabels,
  cellClass,
  DataTable,
  FormRow,
  iconClass,
  JumpBar,
  Label,
  linkClass,
  PModal,
  PrivacyLabel,
  ProtocolLabel,
  rowClass,
  SortHeader,
  TableOptionsModal,
  Toolbar,
  ToolbarButton,
  ToolbarMenu,
  ToolbarSection,
  ToolbarSeparator,
} from '@app/components/Indexers/ui';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Popover, PopoverButton, PopoverPanel } from '@headlessui/react';
import {
  ArrowTopRightOnSquareIcon,
  BeakerIcon,
  CheckCircleIcon,
  CheckIcon,
  ChevronUpDownIcon,
  Cog6ToothIcon,
  ExclamationTriangleIcon,
  FunnelIcon,
  NoSymbolIcon,
  PencilIcon,
  PlusIcon,
  RssIcon,
  TableCellsIcon,
  WrenchIcon,
  XCircleIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Indexers', {
  addIndexer: 'Add Indexer',
  addNewIndexer: 'Add New Indexer',
  testAll: 'Test All Indexers',
  select: 'Select Indexers',
  stopSelecting: 'Stop Selecting',
  selectAll: 'Select All',
  options: 'Options',
  sort: 'Sort',
  filter: 'Filter',
  newCustomFilter: 'New Custom Filter…',
  editFilter: 'Edit Filter',
  hasError: 'Has Error',
  status: 'Status',
  id: 'Id',
  indexerName: 'Indexer Name',
  name: 'Name',
  protocol: 'Protocol',
  privacy: 'Privacy',
  priority: 'Priority',
  added: 'Added',
  categories: 'Categories',
  tags: 'Tags',
  actions: 'Actions',
  all: 'All',
  enabled: 'Enabled',
  disabled: 'Disabled',
  torrent: 'Torrent',
  usenet: 'Usenet',
  error: 'Error',
  indexers: 'Indexers',
  rssFeed: 'RSS Feed',
  website: 'Website',
  editIndexer: 'Edit Indexer',
  failureTitle: 'Indexer failures',
  firstFailure: 'Initial failure: {date}',
  lastFailure: 'Most recent failure: {date}',
  noIndexers:
    "No indexers found, to get started you'll want to add a new indexer.",
  hidden: 'All indexers are hidden due to applied filter.',
  loadFailed: 'Unable to load indexers',
  testAllPassed: 'All indexers passed their test.',
  testAllFailed: '{count} indexer(s) failed: {names}',
  edit: 'Edit',
  setTags: 'Set Tags',
  delete: 'Delete',
  selected: '{count} indexers selected',
  editSelected: 'Edit Selected Indexers',
  enable: 'Enable',
  noChange: 'No Change',
  applyChanges: 'Apply Changes',
  applyTags: 'Apply Tags',
  add: 'Add',
  remove: 'Remove',
  replace: 'Replace',
  applyTagsHelp:
    'How to apply tags to the selected indexers: add to, remove from, or replace their tags.',
  tagsHelp: 'Comma-separated tags',
  deleteSelected: 'Delete Selected Indexer(s)',
  deleteSelectedConfirm:
    'Are you sure you want to delete {count} selected indexer(s)?',
  saveFailed: 'Unable to update the indexers: {error}',
});

const defaultColumns: Column[] = [
  { name: 'status', visible: true },
  { name: 'id', visible: false },
  { name: 'name', visible: true },
  { name: 'protocol', visible: true },
  { name: 'privacy', visible: true },
  { name: 'priority', visible: true },
  { name: 'added', visible: true },
  { name: 'categories', visible: true },
  { name: 'tags', visible: false },
  { name: 'actions', visible: true },
];
const fixedColumns = ['status', 'actions'];
const sortable = [
  'status',
  'id',
  'name',
  'added',
  'priority',
  'protocol',
  'privacy',
];

const sortValue = (ix: Indexer, key: string) => {
  switch (key) {
    case 'status':
      return ix.enabled ? (ix.status ? 1 : 0) : 2;
    case 'added':
      return Date.parse(ix.createdAt);
    case 'id':
      return ix.id;
    case 'priority':
      return ix.priority;
    case 'protocol':
      return ix.protocol;
    case 'privacy':
      return ix.privacy;
    default:
      return ix.name;
  }
};

const NEW_CUSTOM_FILTER = '__newCustomFilter__';

const filterPredicates: Record<string, (ix: Indexer) => boolean> = {
  all: () => true,
  enabled: (ix) => ix.enabled,
  disabled: (ix) => !ix.enabled,
  torrent: (ix) => ix.protocol === 'torrent',
  usenet: (ix) => ix.protocol === 'usenet',
  error: (ix) => !!ix.status,
};

type Dialog =
  | { type: 'add' | 'options' | 'bulkEdit' | 'tags' | 'bulkDelete' }
  | { type: 'info' | 'edit' | 'delete'; id: number }
  | { type: 'customFilter'; filter?: CustomFilter }
  | null;

const BulkEditModal = ({
  onClose,
  onSave,
}: {
  onClose: () => void;
  onSave: (patch: Record<string, unknown>) => void;
}) => {
  const intl = useIntl();
  const [enable, setEnable] = useState('noChange');
  const [priority, setPriority] = useState('');
  return (
    <PModal
      title={intl.formatMessage(messages.editSelected)}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button
            buttonType="primary"
            onClick={() => {
              const patch: Record<string, unknown> = {};
              if (enable !== 'noChange') {
                patch.enabled = enable === 'true';
              }
              if (priority) {
                patch.priority = Number(priority);
              }
              if (Object.keys(patch).length) {
                onSave(patch);
              } else {
                onClose();
              }
            }}
          >
            {intl.formatMessage(messages.applyChanges)}
          </Button>
        </>
      }
    >
      <FormRow
        label={intl.formatMessage(messages.enable)}
        htmlFor="bulkEnable"
      >
        <select
          id="bulkEnable"
          value={enable}
          onChange={(e) => setEnable(e.target.value)}
        >
          <option value="noChange" disabled>
            {intl.formatMessage(messages.noChange)}
          </option>
          <option value="true">{intl.formatMessage(messages.enabled)}</option>
          <option value="false">
            {intl.formatMessage(messages.disabled)}
          </option>
        </select>
      </FormRow>
      <FormRow
        label={intl.formatMessage(messages.priority)}
        htmlFor="bulkPriority"
      >
        <input
          id="bulkPriority"
          type="number"
          min={1}
          max={50}
          placeholder={intl.formatMessage(messages.noChange)}
          value={priority}
          onChange={(e) => setPriority(e.target.value)}
        />
      </FormRow>
    </PModal>
  );
};

const TagsModal = ({
  onClose,
  onSave,
}: {
  onClose: () => void;
  onSave: (patch: Record<string, unknown>) => void;
}) => {
  const intl = useIntl();
  const [tags, setTags] = useState('');
  const [applyTags, setApplyTags] = useState('add');
  return (
    <PModal
      title={intl.formatMessage(messages.tags)}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button
            buttonType="primary"
            onClick={() =>
              onSave({
                applyTags,
                tags: tags
                  .split(',')
                  .map((t) => t.trim())
                  .filter(Boolean),
              })
            }
          >
            {intl.formatMessage(messages.applyTags)}
          </Button>
        </>
      }
    >
      <FormRow
        label={intl.formatMessage(messages.tags)}
        htmlFor="bulkTags"
        help={intl.formatMessage(messages.tagsHelp)}
      >
        <input
          id="bulkTags"
          type="text"
          value={tags}
          onChange={(e) => setTags(e.target.value)}
        />
      </FormRow>
      <FormRow
        label={intl.formatMessage(messages.applyTags)}
        htmlFor="applyTags"
        help={intl.formatMessage(messages.applyTagsHelp)}
      >
        <select
          id="applyTags"
          value={applyTags}
          onChange={(e) => setApplyTags(e.target.value)}
        >
          <option value="add">{intl.formatMessage(messages.add)}</option>
          <option value="remove">{intl.formatMessage(messages.remove)}</option>
          <option value="replace">
            {intl.formatMessage(messages.replace)}
          </option>
        </select>
      </FormRow>
    </PModal>
  );
};

const Indexers = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const refresh = useIndexerRefresh();
  const { data, error } = useSWR<Indexer[]>('/api/v1/indexer');
  const { data: main } = useSWR<{ apiKey: string }>('/api/v1/settings/main');
  const [savedColumns, setColumns] = useStored('columns', defaultColumns);
  const [sort, setSort] = useStored<Sort>('sort', {
    key: 'name',
    ascending: true,
  });
  const [filter, setFilter] = useStored('filter', 'all');
  const [customFilters, setCustomFilters] = useStored<CustomFilter[]>(
    'customFilters',
    []
  );
  const [dialog, setDialog] = useState<Dialog>(null);
  const [selecting, setSelecting] = useState(false);
  const [selected, setSelected] = useState<number[]>([]);
  const [testingAll, setTestingAll] = useState(false);
  const lastSelected = useRef<number | null>(null);
  const rows = useRef<Record<number, HTMLTableRowElement | null>>({});

  const customFilterFields: FilterField<Indexer>[] = [
    { name: 'name', label: intl.formatMessage(messages.name), type: 'string', value: (ix) => ix.name },
    { name: 'enabled', label: intl.formatMessage(messages.enabled), type: 'boolean', value: (ix) => ix.enabled },
    { name: 'protocol', label: intl.formatMessage(messages.protocol), type: 'string', value: (ix) => ix.protocol },
    { name: 'privacy', label: intl.formatMessage(messages.privacy), type: 'string', value: (ix) => ix.privacy },
    { name: 'priority', label: intl.formatMessage(messages.priority), type: 'number', value: (ix) => ix.priority },
    { name: 'added', label: intl.formatMessage(messages.added), type: 'date', value: (ix) => ix.createdAt },
    { name: 'tags', label: intl.formatMessage(messages.tags), type: 'string', value: (ix) => ix.tags.join(', ') },
    { name: 'hasError', label: intl.formatMessage(messages.hasError), type: 'boolean', value: (ix) => !!ix.status },
  ];
  const activeCustomFilter = isCustomFilterKey(filter)
    ? customFilters.find((f) => customFilterKey(f.id) === filter)
    : undefined;

  const all = data ?? [];
  const items = all
    .filter((ix) =>
      activeCustomFilter
        ? evaluateFilter(ix, customFilterFields, activeCustomFilter)
        : (filterPredicates[filter] ?? filterPredicates.all)(ix)
    )
    .sort(
      (a, b) =>
        (compare(sortValue(a, sort.key), sortValue(b, sort.key)) ||
          compare(a.name, b.name)) * (sort.ascending ? 1 : -1)
    );
  const columns = mergeColumns(savedColumns, defaultColumns);
  const visible = columns.filter((c) => c.visible);
  const characters =
    sort.key === 'name'
      ? Array.from(new Set(items.map((i) => jumpCharacter(i.name))))
      : [];
  const chosen = selected.filter((id) => items.some((i) => i.id === id));
  const current =
    dialog && 'id' in dialog ? all.find((i) => i.id === dialog.id) : undefined;

  const onSort = (key: string) =>
    setSort({ key, ascending: sort.key === key ? !sort.ascending : true });
  const jump = (c: string) => {
    const target = items.find((i) => jumpCharacter(i.name) === c);
    if (target) {
      rows.current[target.id]?.scrollIntoView({
        behavior: 'smooth',
        block: 'center',
      });
    }
  };
  const close = () => setDialog(null);

  const toggle = (id: number, shift: boolean) => {
    const on = !selected.includes(id);
    let ids = [id];
    if (shift && lastSelected.current !== null) {
      const from = items.findIndex((i) => i.id === lastSelected.current);
      const to = items.findIndex((i) => i.id === id);
      if (from >= 0) {
        ids = items
          .slice(Math.min(from, to), Math.max(from, to) + 1)
          .map((i) => i.id);
      }
    }
    lastSelected.current = id;
    setSelected(
      on
        ? Array.from(new Set([...selected, ...ids]))
        : selected.filter((s) => !ids.includes(s))
    );
  };

  const testAll = async () => {
    setTestingAll(true);
    try {
      const { data: results } = await axios.post<
        { name: string; ok: boolean }[]
      >('/api/v1/indexer/testall');
      const failed = results.filter((r) => !r.ok);
      addToast(
        failed.length
          ? intl.formatMessage(messages.testAllFailed, {
              count: failed.length,
              names: failed.map((r) => r.name).join(', '),
            })
          : intl.formatMessage(messages.testAllPassed),
        {
          appearance: failed.length ? 'error' : 'success',
          autoDismiss: true,
        }
      );
    } catch (e) {
      addToast(errorText(e), { appearance: 'error', autoDismiss: true });
    } finally {
      setTestingAll(false);
      refresh();
    }
  };

  const bulk = async (method: 'put' | 'delete', patch: object) => {
    close();
    try {
      await axios.request({
        method,
        url: '/api/v1/indexer/editor',
        data: { ids: chosen, ...patch },
      });
      if (method === 'delete') {
        setSelected([]);
      }
    } catch (e) {
      addToast(
        intl.formatMessage(messages.saveFailed, { error: errorText(e) }),
        { appearance: 'error', autoDismiss: true }
      );
    }
    await refresh();
  };

  const columnLabels: Record<string, string> = {
    status: intl.formatMessage(messages.status),
    id: intl.formatMessage(messages.id),
    name: intl.formatMessage(messages.indexerName),
    protocol: intl.formatMessage(messages.protocol),
    privacy: intl.formatMessage(messages.privacy),
    priority: intl.formatMessage(messages.priority),
    added: intl.formatMessage(messages.added),
    categories: intl.formatMessage(messages.categories),
    tags: intl.formatMessage(messages.tags),
    actions: intl.formatMessage(messages.actions),
  };

  const cell = (ix: Indexer, column: string) => {
    switch (column) {
      case 'status':
        return (
          <span className="flex items-center gap-2">
            {ix.enabled ? (
              <CheckIcon
                className="h-4 w-4 text-green-500"
                title={intl.formatMessage(messages.enabled)}
              />
            ) : (
              <NoSymbolIcon
                className="h-4 w-4 text-gray-400"
                title={intl.formatMessage(messages.disabled)}
              />
            )}
            {ix.status && (
              <Popover className="relative">
                <PopoverButton
                  className="flex"
                  aria-label={intl.formatMessage(messages.failureTitle)}
                >
                  <ExclamationTriangleIcon className="h-4 w-4 text-red-500" />
                </PopoverButton>
                <PopoverPanel className="absolute left-0 z-20 mt-1 w-72 rounded-md bg-white p-3 shadow-lg ring-1 ring-gray-300 dark:bg-gray-700 dark:ring-gray-600">
                  <div className="mb-1 font-bold">
                    {intl.formatMessage(messages.failureTitle)}
                  </div>
                  <div>
                    {intl.formatMessage(messages.firstFailure, {
                      date: formatDateTime(ix.status.initialFailure),
                    })}
                  </div>
                  <div>
                    {intl.formatMessage(messages.lastFailure, {
                      date: formatDateTime(ix.status.mostRecentFailure),
                    })}
                  </div>
                  <div className="mt-1 break-words text-red-500">
                    {ix.status.message}
                  </div>
                </PopoverPanel>
              </Popover>
            )}
          </span>
        );
      case 'id':
      case 'name':
        return (
          <button
            type="button"
            className={linkClass}
            onClick={() => setDialog({ type: 'info', id: ix.id })}
          >
            {column === 'id' ? ix.id : ix.name}
          </button>
        );
      case 'protocol':
        return <ProtocolLabel protocol={ix.protocol} />;
      case 'privacy':
        return <PrivacyLabel privacy={ix.privacy} />;
      case 'priority':
        return ix.priority;
      case 'added':
        return (
          <span
            className="whitespace-nowrap"
            title={formatDateTime(ix.createdAt)}
          >
            {formatDay(ix.createdAt)}
          </span>
        );
      case 'categories':
        return <CategoryLabels categories={ix.categoryTree} />;
      case 'tags':
        return ix.tags.map((t) => (
          <Label key={t} tone="info">
            {t}
          </Label>
        ));
      case 'actions':
        return (
          <span className="flex justify-end">
            <a
              className={iconClass}
              href={`${feedUrl(ix.id)}?apikey=${encodeURIComponent(
                main?.apiKey ?? ''
              )}&extended=1&t=search`}
              target="_blank"
              rel="noreferrer"
              title={intl.formatMessage(messages.rssFeed)}
              aria-label={intl.formatMessage(messages.rssFeed)}
            >
              <RssIcon className="h-4 w-4" />
            </a>
            <a
              className={iconClass}
              href={ix.siteUrl}
              target="_blank"
              rel="noreferrer"
              title={intl.formatMessage(messages.website)}
              aria-label={intl.formatMessage(messages.website)}
            >
              <ArrowTopRightOnSquareIcon className="h-4 w-4" />
            </a>
            <button
              type="button"
              className={iconClass}
              title={intl.formatMessage(messages.editIndexer)}
              aria-label={intl.formatMessage(messages.editIndexer)}
              onClick={() => setDialog({ type: 'edit', id: ix.id })}
            >
              <WrenchIcon className="h-4 w-4" />
            </button>
          </span>
        );
    }
  };

  const enabledCount = items.filter((i) => i.enabled).length;
  const torrentCount = items.filter((i) => i.protocol === 'torrent').length;

  return (
    <IndexersLayout>
      <Toolbar>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.addIndexer)}
            icon={PlusIcon}
            onClick={() => setDialog({ type: 'add' })}
          />
          <ToolbarSeparator />
          <ToolbarButton
            label={intl.formatMessage(messages.testAll)}
            icon={BeakerIcon}
            spinning={testingAll}
            disabled={!all.length || testingAll}
            onClick={testAll}
          />
          <ToolbarSeparator />
          <ToolbarButton
            label={intl.formatMessage(
              selecting ? messages.stopSelecting : messages.select
            )}
            icon={selecting ? XCircleIcon : CheckIcon}
            onClick={() => {
              setSelecting(!selecting);
              setSelected([]);
            }}
          />
          {selecting && (
            <ToolbarButton
              label={intl.formatMessage(messages.selectAll)}
              icon={CheckCircleIcon}
              onClick={() =>
                setSelected(
                  chosen.length === items.length ? [] : items.map((i) => i.id)
                )
              }
            />
          )}
        </ToolbarSection>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.options)}
            icon={TableCellsIcon}
            onClick={() => setDialog({ type: 'options' })}
          />
          <ToolbarSeparator />
          <ToolbarMenu
            label={intl.formatMessage(messages.sort)}
            icon={ChevronUpDownIcon}
            disabled={!all.length}
            selected={sort.key}
            ascending={sort.ascending}
            onSelect={onSort}
            options={sortable
              .filter((k) => k !== 'id')
              .map((key) => ({
                key,
                label:
                  key === 'name'
                    ? intl.formatMessage(messages.name)
                    : columnLabels[key],
              }))}
          />
          <ToolbarMenu
            label={intl.formatMessage(messages.filter)}
            icon={FunnelIcon}
            disabled={!all.length}
            selected={filter}
            onSelect={(key) =>
              key === NEW_CUSTOM_FILTER
                ? setDialog({ type: 'customFilter' })
                : setFilter(key)
            }
            options={[
              ...(
                ['all', 'enabled', 'disabled', 'torrent', 'usenet', 'error'] as const
              ).map((key) => ({
                key,
                label: intl.formatMessage(messages[key]),
              })),
              ...customFilters.map((f) => ({
                key: customFilterKey(f.id),
                label: f.name,
              })),
              { key: NEW_CUSTOM_FILTER, label: intl.formatMessage(messages.newCustomFilter) },
            ]}
          />
          {activeCustomFilter && (
            <ToolbarButton
              label={intl.formatMessage(messages.editFilter)}
              icon={PencilIcon}
              onClick={() =>
                setDialog({ type: 'customFilter', filter: activeCustomFilter })
              }
            />
          )}
        </ToolbarSection>
      </Toolbar>

      {!data && !error && <LoadingSpinner />}
      {error && (
        <p className="mt-6 text-center text-red-500">
          {intl.formatMessage(messages.loadFailed)}
        </p>
      )}
      {data && !items.length && (
        <div className="mt-10 text-center">
          <p className="mb-4">
            {intl.formatMessage(
              all.length ? messages.hidden : messages.noIndexers
            )}
          </p>
          {!all.length && (
            <Button
              buttonType="primary"
              onClick={() => setDialog({ type: 'add' })}
            >
              {intl.formatMessage(messages.addNewIndexer)}
            </Button>
          )}
        </div>
      )}

      {items.length > 0 && (
        <div className="flex">
          <div className="min-w-0 flex-1">
            <DataTable
              head={
                <>
                  {selecting && (
                    <th className="w-px px-3">
                      <input
                        type="checkbox"
                        aria-label={intl.formatMessage(messages.selectAll)}
                        checked={chosen.length === items.length}
                        onChange={() =>
                          setSelected(
                            chosen.length === items.length
                              ? []
                              : items.map((i) => i.id)
                          )
                        }
                      />
                    </th>
                  )}
                  {visible.map(({ name }) =>
                    name === 'actions' ? (
                      <th key={name} className="w-px px-3 text-right">
                        <button
                          type="button"
                          className={iconClass}
                          aria-label={intl.formatMessage(messages.options)}
                          onClick={() => setDialog({ type: 'options' })}
                        >
                          <Cog6ToothIcon className="h-4 w-4" />
                        </button>
                      </th>
                    ) : (
                      <SortHeader
                        key={name}
                        className={name === 'status' ? 'w-px' : ''}
                        name={sortable.includes(name) ? name : undefined}
                        sort={sort}
                        onSort={onSort}
                      >
                        {name === 'status' ? (
                          <span className="sr-only">{columnLabels[name]}</span>
                        ) : (
                          columnLabels[name]
                        )}
                      </SortHeader>
                    )
                  )}
                </>
              }
            >
              {items.map((ix) => (
                <tr
                  key={ix.id}
                  ref={(el) => {
                    rows.current[ix.id] = el;
                  }}
                  className={rowClass}
                >
                  {selecting && (
                    <td className={cellClass}>
                      <input
                        type="checkbox"
                        aria-label={ix.name}
                        checked={selected.includes(ix.id)}
                        onClick={(e) => toggle(ix.id, e.shiftKey)}
                        onChange={() => undefined}
                      />
                    </td>
                  )}
                  {visible.map(({ name }) => (
                    <td key={name} className={cellClass}>
                      {cell(ix, name)}
                    </td>
                  ))}
                </tr>
              ))}
            </DataTable>

            <div className="mt-5 flex flex-wrap justify-between gap-6 text-xs">
              <ul>
                {[
                  ['bg-green-500', messages.enabled],
                  ['bg-gray-500', messages.disabled],
                  ['bg-red-500', messages.error],
                ].map(([color, label]) => (
                  <li key={color as string} className="mb-1 flex items-center">
                    <span
                      className={`mr-2 h-4 w-7 rounded ${color as string}`}
                    />
                    {intl.formatMessage(label as typeof messages.enabled)}
                  </li>
                ))}
              </ul>
              <div className="flex gap-10">
                {[
                  [
                    [messages.indexers, items.length],
                    [messages.enabled, enabledCount],
                  ],
                  [
                    [messages.torrent, torrentCount],
                    [messages.usenet, items.length - torrentCount],
                  ],
                ].map((group, i) => (
                  <dl key={i}>
                    {group.map(([label, value]) => (
                      <div key={(label as typeof messages.enabled).id} className="flex gap-3">
                        <dt className="w-16 text-right font-bold">
                          {intl.formatMessage(label as typeof messages.enabled)}
                        </dt>
                        <dd>{value as number}</dd>
                      </div>
                    ))}
                  </dl>
                ))}
              </div>
            </div>
          </div>
          {characters.length > 0 && (
            <JumpBar characters={characters} onJump={jump} />
          )}
        </div>
      )}

      {selecting && (
        <div className="sticky bottom-0 z-[5] -mx-4 mt-4 flex flex-wrap items-center gap-2 bg-gray-200 px-4 py-3 dark:bg-gray-800">
          <Button
            disabled={!chosen.length}
            onClick={() => setDialog({ type: 'bulkEdit' })}
          >
            {intl.formatMessage(messages.edit)}
          </Button>
          <Button
            disabled={!chosen.length}
            onClick={() => setDialog({ type: 'tags' })}
          >
            {intl.formatMessage(messages.setTags)}
          </Button>
          <Button
            buttonType="danger"
            disabled={!chosen.length}
            onClick={() => setDialog({ type: 'bulkDelete' })}
          >
            {intl.formatMessage(messages.delete)}
          </Button>
          <span className="ml-auto">
            {intl.formatMessage(messages.selected, { count: chosen.length })}
          </span>
        </div>
      )}

      {dialog?.type === 'add' && <AddIndexerModal onClose={close} />}
      {dialog?.type === 'options' && (
        <TableOptionsModal
          columns={columns.filter((c) => !fixedColumns.includes(c.name))}
          labels={columnLabels}
          onChange={(next) =>
            setColumns([columns[0], ...next, columns[columns.length - 1]])
          }
          onClose={close}
        />
      )}
      {dialog?.type === 'bulkEdit' && (
        <BulkEditModal
          onClose={close}
          onSave={(patch) => bulk('put', patch)}
        />
      )}
      {dialog?.type === 'tags' && (
        <TagsModal onClose={close} onSave={(patch) => bulk('put', patch)} />
      )}
      {dialog?.type === 'bulkDelete' && (
        <ConfirmModal
          title={intl.formatMessage(messages.deleteSelected)}
          message={intl.formatMessage(messages.deleteSelectedConfirm, {
            count: chosen.length,
          })}
          confirmLabel={intl.formatMessage(messages.delete)}
          onClose={close}
          onConfirm={() => bulk('delete', {})}
        />
      )}
      {dialog?.type === 'info' && current && (
        <IndexerInfoModal indexer={current} onClose={close} />
      )}
      {dialog?.type === 'edit' && current && (
        <EditIndexerModal
          indexer={current}
          onClose={close}
          onDelete={() => setDialog({ type: 'delete', id: current.id })}
        />
      )}
      {dialog?.type === 'delete' && current && (
        <DeleteIndexerModal
          indexer={current}
          onClose={close}
          onDeleted={close}
        />
      )}
      {dialog?.type === 'customFilter' && (
        <CustomFilterModal
          fields={customFilterFields}
          filter={dialog.filter}
          onClose={close}
          onSave={(saved) => {
            setCustomFilters([
              ...customFilters.filter((f) => f.id !== saved.id),
              saved,
            ]);
            setFilter(customFilterKey(saved.id));
            close();
          }}
          onDelete={
            dialog.filter
              ? () => {
                  setCustomFilters(
                    customFilters.filter((f) => f.id !== dialog.filter?.id)
                  );
                  setFilter('all');
                  close();
                }
              : undefined
          }
        />
      )}
    </IndexersLayout>
  );
};

export default Indexers;
