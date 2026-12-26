// Indexers list page: built against Prowlarr (https://github.com/Prowlarr/Prowlarr,
// develop branch) as the reference implementation, but as a module inside
// Castrarium rather than a separate app — it talks to this app's own
// /api/v1/indexer backend, which supports two implementations: a generic
// Torznab/Newznab client (internal/indexers) for sites with a native API,
// and Cardigann (internal/cardigann), an HTML-scraping engine driven by a
// bundled per-site catalog for sites with none (see #245). It reuses
// Castrarium's existing Table/Modal/Button/Badge components, and sits
// under the shared IndexersLayout sub-nav (see #75).
//
// Add Indexer is a two-step flow (#328), matching Prowlarr's own: a
// searchable/filterable catalog browser (GET /api/v1/indexer/catalog, which
// also carries two "Generic Torznab"/"Generic Newznab" pseudo-entries for
// manually-configured API indexers, same as Prowlarr's own catalog), then a
// per-site config dialog whose fields depend on what was picked. Editing an
// existing indexer skips straight to that second step.
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import Table from '@app/components/Common/Table';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Menu, MenuButton, MenuItem, MenuItems, Transition } from '@headlessui/react';
import {
  CheckCircleIcon,
  Cog6ToothIcon,
  MagnifyingGlassIcon,
  PlusIcon,
  ServerStackIcon,
  XCircleIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { Fragment, useMemo, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.Indexers', {
  noIndexers: "No indexers found, to get started you'll want to add a new indexer.",
  addIndexer: 'Add Indexer',
  editIndexer: 'Edit Indexer',
  searchIndexers: 'Search indexers',
  filterProtocol: 'Protocol',
  filterLanguage: 'Language',
  filterPrivacy: 'Privacy',
  filterCategories: 'Categories',
  noCatalogResults: 'No indexers match your search and filters.',
  name: 'Name',
  catalogInfo:
    "Castrarium supports a growing catalog of indexer definitions, in addition to any indexer that uses the Torznab/Newznab standard using 'Generic Torznab' (for torrents) or 'Generic Newznab' (for usenet).",
  useCfsolver: 'Route through Cloudflare bypass',
  useCfsolverTip:
    'Enable if this site shows a Cloudflare challenge page instead of results — see Settings for the cfsolver sidecar.',
  protocol: 'Protocol',
  privacy: 'Privacy',
  privacyPublic: 'Public',
  privacyPrivate: 'Private',
  privacySemiPrivate: 'Semi-Private',
  priority: 'Priority',
  categories: 'Categories',
  categoriesTip: 'Comma-separated Torznab category IDs, e.g. 5000,5070',
  added: 'Added',
  baseUrl: 'URL',
  apiPath: 'API Path',
  apiKey: 'API Key',
  enabled: 'Enabled',
  torrent: 'Torrent',
  usenet: 'Usenet',
  test: 'Test',
  testing: 'Testing…',
  testSuccess: 'Indexer test succeeded.',
  testFailure: 'Indexer test failed: {error}',
  saveSuccess: 'Indexer saved successfully!',
  saveFailure: 'Something went wrong while saving the indexer.',
  deleteIndexer: 'Delete Indexer',
  deleteConfirm: 'Are you sure you want to delete this indexer?',
  deleteSuccess: 'Indexer deleted successfully!',
  deleteFailure: 'Something went wrong while deleting the indexer.',
  validationName: 'You must provide a name',
  validationBaseUrl: 'You must provide a URL',
});

interface IndexerItem {
  id: number;
  name: string;
  enabled: boolean;
  protocol: 'torrent' | 'usenet';
  implementation: 'torznab' | 'cardigann';
  baseUrl: string;
  apiPath: string;
  apiKey?: string;
  categories: number[];
  priority: number;
  createdAt: string;
  settings?: { catalogId?: string; useCfsolver?: boolean };
}

interface CatalogEntry {
  id: string;
  name: string;
  description: string;
  language: string;
  privacy: string;
  protocol: 'torrent' | 'usenet';
  categories: string[];
  kind: 'cardigann' | 'generic';
}

interface GenericFormValues {
  name: string;
  enabled: boolean;
  protocol: 'torrent' | 'usenet';
  baseUrl: string;
  apiPath: string;
  apiKey: string;
  categories: string;
  priority: number;
}

interface CardigannFormValues {
  name: string;
  enabled: boolean;
  useCfsolver: boolean;
  priority: number;
}

