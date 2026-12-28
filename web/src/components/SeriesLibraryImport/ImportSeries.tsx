// Ported from Sonarr's ImportSeries page, row, defaults bar, footer and
// selection rules (GPL-3.0), https://github.com/Sonarr/Sonarr (commit
// f8e9c8e): frontend/src/AddSeries/ImportSeries/Import/.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import SelectSeries from '@app/components/SeriesLibraryImport/SelectSeries';
import type {
  ImportRow,
  ScanStatus,
  SeriesImportFolder,
  SeriesLookupResult,
  SeriesOptions,
} from '@app/components/SeriesLibraryImport/types';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import Link from 'next/link';
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { useIntl, type IntlShape } from 'react-intl';
import useSWR, { useSWRConfig } from 'swr';

const messages = defineMessages('components.SeriesLibraryImport.ImportSeries', {
  media: 'Media',
  importseries: 'Import Series',
  allimported: 'All series in {path} have been imported',
  allfolders: 'your series folders',
  loaderror: 'Unable to load root folders',
  scanning: 'Scanning {current} ({done}/{total})',
  pending: 'Pending',
  existing: 'Already in library',
  duplicate: 'Duplicate match',
  monitor: 'Monitor',
  qualityprofile: 'Quality Profile',
  seriestype: 'Series Type',
  seasontype: 'Season Type',
  airedorder: 'Aired Order',
  language: 'Metadata Language',
  seasonfolder: 'Season Folder',
  yes: 'Yes',
  no: 'No',
  standard: 'Standard',
  daily: 'Daily / Date',
  anime: 'Anime / Absolute',
  monitorall: 'All Episodes',
  monitorfuture: 'Future Episodes',
  monitormissing: 'Missing Episodes',
  monitorexisting: 'Existing Episodes',
  monitorrecent: 'Recent Episodes',
  monitorpilot: 'Pilot Episode',
  monitorfirst: 'First Season',
  monitorlast: 'Last Season',
  monitornone: 'None',
  defaults: 'Defaults',
  apply: 'Apply to Selected',
  selectall: 'Select All',
  selectrow: 'Select Row',
  selected: '{selected} of {total} selected',
  ready: '{count} ready',
  countpending: '{count} pending',
  countexisting: '{count} already in library',
  compact: 'Compact rows',
  metadatasettings: 'Metadata Settings',
  metadatadisabled:
    'Metadata settings cannot be changed once folders have been searched',
  import: 'Import {count} Series',
  search: 'Search {count} {count, plural, one {Folder} other {Folders}}',
  stop: 'Stop',
  imported: '{count} series imported. Episodes are being scanned.',
  importfailed: 'Unable to import: {error}',
});

type Eligibility = 'ready' | 'unmatched' | 'existing' | 'duplicate';

const monitorOptions = [
  ['all', 'monitorall'],
  ['future', 'monitorfuture'],
  ['missing', 'monitormissing'],
  ['existing', 'monitorexisting'],
  ['recent', 'monitorrecent'],
  ['pilot', 'monitorpilot'],
  ['firstSeason', 'monitorfirst'],
  ['lastSeason', 'monitorlast'],
  ['none', 'monitornone'],
] as const;

const languages = [
  'en',
  'da',
  'de',
  'es',
  'fi',
  'fr',
  'hi',
  'it',
  'ja',
  'ko',
  'nl',
  'no',
  'pl',
  'pt',
  'ru',
  'sv',
  'zh',
];

const storageKey = 'castrarium-import-series';

const initialOptions: SeriesOptions = {
  monitor: 'all',
  qualityProfileId: 0,
  seriesType: 'standard',
  language: 'en',
  seasonFolder: true,
};

const readStored = (): Partial<SeriesOptions & { compact: boolean }> => {
  try {
    return JSON.parse(window.localStorage.getItem(storageKey) ?? '{}');
  } catch {
    return {};
  }
};

const fieldClass =
  'h-9 w-full min-w-0 rounded-lg border border-gray-300 bg-white py-0 pl-3 pr-8 text-sm text-gray-900 disabled:opacity-60 dark:border-gray-600 dark:bg-gray-800 dark:text-gray-100';
const labelClass =
  'mb-1 block truncate text-[11px] font-medium uppercase tracking-wide text-gray-500 dark:text-gray-400';
