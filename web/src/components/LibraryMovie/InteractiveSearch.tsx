// Ported from Radarr's InteractiveSearch.tsx, InteractiveSearchRow.tsx,
// Peers.tsx, releaseActions.js and OverrideMatch/OverrideMatchModalContent.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import movieMessages from '@app/components/MovieLibrary/messages';
import type { FilterRule, Movie } from '@app/components/MovieLibrary/types';
import { matches, OPERATORS } from '@app/components/MovieLibrary/utils';
import type { FieldType } from '@app/components/MovieLibrary/utils';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { formatBytes } from '@app/components/SeriesLibrary/utils';
import {
  ArrowDownTrayIcon,
  ClockIcon,
  ExclamationTriangleIcon,
  FlagIcon,
  NoSymbolIcon,
  WrenchScrewdriverIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { row, table } from './Dialogs';
import {
  Field,
  inputClass,
  LanguagesField,
  LanguagesLabel,
  QualityFields,
  QualityLabel,
} from './FileFields';
import { formatAge } from './fileUtils';
import messages from './messages';
import type { FileOptions, MovieDetail, Release } from './types';

interface Grabbing {
  busy?: boolean;
  grabbed?: boolean;
  error?: string;
}

interface Override {
  movieId: number;
  quality: string;
  proper: boolean;
  real: boolean;
  languages: number[];
}

const releaseKey = (r: Release) => `${r.indexerId}-${r.guid}`;

type SortKey =
  | 'protocol'
  | 'age'
  | 'title'
  | 'indexer'
  | 'history'
  | 'size'
  | 'peers'
  | 'languages'
  | 'qualityWeight'
  | 'indexerFlags'
  | 'rejections'
  | 'releaseWeight';

// As releaseActions.js sorts them.
const sortValue = (r: Release, key: SortKey): string | number => {
  switch (key) {
    case 'age':
      return r.ageMinutes ?? 0;
    case 'history':
      return r.history ? (r.history.failed ? 1 : 0) : 2;
    case 'peers':
      return (r.seeders ?? 0) * 1000000 + (r.leechers ?? 0);
    case 'languages':
      return r.languages.length > 1 ? 10000 : (r.languages[0]?.id ?? 0);
    case 'indexerFlags':
      return r.releaseWeight + (r.indexerFlags.length ? 0 : 1000000);
    case 'rejections':
      return r.releaseWeight + (r.rejections.length ? 1000000 : 0);
    default:
      return r[key];
  }
};

const columns: {
  key: SortKey;
  label?: keyof typeof messages;
  icon?: typeof FlagIcon;
  title?: keyof typeof messages;
}[] = [
  { key: 'protocol', label: 'source' },
  { key: 'age', label: 'age' },
  { key: 'title', label: 'releasetitle' },
  { key: 'indexer', label: 'indexer' },
  { key: 'history', label: 'history' },
  { key: 'size', label: 'size' },
  { key: 'peers', label: 'peers' },
  { key: 'languages', label: 'language' },
  { key: 'qualityWeight', label: 'quality' },
  { key: 'indexerFlags', icon: FlagIcon, title: 'indexerflags' },
  { key: 'rejections', icon: ExclamationTriangleIcon, title: 'rejections' },
  { key: 'releaseWeight', icon: ArrowDownTrayIcon, title: 'releaseorder' },
];

// The filter builder of Radarr's release filters.
const filterFields: [string, keyof typeof messages, FieldType][] = [
  ['title', 'releasetitle', 'string'],
  ['age', 'age', 'number'],
  ['protocol', 'protocol', 'exact'],
  ['indexer', 'indexer', 'exact'],
  ['size', 'sizegib', 'number'],
  ['seeders', 'seeders', 'number'],
  ['peers', 'peers', 'number'],
  ['quality', 'quality', 'exact'],
  ['languages', 'languages', 'array'],
  ['rejectionCount', 'rejectioncount', 'number'],
];

const filterValue = (r: Release, field: string) => {
  switch (field) {
    case 'age':
      return Math.floor((r.ageMinutes ?? 0) / 1440);
    case 'size':
      return r.size / 1024 ** 3;
    case 'seeders':
      return r.seeders ?? 0;
    case 'peers':
      return (r.seeders ?? 0) + (r.leechers ?? 0);
    case 'languages':
      return r.languages.map((l) => l.name);
    case 'rejectionCount':
      return r.rejections.length;
    default:
      return String(r[field as 'title' | 'protocol' | 'indexer' | 'quality']);
  }
};

interface ReleaseFilter {
  label: string;
  rules: FilterRule[];
}

const storageKey = 'releases.filters';

const storedFilters = (): {
  selected: string;
  filters: ReleaseFilter[];
} => {
  try {
    const stored = JSON.parse(localStorage.getItem(storageKey) ?? '');
    if (Array.isArray(stored.filters)) return stored;
  } catch {
    // Nothing stored yet.
  }
  return { selected: '', filters: [] };
};

const FilterDialog = ({
  filter,
  onSave,
  onRemove,
  onClose,
}: {
  filter?: ReleaseFilter;
  onSave: (filter: ReleaseFilter) => void;
  onRemove: () => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const tm = (m: string) =>
    intl.formatMessage(movieMessages[m as keyof typeof movieMessages]);
  const [label, setLabel] = useState(filter?.label ?? '');
  const [rules, setRules] = useState<FilterRule[]>(
    filter?.rules ?? [{ field: 'title', op: 'contains', value: '' }]
  );
  const typeOf = (field: string) =>
    filterFields.find(([f]) => f === field)?.[2] ?? 'string';
  const setRule = (i: number, patch: Partial<FilterRule>) =>
    setRules(rules.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  return (
    <Dialog
      title={tm('addcustomfilter')}
      onCancel={onClose}
      cancelText={tm('cancel')}
      okText={tm('save')}
      okDisabled={!label.trim() || !rules.length}
      backgroundClickable={false}
      onOk={() => onSave({ label: label.trim(), rules })}
      {...(filter
        ? {
            onTertiary: onRemove,
            tertiaryText: tm('remove'),
            tertiaryButtonType: 'danger' as const,
          }
        : {})}
    >
      <Field title={tm('label')}>
        <input
          type="text"
          aria-label={tm('label')}
          className={inputClass}
          value={label}
          onChange={(e) => setLabel(e.target.value)}
        />
      </Field>
      {rules.map((rule, i) => (
        <div key={i} className="mb-2 flex gap-2">
          <select
            aria-label={tm('filter')}
            className={inputClass}
            value={rule.field}
            onChange={(e) =>
              setRule(i, {
                field: e.target.value,
                op: OPERATORS[typeOf(e.target.value)][0],
                value: '',
              })
            }
          >
            {filterFields.map(([field, message]) => (
              <option key={field} value={field}>
                {t(message)}
              </option>
            ))}
          </select>
          <select
            className={inputClass}
            value={rule.op}
            onChange={(e) => setRule(i, { op: e.target.value })}
          >
            {OPERATORS[typeOf(rule.field)].map((op) => (
              <option key={op} value={op}>
                {tm(op)}
              </option>
            ))}
          </select>
          <input
            aria-label={t('filtervalue')}
            className={inputClass}
            type={typeOf(rule.field) === 'number' ? 'number' : 'text'}
            value={rule.value}
            onChange={(e) => setRule(i, { value: e.target.value })}
          />
          <button
            type="button"
            title={tm('remove')}
            onClick={() => setRules(rules.filter((_, j) => j !== i))}
          >
            ×
          </button>
        </div>
      ))}
      <button
        type="button"
        className="text-sm text-indigo-500"
        onClick={() =>
          setRules([...rules, { field: 'title', op: 'contains', value: '' }])
        }
      >
        +
      </button>
    </Dialog>
  );
};

const OverrideDialog = ({
  movie,
  release,
  grabbing,
  onGrab,
  onClose,
}: {
  movie: MovieDetail;
  release: Release;
  grabbing: Grabbing;
  onGrab: (override: Override) => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { data: options } = useSWR<FileOptions>('/api/v1/movies/fileoptions');
  const { data: library } = useSWR<Movie[]>('/api/v1/movies');
  const [value, setValue] = useState<Override>({
    movieId: release.downloadAllowed ? movie.id : 0,
    quality: release.quality,
    proper: release.proper,
    real: release.real,
    languages: release.languages.map((l) => l.id),
  });
  const [error, setError] = useState('');

  const grab = () => {
    const problem = !value.movieId
      ? 'overridenomovie'
      : !value.languages.length
        ? 'overridenolanguage'
        : undefined;
    setError(problem ? t(problem) : '');
    if (!problem) onGrab(value);
  };

  return (
    <Dialog
      title={intl.formatMessage(messages.overridetitle, {
        title: release.title,
      })}
      onCancel={onClose}
      cancelText={intl.formatMessage(movieMessages.cancel)}
      okText={t('grabrelease')}
      okButtonType="success"
      okDisabled={grabbing.busy}
      backgroundClickable={false}
      onOk={grab}
    >
      <Field title={t('movie')}>
        <select
          aria-label={t('movie')}
          className={inputClass}
          value={value.movieId}
          onChange={(e) =>
            setValue({ ...value, movieId: Number(e.target.value) })
          }
        >
          <option value={0}>{t('select')}</option>
          {library?.map((m) => (
            <option key={m.id} value={m.id}>
              {m.title}
              {m.year ? ` (${m.year})` : ''}
              {(m.version ?? 1) > 1 ? ` v${m.version}` : ''}
            </option>
          ))}
        </select>
      </Field>
      {options && (
        <>
          <QualityFields
            value={value}
            options={options}
            onChange={(q) => setValue({ ...value, ...q })}
          />
          <LanguagesField
            value={value.languages}
            options={options}
            onChange={(languages) => setValue({ ...value, languages })}
          />
        </>
      )}
      {(error || grabbing.error) && (
        <p role="alert" className="text-sm text-red-500">
          {error || grabbing.error}
        </p>
      )}
    </Dialog>
  );
};

const peerKind = (seeders = 0) =>
  seeders > 50
    ? 'border-indigo-500'
    : seeders > 10
      ? 'border-blue-400'
      : seeders > 0
        ? 'border-yellow-500'
        : 'border-red-500';

const Popover = ({
  icon: Icon,
  title,
  items,
  className,
}: {
  icon: typeof FlagIcon;
  title: string;
  items: string[];
  className?: string;
}) => (
  <span className="group relative" tabIndex={0} aria-label={title}>
    <Icon className={`h-4 w-4 ${className ?? ''}`} />
    <span className="absolute right-full top-0 z-20 hidden w-72 rounded bg-gray-900 p-2 text-left text-sm text-white group-focus-within:block group-hover:block">
      <span className="block font-semibold">{title}</span>
      <ul>
        {items.map((item) => (
          <li key={item}>{item}</li>
        ))}
      </ul>
    </span>
  </span>
);

export const InteractiveSearchDialog = ({
  movie,
  onClose,
  onGrabbed,
}: {
  movie: MovieDetail;
  onClose: () => void;
  onGrabbed: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const tm = (m: keyof typeof movieMessages) =>
    intl.formatMessage(movieMessages[m]);
  const { data, error } = useSWR<{
    releases: Release[];
    errors: { indexerName: string; error: string }[];
  }>(`/api/v1/movies/${movie.id}/releases`, {
    revalidateOnFocus: false,
    revalidateOnReconnect: false,
    // Radarr searches again each time the dialog is opened.
    revalidateOnMount: true,
    shouldRetryOnError: false,
  });
  const [sort, setSort] = useState<{ key: SortKey; descending: boolean }>({
    key: 'releaseWeight',
    descending: false,
  });
  const [filters, setFilters] = useState(storedFilters);
  const [editing, setEditing] = useState<{ filter?: ReleaseFilter }>();
  const [grabbing, setGrabbing] = useState<Record<string, Grabbing>>({});
  const [confirm, setConfirm] = useState<Release>();
  const [override, setOverride] = useState<Release>();

  useEffect(() => {
    localStorage.setItem(storageKey, JSON.stringify(filters));
  }, [filters]);

  const grab = async (release: Release, changes?: Override) => {
    const key = releaseKey(release);
    const set = (state: Grabbing) =>
      setGrabbing((current) => ({ ...current, [key]: state }));
    set({ busy: true });
    try {
      await axios.post(`/api/v1/movies/${movie.id}/releases`, {
        guid: release.guid,
        indexerId: release.indexerId,
        override: changes,
      });
      set({ grabbed: true });
      setOverride(undefined);
      onGrabbed();
    } catch (e) {
      set({
        error:
          (axios.isAxiosError(e) && e.response?.data?.message) ||
          t('grabfailed'),
      });
    }
  };

  const selected = filters.filters.find((f) => f.label === filters.selected);
  const all = data?.releases ?? [];
  const releases = all
    .filter(
      (r) =>
        !selected ||
        selected.rules.every((rule) =>
          matches(
            filterValue(r, rule.field),
            rule,
            filterFields.find(([f]) => f === rule.field)?.[2] ?? 'string'
          )
        )
    )
    .sort((a, b) => {
      const x = sortValue(a, sort.key);
      const y = sortValue(b, sort.key);
      const order =
        typeof x === 'number' && typeof y === 'number'
          ? x - y
          : String(x).localeCompare(String(y));
      return sort.descending ? -order : order;
    });

  return (
    <Dialog
      title={`${t('interactivesearch')} - ${movie.title}${movie.year ? ` (${movie.year})` : ''}`}
      onCancel={onClose}
      cancelText={tm('close')}
      backgroundClickable={false}
      dialogClass="!max-w-7xl"
    >
      <div className="mb-2 flex justify-end gap-2 text-sm">
        <select
          aria-label={tm('filter')}
          className={`${inputClass} !w-auto`}
          value={selected?.label ?? ''}
          onChange={(e) =>
            setFilters({ ...filters, selected: e.target.value })
          }
        >
          <option value="">{tm('all')}</option>
          {filters.filters.map((f) => (
            <option key={f.label} value={f.label}>
              {f.label}
            </option>
          ))}
        </select>
        <button
          type="button"
          className="text-indigo-500"
          onClick={() => setEditing({ filter: selected })}
        >
          {t('customfilter')}
        </button>
      </div>

      {data?.errors.map((e) => (
        <p key={e.indexerName} className="text-sm text-yellow-500">
          {intl.formatMessage(messages.indexerfailed, {
            indexer: e.indexerName,
            error: e.error,
          })}
        </p>
      ))}

      {error ? (
        <p className="text-red-500">{t('searchfailed')}</p>
      ) : !data ? (
        <p role="status">{t('searching')}</p>
      ) : !all.length ? (
        <p>{t('noresults')}</p>
      ) : !releases.length ? (
        <p className="text-yellow-500">{t('allfiltered')}</p>
      ) : (
        <div className="max-h-[60vh] overflow-auto">
          <table className={table}>
            <thead>
              <tr className={row}>
                {columns.map(({ key, label, icon: Icon, title }) => (
                  <th
                    key={key}
                    className="p-2"
                    aria-sort={
                      sort.key === key
                        ? sort.descending
                          ? 'descending'
                          : 'ascending'
                        : undefined
                    }
                  >
                    <button
                      type="button"
                      className="flex items-center gap-1 font-semibold"
                      title={title && t(title)}
                      onClick={() =>
                        setSort({
                          key,
                          descending: sort.key === key && !sort.descending,
                        })
                      }
                    >
                      {Icon ? <Icon className="h-4 w-4" /> : t(label!)}
                      {sort.key === key && (sort.descending ? '▼' : '▲')}
                    </button>
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {releases.map((r) => {
                const state = grabbing[releaseKey(r)] ?? {};
                const blocklisted = r.rejections.some((x) =>
                  x.toLowerCase().includes('blocklisted')
                );
                return (
                  <tr key={releaseKey(r)} className={row}>
                    <td className="p-2">
                      <span className="rounded border border-gray-400 px-1 text-xs uppercase">
                        {r.protocol === 'usenet' ? 'nzb' : r.protocol}
                      </span>
                    </td>
                    <td
                      className="whitespace-nowrap p-2"
                      title={
                        r.publishDate &&
                        new Date(r.publishDate).toLocaleString()
                      }
                    >
                      {formatAge(intl, r.ageMinutes)}
                    </td>
                    <td className="min-w-[16rem] break-all p-2">
                      {r.infoUrl ? (
                        <a
                          href={r.infoUrl}
                          target="_blank"
                          rel="noreferrer"
                          className="hover:text-indigo-400"
                        >
                          {r.title}
                        </a>
                      ) : (
                        r.title
                      )}
                    </td>
                    <td className="p-2">{r.indexer}</td>
                    <td className="p-2">
                      <span className="flex gap-1">
                        {r.history && (
                          <ClockIcon
                            className={`h-4 w-4 ${r.history.failed ? 'text-red-500' : ''}`}
                            title={intl.formatMessage(
                              r.history.failed
                                ? messages.failedat
                                : messages.grabbedat,
                              {
                                date: new Date(
                                  r.history.failed ?? r.history.grabbed
                                ).toLocaleString(),
                              }
                            )}
                          />
                        )}
                        {blocklisted && (
                          <NoSymbolIcon
                            className="h-4 w-4 text-red-500"
                            title={t('blocklisted')}
                          />
                        )}
                      </span>
                    </td>
                    <td className="whitespace-nowrap p-2">
                      {formatBytes(r.size)}
                    </td>
                    <td className="whitespace-nowrap p-2">
                      {r.protocol === 'torrent' && (
                        <span
                          className={`rounded border px-1 ${peerKind(r.seeders)}`}
                          title={`${intl.formatMessage(messages.seedercount, { count: r.seeders ?? -1 })}, ${intl.formatMessage(messages.leechercount, { count: r.leechers ?? -1 })}`}
                        >
                          {r.seeders ?? '-'} / {r.leechers ?? '-'}
                        </span>
                      )}
                    </td>
                    <td className="p-2">
                      <LanguagesLabel languages={r.languages} />
                    </td>
                    <td className="p-2">
                      <QualityLabel
                        quality={r.quality}
                        proper={r.proper}
                        real={r.real}
                      />
                    </td>
                    <td className="p-2">
                      {!!r.indexerFlags.length && (
                        <Popover
                          icon={FlagIcon}
                          title={t('indexerflags')}
                          items={r.indexerFlags}
                        />
                      )}
                    </td>
                    <td className="p-2">
                      {!!r.rejections.length && (
                        <Popover
                          icon={ExclamationTriangleIcon}
                          title={t('releaserejected')}
                          items={r.rejections}
                          className="text-red-500"
                        />
                      )}
                    </td>
                    <td className="whitespace-nowrap p-2">
                      <button
                        type="button"
                        className={`mr-2 ${state.grabbed ? 'text-green-500' : state.error ? 'text-red-500' : ''}`}
                        title={
                          state.grabbed
                            ? t('addedtoqueue')
                            : (state.error ?? t('addtoqueue'))
                        }
                        disabled={state.busy}
                        onClick={() =>
                          r.downloadAllowed ? grab(r) : setConfirm(r)
                        }
                      >
                        <ArrowDownTrayIcon
                          className={`h-5 w-5 ${state.busy ? 'animate-pulse' : ''}`}
                        />
                      </button>
                      <button
                        type="button"
                        title={t('overrideadd')}
                        onClick={() => setOverride(r)}
                      >
                        <WrenchScrewdriverIcon className="h-4 w-4" />
                      </button>
                      {state.error && (
                        <span role="alert" className="sr-only">
                          {state.error}
                        </span>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {!!releases.length && releases.length !== all.length && (
        <p className="mt-2 text-sm">{t('somefiltered')}</p>
      )}

      {editing && (
        <FilterDialog
          filter={editing.filter}
          onClose={() => setEditing(undefined)}
          onSave={(filter) => {
            setFilters({
              selected: filter.label,
              filters: [
                ...filters.filters.filter(
                  (f) =>
                    f.label !== filter.label &&
                    f.label !== editing.filter?.label
                ),
                filter,
              ],
            });
            setEditing(undefined);
          }}
          onRemove={() => {
            setFilters({
              selected: '',
              filters: filters.filters.filter(
                (f) => f.label !== editing.filter?.label
              ),
            });
            setEditing(undefined);
          }}
        />
      )}
      {confirm && (
        <Dialog
          title={t('grabrelease')}
          onCancel={() => setConfirm(undefined)}
          cancelText={tm('cancel')}
          okText={t('grab')}
          okButtonType="warning"
          backgroundClickable={false}
          onOk={() => {
            setConfirm(undefined);
            grab(confirm);
          }}
        >
          <p>
            {intl.formatMessage(messages.grabunknown, {
              title: confirm.title,
            })}
          </p>
        </Dialog>
      )}
      {override && (
        <OverrideDialog
          movie={movie}
          release={override}
          grabbing={grabbing[releaseKey(override)] ?? {}}
          onGrab={(changes) => grab(override, changes)}
          onClose={() => setOverride(undefined)}
        />
      )}
    </Dialog>
  );
};
