// Prowlarr's Search page (frontend/src/Search in
// https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md).
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import { categoryOptions } from '@app/components/Indexers/IndexerModals';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import type { Column, Indexer, Sort } from '@app/components/Indexers/shared';
import {
  categoryName,
  compare,
  errorText,
  formatAge,
  formatDateTime,
  formatSize,
  jumpCharacter,
  knownDate,
  mergeColumns,
  useCategories,
  useStored,
} from '@app/components/Indexers/shared';
import {
  cellClass,
  DataTable,
  iconClass,
  JumpBar,
  Label,
  linkClass,
  MultiSelect,
  ProtocolLabel,
  rowClass,
  SortHeader,
  TableOptionsModal,
  Toolbar,
  ToolbarMenu,
  ToolbarSection,
  ToolbarSeparator,
  ToolbarButton,
} from '@app/components/Indexers/ui';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowDownTrayIcon,
  ArrowTopRightOnSquareIcon,
  CheckIcon,
  ChevronUpDownIcon,
  ExclamationTriangleIcon,
  FunnelIcon,
  LinkIcon,
  TableCellsIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useRouter } from 'next/router';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Indexers.Search', {
  options: 'Options',
  sort: 'Sort',
  filter: 'Filter',
  protocol: 'Protocol',
  age: 'Age',
  title: 'Title',
  indexer: 'Indexer',
  indexers: 'Indexers',
  size: 'Size',
  grabs: 'Grabs',
  peers: 'Peers',
  category: 'Category',
  categories: 'Categories',
  actions: 'Actions',
  all: 'All',
  torrent: 'Torrent',
  usenet: 'Usenet',
  seeded: 'Has Seeders',
  query: 'Query',
  search: 'Search',
  searching: 'Searching…',
  grabReleases: 'Grab Release(s)',
  grab: 'Add to download client',
  grabbed: 'Added to download client',
  grabFailed: 'Unable to add to the download client: {error}',
  magnet: 'Open magnet link',
  download: 'Download file',
  website: 'Open release page',
  searchAll: 'Search all indexers',
  searchCount: 'Search {count} indexers',
  found: 'Found {count} releases',
  selectedOf: 'Selected {selected} of {count} releases',
  start: 'Enter a query and press Search to find releases.',
  noResults: 'No results found',
  searchFailed: 'Search failed: {error}',
  indexerErrors: 'Some indexers failed to respond: {names}',
  selectAll: 'Select All',
});

interface Release {
  title: string;
  downloadUrl: string;
  size: number;
  publishDate: string;
  guid?: string;
  infoUrl?: string;
  magnetUrl?: string;
  seeders?: number;
  leechers?: number;
  grabs?: number;
  categories?: number[];
}

interface SearchResult {
  indexerId: number;
  indexerName: string;
  protocol: string;
  releases?: Release[];
  error?: string;
}

interface Row extends Release {
  key: string;
  indexerId: number;
  indexerName: string;
  protocol: string;
}

const defaultColumns: Column[] = [
  'protocol',
  'age',
  'title',
  'indexer',
  'size',
  'grabs',
  'peers',
  'category',
].map((name) => ({ name, visible: true }));

// Only a magnet or a real download file can go to the download client; some
// sites only link a release page.
const grabbable = (r: Release) =>
  !!r.magnetUrl || (!!r.downloadUrl && r.downloadUrl !== r.infoUrl);

const sortValue = (r: Row, key: string) => {
  switch (key) {
    case 'age':
      return knownDate(r.publishDate)
        ? Date.now() - Date.parse(r.publishDate)
        : Number.MAX_SAFE_INTEGER;
    case 'indexer':
      return r.indexerName;
    case 'size':
      return r.size;
    case 'grabs':
      return r.grabs ?? -1;
    case 'peers':
      return r.seeders ?? -1;
    case 'category':
      return r.categories?.[0] ?? 0;
    case 'protocol':
      return r.protocol;
    default:
      return r.title;
  }
};

const predicates: Record<string, (r: Row) => boolean> = {
  all: () => true,
  torrent: (r) => r.protocol === 'torrent',
  usenet: (r) => r.protocol === 'usenet',
  seeded: (r) => (r.seeders ?? 0) > 0,
};

