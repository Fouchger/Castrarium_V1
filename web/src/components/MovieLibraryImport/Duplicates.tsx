// Compares the copies of a movie found by Library Import. Radarr has no
// equivalent.
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import type {
  LookupResult,
  MovieCopy,
} from '@app/components/MovieLibraryImport/types';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { formatBytes, formatDate } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.MovieLibraryImport.Duplicates', {
  title: 'Duplicate - {title}',
  help: 'Best quality first. Keeping a copy imports it; if the movie already has a copy in the library, "(Version N)" is added to the end of its names.',
  quality: 'Quality',
  copy: 'Folder and file',
  size: 'Size',
  modified: 'Modified',
  subtitles: 'Subtitles',
  inlibrary: 'In library',
  best: 'Best quality',
  nofile: 'No video file',
  foldersize: '{size} in {count} {count, plural, one {file} other {files}}',
  keep: 'Keep and import',
  delete: 'Delete',
  close: 'Close',
  nocopies: 'No copies found.',
  loadfailed: 'Unable to compare the copies.',
  keepfailed: 'Unable to import: {error}',
  deletetitle: 'Delete folder and files',
  deletewarning:
    'This permanently deletes the folder below and all {count} {count, plural, one {file} other {files}} in it ({size}). It cannot be undone.',
  deletefailed: 'Unable to delete: {error}',
});

interface Props {
  movie: LookupResult;
  folders: { rootFolderId: number; relativePath: string }[];
  onKeep: (copy: MovieCopy) => Promise<void>;
  onDeleted: (copy: MovieCopy) => Promise<void>;
  onInLibrary: (tmdbId: number, inLibrary: boolean) => void;
  onClose: () => void;
}

const errorText = (e: unknown) =>
  axios.isAxiosError(e)
    ? (e.response?.data?.message ?? e.message)
    : e instanceof Error
      ? e.message
      : String(e);

const button =
  'h-8 whitespace-nowrap rounded-md border px-3 text-xs font-medium text-white disabled:opacity-60';

