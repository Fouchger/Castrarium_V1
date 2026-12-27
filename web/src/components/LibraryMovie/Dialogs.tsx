// Ported from Radarr's Movie History, InteractiveSearch and Manage Files
// dialogs. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import movieMessages from '@app/components/MovieLibrary/messages';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { formatBytes, formatDate } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { ArrowDownTrayIcon, ClockIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';
import type { HistoryEntry, MovieDetail, MovieFile } from './types';

export const wide = '!max-w-6xl';
export const table =
  'w-full text-left text-sm text-gray-700 dark:text-gray-300';
export const row = 'border-b border-gray-200 dark:border-gray-700';

export const HistoryDialog = ({
  movie,
  onClose,
}: {
  movie: MovieDetail;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { data, error } = useSWR<HistoryEntry[]>(
    `/api/v1/movies/${movie.id}/history`
  );
  return (
    <Dialog
      title={`${t('history')} - ${movie.title}`}
      onCancel={onClose}
      cancelText={intl.formatMessage(movieMessages.close)}
      dialogClass={wide}
    >
      {error ? (
        <p className="text-red-500">
          {intl.formatMessage(movieMessages.actionfailed)}
        </p>
      ) : data && !data.length ? (
        <p>{t('nohistory')}</p>
      ) : (
        <div className="max-h-96 overflow-auto">
          <table className={table}>
            <thead>
              <tr className={row}>
                {[
                  messages.event,
                  messages.sourcetitle,
                  movieMessages.moviefilequalities,
                  messages.indexer,
                  messages.date,
                ].map((m) => (
                  <th key={m.id} className="p-2">
                    {intl.formatMessage(m)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data?.map((h) => (
                <tr key={h.id} className={row}>
                  <td className="p-2">{t(h.eventType)}</td>
                  <td className="break-all p-2">{h.sourceTitle}</td>
                  <td className="p-2">{h.quality}</td>
                  <td className="p-2">{h.indexerName}</td>
                  <td className="whitespace-nowrap p-2">
                    {new Date(h.createdAt).toLocaleString()}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Dialog>
  );
};

interface Release {
  title: string;
  downloadUrl: string;
  magnetUrl?: string;
  infoUrl?: string;
  size: number;
  publishDate: string;
  seeders?: number;
  leechers?: number;
}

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
  const { addToast } = useToasts();
  const [grabbing, setGrabbing] = useState<string>();
  const query = [movie.title, movie.year].filter(Boolean).join(' ');
  const { data, error } = useSWR<
    { indexerName: string; releases?: Release[]; error?: string }[]
  >(`/api/v1/indexer/search?query=${encodeURIComponent(query)}`, {
    revalidateOnFocus: false,
  });
  const { data: history, mutate: mutateHistory } = useSWR<HistoryEntry[]>(
    `/api/v1/movies/${movie.id}/history`
  );

  const releases = (data ?? [])
    .flatMap((r) =>
      (r.releases ?? []).map((release) => ({
        ...release,
        indexer: r.indexerName,
      }))
    )
    .sort((a, b) => (b.seeders ?? 0) - (a.seeders ?? 0));

  const grab = async (release: Release & { indexer: string }) => {
    setGrabbing(release.downloadUrl);
    try {
      await axios.post(`/api/v1/movies/${movie.id}/grab`, {
        downloadUrl: release.magnetUrl || release.downloadUrl,
        title: release.title,
        indexerName: release.indexer,
      });
      addToast(
        intl.formatMessage(messages.grabsent, { title: release.title }),
        { appearance: 'success', autoDismiss: true }
      );
      mutateHistory();
      onGrabbed();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) || t('grabfailed'),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setGrabbing(undefined);
    }
  };

  return (
    <Dialog
      title={`${t('interactivesearch')} - ${movie.title}`}
      onCancel={onClose}
      cancelText={intl.formatMessage(movieMessages.close)}
      dialogClass={wide}
    >
      {error ? (
        <p className="text-red-500">{t('searchfailed')}</p>
      ) : !data ? (
        <p>{t('searching')}</p>
      ) : (
        <div className="max-h-96 overflow-auto">
          {data
            .filter((r) => r.error)
            .map((r) => (
              <p key={r.indexerName} className="text-sm text-yellow-500">
                {intl.formatMessage(messages.indexerfailed, {
                  indexer: r.indexerName,
                  error: r.error,
                })}
              </p>
            ))}
          {!releases.length ? (
            <p>{t('noresults')}</p>
          ) : (
            <table className={table}>
              <thead>
                <tr className={row}>
                  {[
                    messages.age,
                    movieMessages.title,
                    messages.indexer,
                    messages.history,
                    movieMessages.sizeondisk,
                    messages.peers,
                  ].map((m) => (
                    <th key={m.id} className="p-2">
                      {intl.formatMessage(m)}
                    </th>
                  ))}
                  <th />
                </tr>
              </thead>
              <tbody>
                {releases.map((r) => (
                  <tr key={`${r.indexer}-${r.downloadUrl}`} className={row}>
                    <td className="whitespace-nowrap p-2">
                      {formatDate(r.publishDate)}
                    </td>
                    <td className="break-all p-2">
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
                      {history?.some((h) => h.sourceTitle === r.title) && (
                        <ClockIcon
                          className="h-4 w-4"
                          title={t('grabbedbefore')}
                          aria-label={t('grabbedbefore')}
                        />
                      )}
                    </td>
                    <td className="whitespace-nowrap p-2">
                      {formatBytes(r.size)}
                    </td>
                    <td className="p-2">
                      {r.seeders ?? '-'} / {r.leechers ?? '-'}
                    </td>
                    <td className="p-2">
                      <button
                        type="button"
                        title={t('grab')}
                        disabled={grabbing === r.downloadUrl}
                        onClick={() => grab(r)}
                      >
                        <ArrowDownTrayIcon className="h-5 w-5" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          )}
        </div>
      )}
    </Dialog>
  );
};

/**
 * Deletes the chosen movie files after asking. With `preselected`, only that
 * question is asked; otherwise it is Radarr's Manage Files.
 */
export const ManageFilesDialog = ({
  movie,
  files,
  preselected,
  onClose,
  onChanged,
}: {
  movie: MovieDetail;
  files: MovieFile[];
  preselected?: string;
  onClose: () => void;
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { addToast } = useToasts();
  const [selected, setSelected] = useState<string[]>(
    preselected ? [preselected] : []
  );
  const [confirming, setConfirming] = useState(!!preselected);
  const [busy, setBusy] = useState(false);
  const movieFiles = files.filter((f) => f.type === 'movie');

  const remove = async () => {
    setBusy(true);
    try {
      await axios.delete(`/api/v1/movies/${movie.id}/files`, {
        data: { paths: selected },
      });
      setSelected([]);
      setConfirming(false);
      onChanged();
      if (preselected) onClose();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          intl.formatMessage(movieMessages.actionfailed),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={`${t(preselected ? 'deletefile' : 'managefiles')} - ${movie.title}`}
      onCancel={
        confirming && !preselected ? () => setConfirming(false) : onClose
      }
      cancelText={intl.formatMessage(
        confirming ? movieMessages.cancel : movieMessages.close
      )}
      onOk={() => (confirming ? remove() : setConfirming(true))}
      okText={
        confirming
          ? intl.formatMessage(movieMessages.delete)
          : t('deleteselected')
      }
      okButtonType="danger"
      okDisabled={busy || !selected.length}
      dialogClass={wide}
    >
      {confirming ? (
        <p className="break-all">
          {intl.formatMessage(messages.deleteconfirm, {
            path: selected.join(', '),
          })}
        </p>
      ) : !movieFiles.length ? (
        <p>{t('nofiles')}</p>
      ) : (
        <div className="max-h-96 overflow-auto">
          <table className={table}>
            <thead>
              <tr className={row}>
                <th className="p-2">
                  <input
                    type="checkbox"
                    aria-label={intl.formatMessage(movieMessages.all)}
                    checked={selected.length === movieFiles.length}
                    onChange={(e) =>
                      setSelected(
                        e.target.checked
                          ? movieFiles.map((f) => f.relativePath)
                          : []
                      )
                    }
                  />
                </th>
                {[
                  messages.relativepath,
                  movieMessages.sizeondisk,
                  movieMessages.moviefilequalities,
                ].map((m) => (
                  <th key={m.id} className="p-2">
                    {intl.formatMessage(m)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {movieFiles.map((f) => (
                <tr key={f.relativePath} className={row}>
                  <td className="p-2">
                    <input
                      type="checkbox"
                      aria-label={f.relativePath}
                      checked={selected.includes(f.relativePath)}
                      onChange={(e) =>
                        setSelected(
                          e.target.checked
                            ? [...selected, f.relativePath]
                            : selected.filter((p) => p !== f.relativePath)
                        )
                      }
                    />
                  </td>
                  <td className="break-all p-2">{f.relativePath}</td>
                  <td className="whitespace-nowrap p-2">
                    {formatBytes(f.size)}
                  </td>
                  <td className="p-2">{f.quality}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
    </Dialog>
  );
};