const buttonClass =
  'h-9 whitespace-nowrap rounded-lg border border-gray-300 bg-gray-200 px-4 text-sm font-medium text-gray-800 hover:bg-gray-300 disabled:cursor-not-allowed disabled:opacity-60 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-200 dark:hover:bg-gray-600';
const primaryClass =
  'h-9 whitespace-nowrap rounded-lg border border-cyan-700 bg-cyan-700 px-4 text-sm font-medium text-white hover:bg-cyan-800';

interface OptionFieldsProps {
  intl: IntlShape;
  value: SeriesOptions;
  profiles: { id: number; name: string }[];
  disabled?: boolean;
  // Rows also choose a Season Type; the defaults bar does not.
  withSeasonType?: boolean;
  onChange: (change: Partial<SeriesOptions>) => void;
}

const OptionFields = ({
  intl,
  value,
  profiles,
  disabled,
  withSeasonType,
  onChange,
}: OptionFieldsProps) => {
  const languageNames = new Intl.DisplayNames([intl.locale], {
    type: 'language',
  });
  const field = (
    label: string,
    current: string,
    set: (v: string) => void,
    options: [string, string][]
  ) => (
    <label className="min-w-0">
      <span className={labelClass}>{label}</span>
      <select
        className={fieldClass}
        value={current}
        disabled={disabled}
        onChange={(e) => set(e.target.value)}
      >
        {options.map(([key, text]) => (
          <option key={key} value={key}>
            {text}
          </option>
        ))}
      </select>
    </label>
  );

  return (
    <>
      {field(
        intl.formatMessage(messages.monitor),
        value.monitor,
        (monitor) => onChange({ monitor }),
        monitorOptions.map(([key, message]) => [
          key,
          intl.formatMessage(messages[message]),
        ])
      )}
      {field(
        intl.formatMessage(messages.qualityprofile),
        String(value.qualityProfileId),
        (id) => onChange({ qualityProfileId: Number(id) }),
        profiles.map((p) => [String(p.id), p.name])
      )}
      {field(
        intl.formatMessage(messages.seriestype),
        value.seriesType,
        (seriesType) => onChange({ seriesType }),
        (['standard', 'daily', 'anime'] as const).map((key) => [
          key,
          intl.formatMessage(messages[key]),
        ])
      )}
      {withSeasonType &&
        field(
          intl.formatMessage(messages.seasontype),
          'official',
          () => undefined,
          [['official', intl.formatMessage(messages.airedorder)]]
        )}
      {field(
        intl.formatMessage(messages.language),
        value.language,
        (language) => onChange({ language }),
        languages.map((key) => [key, languageNames.of(key) ?? key])
      )}
      {field(
        intl.formatMessage(messages.seasonfolder),
        value.seasonFolder ? 'yes' : 'no',
        (v) => onChange({ seasonFolder: v === 'yes' }),
        [
          ['yes', intl.formatMessage(messages.yes)],
          ['no', intl.formatMessage(messages.no)],
        ]
      )}
    </>
  );
};