const Duplicates = ({
  movie,
  folders,
  onKeep,
  onDeleted,
  onInLibrary,
  onClose,
}: Props) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [copies, setCopies] = useState<MovieCopy[]>();
  const [failed, setFailed] = useState(false);
  const [deleting, setDeleting] = useState<MovieCopy>();
  const [busy, setBusy] = useState(false);
  // Counts the actions taken, each of which changes what there is to compare.
  const [changes, setChanges] = useState(0);
  // The folders are compared by value, as the rows behind them change.
  const key = JSON.stringify(folders);

  useEffect(() => {
    // Only the latest request may apply its answer.
    let stale = false;
    axios
      .post<{ copies: MovieCopy[] }>('/api/v1/libraryimport/copies', {
        tmdbId: movie.tmdbId,
        folders: JSON.parse(key),
      })
      .then(({ data }) => {
        if (stale) return;
        setCopies(data.copies);
        onInLibrary(
          movie.tmdbId,
          data.copies.some((c) => c.inLibrary)
        );
      })
      .catch(() => {
        if (!stale) setFailed(true);
      });
    return () => {
      stale = true;
    };
  }, [movie.tmdbId, key, changes, onInLibrary]);

  const run = async (
    action: () => Promise<void>,
    failure: (typeof messages)['keepfailed']
  ) => {
    setBusy(true);
    try {
      await action();
      setChanges((n) => n + 1);
    } catch (e) {
      addToast(intl.formatMessage(failure, { error: errorText(e) }), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setBusy(false);
    }
  };

  if (deleting) {
    return (
      <Dialog
        title={intl.formatMessage(messages.deletetitle)}
        onCancel={() => setDeleting(undefined)}
        cancelText={intl.formatMessage(messages.close)}
        okText={intl.formatMessage(messages.delete)}
        okButtonType="danger"
        okDisabled={busy}
        onOk={() =>
          run(async () => {
            await axios.delete('/api/v1/libraryimport/copies', {
              data: {
                tmdbId: movie.tmdbId,
                version: deleting.inLibrary ? deleting.version : 0,
                rootFolderId: deleting.rootFolderId,
                relativePath: deleting.relativePath,
              },
            });
            setDeleting(undefined);
            await onDeleted(deleting);
          }, messages.deletefailed)
        }
      >
        <p className="mb-3 break-all font-mono text-sm">{deleting.path}</p>
        <p className="text-sm text-red-500">
          {intl.formatMessage(messages.deletewarning, {
            count: deleting.fileCount,
            size: formatBytes(deleting.folderSize),
          })}
        </p>
      </Dialog>
    );
  }

  return (
    <Dialog
      title={intl.formatMessage(messages.title, {
        title: movie.year ? `${movie.title} (${movie.year})` : movie.title,
      })}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.close)}
      dialogClass="!max-w-6xl"
    >
      {failed ? (
        <p className="text-red-500">
          {intl.formatMessage(messages.loadfailed)}
        </p>
      ) : !copies ? (
        <LoadingSpinner />
      ) : !copies.length ? (
        <p>{intl.formatMessage(messages.nocopies)}</p>
      ) : (
        <>
          <p className="mb-3 text-sm">{intl.formatMessage(messages.help)}</p>
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm text-gray-700 dark:text-gray-300">
              <thead>
                <tr className="border-b border-gray-200 text-xs uppercase dark:border-gray-700">
                  {(
                    [
                      'quality',
                      'copy',
                      'size',
                      'modified',
                      'subtitles',
                    ] as const
                  ).map((h) => (
                    <th key={h} className="p-2">
                      {intl.formatMessage(messages[h])}
                    </th>
                  ))}
                  <th />
                </tr>
              </thead>
              <tbody>
                {copies.map((c, i) => (
                  <tr
                    key={c.path}
                    className="border-b border-gray-200 align-top dark:border-gray-700"
                  >
                    <td className="whitespace-nowrap p-2 font-semibold">
                      {c.quality}
                      {i === 0 && copies.length > 1 && (
                        <span className="mt-1 block text-xs font-medium text-green-500">
                          {intl.formatMessage(messages.best)}
                        </span>
                      )}
                    </td>
                    <td className="min-w-[16rem] break-all p-2">
                      <div className="font-mono text-xs">{c.path}</div>
                      <div className="mt-1 font-mono text-xs opacity-70">
                        {c.file || intl.formatMessage(messages.nofile)}
                      </div>
                      {c.inLibrary && (
                        <span className="mt-1 inline-block rounded-full bg-cyan-600/20 px-2 text-xs text-cyan-500">
                          {intl.formatMessage(messages.inlibrary)}
                        </span>
                      )}
                    </td>
                    <td className="whitespace-nowrap p-2">
                      {formatBytes(c.fileSize)}
                      <span className="block text-xs opacity-70">
                        {intl.formatMessage(messages.foldersize, {
                          size: formatBytes(c.folderSize),
                          count: c.fileCount,
                        })}
                      </span>
                    </td>
                    <td className="whitespace-nowrap p-2">
                      {c.file ? formatDate(c.modified) : ''}
                    </td>
                    <td className="p-2">{c.subtitles}</td>
                    <td className="p-2">
                      <div className="flex justify-end gap-2">
                        {!c.inLibrary && (
                          <button
                            type="button"
                            className={`${button} border-cyan-700 bg-cyan-700 hover:bg-cyan-800`}
                            disabled={busy}
                            onClick={() =>
                              run(() => onKeep(c), messages.keepfailed)
                            }
                          >
                            {intl.formatMessage(messages.keep)}
                          </button>
                        )}
                        <button
                          type="button"
                          className={`${button} border-red-600 bg-red-600 hover:bg-red-700`}
                          disabled={busy}
                          onClick={() => setDeleting(c)}
                        >
                          {intl.formatMessage(messages.delete)}
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </Dialog>
  );
};

export default Duplicates;
