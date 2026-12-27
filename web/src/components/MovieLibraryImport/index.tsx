// Ported from Radarr's ImportMovieSelectFolder (GPL-3.0),
// https://github.com/Radarr/Radarr:
// frontend/src/AddMovie/ImportMovie/SelectFolder/ImportMovieSelectFolder.js
// and frontend/src/RootFolder/RootFolderRow.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import type { ImportFolder } from '@app/components/MovieLibraryImport/types';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { XMarkIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.MovieLibraryImport', {
  libraryimport: 'Library Import',
  header: 'Import an existing organized library to add movies to Castrarium',
  tips: 'Some tips to ensure the import goes smoothly:',
  tipquality:
    'Make sure that your files include the quality in their filenames. e.g. <code>movie.2008.bluray.mkv</code>',
  tiprootpath:
    'Point Castrarium to the folder containing all of your movies, not a specific movie. e.g. <code>/movies</code> and not <code>/movies/the matrix</code>. Additionally, each movie must be in its own folder within the root/library folder.',
  tipdownloads:
    'Do not use for importing downloads from your download client, this is only for existing organized libraries, not unsorted files.',
  scan: 'Scan',
  scanfailed: 'Unable to scan the movie library.',
  recentfolders: 'Recent Folders',
  path: 'Path',
  freespace: 'Free Space',
  unmappedfolders: 'Unmapped Folders',
  unavailable: 'Unavailable',
  remove: 'Remove Root Folder',
  removeconfirm:
    'Are you sure you want to remove the root folder "{path}"? Files and folders are not deleted from disk.',
  nofolders:
    'No movie folders yet. Add a folder with type Movies in <link>Settings > Folders</link>.',
  loaderror: 'Unable to load root folders',
});

const formatBytes = (bytes: number) => {
  if (!bytes) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  const unit = Math.min(Math.floor(Math.log2(bytes) / 10), units.length - 1);
  return `${Number((bytes / 1024 ** unit).toFixed(1))} ${units[unit]}`;
};

const code = (chunks: React.ReactNode) => (
  <code className="font-mono text-xs">{chunks}</code>
);

const MovieLibraryImport = () => {
  const intl = useIntl();
  const router = useRouter();
  const { addToast } = useToasts();
  const [isScanning, setIsScanning] = useState(false);
  const {
    data: folders,
    error,
    mutate,
  } = useSWR<ImportFolder[]>('/api/v1/libraryimport/folders');

  // Re-check the files of movies already in the library, then list the
  // folders still to import.
  const scan = async () => {
    setIsScanning(true);
    try {
      await axios.post('/api/v1/libraryimport/rescan');
      router.push('/movies/libraryimport/all');
    } catch {
      addToast(intl.formatMessage(messages.scanfailed), {
        appearance: 'error',
        autoDismiss: true,
      });
      setIsScanning(false);
    }
  };

  const remove = async (folder: ImportFolder) => {
    if (
      !window.confirm(
        intl.formatMessage(messages.removeconfirm, { path: folder.path })
      )
    ) {
      return;
    }
    await axios.delete(`/api/v1/rootfolder/${folder.id}`);
    mutate();
  };

  return (
    <>
      <PageTitle title={intl.formatMessage(messages.libraryimport)} />
      <div className="mt-6 text-gray-700 dark:text-gray-300">
        <h1 className="mb-10 text-center text-2xl font-light md:text-4xl">
          {intl.formatMessage(messages.header)}
        </h1>

        <div className="text-xl">
          {intl.formatMessage(messages.tips)}
          <ul className="list-disc pl-5 text-sm">
            <li>{intl.formatMessage(messages.tipquality, { code })}</li>
            <li>{intl.formatMessage(messages.tiprootpath, { code })}</li>
            <li>{intl.formatMessage(messages.tipdownloads)}</li>
          </ul>
        </div>

        {error ? (
          <p className="mt-10 text-red-500">
            {intl.formatMessage(messages.loaderror)}
          </p>
        ) : !folders ? (
          <LoadingSpinner />
        ) : folders.length === 0 ? (
          <p className="mt-10 text-center">
            {intl.formatMessage(messages.nofolders, {
              link: (chunks: React.ReactNode) => (
                <Link href="/settings/rootfolders" className="text-[#5d9cec]">
                  {chunks}
                </Link>
              ),
            })}
          </p>
        ) : (
          <>
            <button
              type="button"
              className="mt-10 rounded bg-[#5d9cec] px-4 py-2 text-sm text-white hover:bg-[#4b91ea] disabled:opacity-60"
              disabled={isScanning || !folders.some((f) => f.accessible)}
              onClick={scan}
            >
              {intl.formatMessage(messages.scan)}
            </button>

            <h2 className="mt-6 border-b border-gray-300 pb-1 text-xl dark:border-gray-700">
              {intl.formatMessage(messages.recentfolders)}
            </h2>
            <table className="mt-5 w-full text-sm">
              <thead>
                <tr className="border-b border-gray-300 text-left dark:border-gray-700">
                  <th className="p-2">{intl.formatMessage(messages.path)}</th>
                  <th className="w-36 p-2">
                    {intl.formatMessage(messages.freespace)}
                  </th>
                  <th className="w-40 p-2">
                    {intl.formatMessage(messages.unmappedfolders)}
                  </th>
                  <th className="w-12 p-2" />
                </tr>
              </thead>
              <tbody>
                {folders.map((folder) => (
                  <tr
                    key={folder.id}
                    className="border-b border-gray-200 hover:bg-gray-500/10 dark:border-gray-800"
                  >
                    <td className="p-2">
                      {folder.accessible ? (
                        <Link
                          href={`/movies/libraryimport/${folder.id}`}
                          className="text-[#5d9cec] hover:underline"
                        >
                          {folder.path}
                        </Link>
                      ) : (
                        <>
                          {folder.path}
                          <span className="ml-2 rounded bg-red-500 px-1.5 py-0.5 text-xs text-white">
                            {intl.formatMessage(messages.unavailable)}
                          </span>
                        </>
                      )}
                    </td>
                    <td className="p-2">
                      {folder.accessible
                        ? formatBytes(folder.freeSpaceBytes)
                        : '-'}
                    </td>
                    <td className="p-2">
                      {folder.accessible ? folder.unmappedFolders.length : '-'}
                    </td>
                    <td className="p-2 text-center">
                      <button
                        type="button"
                        title={intl.formatMessage(messages.remove)}
                        aria-label={intl.formatMessage(messages.remove)}
                        onClick={() => remove(folder)}
                      >
                        <XMarkIcon className="h-4 w-4" />
                      </button>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </>
        )}
      </div>
    </>
  );
};

export default MovieLibraryImport;
