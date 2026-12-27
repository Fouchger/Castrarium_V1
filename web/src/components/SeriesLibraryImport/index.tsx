// Ported from Sonarr's ImportSeriesSelectFolder (GPL-3.0),
// https://github.com/Sonarr/Sonarr (commit f8e9c8e):
// frontend/src/AddSeries/ImportSeries/SelectFolder/ and
// frontend/src/RootFolder/RootFolderRow.tsx.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import type { SeriesImportFolder } from '@app/components/SeriesLibraryImport/types';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import {
  ChevronRightIcon,
  FolderIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.SeriesLibraryImport', {
  libraryimport: 'Library Import',
  media: 'Media',
  importseries: 'Import Series',
  header: 'Import series you already have',
  description:
    'Point Castrarium at a folder that holds your organized shows, then pick it to scan and import.',
  tips: 'Some tips to ensure the import goes smoothly:',
  tipquality:
    'Make sure that your files include the quality in their filenames. eg. <code>episode.s02e15.bluray.mkv</code>',
  tiprootpath:
    'Point Castrarium to the folder containing all of your tv shows, not a specific one. eg. "<code>/tv shows</code>" and not "<code>/tv shows/the simpsons</code>". Additionally, each series must be in its own folder within the root/library folder.',
  tipdownloads:
    'Do not use for importing downloads from your download client, this is only for existing organized libraries, not unsorted files.',
  scan: 'Scan',
  scanfailed: 'Unable to start the library scan.',
  nothing: 'Nothing to import',
  folderstoimport:
    '{count} {count, plural, one {folder} other {folders}} to import',
  free: '{space} Free',
  unavailable: 'Unavailable',
  notaccessible: 'Folder is not accessible',
  importfrom: 'Import from {path}',
  remove: 'Remove Root Folder',
  removeconfirm:
    'Are you sure you want to remove the root folder "{path}"? Files and folders are not deleted from disk.',
  nofolders:
    'No series folders yet. Add a folder with type Series in <link>Settings > Folders</link>.',
  choosefolder: 'Choose Another Folder',
  loaderror: 'Unable to load root folders',
});

const formatBytes = (bytes: number) => {
  if (!bytes) return '0 B';
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  const unit = Math.min(Math.floor(Math.log2(bytes) / 10), units.length - 1);
  return `${Number((bytes / 1024 ** unit).toFixed(1))} ${units[unit]}`;
};

const code = (chunks: React.ReactNode) => (
  <code className="rounded border border-gray-300 bg-white px-1.5 py-px font-mono text-xs dark:border-gray-700 dark:bg-gray-900">
    {chunks}
  </code>
);

const button =
  'rounded-lg border border-gray-300 bg-gray-200 px-4 py-2 text-sm font-medium text-gray-800 hover:bg-gray-300 disabled:opacity-60 dark:border-gray-600 dark:bg-gray-700 dark:text-gray-200 dark:hover:bg-gray-600';