type AddFlowState =
  | { step: 'closed' }
  | { step: 'catalog' }
  | { step: 'configure'; entry: CatalogEntry; editing?: IndexerItem };

const ALL_FILTER = '';

const privacyMessage = (privacy: string) => {
  switch (privacy) {
    case 'private':
      return messages.privacyPrivate;
    case 'semi-private':
      return messages.privacySemiPrivate;
    default:
      return messages.privacyPublic;
  }
};

const privacyBadgeType = (privacy: string) => {
  switch (privacy) {
    case 'private':
      return 'danger' as const;
    case 'semi-private':
      return 'warning' as const;
    default:
      return 'success' as const;
  }
};

// Synthesizes the catalog entry an existing indexer was configured from, so
// editing it can reuse the same per-site config dialog the catalog-picker
// flow opens, without a second round trip for one already-known entry.
const entryForIndexer = (indexer: IndexerItem, catalog: CatalogEntry[]): CatalogEntry => {
  if (indexer.implementation === 'cardigann') {
    const catalogId = indexer.settings?.catalogId ?? '';
    const found = catalog.find((entry) => entry.kind === 'cardigann' && entry.id === catalogId);
    if (found) {
      return found;
    }
    return {
      id: catalogId,
      name: indexer.name,
      description: '',
      language: '',
      privacy: '',
      protocol: 'torrent',
      categories: [],
      kind: 'cardigann',
    };
  }
  const id = indexer.protocol === 'usenet' ? 'generic-newznab' : 'generic-torznab';
  const found = catalog.find((entry) => entry.id === id);
  return (
    found ?? {
      id,
      name: indexer.protocol === 'usenet' ? 'Generic Newznab' : 'Generic Torznab',
      description: '',
      language: '',
      privacy: '',
      protocol: indexer.protocol,
      categories: [],
      kind: 'generic',
    }
  );
};

