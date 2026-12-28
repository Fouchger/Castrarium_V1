// Prowlarr's History page (frontend/src/History in
// https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md).
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import { CustomFilterModal } from '@app/components/Indexers/CustomFilterModal';
import {
  customFilterKey,
  evaluateFilter,
  isCustomFilterKey,
  type CustomFilter,
  type FilterField,
} from '@app/components/Indexers/customFilter';
import {
  ConfirmModal,
  IndexerInfoModal,
} from '@app/components/Indexers/IndexerModals';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import type {
  Column,
  HistoryEntry,
  HistoryResponse,
  Indexer,
} from '@app/components/Indexers/shared';
import {
  categoryName,
  errorText,
  formatDateTime,
  mergeColumns,
  useCategories,
  useStored,
} from '@app/components/Indexers/shared';
import {
  cellClass,
  DataTable,
  iconClass,
  Label,
  linkClass,
  PModal,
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
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowDownTrayIcon,
  ArrowPathIcon,
  ChevronDoubleLeftIcon,
  ChevronDoubleRightIcon,
  ChevronLeftIcon,
  ChevronRightIcon,
  FunnelIcon,
  InformationCircleIcon,
  MagnifyingGlassIcon,
  PencilIcon,
  TableCellsIcon,
  TrashIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import Link from 'next/link';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Indexers.History', {
  history: 'History',
  refresh: 'Refresh',
  clear: 'Clear',
  clearHistory: 'Clear History',
  clearConfirm: 'Are you sure you want to clear all history?',
  clearFailed: 'Unable to clear the history: {error}',
  delete: 'Delete',
  options: 'Options',
  filter: 'Filter',
  newCustomFilter: 'New Custom Filter…',
  editFilter: 'Edit Filter',
  success: 'Success',
  all: 'All',
  grabbed: 'Release Grabbed',
  queried: 'Indexer Query',
  failed: 'Failed',
  eventType: 'Event Type',
  indexer: 'Indexer',
  query: 'Query',
  grabTitle: 'Grab Title',
  categories: 'Categories',
  source: 'Source',
  host: 'Host',
  elapsed: 'Elapsed Time',
  date: 'Date',
  details: 'Details',
  repeat: 'Repeat search',
  grabFailed: 'Release grab failed',
  queryFailed: 'Indexer query failed',
  noHistory: 'No history found',
  loadFailed: 'Unable to load history',
  total: 'Total records: {count}',
  first: 'First page',
  previous: 'Previous page',
  next: 'Next page',
  last: 'Last page',
  results: 'Results',
  userAgent: 'User Agent',
  error: 'Error',
  close: 'Close',
});

const defaultColumns: Column[] = [
  ['eventType', true],
  ['indexer', true],
  ['query', true],
  ['grabTitle', true],
  ['categories', true],
  ['source', true],
  ['host', false],
  ['elapsed', true],
  ['date', true],
  ['details', true],
].map(([name, visible]) => ({ name: name as string, visible: !!visible }));

const filters: Record<string, string> = {
  all: '',
  grabbed: '&eventType=releaseGrabbed',
  queried: '&eventType=indexerQuery',
  failed: '&success=false',
};

const NEW_CUSTOM_FILTER = '__newCustomFilter__';

