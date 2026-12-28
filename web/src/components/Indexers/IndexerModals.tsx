// Prowlarr's Add Indexer, Add/Edit Indexer, Indexer Info and delete dialogs.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import { InteractiveLoginModal } from '@app/components/Indexers/InteractiveLoginModal';
import type {
  CatalogEntry,
  Category,
  HistoryResponse,
  Indexer,
  Protocol,
  Sort,
} from '@app/components/Indexers/shared';
import {
  compare,
  errorText,
  feedUrl,
  flattenCategories,
  formatDateTime,
  indexerBody,
  useCategories,
} from '@app/components/Indexers/shared';
import {
  cellClass,
  DataTable,
  FormRow,
  Label,
  linkClass,
  MultiSelect,
  PModal,
  PrivacyLabel,
  ProtocolLabel,
  rowClass,
  SortHeader,
} from '@app/components/Indexers/ui';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Tab, TabGroup, TabList, TabPanel, TabPanels } from '@headlessui/react';
import {
  ArrowPathIcon,
  CheckIcon,
  Cog6ToothIcon,
  XMarkIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { useSWRConfig } from 'swr';

const messages = defineMessages('components.Indexers.IndexerModals', {
  addIndexer: 'Add Indexer',
  addIndexerImplementation: 'Add Indexer - {name}',
  editIndexerImplementation: 'Edit Indexer - {name}',
  filterPlaceholder: 'Search indexers',
  protocol: 'Protocol',
  language: 'Language',
  privacy: 'Privacy',
  categories: 'Categories',
  name: 'Name',
  description: 'Description',
  public: 'Public',
  semiPrivate: 'Semi-Private',
  private: 'Private',
  supports:
    "Castrarium supports many indexers in addition to any indexer that uses the Torznab/Newznab standard using 'Generic Torznab' (for torrents) or 'Generic Newznab' (for usenet).",
  available: '{count} indexers available',
  noneFound: 'No indexers found',
  loadFailed: 'Unable to load indexers',
  enable: 'Enable',
  url: 'URL',
  baseUrl: 'Base Url',
  apiPath: 'API Path',
  apiKey: 'API Key',
  useCfsolver: 'Cloudflare bypass',
  useCfsolverHelp:
    'Enable if this site shows a Cloudflare challenge page instead of results.',
  solveInteractively: 'Solve Login Interactively',
  solveInteractivelyHelp:
    'Opens a remote-controlled browser so you can sign in and solve a CAPTCHA by hand, then captures the resulting session cookie for you.',
  tags: 'Tags',
  tagsHelp: 'Comma-separated tags for this indexer',
  priority: 'Indexer Priority',
  priorityHelp:
    'Indexer Priority from 1 (Highest) to 50 (Lowest). Default: 25.',
  seedRatio: 'Seed Ratio',
  seedRatioHelp:
    "Overrides qbittorrent's default seed ratio limit for a release grabbed from this indexer.",
  seedTime: 'Seed Time',
  seedTimeHelp:
    "Minutes. Overrides qbittorrent's default seeding time limit for a release grabbed from this indexer.",
  seedNoOverride: 'qbittorrent default',
  minimumSeeders: 'Minimum Seeders',
  minimumSeedersHelp:
    'Never automatically grab a release from this indexer with fewer seeders than this.',
  minimumSeedersDefault: 'Project default (5)',
  advanced: 'Show advanced settings',
  test: 'Test',
  testSuccess: 'Indexer test succeeded.',
  testFailure: 'Indexer test failed: {error}',
  save: 'Save',
  saveAnyway: 'Save Anyway',
  saveFailure: 'Unable to save the indexer: {error}',
  nameRequired: 'A name is required',
  urlRequired: 'A URL is required',
  close: 'Close',
  edit: 'Edit',
  clone: 'Clone',
  delete: 'Delete',
  deleteIndexer: 'Delete Indexer',
  deleteConfirm: "Are you sure you want to delete the indexer '{name}'?",
  deleteFailure: 'Unable to delete the indexer.',
  details: 'Details',
  history: 'History',
  indexerDetails: 'Indexer Details',
  id: 'Id',
  encoding: 'Encoding',
  indexerSite: 'Indexer Site',
  torznabUrl: 'Torznab Url',
  newznabUrl: 'Newznab Url',
  searchCapabilities: 'Search Capabilities',
  rawSearch: 'Raw Search Supported',
  searchTypes: 'Search Types',
  tvSearchTypes: 'TV Search Types',
  movieSearchTypes: 'Movie Search Types',
  bookSearchTypes: 'Book Search Types',
  musicSearchTypes: 'Music Search Types',
  notSupported: 'Not Supported',
  no: 'No',
  indexerCategories: 'Indexer Categories',
  noCategories: 'No Indexer Categories',
  noHistory: 'No history found',
  query: 'Query',
  grab: 'Grab',
  date: 'Date',
  source: 'Source',
  bulkAdd: 'Test & Add All Public Indexers',
  bulkAddHelp:
    'Tests every public indexer not already added, with Cloudflare bypass on, and adds whichever ones pass.',
  bulkAddProgress: 'Testing {done} of {total}…',
  bulkAddNone: 'Every public indexer is already added.',
  bulkAddAllPassed: 'Added {added} indexer(s).',
  bulkAddDone: 'Added {added} indexer(s), {failed} failed.',
  bulkAddFailedReason: '{name}: {error}',
});

export const useIndexerRefresh = () => {
  const { mutate } = useSWRConfig();
  return () => mutate('/api/v1/indexer');
};

export const categoryOptions = (categories: Category[]) =>
  categories.flatMap((c) => [
    { key: c.id, label: c.name },
    ...(c.subCategories ?? []).map((s) => ({
      key: s.id,
      label: s.name,
      child: true,
    })),
  ]);

type BulkAddResult = {
  catalogId: string;
  name: string;
  added: boolean;
  error?: string;
};

type BulkAddProgress = {
  total: number;
  done: number;
  finished: boolean;
  results: BulkAddResult[];
};

export const AddIndexerModal = ({ onClose }: { onClose: () => void }) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const refresh = useIndexerRefresh();
  const { data, error } = useSWR<CatalogEntry[]>('/api/v1/indexer/catalog');
  const { data: indexers } = useSWR<Indexer[]>('/api/v1/indexer');
  const [filter, setFilter] = useState('');
  const [protocols, setProtocols] = useState<(string | number)[]>([]);
  const [languages, setLanguages] = useState<(string | number)[]>([]);
  const [privacies, setPrivacies] = useState<(string | number)[]>([]);
  const [categories, setCategories] = useState<(string | number)[]>([]);
  const [sort, setSort] = useState<Sort>({ key: 'name', ascending: true });
  const [picked, setPicked] = useState<CatalogEntry | null>(null);
  // A catalog entry already added as an indexer (matched on
  // settings.catalogId) is dropped from the picker (#463) -- except
  // kind: 'generic' (Generic Torznab/Newznab), which stays addable more
  // than once, same as Prowlarr's own always-available generic entries.
  const addedCatalogIds = useMemo(
    () =>
      new Set(
        (indexers ?? [])
          .map((ix) => ix.settings?.catalogId)
          .filter((id): id is string => !!id)
      ),
    [indexers]
  );
  const catalog = useMemo(
    () =>
      (data ?? []).filter(
        (e) => e.kind === 'generic' || !addedCatalogIds.has(e.id)
      ),
    [data, addedCatalogIds]
  );

  // #465: test every public indexer not yet added (Cloudflare bypass on)
  // and add whichever ones pass. Runs as a background job on the server
  // (a single test can take up to ~55s), polled here for progress.
  const [bulkAdding, setBulkAdding] = useState(false);
  const [bulkProgress, setBulkProgress] = useState<BulkAddProgress | null>(
    null
  );
  const bulkStopped = useRef(false);
  useEffect(() => () => {
    bulkStopped.current = true;
  }, []);
  const pollBulkAdd = (jobId: string) => {
    const tick = async () => {
      if (bulkStopped.current) {
        return;
      }
      try {
        const { data: progress } = await axios.get<BulkAddProgress>(
          `/api/v1/indexer/bulk-add/${jobId}`
        );
        if (bulkStopped.current) {
          return;
        }
        setBulkProgress(progress);
        if (progress.finished) {
          setBulkAdding(false);
          const added = progress.results.filter((r) => r.added).length;
          const failed = progress.results.length - added;
          addToast(
            failed
              ? intl.formatMessage(messages.bulkAddDone, { added, failed })
              : intl.formatMessage(messages.bulkAddAllPassed, { added }),
            { appearance: failed ? 'info' : 'success', autoDismiss: true }
          );
          refresh();
          return;
        }
      } catch (e) {
        if (bulkStopped.current) {
          return;
        }
        setBulkAdding(false);
        addToast(errorText(e), { appearance: 'error', autoDismiss: true });
        return;
      }
      setTimeout(tick, 1500);
    };
    tick();
  };
  const startBulkAdd = async () => {
    setBulkAdding(true);
    setBulkProgress(null);
    try {
      const { data: started } = await axios.post<{
        jobId: string;
        total: number;
      }>('/api/v1/indexer/bulk-add/start');
      if (!started.total) {
        setBulkAdding(false);
        addToast(intl.formatMessage(messages.bulkAddNone), {
          appearance: 'info',
          autoDismiss: true,
        });
        return;
      }
      setBulkProgress({
        total: started.total,
        done: 0,
        finished: false,
        results: [],
      });
      pollBulkAdd(started.jobId);
    } catch (e) {
      setBulkAdding(false);
      addToast(errorText(e), { appearance: 'error', autoDismiss: true });
    }
  };

  const unique = (values: string[]) =>
    Array.from(new Set(values.filter(Boolean))).sort();
  const needle = filter.trim().toLowerCase();
  const shown = catalog
    .filter(
      (e) =>
        (!needle ||
          e.name.toLowerCase().includes(needle) ||
          e.description.toLowerCase().includes(needle)) &&
        (!protocols.length || protocols.includes(e.protocol)) &&
        (!languages.length || languages.includes(e.language)) &&
        (!privacies.length || privacies.includes(e.privacy)) &&
        categories.every((c) => e.categories.includes(c as string))
    )
    .sort((a, b) => {
      const key = sort.key as 'name' | 'protocol' | 'language' | 'privacy';
      return compare(a[key], b[key]) * (sort.ascending ? 1 : -1);
    });
  const onSort = (key: string) =>
    setSort({ key, ascending: sort.key === key ? !sort.ascending : true });
  const header = (name: string, label: string) => (
    <SortHeader name={name} sort={sort} onSort={onSort}>
      {label}
    </SortHeader>
  );

  return (
    <PModal
      wide
      title={intl.formatMessage(messages.addIndexer)}
      onClose={onClose}
      footerLeft={
        data && (
          <span>
            {intl.formatMessage(messages.available, { count: shown.length })}
          </span>
        )
      }
      footer={
        <Button onClick={onClose}>{intl.formatMessage(messages.close)}</Button>
      }
    >
      <input
        type="text"
        autoFocus
        className="mb-3 w-full"
        placeholder={intl.formatMessage(messages.filterPlaceholder)}
        value={filter}
        onChange={(e) => setFilter(e.target.value)}
      />
      <div className="mb-3 grid grid-cols-2 gap-3 md:grid-cols-4">
        {[
          {
            label: intl.formatMessage(messages.protocol),
            value: protocols,
            set: setProtocols,
            options: [
              { key: 'torrent', label: 'torrent' },
              { key: 'usenet', label: 'nzb' },
            ],
          },
          {
            label: intl.formatMessage(messages.language),
            value: languages,
            set: setLanguages,
            options: unique(catalog.map((e) => e.language)).map((l) => ({
              key: l,
              label: l,
            })),
          },
          {
            label: intl.formatMessage(messages.privacy),
            value: privacies,
            set: setPrivacies,
            options: [
              { key: 'private', label: intl.formatMessage(messages.private) },
              {
                key: 'semi-private',
                label: intl.formatMessage(messages.semiPrivate),
              },
              { key: 'public', label: intl.formatMessage(messages.public) },
            ],
          },
          {
            label: intl.formatMessage(messages.categories),
            value: categories,
            set: setCategories,
            options: unique(catalog.flatMap((e) => e.categories)).map((c) => ({
              key: c,
              label: c,
            })),
          },
        ].map((f) => (
          <div key={f.label}>
            <div className="mb-1 font-semibold">{f.label}</div>
            <MultiSelect
              label={f.label}
              options={f.options}
              value={f.value}
              onChange={f.set}
            />
          </div>
        ))}
      </div>
      <div className="mb-3 rounded-md border border-cyan-500/50 bg-cyan-500/10 p-3">
        {intl.formatMessage(messages.supports)}
      </div>
      <div className="mb-3 flex items-center gap-3">
        <Button
          onClick={startBulkAdd}
          disabled={bulkAdding || !data}
          title={intl.formatMessage(messages.bulkAddHelp)}
        >
          {bulkAdding && (
            <ArrowPathIcon className="mr-2 h-4 w-4 animate-spin" />
          )}
          {intl.formatMessage(messages.bulkAdd)}
        </Button>
        {bulkProgress && !bulkProgress.finished && (
          <span>
            {intl.formatMessage(messages.bulkAddProgress, {
              done: bulkProgress.done,
              total: bulkProgress.total,
            })}
          </span>
        )}
      </div>
      {bulkProgress?.finished && bulkProgress.results.some((r) => !r.added) && (
        <div className="mb-3 rounded-md border border-yellow-500/50 bg-yellow-500/10 p-3">
          {bulkProgress.results
            .filter((r) => !r.added)
            .map((r) => (
              <div key={r.catalogId}>
                {intl.formatMessage(messages.bulkAddFailedReason, {
                  name: r.name,
                  error: r.error,
                })}
              </div>
            ))}
        </div>
      )}
      {!data && !error && <LoadingSpinner />}
      {error && (
        <p className="text-red-500">
          {intl.formatMessage(messages.loadFailed)}
        </p>
      )}
      {data && (
        <DataTable
          head={
            <>
              {header('protocol', intl.formatMessage(messages.protocol))}
              {header('name', intl.formatMessage(messages.name))}
              {header('language', intl.formatMessage(messages.language))}
              <SortHeader>
                {intl.formatMessage(messages.description)}
              </SortHeader>
              {header('privacy', intl.formatMessage(messages.privacy))}
              <SortHeader>
                {intl.formatMessage(messages.categories)}
              </SortHeader>
            </>
          }
        >
          {shown.map((entry) => (
            <tr
              key={entry.id}
              className={`${rowClass} cursor-pointer`}
              onClick={() => setPicked(entry)}
            >
              <td className={cellClass}>
                <ProtocolLabel protocol={entry.protocol} />
              </td>
              <td className={`${cellClass} whitespace-nowrap`}>
                <button type="button" className={linkClass}>
                  {entry.name}
                </button>
              </td>
              <td className={cellClass}>{entry.language}</td>
              <td className={cellClass}>{entry.description}</td>
              <td className={cellClass}>
                {entry.privacy && <PrivacyLabel privacy={entry.privacy} />}
              </td>
              <td className={cellClass}>
                {entry.categories.map((c) => (
                  <Label key={c}>{c}</Label>
                ))}
              </td>
            </tr>
          ))}
        </DataTable>
      )}
      {data && !shown.length && (
        <p className="mt-3 rounded-md border border-yellow-500/50 bg-yellow-500/10 p-3">
          {intl.formatMessage(messages.noneFound)}
        </p>
      )}
      {picked && (
        <EditIndexerModal entry={picked} onClose={() => setPicked(null)} />
      )}
    </PModal>
  );
};

