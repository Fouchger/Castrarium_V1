// Sonarr's Root Folders list, over the folders of Settings > Folders, for
// series and movies together.
import Button from '@app/components/Common/Button';
import ConfirmButton from '@app/components/Common/ConfirmButton';
import FolderBrowser from '@app/components/Common/FolderBrowser';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Table from '@app/components/Common/Table';
import useToasts from '@app/hooks/useToasts';
import { PlusIcon, TrashIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import Link from 'next/link';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';

interface ImportFolder {
  id: number;
  path: string;
  accessible: boolean;
  freeSpaceBytes: number;
  unmappedFolders: unknown[];
}

const size = (bytes: number) => {
  const units = ['B', 'KiB', 'MiB', 'GiB', 'TiB', 'PiB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit++;
  }
  return `${value.toFixed(unit ? 1 : 0)} ${units[unit]}`;
};

const RootFolders = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const series = useSWR<ImportFolder[]>('/api/v1/libraryimport/series/folders');
  const movies = useSWR<ImportFolder[]>('/api/v1/libraryimport/folders');
  const [adding, setAdding] = useState<'tv' | 'movie'>();

  const run = async (action: () => Promise<unknown>) => {
    try {
      await action();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          intl.formatMessage(messages.folderfailed),
        { appearance: 'error', autoDismiss: true }
      );
    }
    series.mutate();
    movies.mutate();
  };

  const rows = [
    ...(series.data ?? []).map((f) => ({ ...f, media: 'series' as const })),
    ...(movies.data ?? []).map((f) => ({ ...f, media: 'movies' as const })),
  ].sort((a, b) => a.path.localeCompare(b.path));

  return (
    <section
      className="mb-10"
      aria-label={intl.formatMessage(messages.rootfolders)}
    >
      <h3 className="heading">{intl.formatMessage(messages.rootfolders)}</h3>
      <p className="description mb-4">
        {intl.formatMessage(messages.rootfolderscaption)}
      </p>
      {!series.data || !movies.data ? (
        <LoadingSpinner />
      ) : (
        <Table>
          <thead>
            <tr>
              <Table.TH>{intl.formatMessage(messages.path)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.type)}</Table.TH>
              <Table.TH>{intl.formatMessage(messages.freespace)}</Table.TH>
              <Table.TH>
                {intl.formatMessage(messages.unmappedfolders)}
              </Table.TH>
              <Table.TH />
            </tr>
          </thead>
          <Table.TBody>
            {rows.map((folder) => (
              <tr key={folder.id}>
                <Table.TD>
                  <Link
                    href={`/${folder.media}/libraryimport/${folder.id}`}
                    className="font-mono text-sm text-indigo-500 hover:underline"
                  >
                    {folder.path}
                  </Link>
                </Table.TD>
                <Table.TD>
                  {intl.formatMessage(
                    messages[
                      folder.media === 'series' ? 'typeseries' : 'typemovie'
                    ]
                  )}
                </Table.TD>
                <Table.TD>
                  {folder.accessible
                    ? size(folder.freeSpaceBytes)
                    : intl.formatMessage(messages.unavailable)}
                </Table.TD>
                <Table.TD>
                  {folder.accessible ? folder.unmappedFolders.length : '—'}
                </Table.TD>
                <Table.TD alignText="right">
                  <ConfirmButton
                    onClick={() =>
                      run(() => axios.delete(`/api/v1/rootfolder/${folder.id}`))
                    }
                    confirmText={intl.formatMessage(messages.remove)}
                  >
                    <TrashIcon />
                    <span className="sr-only">
                      {intl.formatMessage(messages.removefolder, {
                        path: folder.path,
                      })}
                    </span>
                  </ConfirmButton>
                </Table.TD>
              </tr>
            ))}
          </Table.TBody>
        </Table>
      )}
      <div className="mt-4 flex gap-2">
        {(['tv', 'movie'] as const).map((type) => (
          <Button key={type} onClick={() => setAdding(type)}>
            <PlusIcon />
            <span>
              {intl.formatMessage(
                messages[type === 'tv' ? 'addseriesfolder' : 'addmoviefolder']
              )}
            </span>
          </Button>
        ))}
      </div>
      <FolderBrowser
        isOpen={!!adding}
        onClose={() => setAdding(undefined)}
        onSelect={(path) => {
          const mediaType = adding;
          setAdding(undefined);
          run(() => axios.post('/api/v1/rootfolder', { path, mediaType }));
        }}
      />
    </section>
  );
};

export default RootFolders;
