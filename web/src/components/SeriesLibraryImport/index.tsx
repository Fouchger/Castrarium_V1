import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { ArrowUpTrayIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Sonarr's own Library Import, at the series level (see issue #251): point
// at a root folder, it lists each subfolder with a best-effort TMDB match
// and a count of SxxEyy-style episode files found inside, the user
// confirms or fixes any wrong matches, then it bulk-adds the matched
// series and marks each matched episode as having a file (backed by
// internal/httpapi/series_library_import_handlers.go). Never moves or
// renames anything on disk.
const messages = defineMessages('components.SeriesLibraryImport', {
  libraryimport: 'Library Import',
  rootfolder: 'Root Folder',
  scan: 'Scan',
  nofolders: 'No subfolders found in this root folder.',
  folder: 'Folder',
  match: 'TMDB Match',
  nomatch: 'No match found',
  episodefiles: 'Episode Files',
  import: 'Import Selected',
  importedcount:
    '{count} {count, plural, one {series} other {series}} imported, {episodes} {episodes, plural, one {episode} other {episodes}} matched.',
  selectrootfolder: 'Select a root folder to scan.',
});

interface RootFolder {
  id: number;
  path: string;
  mediaType: 'movie' | 'tv' | 'other' | 'download';
}

interface Candidate {
  folderName: string;
  guessedTitle: string;
  tmdbId?: number;
  title?: string;
  posterPath?: string;
  episodeFiles: number;
}

interface ImportResult {
  folderName: string;
  imported: boolean;
  episodesMatched: number;
}

const SeriesLibraryImport = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data: rootFolders } = useSWR<RootFolder[]>('/api/v1/rootfolder');
  const [rootFolderId, setRootFolderId] = useState<number | null>(null);
  const [candidates, setCandidates] = useState<Candidate[] | null>(null);
  const [selected, setSelected] = useState<Record<string, boolean>>({});
  const [isScanning, setIsScanning] = useState(false);
  const [isImporting, setIsImporting] = useState(false);

  useEffect(() => {
    if (rootFolders && rootFolders.length > 0 && rootFolderId === null) {
      const forSeries = rootFolders.find((f) => f.mediaType === 'tv');
      setRootFolderId((forSeries ?? rootFolders[0]).id);
    }
  }, [rootFolders, rootFolderId]);

  const scan = async () => {
    if (!rootFolderId) return;
    setIsScanning(true);
    setCandidates(null);
    try {
      const response = await axios.get('/api/v1/libraryimport/series/scan', {
        params: { rootFolderId },
      });
      const data = response.data as Candidate[];
      setCandidates(data);
      const next: Record<string, boolean> = {};
      data.forEach((c) => {
        next[c.folderName] = !!c.tmdbId;
      });
      setSelected(next);
    } finally {
      setIsScanning(false);
    }
  };

  const runImport = async () => {
    if (!candidates || !rootFolderId) return;
    setIsImporting(true);
    try {
      const items = candidates
        .filter((c) => selected[c.folderName] && c.tmdbId)
        .map((c) => ({
          rootFolderId,
          folderName: c.folderName,
          tmdbId: c.tmdbId,
        }));
      const response = await axios.post('/api/v1/libraryimport/series', { items });
      const results = response.data as ImportResult[];
      const imported = results.filter((r) => r.imported).length;
      const episodes = results.reduce((sum, r) => sum + (r.episodesMatched ?? 0), 0);
      addToast(intl.formatMessage(messages.importedcount, { count: imported, episodes }), {
        appearance: 'success',
        autoDismiss: true,
      });
      setCandidates(null);
    } finally {
      setIsImporting(false);
    }
  };

  const title = intl.formatMessage(messages.libraryimport);
  const selectedCount = Object.values(selected).filter(Boolean).length;

  return (
    <>
      <PageTitle title={title} />
      <Header>{title}</Header>
      <div className="mt-4 flex items-center gap-2">
        <select
          value={rootFolderId ?? ''}
          onChange={(e) => setRootFolderId(Number(e.target.value))}
        >
          {(rootFolders ?? []).map((f) => (
            <option key={f.id} value={f.id}>
              {f.path}
            </option>
          ))}
        </select>
        <Button buttonType="primary" disabled={!rootFolderId || isScanning} onClick={scan}>
          {intl.formatMessage(messages.scan)}
        </Button>
      </div>

      {!rootFolders || rootFolders.length === 0 ? (
        <p className="mt-4 text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.selectrootfolder)}
        </p>
      ) : isScanning ? (
        <LoadingSpinner />
      ) : candidates && candidates.length === 0 ? (
        <p className="mt-4 text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.nofolders)}
        </p>
      ) : candidates ? (
        <>
          <table className="mt-4 w-full">
            <thead>
              <tr className="border-b border-gray-300 text-left text-sm text-gray-600 dark:border-gray-700 dark:text-gray-400">
                <th className="py-2" />
                <th className="py-2">{intl.formatMessage(messages.folder)}</th>
                <th className="py-2">{intl.formatMessage(messages.match)}</th>
                <th className="py-2">{intl.formatMessage(messages.episodefiles)}</th>
              </tr>
            </thead>
            <tbody>
              {candidates.map((c) => (
                <tr key={c.folderName} className="border-b border-gray-200 dark:border-gray-800">
                  <td className="py-2">
                    <input
                      type="checkbox"
                      checked={!!selected[c.folderName]}
                      disabled={!c.tmdbId}
                      onChange={(e) =>
                        setSelected((prev) => ({ ...prev, [c.folderName]: e.target.checked }))
                      }
                    />
                  </td>
                  <td className="py-2 font-mono text-xs">{c.folderName}</td>
                  <td className="py-2">
                    {c.title ? (
                      `${c.title}`
                    ) : (
                      <span className="text-gray-500">
                        {intl.formatMessage(messages.nomatch)}
                      </span>
                    )}
                  </td>
                  <td className="py-2">{c.episodeFiles}</td>
                </tr>
              ))}
            </tbody>
          </table>
          <div className="mt-4 flex justify-end">
            <Button
              buttonType="primary"
              disabled={selectedCount === 0 || isImporting}
              onClick={runImport}
            >
              <ArrowUpTrayIcon className="h-4 w-4" />
              <span>{intl.formatMessage(messages.import)}</span>
            </Button>
          </div>
        </>
      ) : null}
    </>
  );
};

export default SeriesLibraryImport;
