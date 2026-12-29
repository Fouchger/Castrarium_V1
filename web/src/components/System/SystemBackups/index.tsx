// Sonarr's System > Backup page (frontend/src/System/Backup/, f8e9c8e).
import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PageTitle from '@app/components/Common/PageTitle';
import Table from '@app/components/Common/Table';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { Transition } from '@headlessui/react';
import {
  ArrowDownTrayIcon,
  ArrowPathIcon,
  ArrowUturnLeftIcon,
  CheckIcon,
  ClockIcon,
  HandRaisedIcon,
  TrashIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { Fragment, useState } from 'react';
import { FormattedRelativeTime, useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.System.SystemBackups', {
  backups: 'Backups',
  system: 'System',
  backupNow: 'Backup Now',
  restoreBackup: 'Restore Backup',
  name: 'Name',
  size: 'Size',
  time: 'Time',
  noBackups: 'No backups are available',
  loadError: 'Unable to load backups',
  scheduled: 'Scheduled',
  manual: 'Manual',
  update: 'Before an update or restore',
  restore: 'Restore',
  deleteBackupWithName: 'Delete backup {name}',
  restoreBackupWithName: 'Restore backup {name}',
  deleteConfirm: "Are you sure you want to delete the backup ''{name}''?",
  restoreConfirm: "Would you like to restore the backup ''{name}''?",
  chooseFile: 'Choose a backup file (.zip) to restore.',
  restartNote:
    'Note: Castrarium will automatically restart and reload the UI during the restore process. A backup of what is replaced is made first.',
  restart: 'Restart',
  reload: 'Reload',
  created: 'Backup created.',
  failed: 'That did not work: {error}',
});

type Backup = {
  id: string;
  name: string;
  type: 'scheduled' | 'manual' | 'update';
  size: number;
  time: string;
};

const typeIcons = {
  scheduled: ClockIcon,
  manual: HandRaisedIcon,
  update: 'Before an update or restore',
};

const url = '/api/v1/system/backup';

const formatSize = (bytes: number) => {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB'];
  const power = bytes > 0 ? Math.floor(Math.log2(bytes) / 10) : 0;
  return `${(bytes / 1024 ** power).toFixed(power ? 1 : 0)} ${units[power]}`;
};

type StepState = 'pending' | 'running' | 'done';

// The app exits once a restore has succeeded and is started again, so wait
// until it has gone and come back, then load it afresh.
const waitForRestart = async () => {
  await new Promise((resolve) => setTimeout(resolve, 5000));
  for (;;) {
    try {
      await axios.get('/api/v1/settings/public', { timeout: 5000 });
      window.location.reload();
      return;
    } catch {
      await new Promise((resolve) => setTimeout(resolve, 2000));
    }
  }
};

// The three steps of a restore, ticked off as Sonarr's dialog does.
const Step = ({ label, state }: { label: string; state: StepState }) => (
  <li className="flex items-center gap-2">
    {state === 'done' ? (
      <CheckIcon className="h-5 w-5 text-green-500" />
    ) : state === 'running' ? (
      <ArrowPathIcon className="h-5 w-5 animate-spin" />
    ) : (
      <ClockIcon className="h-5 w-5 text-gray-500" />
    )}
    <span>{label}</span>
  </li>
);

