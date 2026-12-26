import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PathField from '@app/components/Common/PathField';
import type { ContainerStatus } from '@app/components/DownloaderControls';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { ArrowDownOnSquareIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Field, Form, Formik } from 'formik';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.Settings.SettingsQbittorrentAdvanced', {
  heading: '3. Advanced WebUI & Paths',
  description:
    'Applied live to qBittorrent over its own WebUI API, so it must already be running with its WebUI username/password set above. Not written to .env or qBittorrent.conf directly.',
  notRunning:
    'qBittorrent isn\u2019t running yet. Start it in the Status panel above, then come back here \u2014 these settings can\u2019t be read or saved until it is.',
  authSubnetWhitelist: 'Auth Subnet Whitelist',
  authSubnetWhitelistDescription:
    'Comma-separated CIDR ranges (your own LAN) that skip WebUI login entirely when the toggle below is on.',
  authSubnetWhitelistSuggestion:
    'Recommended for this network: {subnet}',
  authSubnetWhitelistAdd: 'Add',
  authSubnetWhitelistEnabled: 'Enable Auth Subnet Whitelist',
  localHostAuth: 'Require Login From Localhost',
  hostHeaderValidation: 'Enable Host Header Validation',
  hostHeaderValidationDescription:
    'Turn this off if qBittorrent rejects WebUI requests with a host-header error \u2014 expected when it\u2019s reached through a reverse proxy, as it is here.',
  defaultSavePath: 'Default Save Path',
  tempPath: 'Incomplete Downloads Path',
  finishedTorrentBackupDirectory: 'Finished .torrent Backup Directory',
  torrentBackupDirectory: '.torrent Backup Directory',
  saveSuccess: 'qBittorrent advanced settings applied',
  saveFailure: 'Failed to apply qBittorrent advanced settings: {error}',
});

interface AdvancedSettings {
  authSubnetWhitelist: string;
  authSubnetWhitelistEnabled: boolean;
  localHostAuth: boolean;
  hostHeaderValidation: boolean;
  defaultSavePath: string;
  tempPath: string;
  finishedTorrentBackupDirectory: string;
  torrentBackupDirectory: string;
}

interface AdvancedSettingsResponse extends AdvancedSettings {
  suggestedAuthSubnet?: string;
}

const SettingsQbittorrentAdvanced = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<AdvancedSettingsResponse>(
    '/api/v1/settings/qbittorrent/advanced'
  );
  const { data: status } = useSWR<ContainerStatus>('/api/v1/settings/qbittorrent/status', {
    refreshInterval: 10000,
  });

  if (!data) {
    return <LoadingSpinner />;
  }

  const { suggestedAuthSubnet, ...initialValues } = data;
  const isRunning = status?.exists && status?.running;

  return (
    <div className="section">
      <h4 className="text-lg font-medium">{intl.formatMessage(messages.heading)}</h4>
      <p className="description">{intl.formatMessage(messages.description)}</p>

      {status && !isRunning && (
        <Alert type="warning">{intl.formatMessage(messages.notRunning)}</Alert>
      )}

      <Formik
        initialValues={initialValues}
        onSubmit={async (values) => {
          try {
            await axios.post('/api/v1/settings/qbittorrent/advanced', values);
            await mutate({ ...values, suggestedAuthSubnet }, false);
            addToast(intl.formatMessage(messages.saveSuccess), {
              appearance: 'success',
              autoDismiss: true,
            });
          } catch (e) {
            const error = axios.isAxiosError(e) ? e.response?.data?.message ?? e.message : '';
            addToast(intl.formatMessage(messages.saveFailure, { error }), {
              appearance: 'error',
              autoDismiss: true,
            });
          }
        }}
      >
        {({ isSubmitting, values, setFieldValue }) => (
          <Form className="section">
            <div className="form-row">
              <label htmlFor="authSubnetWhitelistEnabled" className="checkbox-label">
                {intl.formatMessage(messages.authSubnetWhitelistEnabled)}
              </label>
              <div className="form-input-area">
                <Field
                  type="checkbox"
                  id="authSubnetWhitelistEnabled"
                  name="authSubnetWhitelistEnabled"
                />
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="authSubnetWhitelist" className="text-label">
                {intl.formatMessage(messages.authSubnetWhitelist)}
                <span className="label-tip">
                  {intl.formatMessage(messages.authSubnetWhitelistDescription)}
                </span>
              </label>
              <div className="form-input-area">
                <Field type="text" id="authSubnetWhitelist" name="authSubnetWhitelist" />
                {suggestedAuthSubnet && !values.authSubnetWhitelist.includes(suggestedAuthSubnet) && (
                  <div className="mt-2 flex items-center gap-2 text-sm text-gray-400">
                    <span>
                      {intl.formatMessage(messages.authSubnetWhitelistSuggestion, {
                        subnet: suggestedAuthSubnet,
                      })}
                    </span>
                    <Button
                      buttonType="default"
                      buttonSize="sm"
                      type="button"
                      onClick={() =>
                        setFieldValue(
                          'authSubnetWhitelist',
                          values.authSubnetWhitelist
                            ? `${values.authSubnetWhitelist}, ${suggestedAuthSubnet}`
                            : suggestedAuthSubnet
                        )
                      }
                    >
                      {intl.formatMessage(messages.authSubnetWhitelistAdd)}
                    </Button>
                  </div>
                )}
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="localHostAuth" className="checkbox-label">
                {intl.formatMessage(messages.localHostAuth)}
              </label>
              <div className="form-input-area">
                <Field type="checkbox" id="localHostAuth" name="localHostAuth" />
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="hostHeaderValidation" className="checkbox-label">
                {intl.formatMessage(messages.hostHeaderValidation)}
                <span className="label-tip">
                  {intl.formatMessage(messages.hostHeaderValidationDescription)}
                </span>
              </label>
              <div className="form-input-area">
                <Field type="checkbox" id="hostHeaderValidation" name="hostHeaderValidation" />
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="defaultSavePath" className="text-label">
                {intl.formatMessage(messages.defaultSavePath)}
              </label>
              <div className="form-input-area">
                <PathField id="defaultSavePath" name="defaultSavePath" />
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="tempPath" className="text-label">
                {intl.formatMessage(messages.tempPath)}
              </label>
              <div className="form-input-area">
                <PathField id="tempPath" name="tempPath" />
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="finishedTorrentBackupDirectory" className="text-label">
                {intl.formatMessage(messages.finishedTorrentBackupDirectory)}
              </label>
              <div className="form-input-area">
                <PathField
                  id="finishedTorrentBackupDirectory"
                  name="finishedTorrentBackupDirectory"
                />
              </div>
            </div>

            <div className="form-row">
              <label htmlFor="torrentBackupDirectory" className="text-label">
                {intl.formatMessage(messages.torrentBackupDirectory)}
              </label>
              <div className="form-input-area">
                <PathField id="torrentBackupDirectory" name="torrentBackupDirectory" />
              </div>
            </div>

            <div className="actions">
              <div className="flex justify-end">
                <span className="ml-3 inline-flex rounded-md shadow-sm">
                  <Button
                    buttonType="primary"
                    type="submit"
                    disabled={isSubmitting || !isRunning}
                  >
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
  );
};

export default SettingsQbittorrentAdvanced;
