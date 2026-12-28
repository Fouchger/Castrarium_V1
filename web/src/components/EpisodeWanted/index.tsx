import Link from 'next/link';
import { Transition } from '@headlessui/react';
import Button from '@app/components/Common/Button';
import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PageTitle from '@app/components/Common/PageTitle';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { ArrowPathIcon, MagnifyingGlassIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { Fragment, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Sonarr's own Wanted > Missing / Cutoff Unmet tables, at episode
// granularity (see issue #251). "Search" enqueues #252's automatic
// search+grab (internal/autosearch) in the background; "Interactive
// Search" opens the same indexer search this app's Settings > Indexers
// page already uses, with a Grab button per result for picking a release
// by hand -- same split MovieWanted gives movies.
const messages = defineMessages('components.EpisodeWanted', {
  missing: 'Missing',
  cutoffunmet: 'Cutoff Unmet',
  unknownquality:
    'A file of unknown quality is not replaced by Search. Use Interactive Search to choose its replacement.',
  empty: 'Nothing here.',
  series: 'Series',
  episode: 'Episode',
  title: 'Title',
  airdate: 'Air Date',
  quality: 'Quality',
  search: 'Interactive Search',
  searchtitle: 'Search releases for {title}',
  grab: 'Grab',
  grabbed: '<strong>{title}</strong> sent to qbittorrent.',
  grabfailed: 'Unable to send this release to qbittorrent.',
  noresults: 'No releases found.',
  autosearch: 'Search',
  autosearchstarted: 'Searching for <strong>{title}</strong>.',
  autosearchfailed: 'Unable to start the search.',
});

interface EpisodeEntry {
  id: number;
  seasonNumber: number;
  episodeNumber: number;
  title: string;
  airDate?: string;
  fileQuality?: string;
  seriesId: number;
  seriesTitle: string;
}

interface Release {
  title: string;
  downloadUrl: string;
  size: number;
  publishDate: string;
}

interface IndexerSearchResult {
  indexerId: number;
  indexerName: string;
  releases?: Release[];
  error?: string;
}

const formatSize = (bytes: number) => {
  if (!bytes) return '';
  const units = ['B', 'KB', 'MB', 'GB', 'TB'];
  let value = bytes;
  let unit = 0;
  while (value >= 1024 && unit < units.length - 1) {
    value /= 1024;
    unit += 1;
  }
  return `${value.toFixed(1)} ${units[unit]}`;
};

interface EpisodeWantedProps {
  variant: 'missing' | 'cutoffUnmet';
}

const episodeCode = (e: EpisodeEntry) =>
  `S${String(e.seasonNumber).padStart(2, '0')}E${String(e.episodeNumber).padStart(2, '0')}`;

const episodeLabel = (e: EpisodeEntry) => `${e.seriesTitle} ${episodeCode(e)}`;

const EpisodeWanted = ({ variant }: EpisodeWantedProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const endpoint =
    variant === 'missing'
      ? '/api/v1/wanted/episodes/missing'
      : '/api/v1/wanted/episodes/cutoffunmet';
  const { data: episodes } = useSWR<EpisodeEntry[]>(endpoint);
  const [searchEpisode, setSearchEpisode] = useState<EpisodeEntry | null>(null);
  const [results, setResults] = useState<IndexerSearchResult[]>([]);
  const [isSearching, setIsSearching] = useState(false);
  const [grabbing, setGrabbing] = useState<string | null>(null);
  const [autoSearching, setAutoSearching] = useState<number | null>(null);

  const openSearch = async (episode: EpisodeEntry) => {
    setSearchEpisode(episode);
    setResults([]);
    setIsSearching(true);
    try {
      const response = await axios.get('/api/v1/indexer/search', {
        params: { query: episodeLabel(episode) },
      });
      setResults(response.data as IndexerSearchResult[]);
    } finally {
      setIsSearching(false);
    }
  };

  const grab = async (episode: EpisodeEntry, release: Release, indexerName: string) => {
    setGrabbing(release.downloadUrl);
    try {
      await axios.post(`/api/v1/series/episodes/${episode.id}/grab`, {
        downloadUrl: release.downloadUrl,
        title: release.title,
        indexerName,
      });
      addToast(
        intl.formatMessage(messages.grabbed, {
          title: release.title,
          strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
        }),
        { appearance: 'success', autoDismiss: true }
      );
      setSearchEpisode(null);
    } catch {
      addToast(intl.formatMessage(messages.grabfailed), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setGrabbing(null);
    }
  };

  // handleAutoSearch triggers #252's automatic search+grab (Wanted's own
  // "Search" action) — it just enqueues a background job
  // (internal/autosearch) and returns; unlike openSearch above, there's
  // no modal to pick a release from, the job picks the best match itself.
  const handleAutoSearch = async (episode: EpisodeEntry) => {
    setAutoSearching(episode.id);
    try {
      await axios.post(`/api/v1/series/episodes/${episode.id}/search`);
      addToast(
        intl.formatMessage(messages.autosearchstarted, {
          title: episodeLabel(episode),
          strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
        }),
        { appearance: 'info', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(messages.autosearchfailed), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setAutoSearching(null);
    }
  };

  const title = intl.formatMessage(
    variant === 'missing' ? messages.missing : messages.cutoffunmet
  );

  return (
    <>
      <PageTitle title={title} />
      <Header>{title}</Header>
      {variant === 'cutoffUnmet' && (
        <p className="mt-2 text-sm text-gray-600 dark:text-gray-400">
          {intl.formatMessage(messages.unknownquality)}
        </p>
      )}
      <div className="mt-4">
        {!episodes ? (
          <LoadingSpinner />
        ) : episodes.length === 0 ? (
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        ) : (
          <table className="w-full">
            <thead>
              <tr className="border-b border-gray-300 text-left text-sm text-gray-600 dark:border-gray-700 dark:text-gray-400">
                <th className="py-2">{intl.formatMessage(messages.series)}</th>
                <th className="py-2">{intl.formatMessage(messages.episode)}</th>
                <th className="py-2">{intl.formatMessage(messages.title)}</th>
                <th className="py-2">{intl.formatMessage(messages.airdate)}</th>
                {variant === 'cutoffUnmet' && (
                  <th className="py-2">{intl.formatMessage(messages.quality)}</th>
                )}
                <th className="py-2 text-right">{intl.formatMessage(messages.search)}</th>
              </tr>
            </thead>
            <tbody>
              {episodes.map((e) => (
                <tr key={e.id} className="border-b border-gray-200 dark:border-gray-800">
                  <td className="py-2">
                    <Link
                      href={`/series/${e.seriesId}`}
                      className="hover:text-indigo-400"
                    >
                      {e.seriesTitle}
                    </Link>
                  </td>
                  <td className="py-2">{episodeCode(e)}</td>
                  <td className="py-2">{e.title}</td>
                  <td className="py-2">{e.airDate}</td>
                  {variant === 'cutoffUnmet' && <td className="py-2">{e.fileQuality}</td>}
                  <td className="py-2 text-right">
                    <Button
                      buttonType="ghost"
                      buttonSize="sm"
                      disabled={autoSearching === e.id}
                      onClick={() => handleAutoSearch(e)}
                      title={intl.formatMessage(messages.autosearch)}
                    >
                      <ArrowPathIcon
                        className={`h-4 w-4 ${autoSearching === e.id ? 'animate-spin' : ''}`}
                      />
                    </Button>
                    <Button
                      buttonType="ghost"
                      buttonSize="sm"
                      onClick={() => openSearch(e)}
                      title={intl.formatMessage(messages.search)}
                    >
                      <MagnifyingGlassIcon className="h-4 w-4" />
                    </Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        )}
      </div>

      {searchEpisode && (
        <Transition
          as={Fragment}
          show
          appear
          enter="transition-opacity duration-300"
          enterFrom="opacity-0"
          enterTo="opacity-100"
        >
          <Modal
            title={intl.formatMessage(messages.searchtitle, {
              title: episodeLabel(searchEpisode),
            })}
            onCancel={() => setSearchEpisode(null)}
            backgroundClickable
          >
            <div className="max-h-96 space-y-4 overflow-y-auto text-left">
              {isSearching && <LoadingSpinner />}
              {!isSearching && results.every((r) => (r.releases ?? []).length === 0) && (
                <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.noresults)}</p>
              )}
              {results.map((result) =>
                (result.releases ?? []).map((release) => (
                  <div
                    key={result.indexerId + release.downloadUrl}
                    className="flex items-center justify-between rounded-md bg-gray-100 p-2 dark:bg-gray-800"
                  >
                    <div>
                      <div className="text-sm text-gray-900 dark:text-white">{release.title}</div>
                      <div className="text-xs text-gray-600 dark:text-gray-400">
                        {result.indexerName} · {formatSize(release.size)}
                      </div>
                    </div>
                    <Button
                      buttonType="primary"
                      buttonSize="sm"
                      disabled={grabbing === release.downloadUrl}
                      onClick={() => grab(searchEpisode, release, result.indexerName)}
                    >
                      {intl.formatMessage(messages.grab)}
                    </Button>
                  </div>
                ))
              )}
            </div>
          </Modal>
        </Transition>
      )}
    </>
  );
};

export default EpisodeWanted;