const IndexersHistory = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const allCategories = useCategories();
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useStored('historyPageSize', 25);
  const [filter, setFilter] = useStored('historyFilter', 'all');
  const [customFilters, setCustomFilters] = useStored<CustomFilter[]>(
    'historyCustomFilters',
    []
  );
  const [ascending, setAscending] = useState(false);
  const [savedColumns, setColumns] = useStored(
    'historyColumns',
    defaultColumns
  );
  const [dialog, setDialog] = useState<
    | { type: 'options' | 'clear' }
    | { type: 'info'; indexerId: number }
    | { type: 'details'; entry: HistoryEntry }
    | { type: 'customFilter'; filter?: CustomFilter }
    | null
  >(null);
  const activeCustomFilter = isCustomFilterKey(filter)
    ? customFilters.find((f) => customFilterKey(f.id) === filter)
    : undefined;
  const { data: indexers } = useSWR<Indexer[]>('/api/v1/indexer');
  const { data, error, mutate, isValidating } = useSWR<HistoryResponse>(
    `/api/v1/indexer/history?take=${pageSize}&skip=${(page - 1) * pageSize}${
      filters[activeCustomFilter ? 'all' : filter] ?? ''
    }${ascending ? '&sortDirection=ascending' : ''}`,
    { keepPreviousData: true }
  );

  const columns = mergeColumns(savedColumns, defaultColumns);
  const visible = columns.filter((c) => c.visible);
  const pages = Math.max(data?.pageInfo.pages ?? 1, 1);
  const customFilterFields: FilterField<HistoryEntry>[] = [
    { name: 'query', label: intl.formatMessage(messages.query), type: 'string', value: (h) => h.query ?? '' },
    { name: 'indexer', label: intl.formatMessage(messages.indexer), type: 'string', value: (h) => h.indexerName },
    { name: 'eventType', label: intl.formatMessage(messages.eventType), type: 'string', value: (h) => h.eventType },
    { name: 'success', label: intl.formatMessage(messages.success), type: 'boolean', value: (h) => h.success },
    { name: 'source', label: intl.formatMessage(messages.source), type: 'string', value: (h) => h.source ?? '' },
    { name: 'host', label: intl.formatMessage(messages.host), type: 'string', value: (h) => h.host ?? '' },
    { name: 'elapsed', label: intl.formatMessage(messages.elapsed), type: 'number', value: (h) => h.elapsedMs },
    { name: 'date', label: intl.formatMessage(messages.date), type: 'date', value: (h) => h.createdAt },
  ];
  const entries = (data?.results ?? []).filter(
    (h) => !activeCustomFilter || evaluateFilter(h, customFilterFields, activeCustomFilter)
  );
  const labels: Record<string, string> = {
    eventType: intl.formatMessage(messages.eventType),
    indexer: intl.formatMessage(messages.indexer),
    query: intl.formatMessage(messages.query),
    grabTitle: intl.formatMessage(messages.grabTitle),
    categories: intl.formatMessage(messages.categories),
    source: intl.formatMessage(messages.source),
    host: intl.formatMessage(messages.host),
    elapsed: intl.formatMessage(messages.elapsed),
    date: intl.formatMessage(messages.date),
    details: intl.formatMessage(messages.details),
  };
  const close = () => setDialog(null);
  const indexer =
    dialog?.type === 'info'
      ? indexers?.find((i) => i.id === dialog.indexerId)
      : undefined;

  const eventTitle = (h: HistoryEntry) =>
    intl.formatMessage(
      h.eventType === 'releaseGrabbed'
        ? h.success
          ? messages.grabbed
          : messages.grabFailed
        : h.success
          ? messages.queried
          : messages.queryFailed
    );

  const cell = (h: HistoryEntry, column: string) => {
    switch (column) {
      case 'eventType': {
        const Icon =
          h.eventType === 'releaseGrabbed'
            ? ArrowDownTrayIcon
            : MagnifyingGlassIcon;
        return (
          <span title={eventTitle(h)} aria-label={eventTitle(h)} role="img">
            <Icon className={`h-4 w-4 ${h.success ? '' : 'text-red-500'}`} />
          </span>
        );
      }
      case 'indexer':
        return (
          <button
            type="button"
            className={linkClass}
            onClick={() =>
              setDialog({ type: 'info', indexerId: h.indexerId })
            }
          >
            {h.indexerName}
          </button>
        );
      case 'query':
        return h.query;
      case 'grabTitle':
        return h.title;
      case 'categories':
        return h.categories.map((c) => (
          <Label key={c}>{categoryName(c, allCategories)}</Label>
        ));
      case 'source':
        return h.source;
      case 'host':
        return h.host;
      case 'elapsed':
        return `${h.elapsedMs}ms`;
      case 'date':
        return (
          <span className="whitespace-nowrap">
            {formatDateTime(h.createdAt)}
          </span>
        );
      case 'details':
        return (
          <span className="flex justify-end">
            {h.eventType === 'indexerQuery' && h.source !== 'Test' && (
              <Link
                className={iconClass}
                href={{
                  pathname: '/indexers/search',
                  query: {
                    query: h.query ?? '',
                    indexerIds: h.indexerId,
                    categories: h.categories.join(','),
                  },
                }}
                title={intl.formatMessage(messages.repeat)}
                aria-label={intl.formatMessage(messages.repeat)}
              >
                <MagnifyingGlassIcon className="h-4 w-4" />
              </Link>
            )}
            <button
              type="button"
              className={iconClass}
              title={intl.formatMessage(messages.details)}
              aria-label={intl.formatMessage(messages.details)}
              onClick={() => setDialog({ type: 'details', entry: h })}
            >
              <InformationCircleIcon className="h-4 w-4" />
            </button>
          </span>
        );
    }
  };

  const pager = [
    { icon: ChevronDoubleLeftIcon, to: 1, label: messages.first },
    { icon: ChevronLeftIcon, to: page - 1, label: messages.previous },
    { icon: ChevronRightIcon, to: page + 1, label: messages.next },
    { icon: ChevronDoubleRightIcon, to: pages, label: messages.last },
  ];
  const pagerButton = ({ icon: Icon, to, label }: (typeof pager)[number]) => (
    <button
      key={label.id}
      type="button"
      className={iconClass}
      aria-label={intl.formatMessage(label)}
      disabled={to < 1 || to > pages || to === page}
      onClick={() => setPage(to)}
    >
      <Icon className="h-4 w-4" />
    </button>
  );

  return (
    <IndexersLayout title={intl.formatMessage(messages.history)}>
      <Toolbar>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.refresh)}
            icon={ArrowPathIcon}
            spinning={isValidating}
            onClick={() => {
              setPage(1);
              mutate();
            }}
          />
          <ToolbarButton
            label={intl.formatMessage(messages.clear)}
            icon={TrashIcon}
            onClick={() => setDialog({ type: 'clear' })}
          />
        </ToolbarSection>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.options)}
            icon={TableCellsIcon}
            onClick={() => setDialog({ type: 'options' })}
          />
          <ToolbarSeparator />
          <ToolbarMenu
            label={intl.formatMessage(messages.filter)}
            icon={FunnelIcon}
            selected={filter}
            onSelect={(key) => {
              if (key === NEW_CUSTOM_FILTER) {
                setDialog({ type: 'customFilter' });
                return;
              }
              setFilter(key);
              setPage(1);
            }}
            options={[
              ...(['all', 'grabbed', 'queried', 'failed'] as const).map(
                (key) => ({ key, label: intl.formatMessage(messages[key]) })
              ),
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
      {data && !entries.length && (
        <p className="mt-10 text-center">
          {intl.formatMessage(messages.noHistory)}
        </p>
      )}
      {entries.length > 0 && (
        <>
          <DataTable
            head={
              <>
                {visible.map(({ name }) => (
                  <SortHeader
                    key={name}
                    name={name === 'date' ? name : undefined}
                    sort={{ key: 'date', ascending }}
                    onSort={() => {
                      setAscending(!ascending);
                      setPage(1);
                    }}
                  >
                    {name === 'eventType' || name === 'details' ? (
                      <span className="sr-only">{labels[name]}</span>
                    ) : (
                      labels[name]
                    )}
                  </SortHeader>
                ))}
              </>
            }
          >
            {entries.map((h) => (
              <tr key={h.id} className={rowClass}>
                {visible.map(({ name }) => (
                  <td key={name} className={cellClass}>
                    {cell(h, name)}
                  </td>
                ))}
              </tr>
            ))}
          </DataTable>
          <nav
            className="mt-4 flex items-center justify-center gap-2"
            aria-label="Pagination"
          >
            {pager.slice(0, 2).map(pagerButton)}
            <span>
              {page} / {pages}
            </span>
            {pager.slice(2).map(pagerButton)}
            <span className="ml-4">
              {intl.formatMessage(messages.total, {
                count: data?.pageInfo.results ?? 0,
              })}
            </span>
          </nav>
        </>
      )}

      {dialog?.type === 'options' && (
        <TableOptionsModal
          columns={columns}
          labels={labels}
          onChange={setColumns}
          onClose={close}
          pageSize={pageSize}
          onPageSize={(size) => {
            setPageSize(size);
            setPage(1);
          }}
        />
      )}
      {dialog?.type === 'clear' && (
        <ConfirmModal
          title={intl.formatMessage(messages.clearHistory)}
          message={intl.formatMessage(messages.clearConfirm)}
          confirmLabel={intl.formatMessage(messages.delete)}
          onClose={close}
          onConfirm={async () => {
            try {
              await axios.delete('/api/v1/indexer/history');
              setPage(1);
              await mutate();
              close();
            } catch (e) {
              addToast(
                intl.formatMessage(messages.clearFailed, {
                  error: errorText(e),
                }),
                { appearance: 'error', autoDismiss: true }
              );
            }
          }}
        />
      )}
      {indexer && <IndexerInfoModal indexer={indexer} onClose={close} />}
      {dialog?.type === 'details' && (
        <PModal
          title={eventTitle(dialog.entry)}
          onClose={close}
          footer={
            <Button onClick={close}>
              {intl.formatMessage(messages.close)}
            </Button>
          }
        >
          <dl>
            {[
              [labels.indexer, dialog.entry.indexerName],
              [labels.query, dialog.entry.query],
              [labels.grabTitle, dialog.entry.title],
              [
                intl.formatMessage(messages.results),
                dialog.entry.eventType === 'indexerQuery'
                  ? dialog.entry.results
                  : '',
              ],
              [
                labels.categories,
                dialog.entry.categories
                  .map((c) => categoryName(c, allCategories))
                  .join(', '),
              ],
              [labels.source, dialog.entry.source],
              [labels.host, dialog.entry.host],
              [
                intl.formatMessage(messages.userAgent),
                dialog.entry.userAgent,
              ],
              [labels.elapsed, `${dialog.entry.elapsedMs}ms`],
              [labels.date, formatDateTime(dialog.entry.createdAt)],
              [
                intl.formatMessage(messages.error),
                dialog.entry.errorMessage,
              ],
            ]
              .filter(([, value]) => value !== '' && value !== undefined)
              .map(([title, value]) => (
                <div key={title as string} className="flex py-1">
                  <dt className="w-32 flex-shrink-0 pr-4 text-right font-bold">
                    {title}
                  </dt>
                  <dd className="min-w-0 break-words">{value}</dd>
                </div>
              ))}
          </dl>
        </PModal>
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
            setPage(1);
            close();
          }}
          onDelete={
            dialog.filter
              ? () => {
                  setCustomFilters(
                    customFilters.filter((f) => f.id !== dialog.filter?.id)
                  );
                  setFilter('all');
                  setPage(1);
                  close();
                }
              : undefined
          }
        />
      )}
    </IndexersLayout>
  );
};

export default IndexersHistory;