const Indexers = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, error, mutate: revalidate } = useSWR<IndexerItem[]>('/api/v1/indexer');
  const { data: catalogData } = useSWR<CatalogEntry[]>('/api/v1/indexer/catalog');
  const catalog = useMemo(() => catalogData ?? [], [catalogData]);

  const [addFlow, setAddFlow] = useState<AddFlowState>({ step: 'closed' });
  const [deleteModal, setDeleteModal] = useState<{ isOpen: boolean; indexer?: IndexerItem }>({
    isOpen: false,
  });
  const [isDeleting, setDeleting] = useState(false);
  const [testingId, setTestingId] = useState<number | null>(null);

  const [catalogSearch, setCatalogSearch] = useState('');
  const [protocolFilter, setProtocolFilter] = useState(ALL_FILTER);
  const [languageFilter, setLanguageFilter] = useState(ALL_FILTER);
  const [privacyFilter, setPrivacyFilter] = useState(ALL_FILTER);
  const [categoryFilter, setCategoryFilter] = useState(ALL_FILTER);

  const languages = useMemo(
    () => Array.from(new Set(catalog.map((e) => e.language).filter(Boolean))).sort(),
    [catalog]
  );
  const privacies = useMemo(
    () => Array.from(new Set(catalog.map((e) => e.privacy).filter(Boolean))).sort(),
    [catalog]
  );
  const allCategories = useMemo(
    () => Array.from(new Set(catalog.flatMap((e) => e.categories))).sort(),
    [catalog]
  );

  const filteredCatalog = useMemo(() => {
    const search = catalogSearch.trim().toLowerCase();
    return catalog.filter((entry) => {
      if (search && !entry.name.toLowerCase().includes(search)) {
        return false;
      }
      if (protocolFilter && entry.protocol !== protocolFilter) {
        return false;
      }
      if (languageFilter && entry.language !== languageFilter) {
        return false;
      }
      if (privacyFilter && entry.privacy !== privacyFilter) {
        return false;
      }
      if (categoryFilter && !entry.categories.includes(categoryFilter)) {
        return false;
      }
      return true;
    });
  }, [catalog, catalogSearch, protocolFilter, languageFilter, privacyFilter, categoryFilter]);

  const closeAddFlow = () => setAddFlow({ step: 'closed' });

  const GenericIndexerSchema = Yup.object().shape({
    name: Yup.string().required(intl.formatMessage(messages.validationName)),
    baseUrl: Yup.string().required(intl.formatMessage(messages.validationBaseUrl)),
  });

  const CardigannIndexerSchema = Yup.object().shape({
    name: Yup.string().required(intl.formatMessage(messages.validationName)),
  });

  const testIndexer = async (indexer: IndexerItem) => {
    setTestingId(indexer.id);
    try {
      await axios.post(`/api/v1/indexer/${indexer.id}/test`);
      addToast(intl.formatMessage(messages.testSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
    } catch (e) {
      addToast(
        intl.formatMessage(messages.testFailure, {
          error: e?.response?.data?.message ?? 'unknown error',
        }),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setTestingId(null);
    }
  };

  const deleteIndexer = async () => {
    if (!deleteModal.indexer) {
      return;
    }
    setDeleting(true);
    try {
      await axios.delete(`/api/v1/indexer/${deleteModal.indexer.id}`);
      addToast(intl.formatMessage(messages.deleteSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
      setDeleteModal({ isOpen: false });
    } catch {
      addToast(intl.formatMessage(messages.deleteFailure), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setDeleting(false);
      revalidate();
    }
  };

  const saveIndexer = async (body: Record<string, unknown>, editing?: IndexerItem) => {
    try {
      if (editing) {
        await axios.put(`/api/v1/indexer/${editing.id}`, body);
      } else {
        await axios.post('/api/v1/indexer', body);
      }
      addToast(intl.formatMessage(messages.saveSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
      closeAddFlow();
    } catch {
      addToast(intl.formatMessage(messages.saveFailure), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      revalidate();
    }
  };

  // The display name for a Cardigann-backed row's Categories/Privacy
  // columns comes from its catalog entry (human names), not the raw
  // Torznab category ids db.Indexer itself stores.
  const catalogEntryFor = (indexer: IndexerItem) =>
    indexer.implementation === 'cardigann'
      ? catalog.find(
          (entry) => entry.kind === 'cardigann' && entry.id === indexer.settings?.catalogId
        )
      : undefined;

  if (!data && !error) {
    return <LoadingSpinner />;
  }

  const indexers = data ?? [];

  return (
    <IndexersLayout>
      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={addFlow.step === 'catalog'}
      >
        <Modal
          title={intl.formatMessage(messages.addIndexer)}
          dialogClass="sm:max-w-5xl"
          onCancel={closeAddFlow}
        >
          <div className="mb-4 rounded-md border border-indigo-500/40 bg-indigo-500/10 p-3 text-sm text-gray-700 dark:text-gray-300">
            {intl.formatMessage(messages.catalogInfo)}
          </div>
          <div className="mb-4 flex flex-col flex-wrap gap-2 sm:flex-row">
            <div className="flex flex-grow">
              <span className="inline-flex cursor-default items-center rounded-l-md border border-r-0 border-gray-300 bg-gray-200 px-3 text-sm text-gray-700 dark:border-gray-500 dark:bg-gray-800 dark:text-gray-100">
                <MagnifyingGlassIcon className="h-5 w-5" />
              </span>
              <input
                type="text"
                className="rounded-r-only w-full"
                placeholder={intl.formatMessage(messages.searchIndexers)}
                value={catalogSearch}
                onChange={(e) => setCatalogSearch(e.target.value)}
              />
            </div>
            <select
              value={protocolFilter}
              onChange={(e) => setProtocolFilter(e.target.value)}
              aria-label={intl.formatMessage(messages.filterProtocol)}
            >
              <option value={ALL_FILTER}>{intl.formatMessage(messages.filterProtocol)}</option>
              <option value="torrent">{intl.formatMessage(messages.torrent)}</option>
              <option value="usenet">{intl.formatMessage(messages.usenet)}</option>
            </select>
            <select
              value={languageFilter}
              onChange={(e) => setLanguageFilter(e.target.value)}
              aria-label={intl.formatMessage(messages.filterLanguage)}
            >
              <option value={ALL_FILTER}>{intl.formatMessage(messages.filterLanguage)}</option>
              {languages.map((language) => (
                <option key={language} value={language}>
                  {language}
                </option>
              ))}
            </select>
            <select
              value={privacyFilter}
              onChange={(e) => setPrivacyFilter(e.target.value)}
              aria-label={intl.formatMessage(messages.filterPrivacy)}
            >
              <option value={ALL_FILTER}>{intl.formatMessage(messages.filterPrivacy)}</option>
              {privacies.map((privacy) => (
                <option key={privacy} value={privacy}>
                  {intl.formatMessage(privacyMessage(privacy))}
                </option>
              ))}
            </select>
            <select
              value={categoryFilter}
              onChange={(e) => setCategoryFilter(e.target.value)}
              aria-label={intl.formatMessage(messages.filterCategories)}
            >
              <option value={ALL_FILTER}>{intl.formatMessage(messages.filterCategories)}</option>
              {allCategories.map((category) => (
                <option key={category} value={category}>
                  {category}
                </option>
              ))}
            </select>
          </div>
          {filteredCatalog.length === 0 ? (
            <p className="py-8 text-center text-gray-600 dark:text-gray-400">
              {intl.formatMessage(messages.noCatalogResults)}
            </p>
          ) : (
            <div className="max-h-[28rem] overflow-y-auto rounded-md border border-gray-300 dark:border-gray-700">
              {filteredCatalog.map((entry) => (
                <button
                  key={entry.id}
                  type="button"
                  onClick={() => setAddFlow({ step: 'configure', entry })}
                  className="flex w-full items-start justify-between gap-4 border-b border-gray-200 px-4 py-3 text-left last:border-b-0 hover:bg-gray-100 dark:border-gray-700 dark:hover:bg-gray-700"
                >
                  <div className="min-w-0 flex-1">
                    <div className="flex flex-wrap items-center gap-2">
                      <span className="font-semibold text-gray-900 dark:text-white">
                        {entry.name}
                      </span>
                      {entry.privacy && (
                        <Badge badgeType={privacyBadgeType(entry.privacy)}>
                          {intl.formatMessage(privacyMessage(entry.privacy))}
                        </Badge>
                      )}
                      {entry.language && <Badge badgeType="dark">{entry.language}</Badge>}
                    </div>
                    {entry.description && (
                      <p className="mt-1 truncate text-sm text-gray-600 dark:text-gray-400">
                        {entry.description}
                      </p>
                    )}
                    {entry.categories.length > 0 && (
                      <div className="mt-2 flex flex-wrap gap-1">
                        {entry.categories.map((category) => (
                          <Badge key={category} badgeType="light">
                            {category}
                          </Badge>
                        ))}
                      </div>
                    )}
                  </div>
                  <PlusIcon className="mt-1 h-5 w-5 flex-shrink-0 text-gray-400" />
                </button>
              ))}
            </div>
          )}
        </Modal>
      </Transition>

      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={addFlow.step === 'configure'}
      >
        {addFlow.step === 'configure' && addFlow.entry.kind === 'generic' && (
          <Formik<GenericFormValues>
            key={addFlow.editing?.id ?? addFlow.entry.id}
            initialValues={
              addFlow.editing
                ? {
                    name: addFlow.editing.name,
                    enabled: addFlow.editing.enabled,
                    protocol: addFlow.editing.protocol,
                    baseUrl: addFlow.editing.baseUrl,
                    apiPath: addFlow.editing.apiPath,
                    apiKey: addFlow.editing.apiKey ?? '',
                    categories: addFlow.editing.categories.join(','),
                    priority: addFlow.editing.priority,
                  }
                : {
                    name: addFlow.entry.name,
                    enabled: true,
                    protocol: addFlow.entry.protocol,
                    baseUrl: '',
                    apiPath: '/api',
                    apiKey: '',
                    categories: '',
                    priority: 25,
                  }
            }
            validationSchema={GenericIndexerSchema}
            onSubmit={(values) =>
              saveIndexer(
                {
                  ...values,
                  implementation: 'torznab',
                  priority: Number(values.priority) || 25,
                  categories: values.categories
                    .split(',')
                    .map((c) => parseInt(c.trim(), 10))
                    .filter((c) => !isNaN(c)),
                },
                addFlow.editing
              )
            }
          >
            {({ errors, touched, isSubmitting, isValid, values, setFieldValue, handleSubmit }) => (
              <Modal
                title={intl.formatMessage(
                  addFlow.editing ? messages.editIndexer : messages.addIndexer
                )}
                subTitle={addFlow.entry.name}
                onOk={() => handleSubmit()}
                okText={
                  isSubmitting
                    ? intl.formatMessage(globalMessages.saving)
                    : intl.formatMessage(globalMessages.save)
                }
                okDisabled={isSubmitting || !isValid}
                okButtonType="primary"
                cancelText={addFlow.editing ? undefined : intl.formatMessage(globalMessages.back)}
                onCancel={() =>
                  addFlow.editing ? closeAddFlow() : setAddFlow({ step: 'catalog' })
                }
                onSecondary={addFlow.editing ? undefined : closeAddFlow}
                secondaryText={
                  addFlow.editing ? undefined : intl.formatMessage(globalMessages.cancel)
                }
              >
                <Form className="section">
                  <div className="form-row">
                    <label htmlFor="name" className="text-label">
                      {intl.formatMessage(messages.name)}
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <Field id="name" name="name" type="text" />
                      </div>
                      {errors.name && touched.name && (
                        <div className="error">{errors.name}</div>
                      )}
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="protocol" className="text-label">
                      {intl.formatMessage(messages.protocol)}
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <Field as="select" id="protocol" name="protocol">
                          <option value="torrent">{intl.formatMessage(messages.torrent)}</option>
                          <option value="usenet">{intl.formatMessage(messages.usenet)}</option>
                        </Field>
                      </div>
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="baseUrl" className="text-label">
                      {intl.formatMessage(messages.baseUrl)}
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <Field id="baseUrl" name="baseUrl" type="text" inputMode="url" />
                      </div>
                      {errors.baseUrl && touched.baseUrl && (
                        <div className="error">{errors.baseUrl}</div>
                      )}
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="apiPath" className="text-label">
                      {intl.formatMessage(messages.apiPath)}
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <Field id="apiPath" name="apiPath" type="text" />
                      </div>
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="apiKey" className="text-label">
                      {intl.formatMessage(messages.apiKey)}
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <SensitiveInput as="field" id="apiKey" name="apiKey" type="text" />
                      </div>
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="categories" className="text-label">
                      <span>{intl.formatMessage(messages.categories)}</span>
                      <span className="label-tip">
                        {intl.formatMessage(messages.categoriesTip)}
                      </span>
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <Field id="categories" name="categories" type="text" />
                      </div>
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="priority" className="text-label">
                      {intl.formatMessage(messages.priority)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        id="priority"
                        name="priority"
                        type="text"
                        inputMode="numeric"
                        className="short"
                      />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="enabled" className="checkbox-label">
                      <span className="mr-2">{intl.formatMessage(messages.enabled)}</span>
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="checkbox"
                        id="enabled"
                        name="enabled"
                        onChange={() => setFieldValue('enabled', !values.enabled)}
                      />
                    </div>
                  </div>
                </Form>
              </Modal>
            )}
          </Formik>
        )}

        {addFlow.step === 'configure' && addFlow.entry.kind === 'cardigann' && (
          <Formik<CardigannFormValues>
            key={addFlow.editing?.id ?? addFlow.entry.id}
            initialValues={
              addFlow.editing
                ? {
                    name: addFlow.editing.name,
                    enabled: addFlow.editing.enabled,
                    useCfsolver: addFlow.editing.settings?.useCfsolver ?? false,
                    priority: addFlow.editing.priority,
                  }
                : {
                    name: addFlow.entry.name,
                    enabled: true,
                    useCfsolver: false,
                    priority: 25,
                  }
            }
            validationSchema={CardigannIndexerSchema}
            onSubmit={(values) =>
              saveIndexer(
                {
                  ...values,
                  implementation: 'cardigann',
                  catalogId: addFlow.entry.id,
                  priority: Number(values.priority) || 25,
                },
                addFlow.editing
              )
            }
          >
            {({ errors, touched, isSubmitting, isValid, values, setFieldValue, handleSubmit }) => (
              <Modal
                title={intl.formatMessage(
                  addFlow.editing ? messages.editIndexer : messages.addIndexer
                )}
                subTitle={addFlow.entry.name}
                onOk={() => handleSubmit()}
                okText={
                  isSubmitting
                    ? intl.formatMessage(globalMessages.saving)
                    : intl.formatMessage(globalMessages.save)
                }
                okDisabled={isSubmitting || !isValid}
                okButtonType="primary"
                cancelText={addFlow.editing ? undefined : intl.formatMessage(globalMessages.back)}
                onCancel={() =>
                  addFlow.editing ? closeAddFlow() : setAddFlow({ step: 'catalog' })
                }
                onSecondary={addFlow.editing ? undefined : closeAddFlow}
                secondaryText={
                  addFlow.editing ? undefined : intl.formatMessage(globalMessages.cancel)
                }
              >
                <Form className="section">
                  <div className="form-row">
                    <label htmlFor="name" className="text-label">
                      {intl.formatMessage(messages.name)}
                    </label>
                    <div className="form-input-area">
                      <div className="form-input-field">
                        <Field id="name" name="name" type="text" />
                      </div>
                      {errors.name && touched.name && (
                        <div className="error">{errors.name}</div>
                      )}
                    </div>
                  </div>
                  {addFlow.entry.categories.length > 0 && (
                    <div className="form-row">
                      <label className="text-label">
                        {intl.formatMessage(messages.categories)}
                      </label>
                      <div className="form-input-area flex flex-wrap gap-1 pt-2">
                        {addFlow.entry.categories.map((category) => (
                          <Badge key={category} badgeType="light">
                            {category}
                          </Badge>
                        ))}
                      </div>
                    </div>
                  )}
                  <div className="form-row">
                    <label htmlFor="useCfsolver" className="checkbox-label">
                      <span className="mr-2">{intl.formatMessage(messages.useCfsolver)}</span>
                      <span className="label-tip">
                        {intl.formatMessage(messages.useCfsolverTip)}
                      </span>
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="checkbox"
                        id="useCfsolver"
                        name="useCfsolver"
                        onChange={() => setFieldValue('useCfsolver', !values.useCfsolver)}
                      />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="priority" className="text-label">
                      {intl.formatMessage(messages.priority)}
                    </label>
                    <div className="form-input-area">
                      <Field
                        id="priority"
                        name="priority"
                        type="text"
                        inputMode="numeric"
                        className="short"
                      />
                    </div>
                  </div>
                  <div className="form-row">
                    <label htmlFor="enabled" className="checkbox-label">
                      <span className="mr-2">{intl.formatMessage(messages.enabled)}</span>
                    </label>
                    <div className="form-input-area">
                      <Field
                        type="checkbox"
                        id="enabled"
                        name="enabled"
                        onChange={() => setFieldValue('enabled', !values.enabled)}
                      />
                    </div>
                  </div>
                </Form>
              </Modal>
            )}
          </Formik>
        )}
      </Transition>

      <Transition
        as="div"
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={deleteModal.isOpen}
      >
        <Modal
          onOk={() => deleteIndexer()}
          okText={
            isDeleting
              ? intl.formatMessage(globalMessages.deleting)
              : intl.formatMessage(globalMessages.delete)
          }
          okDisabled={isDeleting}
          okButtonType="danger"
          onCancel={() => setDeleteModal({ isOpen: false })}
          title={intl.formatMessage(messages.deleteIndexer)}
          subTitle={deleteModal.indexer?.name}
        >
          {intl.formatMessage(messages.deleteConfirm)}
        </Modal>
      </Transition>

      <div className="mb-4 flex justify-end">
        <Button buttonType="primary" onClick={() => setAddFlow({ step: 'catalog' })}>
          <PlusIcon />
          <span>{intl.formatMessage(messages.addIndexer)}</span>
        </Button>
      </div>

      {indexers.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-gray-300 px-4 py-16 text-center dark:border-gray-600">
          <ServerStackIcon className="mb-4 h-12 w-12 text-gray-500" />
          <p className="mb-4 max-w-sm text-gray-600 dark:text-gray-400">
            {intl.formatMessage(messages.noIndexers)}
          </p>
          <Button buttonType="primary" onClick={() => setAddFlow({ step: 'catalog' })}>
            <PlusIcon />
            <span>{intl.formatMessage(messages.addIndexer)}</span>
          </Button>
        </div>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.name)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.protocol)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.privacy)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.priority)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.categories)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.added)}</Table.TH>
              <Table.TH className="w-px whitespace-nowrap text-center">
                {intl.formatMessage(messages.enabled)}
              </Table.TH>
              <Table.TH className="w-px" />
            </tr>
          </thead>
          <Table.TBody>
            {indexers.map((indexer) => {
              const matchedEntry = catalogEntryFor(indexer);
              return (
                <tr key={`indexer-${indexer.id}`}>
                  <Table.TD>{indexer.name}</Table.TD>
                  <Table.TD>
                    {intl.formatMessage(
                      indexer.protocol === 'torrent' ? messages.torrent : messages.usenet
                    )}
                  </Table.TD>
                  <Table.TD>
                    {matchedEntry?.privacy ? (
                      <Badge badgeType={privacyBadgeType(matchedEntry.privacy)}>
                        {intl.formatMessage(privacyMessage(matchedEntry.privacy))}
                      </Badge>
                    ) : (
                      '—'
                    )}
                  </Table.TD>
                  <Table.TD>{indexer.priority}</Table.TD>
                  <Table.TD>
                    {matchedEntry?.categories.length ? (
                      <div className="flex flex-wrap gap-1">
                        {matchedEntry.categories.map((category) => (
                          <Badge key={category} badgeType="light">
                            {category}
                          </Badge>
                        ))}
                      </div>
                    ) : (
                      indexer.categories.join(', ')
                    )}
                  </Table.TD>
                  <Table.TD>
                    {intl.formatDate(indexer.createdAt, {
                      year: 'numeric',
                      month: 'short',
                      day: 'numeric',
                    })}
                  </Table.TD>
                  <Table.TD alignText="center">
                    {indexer.enabled ? (
                      <CheckCircleIcon className="inline h-5 w-5 text-green-500" />
                    ) : (
                      <XCircleIcon className="inline h-5 w-5 text-gray-400" />
                    )}
                  </Table.TD>
                  <Table.TD alignText="right">
                    <Menu as="div" className="relative inline-block text-left">
                      <MenuButton className="flex items-center rounded-md p-1.5 text-gray-500 hover:bg-gray-200 hover:text-gray-700 focus:outline-none dark:text-gray-300 dark:hover:bg-gray-700 dark:hover:text-white">
                        <Cog6ToothIcon className="h-5 w-5" />
                      </MenuButton>
                      <Transition
                        as={Fragment}
                        enter="transition ease-out duration-100"
                        enterFrom="opacity-0 scale-95"
                        enterTo="opacity-100 scale-100"
                        leave="transition ease-in duration-75"
                        leaveFrom="opacity-100 scale-100"
                        leaveTo="opacity-0 scale-95"
                      >
                        <MenuItems className="absolute right-0 z-10 mt-2 w-40 origin-top-right rounded-md bg-white shadow-lg ring-1 ring-gray-300 focus:outline-none dark:bg-gray-800 dark:ring-gray-700">
                          <div className="p-1">
                            <MenuItem>
                              {({ active }) => (
                                <button
                                  type="button"
                                  disabled={testingId === indexer.id}
                                  onClick={() => testIndexer(indexer)}
                                  className={`flex w-full items-center rounded px-3 py-2 text-left text-sm ${
                                    active
                                      ? 'bg-gradient-to-br from-indigo-600 to-purple-600 text-white'
                                      : 'text-gray-700 dark:text-gray-200'
                                  }`}
                                >
                                  {testingId === indexer.id
                                    ? intl.formatMessage(messages.testing)
                                    : intl.formatMessage(messages.test)}
                                </button>
                              )}
                            </MenuItem>
                            <MenuItem>
                              {({ active }) => (
                                <button
                                  type="button"
                                  onClick={() =>
                                    setAddFlow({
                                      step: 'configure',
                                      entry: entryForIndexer(indexer, catalog),
                                      editing: indexer,
                                    })
                                  }
                                  className={`flex w-full items-center rounded px-3 py-2 text-left text-sm ${
                                    active
                                      ? 'bg-gradient-to-br from-indigo-600 to-purple-600 text-white'
                                      : 'text-gray-700 dark:text-gray-200'
                                  }`}
                                >
                                  {intl.formatMessage(globalMessages.edit)}
                                </button>
                              )}
                            </MenuItem>
                            <MenuItem>
                              {({ active }) => (
                                <button
                                  type="button"
                                  onClick={() => setDeleteModal({ isOpen: true, indexer })}
                                  className={`flex w-full items-center rounded px-3 py-2 text-left text-sm ${
                                    active
                                      ? 'bg-gradient-to-br from-red-600 to-red-700 text-white'
                                      : 'text-red-600 dark:text-red-400'
                                  }`}
                                >
                                  {intl.formatMessage(globalMessages.delete)}
                                </button>
                              )}
                            </MenuItem>
                          </div>
                        </MenuItems>
                      </Transition>
                    </Menu>
                  </Table.TD>
                </tr>
              );
            })}
          </Table.TBody>
        </Table>
      )}
    </IndexersLayout>
  );
};

export default Indexers;
