import Button from '@app/components/Common/Button';
import PageTitle from '@app/components/Common/PageTitle';
import DownloaderControls from '@app/components/DownloaderControls';
import AliasList from '@app/components/Settings/SettingsDocker/AliasList';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { ArrowPathIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Settings.SettingsDocker', {
  docker: 'Docker',
  updateAll: 'Update All',
  updateAllDescription:
    'Pulls the latest image for every container and recreates any that changed, including Castrarium itself. Updating Castrarium causes it to restart briefly — this page will be unreachable for a few seconds while it does.',
  updateAllStarted:
    'Updating containers — this page may be briefly unreachable if Castrarium itself updates.',
  updateAllFailed: 'Update failed: {error}',
  app: 'Castrarium (App)',
  postgres: 'Database',
  gluetun: 'Gluetun',
  qbittorrent: 'qBittorrent',
});

const SettingsDocker = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [updating, setUpdating] = useState(false);

  const updateAll = async () => {
    setUpdating(true);
    try {
      await axios.post('/api/v1/settings/containers/update-all');
      addToast(intl.formatMessage(messages.updateAllStarted), {
        appearance: 'info',
        autoDismiss: true,
      });
    } catch (err) {
      const error = axios.isAxiosError(err)
        ? (err.response?.data as { message?: string } | undefined)?.message ??
          err.message
        : 'Unknown error';
      addToast(intl.formatMessage(messages.updateAllFailed, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setUpdating(false);
    }
  };

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.docker)} />
      <div className="mb-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
        <h3 className="mb-2 text-lg font-medium text-gray-900 dark:text-white">
          {intl.formatMessage(messages.updateAll)}
        </h3>
        <p className="mb-4 text-sm text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.updateAllDescription)}
        </p>
        <Button buttonType="primary" disabled={updating} onClick={updateAll}>
          <ArrowPathIcon />
          <span>{intl.formatMessage(messages.updateAll)}</span>
        </Button>
      </div>

      <DownloaderControls
        service="app"
        title={intl.formatMessage(messages.app)}
        allowStop={false}
      />
      <DownloaderControls
        service="postgres"
        title={intl.formatMessage(messages.postgres)}
        allowStop={false}
      />
      <DownloaderControls service="gluetun" title={intl.formatMessage(messages.gluetun)} />
      <DownloaderControls
        service="qbittorrent"
        title={intl.formatMessage(messages.qbittorrent)}
      />
      <AliasList />
    </>
  );
};

export default SettingsDocker;
