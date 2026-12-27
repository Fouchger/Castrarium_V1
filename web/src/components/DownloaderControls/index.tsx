import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import {
  ArrowDownTrayIcon,
  ArrowPathIcon,
  PlayIcon,
  StopIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.DownloaderControls', {
  up: 'Up',
  stop: 'Stop',
  restart: 'Restart',
  pull: 'Pull Latest Image',
  status: 'Status',
  statusRunning: 'Running',
  statusStopped: 'Stopped',
  statusNotCreated: 'Not Created',
  statusError: 'Error',
  healthHealthy: 'Healthy',
  healthUnhealthy: 'Unhealthy',
  healthStarting: 'Starting',
  actionFailed: 'Action failed: {error}',
});

export interface ContainerStatus {
  exists: boolean;
  running: boolean;
  status?: string;
  health?: string;
  error?: string;
  image?: string;
}

type Action = 'up' | 'stop' | 'restart' | 'pull';

export type ManagedService =
  | 'app'
  | 'postgres'
  | 'gluetun'
  | 'qbittorrent'
  | 'grabber';

interface DownloaderControlsProps {
  // Matches the service name in the
  // /api/v1/settings/{service}/{status,up,stop,restart,pull} routes (see
  // internal/dockerctl.Service).
  service: ManagedService;
  // Shown instead of messages.status as this panel's heading — lets
  // Settings > Docker tell its four panels apart. Defaults to the plain
  // "Status" heading the Downloaders pages have always shown, since each
  // of those only ever has one panel on the page.
  title?: string;
  // Settings > Docker uses this for app/postgres: "Stop" there would take
  // the whole app (or its database) down with no way to bring it back up
  // except from the host itself, unlike gluetun/qbittorrent, where it's a
  // normal, recoverable action from this same page.
  allowStop?: boolean;
}

const DownloaderControls = ({ service, title, allowStop = true }: DownloaderControlsProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [pendingAction, setPendingAction] = useState<Action | null>(null);

  const { data: status, mutate } = useSWR<ContainerStatus>(
    `/api/v1/settings/${service}/status`,
    { refreshInterval: 10000 }
  );

  const runAction = async (action: Action) => {
    setPendingAction(action);
    try {
      await axios.post(`/api/v1/settings/${service}/${action}`);
      await mutate();
    } catch (err) {
      const error = axios.isAxiosError(err)
        ? (err.response?.data as { message?: string } | undefined)?.message ??
          err.message
        : 'Unknown error';
      addToast(intl.formatMessage(messages.actionFailed, { error }), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setPendingAction(null);
    }
  };

  const badge = (() => {
    if (!status) {
      return <Badge badgeType="warning">…</Badge>;
    }
    if (status.error) {
      return (
        <Badge badgeType="danger">{intl.formatMessage(messages.statusError)}</Badge>
      );
    }
    if (!status.exists) {
      return (
        <Badge badgeType="warning">
          {intl.formatMessage(messages.statusNotCreated)}
        </Badge>
      );
    }
    if (!status.running) {
      return (
        <Badge badgeType="warning">{intl.formatMessage(messages.statusStopped)}</Badge>
      );
    }
    // Only gluetun defines a real Docker healthcheck today, so this is the
    // only service whose badge goes beyond plain Running — app/postgres/
    // qbittorrent fall through to the plain "Running" badge below.
    switch (status.health) {
      case 'healthy':
        return (
          <Badge badgeType="success">{intl.formatMessage(messages.healthHealthy)}</Badge>
        );
      case 'unhealthy':
        return (
          <Badge badgeType="danger">{intl.formatMessage(messages.healthUnhealthy)}</Badge>
        );
      case 'starting':
        return (
          <Badge badgeType="warning">{intl.formatMessage(messages.healthStarting)}</Badge>
        );
      default:
        return (
          <Badge badgeType="success">{intl.formatMessage(messages.statusRunning)}</Badge>
        );
    }
  })();

  const isBusy = pendingAction !== null;

  return (
    <div className="mb-6 rounded-lg bg-gray-100 p-4 dark:bg-gray-800">
      <div className="mb-3 flex items-center justify-between">
        <h4 className="text-lg font-medium text-gray-900 dark:text-white">
          {title ?? intl.formatMessage(messages.status)}
        </h4>
        {badge}
      </div>
      {status?.image && (
        <p className="-mt-2 mb-3 truncate text-xs text-gray-600 dark:text-gray-400">{status.image}</p>
      )}
      <div className="flex flex-wrap gap-2">
        <Button
          buttonType="success"
          disabled={isBusy}
          onClick={() => runAction('up')}
        >
          <PlayIcon />
          <span>{intl.formatMessage(messages.up)}</span>
        </Button>
        {allowStop && (
          <Button buttonType="danger" disabled={isBusy} onClick={() => runAction('stop')}>
            <StopIcon />
            <span>{intl.formatMessage(messages.stop)}</span>
          </Button>
        )}
        <Button
          buttonType="warning"
          disabled={isBusy}
          onClick={() => runAction('restart')}
        >
          <ArrowPathIcon />
          <span>{intl.formatMessage(messages.restart)}</span>
        </Button>
        <Button
          buttonType="default"
          disabled={isBusy}
          onClick={() => runAction('pull')}
        >
          <ArrowDownTrayIcon />
          <span>{intl.formatMessage(messages.pull)}</span>
        </Button>
      </div>
    </div>
  );
};

export default DownloaderControls;