const ImportSeries = ({ rootFolderId }: { rootFolderId: string }) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { mutate: mutateCache } = useSWRConfig();
  const { data: folders, error } = useSWR<SeriesImportFolder[]>(
    '/api/v1/libraryimport/series/folders',
    { revalidateOnFocus: false }
  );
  const { data: profiles } = useSWR<{ id: number; name: string }[]>(
    '/api/v1/qualityprofile?type=series'
  );
  const { data: scan } = useSWR<ScanStatus>(
    '/api/v1/libraryimport/series/scan',
    { refreshInterval: (status) => (status?.running ? 1500 : 0) }
  );

  const [rows, setRows] = useState<ImportRow[]>([]);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [queue, setQueue] = useState<string[]>([]);
  const [fetching, setFetching] = useState<Set<string>>(new Set());
  const [defaults, setDefaults] = useState(initialOptions);
  const [compact, setCompact] = useState(false);
  const [isImporting, setIsImporting] = useState(false);
  // Only the latest search of a row may apply its results.
  const latest = useRef<Record<string, number>>({});

  useEffect(() => {
    const { compact: storedCompact, ...stored } = readStored();
    setDefaults((d) => ({ ...d, ...stored }));
    setCompact(!!storedCompact);
  }, []);

  const store = (options: SeriesOptions, isCompact: boolean) =>
    window.localStorage.setItem(
      storageKey,
      JSON.stringify({ ...options, compact: isCompact })
    );

  const visible = useMemo(
    () =>
      folders?.filter(
        (f) => rootFolderId === 'all' || String(f.id) === rootFolderId
      ),
    [folders, rootFolderId]
  );

  useEffect(() => {
    if (!visible || !profiles?.length) return;
    const profileId = profiles.some((p) => p.id === defaults.qualityProfileId)
      ? defaults.qualityProfileId
      : profiles[0].id;
    if (profileId !== defaults.qualityProfileId) {
      setDefaults((d) => ({ ...d, qualityProfileId: profileId }));
      return;
    }
    setRows((current) => {
      const known = new Map(current.map((row) => [row.id, row]));
      return visible.flatMap((folder) =>
        folder.unmappedFolders.map((sub) => {
          const id = `${folder.id}/${sub.relativePath}`;
          return (
            known.get(id) ?? {
              ...defaults,
              id,
              rootFolderId: folder.id,
              relativePath: sub.relativePath,
              path: sub.path,
              results: [],
              hasSearched: false,
              hasError: false,
            }
          );
        })
      );
    });
  }, [visible, profiles, defaults]);

  const update = useCallback((id: string, change: Partial<ImportRow>) => {
    setRows((current) =>
      current.map((row) => (row.id === id ? { ...row, ...change } : row))
    );
  }, []);

  // autoMatch takes the first result, as Sonarr does for a folder name; a
  // typed search only fills the list.
  const search = useCallback(
    async (row: ImportRow, term: string, autoMatch: boolean) => {
      const request = (latest.current[row.id] ?? 0) + 1;
      latest.current[row.id] = request;
      setFetching((f) => new Set(f).add(row.id));
      let change: Partial<ImportRow>;
      try {
        const { data } = await axios.get<SeriesLookupResult[]>(
          '/api/v1/libraryimport/series/lookup',
          { params: { term, language: row.language } }
        );
        change = { results: data, hasSearched: true, hasError: false };
        if (autoMatch && data[0]) change.selected = data[0];
      } catch {
        change = { results: [], hasSearched: true, hasError: true };
      }
      if (latest.current[row.id] !== request) return;
      update(row.id, change);
      setFetching((f) => {
        const next = new Set(f);
        next.delete(row.id);
        return next;
      });
    },
    [update]
  );

  // Folders are searched one at a time so the metadata source isn't flooded.
  const busy = useRef(false);
  useEffect(() => {
    if (!queue.length || busy.current) return;
    const row = rows.find((r) => r.id === queue[0]);
    const done = () => setQueue((q) => q.slice(1));
    if (!row || row.hasSearched) {
      done();
      return;
    }
    busy.current = true;
    search(row, row.relativePath, true).finally(() => {
      busy.current = false;
      done();
    });
  }, [queue, rows, search]);

  const { eligibility, duplicates } = useMemo(() => {
    const byTmdbId = new Map<number, string[]>();
    rows.forEach((row) => {
      if (!row.selected) return;
      byTmdbId.set(row.selected.tmdbId, [
        ...(byTmdbId.get(row.selected.tmdbId) ?? []),
        row.id,
      ]);
    });
    const eligibility = new Map<string, Eligibility>();
    const duplicates = new Map<string, string[]>();
    rows.forEach((row) => {
      const ids = row.selected ? byTmdbId.get(row.selected.tmdbId) : undefined;
      if (!row.selected) eligibility.set(row.id, 'unmatched');
      else if (row.selected.isExisting) eligibility.set(row.id, 'existing');
      else if (ids && ids.length > 1) {
        eligibility.set(row.id, 'duplicate');
        duplicates.set(row.id, ids);
      } else eligibility.set(row.id, 'ready');
    });
    return { eligibility, duplicates };
  }, [rows]);

  // A row is ticked when it becomes ready.
  const readyBefore = useRef(new Set<string>());
  useEffect(() => {
    const ready = new Set(
      rows.filter((r) => eligibility.get(r.id) === 'ready').map((r) => r.id)
    );
    const newlyReady = [...ready].filter((id) => !readyBefore.current.has(id));
    readyBefore.current = ready;
    if (newlyReady.length) {
      setSelectedIds((s) => new Set([...s, ...newlyReady]));
    }
  }, [rows, eligibility]);

  const importable = useMemo(() => {
    const taken = new Set<number>();
    return rows.filter((row) => {
      const status = eligibility.get(row.id);
      if (
        !row.selected ||
        !selectedIds.has(row.id) ||
        (status !== 'ready' && status !== 'duplicate') ||
        taken.has(row.selected.tmdbId)
      ) {
        return false;
      }
      taken.add(row.selected.tmdbId);
      return true;
    });
  }, [rows, selectedIds, eligibility]);

  const toggle = (id: string, checked: boolean) => {
    setSelectedIds((current) => {
      const next = new Set(current);
      // Only one of a set of duplicate matches may be chosen.
      if (checked) duplicates.get(id)?.forEach((other) => next.delete(other));
      if (checked) next.add(id);
      else next.delete(id);
      return next;
    });
  };

  const selectableCount = useMemo(() => {
    const ids = new Set<number>();
    rows.forEach((row) => {
      const status = eligibility.get(row.id);
      if (row.selected && (status === 'ready' || status === 'duplicate')) {
        ids.add(row.selected.tmdbId);
      }
    });
    return ids.size;
  }, [rows, eligibility]);

  const selectAll = (checked: boolean) => {
    const taken = new Set<number>();
    setSelectedIds(
      new Set(
        checked
          ? rows
              .filter((row) => {
                const status = eligibility.get(row.id);
                if (
                  !row.selected ||
                  (status !== 'ready' && status !== 'duplicate') ||
                  taken.has(row.selected.tmdbId)
                ) {
                  return false;
                }
                taken.add(row.selected.tmdbId);
                return true;
              })
              .map((row) => row.id)
          : []
      )
    );
  };

  const changeDefaults = (change: Partial<SeriesOptions>) => {
    const next = { ...defaults, ...change };
    setDefaults(next);
    store(next, compact);
  };

  const applyDefaults = () => {
    const ids = new Set(importable.map((r) => r.id));
    setRows((current) =>
      current.map((row) => (ids.has(row.id) ? { ...row, ...defaults } : row))
    );
  };

  const runImport = async () => {
    setIsImporting(true);
    try {
      const { data } = await axios.post<
        {
          rootFolderId: number;
          relativePath: string;
          imported: boolean;
          error?: string;
        }[]
      >('/api/v1/libraryimport/series', {
        items: importable.map((row) => ({
          rootFolderId: row.rootFolderId,
          relativePath: row.relativePath,
          tmdbId: row.selected?.tmdbId,
          qualityProfileId: row.qualityProfileId,
          monitor: row.monitor,
          seriesType: row.seriesType,
          seasonFolder: row.seasonFolder,
          language: row.language,
        })),
      });
      const imported = new Set(
        data
          .filter((r) => r.imported)
          .map((r) => `${r.rootFolderId}/${r.relativePath}`)
      );
      setRows((current) => current.filter((row) => !imported.has(row.id)));
      setSelectedIds(
        (current) => new Set([...current].filter((id) => !imported.has(id)))
      );
      if (imported.size) {
        addToast(
          intl.formatMessage(messages.imported, { count: imported.size }),
          { appearance: 'success', autoDismiss: true }
        );
      }
      const failed = data.find((r) => r.error);
      if (failed) {
        addToast(
          intl.formatMessage(messages.importfailed, {
            error: `${failed.relativePath}: ${failed.error}`,
          }),
          { appearance: 'error', autoDismiss: true }
        );
      }
      mutateCache('/api/v1/libraryimport/series/folders');
    } catch (e) {
      addToast(
        intl.formatMessage(messages.importfailed, {
          error: axios.isAxiosError(e)
            ? (e.response?.data?.message ?? e.message)
            : String(e),
        }),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setIsImporting(false);
    }
  };

  const unsearched = rows.filter((r) => !r.hasSearched);
  const existingCount = rows.filter(
    (r) => eligibility.get(r.id) === 'existing'
  ).length;
  const importableIds = new Set(importable.map((r) => r.id));
  const readyCount = rows.filter(
    (r) =>
      eligibility.get(r.id) === 'ready' ||
      (eligibility.get(r.id) === 'duplicate' && importableIds.has(r.id))
  ).length;
  const pendingCount = rows.length - readyCount - existingCount;
  const isLookingUp = queue.length > 0;
  const metadataLocked = isLookingUp || rows.some((r) => r.hasSearched);
  const allSelected =
    importable.length > 0 && importable.length === selectableCount;

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.importseries)} />
      <div className="mt-6 min-h-[60vh] text-gray-700 dark:text-gray-300">
        <div className="mb-6 text-sm">
          {intl.formatMessage(messages.media)} ·{' '}
          <Link
            href="/series/libraryimport"
            className="font-medium text-gray-900 hover:underline dark:text-white"
          >
            {intl.formatMessage(messages.importseries)}
          </Link>
        </div>

        {scan?.running && (
          <p className="mb-3 text-sm">
            {intl.formatMessage(messages.scanning, {
              current: scan.current,
              done: scan.done,
              total: scan.total,
            })}
          </p>
        )}

        {error ? (
          <p className="text-red-500">
            {intl.formatMessage(messages.loaderror)}
          </p>
        ) : !visible || !profiles ? (
          <LoadingSpinner />
        ) : !visible.some((f) => f.unmappedFolders.length) ? (
          <p className="rounded-lg border border-cyan-600/40 bg-cyan-600/10 p-3 text-sm">
            {intl.formatMessage(messages.allimported, {
              path:
                rootFolderId === 'all'
                  ? intl.formatMessage(messages.allfolders)
                  : (visible[0]?.path ?? ''),
            })}
          </p>
        ) : (
          rows.map((row) => {
            const status = eligibility.get(row.id) ?? 'unmatched';
            const isBlocked = status === 'unmatched' || status === 'existing';
            const isSelected = selectedIds.has(row.id);
            const needsAttention =
              isBlocked || (status === 'duplicate' && !isSelected);
            const isSearching =
              fetching.has(row.id) || queue.includes(row.id);
            const selector = (
              <SelectSeries
                row={row}
                isSearching={isSearching}
                onSearch={(term) => search(row, term, false)}
                onSelect={(series) =>
                  update(row.id, {
                    selected: series,
                    hasSearched: true,
                  })
                }
              />
            );

            return (
              <div
                key={row.id}
                className={`flex items-center gap-3.5 border-b border-gray-300 px-2 dark:border-gray-700 ${
                  compact ? 'min-h-[4rem] py-1' : 'min-h-[7rem] py-3'
                }`}
                // Lets the browser skip rows that are off screen.
                style={{
                  contentVisibility: 'auto',
                  containIntrinsicSize: compact ? '4rem' : '7rem',
                }}
              >
                <input
                  type="checkbox"
                  className="h-4 w-4 shrink-0 rounded disabled:opacity-40"
                  aria-label={intl.formatMessage(messages.selectrow)}
                  checked={isSelected && !isBlocked}
                  disabled={isBlocked}
                  onChange={(e) => toggle(row.id, e.target.checked)}
                />
                {!compact && (
                  <div className="relative h-[69px] w-[46px] shrink-0 overflow-hidden rounded-md">
                    {row.selected?.posterPath ? (
                      <CachedImage
                        type="tmdb"
                        src={`https://image.tmdb.org/t/p/w92${row.selected.posterPath}`}
                        alt=""
                        fill
                        style={{ objectFit: 'cover' }}
                      />
                    ) : (
                      <div className="flex h-full w-full items-center justify-center rounded-md border border-dashed border-gray-400 text-xl text-gray-400">
                        ?
                      </div>
                    )}
                  </div>
                )}
                <div className="flex min-w-0 flex-1 flex-col gap-3 xl:flex-row xl:items-center xl:justify-between">
                  <div className="min-w-0">
                    {row.selected ? (
                      selector
                    ) : (
                      <div className="truncate text-[15px] font-semibold text-gray-900 dark:text-white">
                        {row.relativePath}
                      </div>
                    )}
                    <div className="mt-0.5 truncate text-xs">
                      <span className="font-mono text-[11px]">
                        {row.selected ? row.relativePath : row.path}
                      </span>
                      {row.selected?.network && ` · ${row.selected.network}`}
                    </div>
                  </div>
                  {needsAttention ? (
                    <div className="flex items-center justify-end gap-5">
                      <span className="rounded-full bg-yellow-500/15 px-2.5 py-0.5 text-xs font-medium tracking-wide text-yellow-700 dark:text-yellow-400">
                        •{' '}
                        {intl.formatMessage(
                          status === 'existing'
                            ? messages.existing
                            : status === 'duplicate'
                              ? messages.duplicate
                              : messages.pending
                        )}
                      </span>
                      {!row.selected && selector}
                    </div>
                  ) : (
                    <div className="grid grid-cols-2 gap-2 sm:grid-cols-3 xl:w-[64%] xl:shrink-0 xl:grid-cols-6">
                      <OptionFields
                        intl={intl}
                        value={row}
                        profiles={profiles}
                        withSeasonType
                        onChange={(change) => update(row.id, change)}
                      />
                    </div>
                  )}
                </div>
              </div>
            );
          })
        )}
      </div>

      {!!rows.length && profiles && (
        <div className="sticky bottom-16 z-10 -mx-4 mt-4 border-t border-gray-300 bg-gray-200 text-gray-700 sm:bottom-0 dark:border-gray-700 dark:bg-gray-800 dark:text-gray-300">
          <div className="grid grid-cols-2 items-end gap-2 border-b border-gray-300 px-6 py-3 md:grid-cols-7 dark:border-gray-700">
            <div className="col-span-2 self-center text-[11px] font-semibold uppercase tracking-wide md:col-span-1">
              {intl.formatMessage(messages.defaults)}
            </div>
            <OptionFields
              intl={intl}
              value={defaults}
              profiles={profiles}
              onChange={changeDefaults}
            />
            <button
              type="button"
              className={buttonClass}
              disabled={!importable.length}
              onClick={applyDefaults}
            >
              {intl.formatMessage(messages.apply)}
            </button>
          </div>
          <div className="flex flex-wrap items-center gap-x-7 gap-y-3 px-6 py-3.5 text-[13px]">
            <label className="flex items-center gap-2 font-medium">
              <input
                type="checkbox"
                className="h-4 w-4 rounded"
                aria-label={intl.formatMessage(messages.selectall)}
                checked={allSelected}
                ref={(el) => {
                  if (el) {
                    el.indeterminate = !allSelected && importable.length > 0;
                  }
                }}
                onChange={(e) => selectAll(e.target.checked)}
              />
              {intl.formatMessage(messages.selected, {
                selected: importable.length,
                total: rows.length,
              })}
            </label>
            <div className="flex flex-1 gap-5">
              <span>
                <span className="mr-1.5 inline-block h-1.5 w-1.5 rounded-full bg-green-500 align-middle" />
                <strong>
                  {intl.formatMessage(messages.ready, { count: readyCount })}
                </strong>
              </span>
              {!!pendingCount && (
                <span>
                  <span className="mr-1.5 inline-block h-1.5 w-1.5 rounded-full bg-yellow-500 align-middle" />
                  {intl.formatMessage(messages.countpending, {
                    count: pendingCount,
                  })}
                </span>
              )}
              {!!existingCount && (
                <span>
                  <span className="mr-1.5 inline-block h-1.5 w-1.5 rounded-full bg-gray-400 align-middle" />
                  {intl.formatMessage(messages.countexisting, {
                    count: existingCount,
                  })}
                </span>
              )}
            </div>
            <label className="flex items-center gap-2 font-medium">
              <input
                type="checkbox"
                className="h-4 w-4 rounded"
                checked={compact}
                onChange={(e) => {
                  setCompact(e.target.checked);
                  store(defaults, e.target.checked);
                }}
              />
              {intl.formatMessage(messages.compact)}
            </label>
            <div className="flex flex-wrap gap-2">
              {metadataLocked ? (
                <button
                  type="button"
                  className={buttonClass}
                  disabled
                  title={intl.formatMessage(messages.metadatadisabled)}
                >
                  {intl.formatMessage(messages.metadatasettings)}
                </button>
              ) : (
                <Link
                  href="/settings/metadata"
                  className={`${buttonClass} flex items-center`}
                >
                  {intl.formatMessage(messages.metadatasettings)}
                </Link>
              )}
              <button
                type="button"
                className={buttonClass}
                disabled={!importable.length || isLookingUp || isImporting}
                onClick={runImport}
              >
                {intl.formatMessage(messages.import, {
                  count: importable.length,
                })}
              </button>
              {isLookingUp ? (
                <button
                  type="button"
                  className={primaryClass}
                  onClick={() => setQueue([])}
                >
                  {intl.formatMessage(messages.stop)}
                </button>
              ) : (
                !!unsearched.length && (
                  <button
                    type="button"
                    className={primaryClass}
                    onClick={() => setQueue(unsearched.map((r) => r.id))}
                  >
                    {intl.formatMessage(messages.search, {
                      count: unsearched.length,
                    })}
                  </button>
                )
              )}
            </div>
          </div>
        </div>
      )}
    </>
  );
};

export default ImportSeries;
