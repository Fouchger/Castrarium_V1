import DownloaderControls from '@app/components/DownloaderControls';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import TimezoneSelect from '@app/components/Common/TimezoneSelect';
import SettingsQbittorrentAdvanced from '@app/components/Settings/SettingsQbittorrentAdvanced';
import SettingsQbittorrentCategories from '@app/components/Settings/SettingsQbittorrentCategories';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon, ArrowTopRightOnSquareIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings.SettingsQbittorrent', {
  qbittorrent: 'qBittorrent',
  qbittorrentSettings: 'qBittorrent Settings',
  qbittorrentSettingsDescription:
    'qBittorrent runs on gluetun\u2019s network, so its traffic always goes through the VPN. Saved values are written to .env for docker-compose; changing the WebUI or torrenting port also needs docker-compose.yml updated to match.',
  containerAndCredentials: '1. Container & WebUI Setup',
  puid: 'User ID (PUID)',
  pgid: 'Group ID (PGID)',
  tz: 'Timezone',
  webuiPort: 'WebUI Port',
  torrentingPort: 'Torrenting Port',
  webuiUsername: 'WebUI Username',
  webuiPassword: 'WebUI Password',
  webuiCredentialsDescription:
    'Set once here, these are pushed straight into qBittorrent\u2019s own WebUI login \u2014 no need to find its auto-generated first-boot password or set this up separately.',
  openWebui: 'Open WebUI',
  saveSuccess: 'qBittorrent settings saved',
  saveFailure: 'Failed to save qBittorrent settings',
  credentialsApplied: 'qBittorrent WebUI login updated',
  credentialsFailed: 'Settings saved, but could not update qBittorrent\u2019s WebUI login: {error}',
});

interface QbittorrentSettings {
  puid: string;
  pgid: string;
  tz: string;
  webuiPort: string;
  torrentingPort: string;
  webuiUsername: string;
  webuiPassword: string;
}

interface SaveResponse {
  credentialsApplied?: boolean;
  credentialsError?: string;
}

const SettingsQbittorrent = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<QbittorrentSettings>('/api/v1/settings/qbittorrent');

  if (!data) {
    return <LoadingSpinner />;
  }

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.qbittorrent)} />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.qbittorrentSettings)}</h3>
        <p className="description">
          {intl.formatMessage(messages.qbittorrentSettingsDescription)}
        </p>
      </div>

      <DownloaderControls service="qbittorrent" />

      <div className="mb-6">
        <a
          href="/qbittorrent/"
          target="_blank"
          rel="noreferrer"
          className="flex w-fit items-center rounded-md bg-gray-200 px-3 py-2 text-sm font-medium text-gray-900 hover:bg-gray-300 dark:bg-gray-700 dark:text-white dark:hover:bg-gray-600"
        >
          <ArrowTopRightOnSquareIcon className="mr-2 h-4 w-4" />
          {intl.formatMessage(messages.openWebui)}
        </a>
      </div>

      <div className="section">
        <h4 className="text-lg font-medium">
          {intl.formatMessage(messages.containerAndCredentials)}
        </h4>
        <Formik
          initialValues={data}
          onSubmit={async (values) => {
            try {
              const response = await axios.post<SaveResponse>(
                '/api/v1/settings/qbittorrent',
                values
              );
              await mutate(values, false);
              addToast(intl.formatMessage(messages.saveSuccess), {
                appearance: 'success',
                autoDismiss: true,
              });
              if (response.data.credentialsApplied) {
                addToast(intl.formatMessage(messages.credentialsApplied), {
                  appearance: 'success',
                  autoDismiss: true,
                });
              } else if (response.data.credentialsError) {
                addToast(
                  intl.formatMessage(messages.credentialsFailed, {
                    error: response.data.credentialsError,
                  }),
                  { appearance: 'error', autoDismiss: true }
                );
              }
            } catch {
              addToast(intl.formatMessage(messages.saveFailure), {
                appearance: 'error',
                autoDismiss: true,
              });
            }
          }}
        >
          {({ isSubmitting, values, setFieldValue }) => (
            <Form className="section">
              <div className="form-row">
                <label htmlFor="puid" className="text-label">
                  {intl.formatMessage(messages.puid)}
                </label>
                <div className="form-input-area">
                  <Field type="text" inputMode="numeric" id="puid" name="puid" className="short" />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="pgid" className="text-label">
                  {intl.formatMessage(messages.pgid)}
                </label>
                <div className="form-input-area">
                  <Field type="text" inputMode="numeric" id="pgid" name="pgid" className="short" />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="tz" className="text-label">
                  {intl.formatMessage(messages.tz)}
                </label>
                <div className="form-input-area">
                  <TimezoneSelect
                    inputId="tz"
                    value={values.tz}
                    onChange={(v) => setFieldValue('tz', v)}
                  />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="webuiPort" className="text-label">
                  {intl.formatMessage(messages.webuiPort)}
                </label>
                <div className="form-input-area">
                  <Field
                    type="text"
                    inputMode="numeric"
                    id="webuiPort"
                    name="webuiPort"
                    className="short"
                  />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="torrentingPort" className="text-label">
                  {intl.formatMessage(messages.torrentingPort)}
                </label>
                <div className="form-input-area">
                  <Field
                    type="text"
                    inputMode="numeric"
                    id="torrentingPort"
                    name="torrentingPort"
                    className="short"
                  />
                </div>
              </div>

              <div className="mb-6 mt-6">
                <h4 className="text-lg font-medium">
                  {intl.formatMessage(messages.webuiUsername)} &amp;{' '}
                  {intl.formatMessage(messages.webuiPassword)}
                </h4>
                <p className="description">
                  {intl.formatMessage(messages.webuiCredentialsDescription)}
                </p>
              </div>

              <div className="form-row">
                <label htmlFor="webuiUsername" className="text-label">
                  {intl.formatMessage(messages.webuiUsername)}
                </label>
                <div className="form-input-area">
                  <Field type="text" id="webuiUsername" name="webuiUsername" autoComplete="off" />
                </div>
              </div>

              <div className="form-row">
                <label htmlFor="webuiPassword" className="text-label">
                  {intl.formatMessage(messages.webuiPassword)}
                </label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <SensitiveInput
                      as="field"
                      id="webuiPassword"
                      name="webuiPassword"
                      autoComplete="new-password"
                    />
                  </div>
                </div>
              </div>

              <div className="actions">
                <div className="flex justify-end">
                  <span className="ml-3 inline-flex rounded-md shadow-sm">
                    <Button buttonType="primary" type="submit" disabled={isSubmitting}>
                      <ArrowDownOnSquareIcon />
                      <span>
                        {isSubmitting
                          ? intl.formatMessage(globalMessages.saving)
                          : intl.formatMessage(globalMessages.save)}
                      </span>
                    </Button>
                  </span>
                </div>
              </div>
            </Form>
          )}
        </Formik>
      </div>

      <SettingsQbittorrentCategories />
      <SettingsQbittorrentAdvanced />
    </>
  );
};

export default SettingsQbittorrent;
