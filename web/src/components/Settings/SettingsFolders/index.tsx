import Button from '@app/components/Common/Button';
import FolderBrowser from '@app/components/Common/FolderBrowser';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import {
  ChevronRightIcon,
  FolderIcon,
  PlusIcon,
  TrashIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Settings > Folders (#337): one page for what used to be two (External
// Folders + Root Folders), since mapping a folder into a container and
// saying what it holds (Movies/TV Series/Other) is one admin task, not
// two. A row backed by a real External Mount (mountId set) can have its
// Containers and Media Type edited in place; one with no backing mount
// (builtin — the /data path docker-compose.yml always mounts into the
// app container on its own, or a path registered directly before this
// page existed) only has its Media Type editable.
//
// Free Space/Status for a folder mounted into the app (mountApp or
// builtin) comes from stat'ing its own container path. For one mapped to
// qBittorrent only, the app has no direct view of it at all — but can
// often still check it through the same read-only /mnt, /srv mirror
// Settings > Folders' Host Path browser uses (internal/httpapi/
// folder_status.go), so that case shows real numbers too instead of a
// blanket "Not Accessible". statusKnown is false only when neither is
// possible, in which case the UI shows "\u2014" rather than guessing.
const messages = defineMessages('components.Settings.SettingsFolders', {
  heading: 'Folders',
  path: 'Path',
  description:
    'Map a folder on the Docker host (e.g. a separate drive like /mnt/TB10a/movies) into the app and/or qBittorrent containers at /data/<name>, and say what it holds so Library Import and auto-approval use the right one. Saving or removing a mapping briefly restarts whichever container(s) it applies to \u2014 Docker can\u2019t add a mount to an already-running container. There is no music library yet, so a folder mapped for music has nothing in Castrarium to use it.',
  name: 'Name',
  namehint: 'Appears inside the container(s) at /data/<name>.',
  nameplaceholder: 'movies',
  hostpath: 'Host Path',
  hostpathhint:
    'The real path on the machine running Docker. Folders under /mnt and /srv can be browsed; type any other path.',
  browse: 'Browse host folders',
  hostpathplaceholder: '/mnt/TB10a/movies',
  containers: 'Containers',
  app: 'App',
  qbittorrent: 'qBittorrent',
  mediatype: 'Type',
  mediatypemovie: 'Movies',
  mediatypetv: 'TV Series',
  mediatypeother: 'Other',
  mediatypedownload: 'Download',
  builtin: 'Built-in',
  notapplicable: '\u2014',
  freespace: 'Free Space',
  status: 'Status',
  accessible: 'Accessible',
  notaccessible: 'Not Accessible',
  notchecked: 'Not checked from here',
  add: 'Add Folder',
  addfailed: 'Unable to add this folder: {error}',
  removefailed: 'Unable to remove this folder: {error}',
  updatefailed: 'Unable to update this folder: {error}',
  needsonecontainer: 'Select at least one of App or qBittorrent.',
  empty: 'No folders mapped yet.',
});

interface FolderRow {
  mountId?: number;
  rootFolderId?: number;
  name: string;
  hostPath: string;
  mountApp: boolean;
  mountQbittorrent: boolean;
  builtin: boolean;
  mediaType?: 'movie' | 'tv' | 'other' | 'download' | '';
  statusKnown: boolean;
  accessible: boolean;
  freeSpaceBytes: number;
}

const formatSize = (bytes: number) => {
  if (!bytes) return '\u2014';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
};

const errorMessage = (e: unknown) =>
  axios.isAxiosError(e) ? e.response?.data?.message ?? e.message : '';

const SettingsFolders = () => {
  const intl = useIntl();
  const { data: folders, mutate } = useSWR<FolderRow[]>('/api/v1/settings/folders');
  const [name, setName] = useState('');
  const [hostPath, setHostPath] = useState('');
  const [mountApp, setMountApp] = useState(true);
  const [mountQbittorrent, setMountQbittorrent] = useState(true);
  const [mediaType, setMediaType] = useState<'movie' | 'tv' | 'other' | 'download'>('movie');
  const [error, setError] = useState('');
  const [isAdding, setIsAdding] = useState(false);
  const [browserOpen, setBrowserOpen] = useState(false);

  const mediaTypeLabel = (type?: string) => {
    switch (type) {
      case 'movie':
        return intl.formatMessage(messages.mediatypemovie);
      case 'tv':
        return intl.formatMessage(messages.mediatypetv);
      case 'download':
        return intl.formatMessage(messages.mediatypedownload);
      default:
        return intl.formatMessage(messages.mediatypeother);
    }
  };

  const addFolder = async () => {
    if (!name || !hostPath) return;
    if (!mountApp && !mountQbittorrent) {
      setError(intl.formatMessage(messages.needsonecontainer));
      return;
    }
    setIsAdding(true);
    setError('');
    try {
      await axios.post('/api/v1/settings/externalmounts', {
        name,
        hostPath,
        mountApp,
        mountQbittorrent,
        mediaType,
      });
      setName('');
      setHostPath('');
      mutate();
    } catch (e) {
      setError(intl.formatMessage(messages.addfailed, { error: errorMessage(e) }));
    } finally {
      setIsAdding(false);
    }
  };

  const removeFolder = async (folder: FolderRow) => {
    setError('');
    try {
      if (folder.builtin) {
        await axios.delete(`/api/v1/rootfolder/${folder.rootFolderId}`);
      } else {
        await axios.delete(`/api/v1/settings/externalmounts/${folder.mountId}`);
      }
      mutate();
    } catch (e) {
      setError(intl.formatMessage(messages.removefailed, { error: errorMessage(e) }));
    }
  };

  const retagFolder = async (
    folder: FolderRow,
    type: 'movie' | 'tv' | 'other' | 'download'
  ) => {
    setError('');
    try {
      if (folder.rootFolderId) {
        await axios.patch(`/api/v1/rootfolder/${folder.rootFolderId}`, { mediaType: type });
      } else {
        await axios.patch(`/api/v1/settings/externalmounts/${folder.mountId}`, {
          mountApp: folder.mountApp,
          mountQbittorrent: folder.mountQbittorrent,
          mediaType: type,
        });
      }
      mutate();
    } catch (e) {
      setError(intl.formatMessage(messages.updatefailed, { error: errorMessage(e) }));
    }
  };

  const retagContainers = async (
    folder: FolderRow,
    next: { mountApp: boolean; mountQbittorrent: boolean }
  ) => {
    if (!next.mountApp && !next.mountQbittorrent) {
      setError(intl.formatMessage(messages.needsonecontainer));
      return;
    }
    setError('');
    try {
      await axios.patch(`/api/v1/settings/externalmounts/${folder.mountId}`, {
        ...next,
        mediaType: folder.mediaType || undefined,
      });
      mutate();
    } catch (e) {
      setError(intl.formatMessage(messages.updatefailed, { error: errorMessage(e) }));
    }
  };

  return (
    <div className="section">
      <h4 className="text-lg font-medium">{intl.formatMessage(messages.heading)}</h4>
      <p className="description">{intl.formatMessage(messages.description)}</p>

      <div className="form-row mt-4">
        <label className="text-label">{intl.formatMessage(messages.name)}</label>
        <div className="form-input-area">
          <input
            type="text"
            value={name}
            placeholder={intl.formatMessage(messages.nameplaceholder)}
            onChange={(e) => setName(e.target.value)}
          />
          <p className="mt-1 text-sm text-gray-400">
            {intl.formatMessage(messages.namehint)}
          </p>
        </div>
      </div>

      <div className="form-row">
        <label className="text-label">{intl.formatMessage(messages.hostpath)}</label>
        <div className="form-input-area">
          <div className="flex space-x-2">
            <input
              type="text"
              className="flex-1"
              value={hostPath}
              placeholder={intl.formatMessage(messages.hostpathplaceholder)}
              onChange={(e) => setHostPath(e.target.value)}
            />
            <Button
              buttonType="default"
              type="button"
              aria-label={intl.formatMessage(messages.browse)}
              onClick={() => setBrowserOpen(true)}
            >
              <ChevronRightIcon />
            </Button>
          </div>
          <FolderBrowser
            hostFilesystem
            isOpen={browserOpen}
            initialPath={hostPath || undefined}
            onSelect={(path) => {
              setHostPath(path);
              setBrowserOpen(false);
            }}
            onClose={() => setBrowserOpen(false)}
          />
          <p className="mt-1 text-sm text-gray-400">
            {intl.formatMessage(messages.hostpathhint)}
          </p>
        </div>
      </div>

      <div className="form-row">
        <label className="text-label">{intl.formatMessage(messages.containers)}</label>
        <div className="form-input-area flex items-center space-x-6">
          <label className="flex items-center space-x-2">
            <input
              type="checkbox"
              checked={mountApp}
              onChange={(e) => setMountApp(e.target.checked)}
            />
            <span>{intl.formatMessage(messages.app)}</span>
          </label>
          <label className="flex items-center space-x-2">
            <input
              type="checkbox"
              checked={mountQbittorrent}
              onChange={(e) => setMountQbittorrent(e.target.checked)}
            />
            <span>{intl.formatMessage(messages.qbittorrent)}</span>
          </label>
        </div>
      </div>

      <div className="form-row">
        <label className="text-label">{intl.formatMessage(messages.mediatype)}</label>
        <div className="form-input-area">
          <select
            value={mediaType}
            disabled={!mountApp}
            onChange={(e) =>
              setMediaType(e.target.value as 'movie' | 'tv' | 'other' | 'download')
            }
          >
            <option value="movie">{intl.formatMessage(messages.mediatypemovie)}</option>
            <option value="tv">{intl.formatMessage(messages.mediatypetv)}</option>
            <option value="other">{intl.formatMessage(messages.mediatypeother)}</option>
            <option value="download">{intl.formatMessage(messages.mediatypedownload)}</option>
          </select>
        </div>
      </div>

      <div className="form-row">
        <div className="form-input-area">
          <Button
            buttonType="primary"
            disabled={isAdding || !name || !hostPath}
            onClick={addFolder}
          >
            <PlusIcon />
            <span>{intl.formatMessage(messages.add)}</span>
          </Button>
        </div>
        {error && <div className="error">{error}</div>}
      </div>

      {!folders ? (
        <LoadingSpinner />
      ) : folders.length === 0 ? (
        <div className="flex flex-col items-center justify-center rounded-lg border border-dashed border-gray-300 px-4 py-16 text-center dark:border-gray-600">
          <FolderIcon className="mb-4 h-12 w-12 text-gray-500" />
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        </div>
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.path)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.hostpath)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.containers)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.mediatype)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.freespace)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.status)}</Table.TH>
              <Table.TH className="w-1/12 min-w-[8rem] whitespace-nowrap text-right" />
            </tr>
          </thead>
          <Table.TBody>
            {folders.map((folder) => (
              <tr key={folder.mountId ?? `root-${folder.rootFolderId}`}>
                <Table.TD className="font-mono text-xs">
                  {folder.builtin ? folder.hostPath : `/data/${folder.name}`}
                </Table.TD>
                <Table.TD className="font-mono text-xs">
                  {folder.builtin ? (
                    <span className="italic text-gray-500">
                      {intl.formatMessage(messages.builtin)}
                    </span>
                  ) : (
                    folder.hostPath
                  )}
                </Table.TD>
                <Table.TD>
                  {folder.builtin ? (
                    intl.formatMessage(messages.app)
                  ) : (
                    <div className="flex items-center space-x-4">
                      <label className="flex items-center space-x-1">
                        <input
                          type="checkbox"
                          checked={folder.mountApp}
                          onChange={(e) =>
                            retagContainers(folder, {
                              mountApp: e.target.checked,
                              mountQbittorrent: folder.mountQbittorrent,
                            })
                          }
                        />
                        <span>{intl.formatMessage(messages.app)}</span>
                      </label>
                      <label className="flex items-center space-x-1">
                        <input
                          type="checkbox"
                          checked={folder.mountQbittorrent}
                          onChange={(e) =>
                            retagContainers(folder, {
                              mountApp: folder.mountApp,
                              mountQbittorrent: e.target.checked,
                            })
                          }
                        />
                        <span>{intl.formatMessage(messages.qbittorrent)}</span>
                      </label>
                    </div>
                  )}
                </Table.TD>
                <Table.TD>
                  {folder.mountApp ? (
                    <select
                      value={folder.mediaType || 'other'}
                      aria-label={mediaTypeLabel(folder.mediaType)}
                      onChange={(e) =>
                        retagFolder(
                          folder,
                          e.target.value as 'movie' | 'tv' | 'other' | 'download'
                        )
                      }
                    >
                      <option value="movie">{intl.formatMessage(messages.mediatypemovie)}</option>
                      <option value="tv">{intl.formatMessage(messages.mediatypetv)}</option>
                      <option value="other">{intl.formatMessage(messages.mediatypeother)}</option>
                      <option value="download">
                        {intl.formatMessage(messages.mediatypedownload)}
                      </option>
                    </select>
                  ) : (
                    <span className="text-gray-500">
                      {intl.formatMessage(messages.notapplicable)}
                    </span>
                  )}
                </Table.TD>
                <Table.TD>
                  {folder.statusKnown ? formatSize(folder.freeSpaceBytes) : '\u2014'}
                </Table.TD>
                <Table.TD>
                  {folder.statusKnown
                    ? folder.accessible
                      ? intl.formatMessage(messages.accessible)
                      : intl.formatMessage(messages.notaccessible)
                    : intl.formatMessage(messages.notchecked)}
                </Table.TD>
                <Table.TD alignText="right">
                  <Button buttonType="danger" onClick={() => removeFolder(folder)}>
                    <TrashIcon />
                    <span>{intl.formatMessage(globalMessages.delete)}</span>
                  </Button>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
    </div>
  );
};

export default SettingsFolders;