// EditIndexerModal adds a catalog entry (entry), edits a saved indexer
// (indexer) or adds a copy of one (clone).
export const EditIndexerModal = ({
  entry,
  indexer,
  clone,
  onClose,
  onDelete,
}: {
  entry?: CatalogEntry;
  indexer?: Indexer;
  clone?: boolean;
  onClose: () => void;
  onDelete?: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const refresh = useIndexerRefresh();
  const allCategories = useCategories();
  const implementation =
    indexer?.implementation ??
    (entry?.kind === 'cardigann' ? 'cardigann' : 'torznab');
  const id = indexer && !clone ? indexer.id : undefined;
  const [values, setValues] = useState(() =>
    indexer
      ? {
          ...indexerBody(indexer),
          name: clone ? `${indexer.name} - Copy` : indexer.name,
          tags: indexer.tags.join(', '),
        }
      : {
          name: entry?.name ?? '',
          enabled: true,
          protocol: (entry?.protocol ?? 'torrent') as Protocol,
          implementation,
          baseUrl: '',
          apiPath: '/api',
          apiKey: '',
          catalogId: implementation === 'cardigann' ? (entry?.id ?? '') : '',
          useCfsolver: false,
          config: {} as Record<string, string>,
          categories: [] as number[],
          priority: 25,
          tags: '',
          seedRatio: undefined as number | undefined,
          seedTime: undefined as number | undefined,
          minimumSeeders: undefined as number | undefined,
        }
  );
  // The definition's credential/option fields (#383), e.g. a private
  // tracker's username/password: from the picked catalog entry when adding,
  // or the indexer's own settingFields (its definition, looked up
  // server-side) when editing one already saved.
  const settingFields = entry?.settings ?? indexer?.settingFields ?? [];
  // Whether the Add/Edit UI can offer the "Solve Login Interactively"
  // button (#481/#439), from whichever of entry/indexer is in hand.
  const supportsInteractiveLogin =
    entry?.supportsInteractiveLogin ?? indexer?.supportsInteractiveLogin ?? false;
  const [advanced, setAdvanced] = useState(false);
  const [busy, setBusy] = useState<'test' | 'save' | null>(null);
  const [tested, setTested] = useState<boolean | null>(null);
  const [problem, setProblem] = useState('');
  const [interactiveLogin, setInteractiveLogin] = useState(false);

  const set = (patch: Partial<typeof values>) => {
    setValues({ ...values, ...patch });
    setTested(null);
    setProblem('');
  };
  const body = () => ({
    ...values,
    priority: Math.min(50, Math.max(1, Number(values.priority) || 25)),
    tags: values.tags
      .split(',')
      .map((t) => t.trim())
      .filter(Boolean),
  });
  const invalid = !values.name.trim()
    ? intl.formatMessage(messages.nameRequired)
    : implementation === 'torznab' && !values.baseUrl.trim()
      ? intl.formatMessage(messages.urlRequired)
      : '';

  const runTest = async () => {
    try {
      await axios.post('/api/v1/indexer/test', body());
      setTested(true);
      return '';
    } catch (e) {
      setTested(false);
      return errorText(e);
    }
  };

  const test = async () => {
    if (invalid) {
      setProblem(invalid);
      return;
    }
    setBusy('test');
    const failure = await runTest();
    setBusy(null);
    setProblem(
      failure
        ? intl.formatMessage(messages.testFailure, { error: failure })
        : ''
    );
    if (!failure) {
      addToast(intl.formatMessage(messages.testSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
    }
  };

  const save = async () => {
    if (invalid) {
      setProblem(invalid);
      return;
    }
    setBusy('save');
    // Like Prowlarr, saving an enabled indexer tests it first. A failure is
    // shown, and saving again keeps the indexer anyway.
    if (values.enabled && tested === null) {
      const failure = await runTest();
      if (failure) {
        setProblem(
          intl.formatMessage(messages.testFailure, { error: failure })
        );
        setBusy(null);
        return;
      }
    }
    try {
      if (id) {
        await axios.put(`/api/v1/indexer/${id}`, body());
      } else {
        await axios.post('/api/v1/indexer', body());
      }
      await refresh();
      onClose();
    } catch (e) {
      addToast(
        intl.formatMessage(messages.saveFailure, { error: errorText(e) }),
        { appearance: 'error', autoDismiss: true }
      );
      setBusy(null);
    }
  };

  const text = (
    key: 'name' | 'baseUrl' | 'apiPath' | 'tags',
    label: string,
    help?: string
  ) => (
    <FormRow label={label} htmlFor={key} help={help}>
      <input
        id={key}
        type="text"
        value={values[key]}
        onChange={(e) => set({ [key]: e.target.value })}
      />
    </FormRow>
  );
  const check = (
    key: 'enabled' | 'useCfsolver',
    label: string,
    help?: string
  ) => (
    <FormRow label={label} htmlFor={key} help={help}>
      <input
        id={key}
        type="checkbox"
        className="mt-2"
        checked={values[key]}
        onChange={() => set({ [key]: !values[key] })}
      />
    </FormRow>
  );
  const title =
    entry?.name ??
    (implementation === 'torznab'
      ? indexer?.protocol === 'usenet'
        ? 'Generic Newznab'
        : 'Generic Torznab'
      : (indexer?.name ?? ''));

  return (
    <PModal
      title={intl.formatMessage(
        id
          ? messages.editIndexerImplementation
          : messages.addIndexerImplementation,
        { name: title }
      )}
      onClose={onClose}
      footerLeft={
        id &&
        onDelete && (
          <Button buttonType="danger" onClick={onDelete}>
            {intl.formatMessage(messages.delete)}
          </Button>
        )
      }
      footer={
        <>
          <Button
            onClick={() => setAdvanced(!advanced)}
            aria-pressed={advanced}
            aria-label={intl.formatMessage(messages.advanced)}
            title={intl.formatMessage(messages.advanced)}
          >
            <Cog6ToothIcon
              className={`h-5 w-5 ${advanced ? 'text-orange-400' : ''}`}
            />
          </Button>
          <Button disabled={!!busy} onClick={test}>
            {busy === 'test' ? (
              <LoadingSpinnerInline />
            ) : tested === true ? (
              <CheckIcon className="mr-1 h-4 w-4 text-green-500" />
            ) : tested === false ? (
              <XMarkIcon className="mr-1 h-4 w-4 text-red-500" />
            ) : null}
            <span>{intl.formatMessage(messages.test)}</span>
          </Button>
          <Button onClick={onClose}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button buttonType="primary" disabled={!!busy} onClick={save}>
            {busy === 'save' && <LoadingSpinnerInline />}
            <span>
              {intl.formatMessage(
                tested === false ? messages.saveAnyway : messages.save
              )}
            </span>
          </Button>
        </>
      }
    >
      {text('name', intl.formatMessage(messages.name))}
      {check('enabled', intl.formatMessage(messages.enable))}
      {implementation === 'torznab' ? (
        <>
          {text('baseUrl', intl.formatMessage(messages.url))}
          {text('apiPath', intl.formatMessage(messages.apiPath))}
          <FormRow
            label={intl.formatMessage(messages.apiKey)}
            htmlFor="apiKey"
          >
            <SensitiveInput
              id="apiKey"
              type="text"
              value={values.apiKey}
              onChange={(e) => set({ apiKey: e.target.value })}
            />
          </FormRow>
          <FormRow label={intl.formatMessage(messages.categories)}>
            <MultiSelect
              label={intl.formatMessage(messages.categories)}
              options={categoryOptions(allCategories)}
              value={values.categories}
              onChange={(v) => set({ categories: v as number[] })}
            />
          </FormRow>
        </>
      ) : (
        <>
          {indexer && (
            <FormRow
              label={intl.formatMessage(messages.baseUrl)}
              htmlFor="siteUrl"
            >
              <input
                id="siteUrl"
                type="text"
                readOnly
                value={indexer.siteUrl}
              />
            </FormRow>
          )}
          {check(
            'useCfsolver',
            intl.formatMessage(messages.useCfsolver),
            intl.formatMessage(messages.useCfsolverHelp)
          )}
          {supportsInteractiveLogin && (
            <FormRow
              label=""
              help={intl.formatMessage(messages.solveInteractivelyHelp)}
            >
              <Button onClick={() => setInteractiveLogin(true)}>
                {intl.formatMessage(messages.solveInteractively)}
              </Button>
            </FormRow>
          )}
          {settingFields.map((field) => {
            // A field's own Default (#531, e.g. TorrentLeech's Sort/Order)
            // shows until the admin picks something else -- mirrored
            // server-side by cardigann.DefaultedConfig for a saved indexer
            // whose config predates the field, or whose form never touched
            // it at all.
            const value = values.config[field.name] ?? field.default ?? '';
            const onChangeConfig = (v: string) =>
              set({ config: { ...values.config, [field.name]: v } });
            return (
              <FormRow
                key={field.name}
                label={field.label}
                htmlFor={field.name}
                help={field.help}
              >
                {field.type === 'password' ? (
                  <SensitiveInput
                    id={field.name}
                    type="text"
                    value={value}
                    onChange={(e) => onChangeConfig(e.target.value)}
                  />
                ) : field.type === 'checkbox' ? (
                  <input
                    id={field.name}
                    type="checkbox"
                    className="mt-2"
                    checked={value === 'true'}
                    onChange={() =>
                      onChangeConfig(value === 'true' ? 'false' : 'true')
                    }
                  />
                ) : field.type === 'select' ? (
                  <select
                    id={field.name}
                    value={value}
                    onChange={(e) => onChangeConfig(e.target.value)}
                  >
                    {(field.options ?? []).map((o) => (
                      <option key={o.value} value={o.value}>
                        {o.label}
                      </option>
                    ))}
                  </select>
                ) : (
                  <input
                    id={field.name}
                    type="text"
                    value={value}
                    onChange={(e) => onChangeConfig(e.target.value)}
                  />
                )}
              </FormRow>
            );
          })}
        </>
      )}
      {text(
        'tags',
        intl.formatMessage(messages.tags),
        intl.formatMessage(messages.tagsHelp)
      )}
      {advanced && (
        <FormRow
          label={intl.formatMessage(messages.priority)}
          help={intl.formatMessage(messages.priorityHelp)}
          htmlFor="priority"
        >
          <input
            id="priority"
            type="number"
            min={1}
            max={50}
            value={values.priority}
            onChange={(e) => set({ priority: Number(e.target.value) })}
          />
        </FormRow>
      )}
      {advanced && values.protocol === 'torrent' && (
        <>
          <FormRow
            label={intl.formatMessage(messages.seedRatio)}
            help={intl.formatMessage(messages.seedRatioHelp)}
            htmlFor="seedRatio"
          >
            <input
              id="seedRatio"
              type="number"
              min={0}
              step={0.1}
              placeholder={intl.formatMessage(messages.seedNoOverride)}
              value={values.seedRatio ?? ''}
              onChange={(e) =>
                set({
                  seedRatio: e.target.value ? Number(e.target.value) : undefined,
                })
              }
            />
          </FormRow>
          <FormRow
            label={intl.formatMessage(messages.seedTime)}
            help={intl.formatMessage(messages.seedTimeHelp)}
            htmlFor="seedTime"
          >
            <input
              id="seedTime"
              type="number"
              min={0}
              placeholder={intl.formatMessage(messages.seedNoOverride)}
              value={values.seedTime ?? ''}
              onChange={(e) =>
                set({
                  seedTime: e.target.value ? Number(e.target.value) : undefined,
                })
              }
            />
          </FormRow>
          <FormRow
            label={intl.formatMessage(messages.minimumSeeders)}
            help={intl.formatMessage(messages.minimumSeedersHelp)}
            htmlFor="minimumSeeders"
          >
            <input
              id="minimumSeeders"
              type="number"
              min={0}
              placeholder={intl.formatMessage(messages.minimumSeedersDefault)}
              value={values.minimumSeeders ?? ''}
              onChange={(e) =>
                set({
                  minimumSeeders: e.target.value
                    ? Number(e.target.value)
                    : undefined,
                })
              }
            />
          </FormRow>
        </>
      )}
      {problem && (
        <p role="alert" className="break-words text-red-500">
          {problem}
        </p>
      )}
      {interactiveLogin && (
        <InteractiveLoginModal
          catalogId={values.catalogId}
          onCaptured={(cookie) => {
            // Every method:cookie definition's login.inputs key is named
            // "cookie" by convention (see internal/cardigann/catalog's own
            // examples) -- the same settings field a user would otherwise
            // paste a DevTools-copied cookie into.
            set({ config: { ...values.config, cookie } });
            setInteractiveLogin(false);
          }}
          onClose={() => setInteractiveLogin(false)}
        />
      )}
    </PModal>
  );
};

const LoadingSpinnerInline = () => (
  <span className="mr-1 h-4 w-4 animate-spin rounded-full border-2 border-current border-t-transparent" />
);

export const ConfirmModal = ({
  title,
  message,
  confirmLabel,
  onConfirm,
  onClose,
}: {
  title: string;
  message: string;
  confirmLabel: string;
  onConfirm: () => Promise<unknown>;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const [busy, setBusy] = useState(false);
  return (
    <PModal
      title={title}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button
            buttonType="danger"
            disabled={busy}
            onClick={async () => {
              setBusy(true);
              await onConfirm();
              setBusy(false);
            }}
          >
            {confirmLabel}
          </Button>
        </>
      }
    >
      {message}
    </PModal>
  );
};

export const DeleteIndexerModal = ({
  indexer,
  onClose,
  onDeleted,
}: {
  indexer: Indexer;
  onClose: () => void;
  onDeleted: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const refresh = useIndexerRefresh();
  return (
    <ConfirmModal
      title={intl.formatMessage(messages.deleteIndexer)}
      message={intl.formatMessage(messages.deleteConfirm, {
        name: indexer.name,
      })}
      confirmLabel={intl.formatMessage(messages.delete)}
      onClose={onClose}
      onConfirm={async () => {
        try {
          await axios.delete(`/api/v1/indexer/${indexer.id}`);
          onDeleted();
          await refresh();
        } catch {
          addToast(intl.formatMessage(messages.deleteFailure), {
            appearance: 'error',
            autoDismiss: true,
          });
        }
      }}
    />
  );
};

const Fieldset = ({
  legend,
  children,
}: {
  legend: string;
  children: React.ReactNode;
}) => (
  <fieldset className="mb-4">
    <legend className="mb-2 w-full border-b border-gray-200 pb-1 text-lg dark:border-gray-700">
      {legend}
    </legend>
    {children}
  </fieldset>
);

const Item = ({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) => (
  <div className="py-1 sm:flex">
    <dt className="font-bold sm:w-52 sm:flex-shrink-0 sm:pr-4 sm:text-right">
      {title}
    </dt>
    <dd className="min-w-0 break-words">{children}</dd>
  </div>
);

const IndexerHistoryTab = ({ indexerId }: { indexerId: number }) => {
  const intl = useIntl();
  const { data } = useSWR<HistoryResponse>(
    `/api/v1/indexer/history?indexerId=${indexerId}&take=25`
  );
  if (!data) {
    return <LoadingSpinner />;
  }
  if (!data.results.length) {
    return <p>{intl.formatMessage(messages.noHistory)}</p>;
  }
  return (
    <DataTable
      head={
        <>
          <SortHeader />
          <SortHeader>{intl.formatMessage(messages.query)}</SortHeader>
          <SortHeader>{intl.formatMessage(messages.date)}</SortHeader>
          <SortHeader>{intl.formatMessage(messages.source)}</SortHeader>
        </>
      }
    >
      {data.results.map((h) => (
        <tr key={h.id} className={rowClass}>
          <td className={cellClass}>
            {h.success ? (
              <CheckIcon className="h-4 w-4 text-green-500" />
            ) : (
              <XMarkIcon
                className="h-4 w-4 text-red-500"
                title={h.errorMessage}
              />
            )}
          </td>
          <td className={cellClass}>
            {h.eventType === 'releaseGrabbed'
              ? `${intl.formatMessage(messages.grab)}: ${h.title}`
              : h.query}
          </td>
          <td className={`${cellClass} whitespace-nowrap`}>
            {formatDateTime(h.createdAt)}
          </td>
          <td className={cellClass}>{h.source}</td>
        </tr>
      ))}
    </DataTable>
  );
};

export const IndexerInfoModal = ({
  indexer,
  onClose,
}: {
  indexer: Indexer;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const [child, setChild] = useState<'edit' | 'delete' | 'clone' | null>(null);
  const categories = flattenCategories(indexer.categoryTree);
  const modes = (name: string) => {
    const params = indexer.searchModes[name];
    return params?.length
      ? params.map((p) => (
          <Label key={p} tone="info">
            {p}
          </Label>
        ))
      : intl.formatMessage(messages.notSupported);
  };
  const tabs = [
    intl.formatMessage(messages.details),
    intl.formatMessage(messages.categories),
    intl.formatMessage(messages.history),
  ];
  return (
    <PModal
      wide
      title={indexer.name}
      onClose={onClose}
      footerLeft={
        <>
          <Button buttonType="danger" onClick={() => setChild('delete')}>
            {intl.formatMessage(messages.delete)}
          </Button>
          <Button onClick={() => setChild('clone')}>
            {intl.formatMessage(messages.clone)}
          </Button>
        </>
      }
      footer={
        <>
          <Button onClick={() => setChild('edit')}>
            {intl.formatMessage(messages.edit)}
          </Button>
          <Button onClick={onClose}>
            {intl.formatMessage(messages.close)}
          </Button>
        </>
      }
    >
      <TabGroup>
        <TabList className="mb-4 flex border-b border-gray-200 dark:border-gray-700">
          {tabs.map((t) => (
            <Tab
              key={t}
              className="border-b-2 border-transparent px-4 py-2 focus:outline-none data-[selected]:border-indigo-500 data-[selected]:font-bold"
            >
              {t}
            </Tab>
          ))}
        </TabList>
        <TabPanels>
          <TabPanel>
            <Fieldset legend={intl.formatMessage(messages.indexerDetails)}>
              <dl>
                <Item title={intl.formatMessage(messages.id)}>
                  {indexer.id}
                </Item>
                <Item title={intl.formatMessage(messages.description)}>
                  {indexer.description || '-'}
                </Item>
                <Item title={intl.formatMessage(messages.encoding)}>
                  {indexer.encoding || '-'}
                </Item>
                <Item title={intl.formatMessage(messages.language)}>
                  {indexer.language || '-'}
                </Item>
                <Item title={intl.formatMessage(messages.privacy)}>
                  <PrivacyLabel privacy={indexer.privacy} />
                </Item>
                <Item title={intl.formatMessage(messages.indexerSite)}>
                  <a
                    className={linkClass}
                    href={indexer.siteUrl}
                    target="_blank"
                    rel="noreferrer"
                  >
                    {indexer.siteUrl}
                  </a>
                </Item>
                <Item
                  title={intl.formatMessage(
                    indexer.protocol === 'usenet'
                      ? messages.newznabUrl
                      : messages.torznabUrl
                  )}
                >
                  {feedUrl(indexer.id)}
                </Item>
                {indexer.tags.length > 0 && (
                  <Item title={intl.formatMessage(messages.tags)}>
                    {indexer.tags.map((t) => (
                      <Label key={t} tone="info">
                        {t}
                      </Label>
                    ))}
                  </Item>
                )}
              </dl>
            </Fieldset>
            <Fieldset legend={intl.formatMessage(messages.searchCapabilities)}>
              <dl>
                <Item title={intl.formatMessage(messages.rawSearch)}>
                  {intl.formatMessage(messages.no)}
                </Item>
                <Item title={intl.formatMessage(messages.searchTypes)}>
                  {modes('search')}
                </Item>
                <Item title={intl.formatMessage(messages.tvSearchTypes)}>
                  {modes('tv-search')}
                </Item>
                <Item title={intl.formatMessage(messages.movieSearchTypes)}>
                  {modes('movie-search')}
                </Item>
                <Item title={intl.formatMessage(messages.bookSearchTypes)}>
                  {modes('book-search')}
                </Item>
                <Item title={intl.formatMessage(messages.musicSearchTypes)}>
                  {modes('music-search')}
                </Item>
              </dl>
            </Fieldset>
          </TabPanel>
          <TabPanel>
            {categories.length ? (
              <Fieldset
                legend={intl.formatMessage(messages.indexerCategories)}
              >
                <DataTable
                  head={
                    <>
                      <SortHeader>
                        {intl.formatMessage(messages.id)}
                      </SortHeader>
                      <SortHeader>
                        {intl.formatMessage(messages.name)}
                      </SortHeader>
                    </>
                  }
                >
                  {categories.map((c) => (
                    <tr key={c.id} className={rowClass}>
                      <td className={cellClass}>{c.id}</td>
                      <td className={cellClass}>{c.name}</td>
                    </tr>
                  ))}
                </DataTable>
              </Fieldset>
            ) : (
              <p>{intl.formatMessage(messages.noCategories)}</p>
            )}
          </TabPanel>
          <TabPanel>
            <IndexerHistoryTab indexerId={indexer.id} />
          </TabPanel>
        </TabPanels>
      </TabGroup>
      {child === 'edit' && (
        <EditIndexerModal
          indexer={indexer}
          onClose={() => setChild(null)}
          onDelete={() => setChild('delete')}
        />
      )}
      {child === 'clone' && (
        <EditIndexerModal
          indexer={indexer}
          clone
          onClose={() => setChild(null)}
        />
      )}
      {child === 'delete' && (
        <DeleteIndexerModal
          indexer={indexer}
          onClose={() => setChild(null)}
          onDeleted={onClose}
        />
      )}
    </PModal>
  );
};