const IndexersSearch = () => {
  const intl = useIntl();
  const router = useRouter();
  const { addToast } = useToasts();
  const allCategories = useCategories();
  const { data: indexers } = useSWR<Indexer[]>('/api/v1/indexer');
  const [query, setQuery] = useState('');
  const [indexerIds, setIndexerIds] = useState<(string | number)[]>([]);
  const [categories, setCategories] = useState<(string | number)[]>([]);
  const [loading, setLoading] = useState(false);
  const [results, setResults] = useState<SearchResult[] | null>(null);
  const [selected, setSelected] = useState<string[]>([]);
  const [grabbed, setGrabbed] = useState<string[]>([]);
  const [grabbing, setGrabbing] = useState<string[]>([]);
  const [options, setOptions] = useState(false);
  const [savedColumns, setColumns] = useStored(
    'searchColumns',
    defaultColumns
  );
  const [sort, setSort] = useStored<Sort>('searchSort', {
    key: 'age',
    ascending: true,
  });
  const [filter, setFilter] = useStored('searchFilter', 'all');
  const rowRefs = useRef<Record<string, HTMLTableRowElement | null>>({});

  const search = async (
    term: string,
    ids: (string | number)[],
    cats: (string | number)[]
  ) => {
    setLoading(true);
    setSelected([]);
    try {
      const { data } = await axios.get<SearchResult[]>(
        '/api/v1/indexer/search',
        {
          params: {
            query: term,
            indexerIds: ids.join(',') || undefined,
            categories: cats.join(',') || undefined,
          },
        }
      );
      setResults(data);
    } catch (e) {
      addToast(
        intl.formatMessage(messages.searchFailed, { error: errorText(e) }),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setLoading(false);
    }
  };

  // History's "repeat search" links here with the search in the URL.
  useEffect(() => {
    if (!router.isReady || router.query.query === undefined) {
      return;
    }
    const list = (v: unknown) =>
      String(v ?? '')
        .split(',')
        .map(Number)
        .filter(Boolean);
    const term = String(router.query.query);
    const ids = list(router.query.indexerIds);
    const cats = list(router.query.categories);
    setQuery(term);
    setIndexerIds(ids);
    setCategories(cats);
    search(term, ids, cats);
    // Only the URL starts a search here; typing must not.
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [router.isReady, router.asPath]);

  const rows: Row[] = (results ?? []).flatMap((r) =>
    (r.releases ?? []).map((release, i) => ({
      ...release,
      key: `${r.indexerId}-${i}`,
      indexerId: r.indexerId,
      indexerName: r.indexerName,
      protocol: r.protocol,
    }))
  );
  const items = rows
    .filter(predicates[filter] ?? predicates.all)
    .sort(
      (a, b) =>
        compare(sortValue(a, sort.key), sortValue(b, sort.key)) *
        (sort.ascending ? 1 : -1)
    );
  const columns = mergeColumns(savedColumns, defaultColumns);
  const visible = columns.filter((c) => c.visible);
  const failed = (results ?? []).filter((r) => r.error);
  const chosen = items.filter((r) => selected.includes(r.key));
  const selectable = items.filter(grabbable);
  const characters =
    sort.key === 'title'
      ? Array.from(new Set(items.map((r) => jumpCharacter(r.title))))
      : [];
  const labels: Record<string, string> = {
    protocol: intl.formatMessage(messages.protocol),
    age: intl.formatMessage(messages.age),
    title: intl.formatMessage(messages.title),
    indexer: intl.formatMessage(messages.indexer),
    size: intl.formatMessage(messages.size),
    grabs: intl.formatMessage(messages.grabs),
    peers: intl.formatMessage(messages.peers),
    category: intl.formatMessage(messages.category),
  };
  const onSort = (key: string) =>
    setSort({ key, ascending: sort.key === key ? !sort.ascending : true });

  const grab = async (release: Row) => {
    setGrabbing((g) => [...g, release.key]);
    try {
      await axios.post('/api/v1/indexer/search/grab', {
        indexerId: release.indexerId,
        title: release.title,
        downloadUrl: release.magnetUrl ?? release.downloadUrl,
      });
      setGrabbed((g) => [...g, release.key]);
      addToast(intl.formatMessage(messages.grabbed), {
        appearance: 'success',
        autoDismiss: true,
      });
    } catch (e) {
      addToast(
        intl.formatMessage(messages.grabFailed, { error: errorText(e) }),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setGrabbing((g) => g.filter((k) => k !== release.key));
    }
  };

  const cell = (r: Row, column: string) => {
    switch (column) {
      case 'protocol':
        return <ProtocolLabel protocol={r.protocol} />;
      case 'age':
        return knownDate(r.publishDate) ? (
          <span
            className="whitespace-nowrap"
            title={formatDateTime(r.publishDate)}
          >
            {formatAge(r.publishDate)}
          </span>
        ) : (
          ''
        );
      case 'title': {
        const href = r.infoUrl ?? r.downloadUrl;
        return (
          <a
            className={`${linkClass} break-all`}
            href={href}
            target="_blank"
            rel="noreferrer"
          >
            {r.title}
          </a>
        );
      }
      case 'indexer':
        return r.indexerName;
      case 'size':
        return <span className="whitespace-nowrap">{formatSize(r.size)}</span>;
      case 'grabs':
        return r.grabs ?? '';
      case 'peers':
        return r.seeders === undefined ? (
          ''
        ) : (
          <Label tone={r.seeders > 0 ? 'success' : 'danger'}>
            {r.seeders}/{r.leechers ?? 0}
          </Label>
        );
      case 'category':
        return r.categories?.[0] ? (
          <Label>{categoryName(r.categories[0], allCategories)}</Label>
        ) : (
          ''
        );
    }
  };

  const enabled = (indexers ?? []).filter((i) => i.enabled);

  return (
    <IndexersLayout title={intl.formatMessage(messages.search)}>
      <Toolbar>
        <ToolbarSection>{null}</ToolbarSection>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.options)}
            icon={TableCellsIcon}
            onClick={() => setOptions(true)}
          />
          <ToolbarSeparator />
          <ToolbarMenu
            label={intl.formatMessage(messages.sort)}
            icon={ChevronUpDownIcon}
            disabled={!rows.length}
            selected={sort.key}
            ascending={sort.ascending}
            onSelect={onSort}
            options={defaultColumns.map((c) => ({
              key: c.name,
              label: labels[c.name],
            }))}
          />
          <ToolbarMenu
            label={intl.formatMessage(messages.filter)}
            icon={FunnelIcon}
            disabled={!rows.length}
            selected={filter}
            onSelect={setFilter}
            options={(['all', 'torrent', 'usenet', 'seeded'] as const).map(
              (key) => ({ key, label: intl.formatMessage(messages[key]) })
            )}
          />
        </ToolbarSection>
      </Toolbar>

      {failed.length > 0 && !loading && (
        <p
          className="mt-3 flex items-center gap-2 text-yellow-600 dark:text-yellow-400"
          title={failed.map((f) => `${f.indexerName}: ${f.error}`).join('\n')}
        >
          <ExclamationTriangleIcon className="h-4 w-4" />
          {intl.formatMessage(messages.indexerErrors, {
            names: failed.map((f) => f.indexerName).join(', '),
          })}
        </p>
      )}

      <div className="min-h-[50vh]">
        {loading && <LoadingSpinner />}
        {!loading && results === null && (
          <p className="mt-10 text-center">
            {intl.formatMessage(messages.start)}
          </p>
        )}
        {!loading && results !== null && !items.length && (
          <p className="mt-10 text-center">
            {intl.formatMessage(messages.noResults)}
          </p>
        )}
        {!loading && items.length > 0 && (
          <div className="flex">
            <div className="min-w-0 flex-1">
              <DataTable
                head={
                  <>
                    <th className="w-px px-3">
                      <input
                        type="checkbox"
                        aria-label={intl.formatMessage(messages.selectAll)}
                        checked={
                          !!selectable.length &&
                          chosen.length === selectable.length
                        }
                        onChange={() =>
                          setSelected(
                            chosen.length === selectable.length
                              ? []
                              : selectable.map((r) => r.key)
                          )
                        }
                      />
                    </th>
                    {visible.map(({ name }) => (
                      <SortHeader
                        key={name}
                        name={name}
                        sort={sort}
                        onSort={onSort}
                      >
                        {labels[name]}
                      </SortHeader>
                    ))}
                    <SortHeader>
                      <span className="sr-only">
                        {intl.formatMessage(messages.actions)}
                      </span>
                    </SortHeader>
                  </>
                }
              >
                {items.map((r) => (
                  <tr
                    key={r.key}
                    ref={(el) => {
                      rowRefs.current[r.key] = el;
                    }}
                    className={rowClass}
                  >
                    <td className={cellClass}>
                      <input
                        type="checkbox"
                        aria-label={r.title}
                        disabled={!grabbable(r)}
                        checked={selected.includes(r.key)}
                        onChange={() =>
                          setSelected(
                            selected.includes(r.key)
                              ? selected.filter((k) => k !== r.key)
                              : [...selected, r.key]
                          )
                        }
                      />
                    </td>
                    {visible.map(({ name }) => (
                      <td key={name} className={cellClass}>
                        {cell(r, name)}
                      </td>
                    ))}
                    <td className={`${cellClass} whitespace-nowrap text-right`}>
                      {grabbable(r) && (
                        <button
                          type="button"
                          className={iconClass}
                          title={intl.formatMessage(messages.grab)}
                          aria-label={intl.formatMessage(messages.grab)}
                          disabled={grabbing.includes(r.key)}
                          onClick={() => grab(r)}
                        >
                          {grabbed.includes(r.key) ? (
                            <CheckIcon className="h-4 w-4 text-green-500" />
                          ) : (
                            <ArrowDownTrayIcon
                              className={`h-4 w-4 ${
                                grabbing.includes(r.key) ? 'animate-pulse' : ''
                              }`}
                            />
                          )}
                        </button>
                      )}
                      {r.magnetUrl ? (
                        <a
                          className={iconClass}
                          href={r.magnetUrl}
                          title={intl.formatMessage(messages.magnet)}
                          aria-label={intl.formatMessage(messages.magnet)}
                        >
                          <LinkIcon className="h-4 w-4" />
                        </a>
                      ) : (
                        grabbable(r) && (
                          <a
                            className={iconClass}
                            href={r.downloadUrl}
                            target="_blank"
                            rel="noreferrer"
                            title={intl.formatMessage(messages.download)}
                            aria-label={intl.formatMessage(messages.download)}
                          >
                            <ArrowDownTrayIcon className="h-4 w-4" />
                          </a>
                        )
                      )}
                      {r.infoUrl && (
                        <a
                          className={iconClass}
                          href={r.infoUrl}
                          target="_blank"
                          rel="noreferrer"
                          title={intl.formatMessage(messages.website)}
                          aria-label={intl.formatMessage(messages.website)}
                        >
                          <ArrowTopRightOnSquareIcon className="h-4 w-4" />
                        </a>
                      )}
                    </td>
                  </tr>
                ))}
              </DataTable>
            </div>
            {characters.length > 0 && (
              <JumpBar
                characters={characters}
                onJump={(c) => {
                  const target = items.find(
                    (r) => jumpCharacter(r.title) === c
                  );
                  if (target) {
                    rowRefs.current[target.key]?.scrollIntoView({
                      behavior: 'smooth',
                      block: 'center',
                    });
                  }
                }}
              />
            )}
          </div>
        )}
      </div>

      <form
        className="sticky bottom-0 z-[5] -mx-4 mt-4 grid gap-3 bg-gray-200 px-4 py-3 dark:bg-gray-800 md:grid-cols-[2fr_1fr_1fr_auto]"
        onSubmit={(e) => {
          e.preventDefault();
          search(query, indexerIds, categories);
        }}
      >
        <div>
          <div className="mb-1 font-bold">
            {intl.formatMessage(messages.query)}
          </div>
          <input
            type="text"
            aria-label={intl.formatMessage(messages.query)}
            value={query}
            onChange={(e) => setQuery(e.target.value)}
          />
        </div>
        <div>
          <div className="mb-1 font-bold">
            {intl.formatMessage(messages.indexers)}
          </div>
          <MultiSelect
            up
            label={intl.formatMessage(messages.indexers)}
            options={enabled.map((i) => ({ key: i.id, label: i.name }))}
            value={indexerIds}
            onChange={setIndexerIds}
          />
        </div>
        <div>
          <div className="mb-1 font-bold">
            {intl.formatMessage(messages.categories)}
          </div>
          <MultiSelect
            up
            label={intl.formatMessage(messages.categories)}
            options={categoryOptions(allCategories)}
            value={categories}
            onChange={setCategories}
          />
        </div>
        <div className="flex flex-col justify-end">
          <div className="mb-1 text-right font-bold">
            {results === null
              ? indexerIds.length
                ? intl.formatMessage(messages.searchCount, {
                    count: indexerIds.length,
                  })
                : intl.formatMessage(messages.searchAll)
              : chosen.length
                ? intl.formatMessage(messages.selectedOf, {
                    selected: chosen.length,
                    count: items.length,
                  })
                : intl.formatMessage(messages.found, { count: items.length })}
          </div>
          <div className="flex justify-end gap-2">
            {chosen.length > 0 && (
              <Button type="button" onClick={() => chosen.forEach(grab)}>
                {intl.formatMessage(messages.grabReleases)}
              </Button>
            )}
            <Button buttonType="primary" type="submit" disabled={loading}>
              {intl.formatMessage(
                loading ? messages.searching : messages.search
              )}
            </Button>
          </div>
        </div>
      </form>

      {options && (
        <TableOptionsModal
          columns={columns}
          labels={labels}
          onChange={setColumns}
          onClose={() => setOptions(false)}
        />
      )}
    </IndexersLayout>
  );
};

export default IndexersSearch;