const SystemBackups = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, error, mutate } = useSWR<Backup[]>(url);
  const [busy, setBusy] = useState(false);
  const [restarting, setRestarting] = useState(false);
  const [deleting, setDeleting] = useState<Backup | null>(null);
  // null: closed; 'upload': from a file; otherwise the backup in the list.
  const [restoring, setRestoring] = useState<Backup | 'upload' | null>(null);
  const [file, setFile] = useState<File | null>(null);

  if (!data && !error) {
    return <LoadingSpinner />;
  }
  if (!data) {
    return <Alert title={intl.formatMessage(messages.loadError)} type="error" />;
  }

  const run = async (action: () => Promise<void>) => {
    setBusy(true);
    try {
      await action();
    } catch (e) {
      const reason = axios.isAxiosError(e)
        ? (e.response?.data?.message ?? e.message)
        : String(e);
      addToast(intl.formatMessage(messages.failed, { error: reason }), {
        appearance: 'error',
      });
    } finally {
      setBusy(false);
    }
  };

  const backupNow = () =>
    run(async () => {
      await axios.post(url);
      await mutate();
      addToast(intl.formatMessage(messages.created), {
        appearance: 'success',
      });
    });

  const remove = (backup: Backup) =>
    run(async () => {
      await axios.delete(`${url}/${backup.id}`);
      setDeleting(null);
      await mutate();
    });

  const restore = () =>
    run(async () => {
      if (restoring === 'upload') {
        const form = new FormData();
        form.append('restore', file as File);
        await axios.post(`${url}/restore/upload`, form);
      } else if (restoring) {
        await axios.post(`${url}/restore/${restoring.id}`);
      }
      setRestarting(true);
      waitForRestart();
    });

  const closeRestore = () => {
    setRestoring(null);
    setFile(null);
  };

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.backups),
          intl.formatMessage(messages.system),
        ]}
      />
      <Transition
        as={Fragment}
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={deleting !== null}
      >
        <Modal
          title={intl.formatMessage(messages.deleteBackupWithName, {
            name: deleting?.name,
          })}
          okText={intl.formatMessage(globalMessages.delete)}
          okButtonType="danger"
          okDisabled={busy}
          onOk={() => deleting && remove(deleting)}
          onCancel={() => setDeleting(null)}
        >
          {intl.formatMessage(messages.deleteConfirm, {
            name: deleting?.name,
          })}
        </Modal>
      </Transition>
      <Transition
        as={Fragment}
        enter="transition-opacity duration-300"
        enterFrom="opacity-0"
        enterTo="opacity-100"
        leave="transition-opacity duration-300"
        leaveFrom="opacity-100"
        leaveTo="opacity-0"
        show={restoring !== null}
      >
        <Modal
          title={intl.formatMessage(messages.restoreBackup)}
          okText={intl.formatMessage(messages.restore)}
          okButtonType="warning"
          okDisabled={
            busy || restarting || (restoring === 'upload' && file === null)
          }
          onOk={restore}
          onCancel={restarting ? undefined : closeRestore}
          backgroundClickable={!busy && !restarting}
        >
          <p>
            {restoring === 'upload'
              ? intl.formatMessage(messages.chooseFile)
              : intl.formatMessage(messages.restoreConfirm, {
                  name: restoring?.name,
                })}
          </p>
          {restoring === 'upload' && (
            <input
              type="file"
              accept=".zip"
              className="mt-4 block w-full"
              aria-label={intl.formatMessage(messages.chooseFile)}
              onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            />
          )}
          <ul className="mt-4 space-y-2" role="status">
            <Step
              label={intl.formatMessage(messages.restore)}
              state={restarting ? 'done' : busy ? 'running' : 'pending'}
            />
            <Step
              label={intl.formatMessage(messages.restart)}
              state={restarting ? 'running' : 'pending'}
            />
            <Step
              label={intl.formatMessage(messages.reload)}
              state="pending"
            />
          </ul>
          <p className="mt-4">{intl.formatMessage(messages.restartNote)}</p>
        </Modal>
      </Transition>

      <div className="mt-6 flex flex-wrap items-center justify-between gap-2">
        <Header>{intl.formatMessage(messages.backups)}</Header>
        <div className="flex gap-2">
          <Button buttonType="primary" onClick={backupNow} disabled={busy}>
            <ArrowPathIcon />
            <span>{intl.formatMessage(messages.backupNow)}</span>
          </Button>
          <Button onClick={() => setRestoring('upload')} disabled={busy}>
            <ArrowUturnLeftIcon />
            <span>{intl.formatMessage(messages.restoreBackup)}</span>
          </Button>
        </div>
      </div>

      {data.length === 0 ? (
        <p className="mt-6 text-gray-400">
          {intl.formatMessage(messages.noBackups)}
        </p>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH className="w-10">
                <span className="sr-only">Type</span>
              </Table.TH>
              <Table.TH>{intl.formatMessage(messages.name)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.size)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.time)}</Table.TH>
              <Table.TH />
            </tr>
          </thead>
          <Table.TBody>
            {data.map((backup) => {
              const Icon = typeIcons[backup.type];
              const type = intl.formatMessage(messages[backup.type]);
              return (
                <tr key={backup.id}>
                  <Table.TD>
                    <span title={type}>
                      <Icon className="h-5 w-5" aria-label={type} />
                    </span>
                  </Table.TD>
                  <Table.TD>
                    <a
                      href={`${url}/${backup.id}`}
                      className="inline-flex items-center gap-2 break-all hover:underline"
                      download
                    >
                      <ArrowDownTrayIcon className="h-4 w-4 flex-shrink-0" />
                      {backup.name}
                    </a>
                  </Table.TD>
                  <Table.TD className="whitespace-nowrap">
                    {formatSize(backup.size)}
                  </Table.TD>
                  <Table.TD className="whitespace-nowrap">
                    <span
                      title={intl.formatDate(backup.time, {
                        dateStyle: 'full',
                        timeStyle: 'medium',
                      })}
                    >
                      <FormattedRelativeTime
                        value={Math.floor(
                          (new Date(backup.time).getTime() - Date.now()) / 1000
                        )}
                        updateIntervalInSeconds={1}
                        numeric="auto"
                      />
                    </span>
                  </Table.TD>
                  <Table.TD alignText="right" className="whitespace-nowrap">
                    <Button
                      buttonSize="sm"
                      className="mr-2"
                      title={intl.formatMessage(messages.restoreBackupWithName, {
                        name: backup.name,
                      })}
                      aria-label={intl.formatMessage(
                        messages.restoreBackupWithName,
                        { name: backup.name }
                      )}
                      onClick={() => setRestoring(backup)}
                    >
                      <ArrowUturnLeftIcon />
                    </Button>
                    <Button
                      buttonSize="sm"
                      buttonType="danger"
                      title={intl.formatMessage(messages.deleteBackupWithName, {
                        name: backup.name,
                      })}
                      aria-label={intl.formatMessage(
                        messages.deleteBackupWithName,
                        { name: backup.name }
                      )}
                      onClick={() => setDeleting(backup)}
                    >
                      <TrashIcon />
                    </Button>
                  </Table.TD>
                </tr>
              );
            })}
          </Table.TBody>
        </Table>
      )}
    </>
  );
};

export default SystemBackups;