const SeriesLibraryImport = () => {
  const intl = useIntl();
  const router = useRouter();
  const { addToast } = useToasts();
  const [isStarting, setIsStarting] = useState(false);
  const {
    data: folders,
    error,
    mutate,
  } = useSWR<SeriesImportFolder[]>('/api/v1/libraryimport/series/folders');

  // Sonarr's library scan rescans the series already in the library; the
  // folders still to import are then listed, ready to search.
  const scan = async () => {
    setIsStarting(true);
    try {
      await axios.post('/api/v1/libraryimport/series/scan');
      router.push('/series/libraryimport/all');
    } catch {
      addToast(intl.formatMessage(messages.scanfailed), {
        appearance: 'error',
        autoDismiss: true,
      });
      setIsStarting(false);
    }
  };

  const remove = async (folder: SeriesImportFolder) => {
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
        <div className="mb-6 text-sm">
          {intl.formatMessage(messages.media)} ·{' '}
          <span className="font-medium text-gray-900 dark:text-white">
            {intl.formatMessage(messages.importseries)}
          </span>
        </div>
        <h1 className="text-lg font-semibold text-gray-900 dark:text-white">
          {intl.formatMessage(messages.header)}
        </h1>
        <p className="mb-5 mt-1 max-w-lg text-sm">
          {intl.formatMessage(messages.description)}
        </p>

        <details className="group mb-5 rounded-xl border border-gray-300 bg-gray-200 dark:border-gray-700 dark:bg-gray-800">
          <summary className="flex cursor-pointer list-none items-center gap-2 px-3.5 py-3 text-sm font-medium [&::-webkit-details-marker]:hidden">
            <ChevronRightIcon className="h-3 w-3 shrink-0 transition-transform group-open:rotate-90" />
            {intl.formatMessage(messages.tips)}
          </summary>
          <ul className="list-disc space-y-2 pb-3 pl-9 pr-4 text-sm">
            <li>{intl.formatMessage(messages.tipquality, { code })}</li>
            <li>{intl.formatMessage(messages.tiprootpath, { code })}</li>
            <li>{intl.formatMessage(messages.tipdownloads)}</li>
          </ul>
        </details>

        {error ? (
          <p className="text-red-500">
            {intl.formatMessage(messages.loaderror)}
          </p>
        ) : !folders ? (
          <LoadingSpinner />
        ) : (
          <>
            {folders.length === 0 ? (
              <p className="mb-5 text-sm">
                {intl.formatMessage(messages.nofolders, {
                  link: (chunks: React.ReactNode) => (
                    <Link
                      href="/settings/rootfolders"
                      className="text-cyan-700 underline dark:text-cyan-400"
                    >
                      {chunks}
                    </Link>
                  ),
                })}
              </p>
            ) : (
              <button
                type="button"
                className={`${button} mb-3`}
                disabled={isStarting || !folders.some((f) => f.accessible)}
                onClick={scan}
              >
                {intl.formatMessage(messages.scan)}
              </button>
            )}

            <ul className="flex flex-col gap-1.5">
              {folders.map((folder) => (
                <li
                  key={folder.id}
                  className={`relative rounded-lg border border-gray-300 bg-white dark:border-gray-700 dark:bg-gray-800 ${
                    folder.accessible ? 'hover:border-cyan-600' : 'opacity-80'
                  }`}
                >
                  {folder.accessible && (
                    <Link
                      href={`/series/libraryimport/${folder.id}`}
                      className="absolute inset-0 rounded-lg"
                      aria-label={intl.formatMessage(messages.importfrom, {
                        path: folder.path,
                      })}
                    />
                  )}
                  <div className="pointer-events-none relative flex items-center gap-3 py-2.5 pl-3.5 pr-3">
                    <FolderIcon className="h-5 w-5 shrink-0" />
                    <div className="min-w-0 flex-1">
                      <div className="truncate font-mono text-sm font-medium text-cyan-700 dark:text-cyan-400">
                        {folder.path}
                      </div>
                      <div className="text-xs">
                        {folder.accessible ? (
                          <>
                            {folder.unmappedFolders.length
                              ? intl.formatMessage(messages.folderstoimport, {
                                  count: folder.unmappedFolders.length,
                                })
                              : intl.formatMessage(messages.nothing)}
                            <span className="mx-2 text-gray-400">·</span>
                            {intl.formatMessage(messages.free, {
                              space: formatBytes(folder.freeSpaceBytes),
                            })}
                          </>
                        ) : (
                          intl.formatMessage(messages.notaccessible)
                        )}
                      </div>
                    </div>
                    {!folder.accessible && (
                      <span className="rounded bg-red-500 px-1.5 py-0.5 text-xs text-white">
                        {intl.formatMessage(messages.unavailable)}
                      </span>
                    )}
                    <button
                      type="button"
                      className="pointer-events-auto p-1"
                      title={intl.formatMessage(messages.remove)}
                      aria-label={intl.formatMessage(messages.remove)}
                      onClick={() => remove(folder)}
                    >
                      <XMarkIcon className="h-4 w-4" />
                    </button>
                  </div>
                </li>
              ))}
            </ul>

            <Link
              href="/settings/rootfolders"
              className={`${button} mt-5 inline-block`}
            >
              {intl.formatMessage(messages.choosefolder)}
            </Link>
          </>
        )}
      </div>
    </>
  );
};

export default SeriesLibraryImport;
