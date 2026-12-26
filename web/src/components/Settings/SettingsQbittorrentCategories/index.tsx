import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PathField from '@app/components/Common/PathField';
import Table from '@app/components/Common/Table';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Transition } from '@headlessui/react';
import { FolderIcon, PlusIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import * as Yup from 'yup';

const messages = defineMessages('components.Settings.SettingsQbittorrentCategories', {
  heading: '2. Categories',
  description:
    'Written directly to categories.json alongside qBittorrent.conf \u2014 qBittorrent\u2019s own WebUI API has no way to set a category\u2019s share limits, only its name and save path. Saving stops and restarts qBittorrent if it\u2019s running.',
  noCategories: "No categories found, to get started you'll want to add a new category.",
  addCategory: 'Add Category',
  editCategory: 'Edit Category',
  deleteCategory: 'Delete Category',
  deleteConfirm: 'Are you sure you want to delete this category?',
  category: 'Category',
  savePath: 'Save Path',
  useIncompletePath: 'Use another path for incomplete torrents',
  incompletePath: 'Path',
  ratioLimit: 'Ratio',
  seedingTimeLimit: 'Seeding time',
  inactiveSeedingTimeLimit: 'Inactive seeding time',
  shareLimitAction: 'Action when the limit is reached',
  limitDefault: 'Default',
  limitCustom: 'Custom',
  minutes: 'min',
  optionYes: 'Yes',
  optionNo: 'No',
  actionDefault: 'Default (Stop torrent)',
  actionStop: 'Stop torrent',
  actionRemove: 'Remove torrent',
  actionRemoveWithContent: 'Remove torrent and its files',
  actionEnableSuperSeeding: 'Enable super seeding for torrent',
  categoryRequired: 'Category name is required',
  categoryTaken: 'A category with this name already exists',
  saveSuccess: 'qBittorrent categories saved',
  saveFailure: 'Failed to save qBittorrent categories: {error}',
});

interface Category {
  download_path: string | null;
  inactive_seeding_time_limit: number;
  ratio_limit: number;
  save_path: string;
  seeding_time_limit: number;
  share_limit_action: string;
}

type Categories = Record<string, Category>;

interface CategoryFormValues {
  name: string;
  savePath: string;
  useIncompletePath: 'yes' | 'no';
  incompletePath: string;
  ratioMode: 'default' | 'custom';
  ratioValue: number;
  seedingMode: 'default' | 'custom';
  seedingValue: number;
  inactiveMode: 'default' | 'custom';
  inactiveValue: number;
  shareLimitAction: string;
}

const toFormValues = (name: string, category?: Category): CategoryFormValues => ({
  name,
  savePath: category?.save_path ?? '',
  useIncompletePath: category?.download_path ? 'yes' : 'no',
  incompletePath: category?.download_path ?? '',
  ratioMode: !category || category.ratio_limit === -2 ? 'default' : 'custom',
  ratioValue: category && category.ratio_limit !== -2 ? category.ratio_limit : 0,
  seedingMode: !category || category.seeding_time_limit === -2 ? 'default' : 'custom',
  seedingValue: category && category.seeding_time_limit !== -2 ? category.seeding_time_limit : 0,
  inactiveMode: !category || category.inactive_seeding_time_limit === -2 ? 'default' : 'custom',
  inactiveValue:
    category && category.inactive_seeding_time_limit !== -2
      ? category.inactive_seeding_time_limit
      : 0,
  shareLimitAction: category?.share_limit_action ?? 'Default',
});

const toCategory = (values: CategoryFormValues): Category => ({
  save_path: values.savePath,
  download_path: values.useIncompletePath === 'yes' ? values.incompletePath : null,
  ratio_limit: values.ratioMode === 'custom' ? values.ratioValue : -2,
  seeding_time_limit: values.seedingMode === 'custom' ? values.seedingValue : -2,
  inactive_seeding_time_limit: values.inactiveMode === 'custom' ? values.inactiveValue : -2,
  share_limit_action: values.shareLimitAction,
});

const SettingsQbittorrentCategories = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<Categories>('/api/v1/settings/qbittorrent/categories');
  const [editModal, setEditModal] = useState<{ isOpen: boolean; name?: string }>({
    isOpen: false,
  });
  const [deleteModal, setDeleteModal] = useState<{ isOpen: boolean; name?: string }>({
    isOpen: false,
  });
  const [isDeleting, setIsDeleting] = useState(false);
  const [isBrowsingPath, setIsBrowsingPath] = useState(false);

  if (!data) {
    return <LoadingSpinner />;
  }

  const names = Object.keys(data).sort((a, b) => a.localeCompare(b));

  const saveCategories = async (next: Categories) => {
    try {
      await axios.post('/api/v1/settings/qbittorrent/categories', next);
      await mutate(next, false);
      addToast(intl.formatMessage(messages.saveSuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
      return true;
    } catch (e) {
      const error = axios.isAxiosError(e) ? e.response?.data?.message ?? e.message : '';
      addToast(intl.formatMessage(messages.saveFailure, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
      return false;
    }
  };

  const deleteCategory = async () => {
    if (!deleteModal.name) {
      return;
    }
    setIsDeleting(true);
    const next = { ...data };
    delete next[deleteModal.name];
    if (await saveCategories(next)) {
      setDeleteModal({ isOpen: false });
    }
    setIsDeleting(false);
  };

  const editing = editModal.name ? data[editModal.name] : undefined;

  return (
    <div className="section">
      <h4 className="text-lg font-medium">{intl.formatMessage(messages.heading)}</h4>
      <p className="description">{intl.formatMessage(messages.description)}</p>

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
          onOk={() => deleteCategory()}
          okText={
            isDeleting
              ? intl.formatMessage(globalMessages.deleting)
              : intl.formatMessage(globalMessages.delete)
          }
          okDisabled={isDeleting}
          okButtonType="danger"
          onCancel={() => setDeleteModal({ isOpen: false })}
          title={intl.formatMessage(messages.deleteCategory)}
          subTitle={deleteModal.name}
        >
          {intl.formatMessage(messages.deleteConfirm)}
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
        show={editModal.isOpen}
      >
        <Formik
          key={editModal.name ?? 'new'}
          initialValues={toFormValues(editModal.name ?? '', editing)}
          validationSchema={Yup.object().shape({
            name: Yup.string()
              .required(intl.formatMessage(messages.categoryRequired))
              .test('unique', intl.formatMessage(messages.categoryTaken), (value) => {
                if (!value) {
                  return true;
                }
                if (editModal.name && value === editModal.name) {
                  return true;
                }
                return !Object.prototype.hasOwnProperty.call(data, value);
              }),
          })}
          onSubmit={async (values) => {
            const next = { ...data };
            if (editModal.name && editModal.name !== values.name) {
              delete next[editModal.name];
            }
            next[values.name] = toCategory(values);
            if (await saveCategories(next)) {
              setEditModal({ isOpen: false });
            }
          }}
        >
          {({ values, errors, touched, isSubmitting, handleSubmit }) => (
            <Modal
              title={intl.formatMessage(
                editModal.name ? messages.editCategory : messages.addCategory
              )}
              onCancel={() => setEditModal({ isOpen: false })}
              onOk={() => handleSubmit()}
              okDisabled={isSubmitting}
              backgroundClickable={!isBrowsingPath}
              okText={
                isSubmitting
                  ? intl.formatMessage(globalMessages.saving)
                  : intl.formatMessage(globalMessages.save)
              }
            >
              <Form className="section">
                <div className="form-row">
                  <label htmlFor="name" className="text-label">
                    {intl.formatMessage(messages.category)}
                  </label>
                  <div className="form-input-area">
                    <Field type="text" id="name" name="name" />
                    {errors.name && touched.name && <div className="error">{errors.name}</div>}
                  </div>
                </div>

                <div className="form-row">
                  <label htmlFor="savePath" className="text-label">
                    {intl.formatMessage(messages.savePath)}
                  </label>
                  <div className="form-input-area">
                    <PathField
                      id="savePath"
                      name="savePath"
                      onBrowserOpenChange={setIsBrowsingPath}
                    />
                  </div>
                </div>

                <div className="form-row">
                  <label htmlFor="useIncompletePath" className="text-label">
                    {intl.formatMessage(messages.useIncompletePath)}
                  </label>
                  <div className="form-input-area">
                    <Field as="select" id="useIncompletePath" name="useIncompletePath">
                      <option value="no">{intl.formatMessage(messages.optionNo)}</option>
                      <option value="yes">{intl.formatMessage(messages.optionYes)}</option>
                    </Field>
                  </div>
                </div>

                {values.useIncompletePath === 'yes' && (
                  <div className="form-row">
                    <label htmlFor="incompletePath" className="text-label">
                      {intl.formatMessage(messages.incompletePath)}
                    </label>
                    <div className="form-input-area">
                      <PathField
                        id="incompletePath"
                        name="incompletePath"
                        onBrowserOpenChange={setIsBrowsingPath}
                      />
                    </div>
                  </div>
                )}

                <div className="form-row">
                  <label htmlFor="ratioMode" className="text-label">
                    {intl.formatMessage(messages.ratioLimit)}
                  </label>
                  <div className="form-input-area flex items-center space-x-2">
                    <Field as="select" id="ratioMode" name="ratioMode" className="short">
                      <option value="default">{intl.formatMessage(messages.limitDefault)}</option>
                      <option value="custom">{intl.formatMessage(messages.limitCustom)}</option>
                    </Field>
                    {values.ratioMode === 'custom' && (
                      <Field
                        type="number"
                        step="0.1"
                        id="ratioValue"
                        name="ratioValue"
                        className="short"
                      />
                    )}
                  </div>
                </div>

                <div className="form-row">
                  <label htmlFor="seedingMode" className="text-label">
                    {intl.formatMessage(messages.seedingTimeLimit)}
                  </label>
                  <div className="form-input-area flex items-center space-x-2">
                    <Field as="select" id="seedingMode" name="seedingMode" className="short">
                      <option value="default">{intl.formatMessage(messages.limitDefault)}</option>
                      <option value="custom">{intl.formatMessage(messages.limitCustom)}</option>
                    </Field>
                    {values.seedingMode === 'custom' && (
                      <>
                        <Field
                          type="number"
                          id="seedingValue"
                          name="seedingValue"
                          className="short"
                        />
                        <span>{intl.formatMessage(messages.minutes)}</span>
                      </>
                    )}
                  </div>
                </div>

                <div className="form-row">
                  <label htmlFor="inactiveMode" className="text-label">
                    {intl.formatMessage(messages.inactiveSeedingTimeLimit)}
                  </label>
                  <div className="form-input-area flex items-center space-x-2">
                    <Field as="select" id="inactiveMode" name="inactiveMode" className="short">
                      <option value="default">{intl.formatMessage(messages.limitDefault)}</option>
                      <option value="custom">{intl.formatMessage(messages.limitCustom)}</option>
                    </Field>
                    {values.inactiveMode === 'custom' && (
                      <>
                        <Field
                          type="number"
                          id="inactiveValue"
                          name="inactiveValue"
                          className="short"
                        />
                        <span>{intl.formatMessage(messages.minutes)}</span>
                      </>
                    )}
                  </div>
                </div>

                <div className="form-row">
                  <label htmlFor="shareLimitAction" className="text-label">
                    {intl.formatMessage(messages.shareLimitAction)}
                  </label>
                  <div className="form-input-area">
                    <Field as="select" id="shareLimitAction" name="shareLimitAction">
                      <option value="Default">{intl.formatMessage(messages.actionDefault)}</option>
                      <option value="Stop">{intl.formatMessage(messages.actionStop)}</option>
                      <option value="Remove">{intl.formatMessage(messages.actionRemove)}</option>
                      <option value="RemoveWithContent">
                        {intl.formatMessage(messages.actionRemoveWithContent)}
                      </option>
                      <option value="EnableSuperSeeding">
                        {intl.formatMessage(messages.actionEnableSuperSeeding)}
                      </option>
                    </Field>
                  </div>
                </div>
              </Form>
            </Modal>
          )}
        </Formik>
      </Transition>

      <div className="mb-4 mt-4 flex justify-end">
        <Button buttonType="primary" onClick={() => setEditModal({ isOpen: true })}>
          <PlusIcon />
          <span>{intl.formatMessage(messages.addCategory)}</span>
        </Button>
      </div>

      {names.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-gray-300 px-4 py-16 text-center dark:border-gray-600">
          <FolderIcon className="mb-4 h-12 w-12 text-gray-500" />
          <p className="mb-4 max-w-sm text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.noCategories)}</p>
          <Button buttonType="primary" onClick={() => setEditModal({ isOpen: true })}>
            <PlusIcon />
            <span>{intl.formatMessage(messages.addCategory)}</span>
          </Button>
        </div>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.category)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.savePath)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[12rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {names.map((name) => (
              <tr key={name}>
                <Table.TD className="font-mono text-xs">{name}</Table.TD>
                <Table.TD>{data[name].save_path}</Table.TD>
                <Table.TD alignText="right">
                  <div className="grid grid-cols-1 gap-1 sm:grid-cols-2 sm:gap-2">
                    <Button
                      buttonType="warning"
                      onClick={() => setEditModal({ isOpen: true, name })}
                    >
                      {intl.formatMessage(globalMessages.edit)}
                    </Button>
                    <Button
                      buttonType="danger"
                      onClick={() => setDeleteModal({ isOpen: true, name })}
                    >
                      {intl.formatMessage(globalMessages.delete)}
                    </Button>
                  </div>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
    </div>
  );
};

export default SettingsQbittorrentCategories;
