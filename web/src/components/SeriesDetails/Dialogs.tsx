// Ported from Sonarr's Episode details, History, InteractiveSearch and Manage
// Episodes dialogs. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import seriesMessages from '@app/components/SeriesLibrary/messages';
import { formatBytes, formatDate } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { ArrowDownTrayIcon } from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import EpisodeSummary from './EpisodeSummary';
import messages from './messages';
import { Status } from './Season';
import { code, type Episode, type SeriesDetail } from './types';

const wide = '!max-w-6xl';
const table = 'w-full text-left text-sm text-gray-700 dark:text-gray-300';
const row = 'border-b border-gray-200 dark:border-gray-700';

export const History = ({
  seriesId,
  season,
  episodeId,
}: {
  seriesId: number;
  season?: number;
  episodeId?: number;
}) => {
  const intl = useIntl();
  const query = new URLSearchParams();
  if (season !== undefined) query.set('season', String(season));
  if (episodeId) query.set('episodeId', String(episodeId));
  const { data } = useSWR<
    {
      id: number;
      eventType: 'grabbed' | 'imported' | 'failed';
      sourceTitle: string;
      quality: string;
      indexerName?: string;
      createdAt: string;
      seasonNumber?: number;
      episodeNumber?: number;
    }[]
  >(`/api/v1/series/${seriesId}/history?${query}`);
  if (data && !data.length) {
    return <p>{intl.formatMessage(messages.nohistory)}</p>;
  }
  return (
    <div className="max-h-96 overflow-auto">
      <table className={table}>
        <thead>
          <tr className={row}>
            {[
              messages.event,
              messages.episode,
              messages.sourcetitle,
              messages.quality,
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
              <td className="p-2">
                {intl.formatMessage(messages[h.eventType])}
              </td>
              <td className="p-2">
                {code(h.seasonNumber ?? 0, h.episodeNumber ?? 0)}
              </td>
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

/**
 * Sonarr's InteractiveSearch for one episode, or for a season when no episode
 * is given.
 */
export const InteractiveSearch = ({
  series,
  season,
  episode,
  episodes,
  onGrabbed,
}: {
  series: SeriesDetail;
  season: number;
  episode?: Episode;
  episodes: Episode[];
  onGrabbed: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [grabbing, setGrabbing] = useState<string>();
  const query = `${series.title} ${code(season, episode?.episodeNumber)}`;
  const { data } = useSWR<
    { indexerName: string; releases?: Release[]; error?: string }[]
  >(`/api/v1/indexer/search?query=${encodeURIComponent(query)}`, {
    revalidateOnFocus: false,
  });

  const releases = (data ?? [])
    .flatMap((r) =>
      (r.releases ?? []).map((release) => ({
        ...release,
        indexer: r.indexerName,
      }))
    )
    .sort((a, b) => (b.seeders ?? 0) - (a.seeders ?? 0));

  // A release is recorded against one episode: the one it names, else the
  // first of the season still wanted. A pack then imports every episode.
  const episodeFor = (title: string) => {
    if (episode) return episode;
    const named = /s\d{1,2}[ ._-]?e(\d{1,3})/i.exec(title);
    const inSeason = episodes.filter((e) => e.seasonNumber === season);
    return (
      (named &&
        inSeason.find((e) => e.episodeNumber === Number(named[1]))) ??
      inSeason.find((e) => e.monitored && !e.hasFile) ??
      inSeason[0]
    );
  };

  const grab = async (release: Release & { indexer: string }) => {
    const target = episodeFor(release.title);
    if (!target) return;
    setGrabbing(release.downloadUrl);
    try {
      await axios.post(`/api/v1/series/episodes/${target.id}/grab`, {
        downloadUrl: release.magnetUrl || release.downloadUrl,
        title: release.title,
        indexerName: release.indexer,
      });
      addToast(
        intl.formatMessage(messages.grabsent, { title: release.title }),
        { appearance: 'success', autoDismiss: true }
      );
      onGrabbed();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          intl.formatMessage(messages.grabfailed),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setGrabbing(undefined);
    }
  };

  if (!data) return <p>{intl.formatMessage(messages.searching)}</p>;
  return (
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
        <p>{intl.formatMessage(messages.noresults)}</p>
      ) : (
        <table className={table}>
          <thead>
            <tr className={row}>
              {[
                messages.age,
                messages.title,
                messages.indexer,
                messages.size,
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
                <td className="whitespace-nowrap p-2">{formatBytes(r.size)}</td>
                <td className="p-2">
                  {r.seeders ?? '-'} / {r.leechers ?? '-'}
                </td>
                <td className="p-2">
                  <button
                    type="button"
                    title={intl.formatMessage(messages.grab)}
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
  );
};

export type EpisodeTab = 'details' | 'history' | 'search';

export const EpisodeDialog = ({
  series,
  episode,
  initialTab,
  episodes,
  onClose,
  onChanged,
}: {
  series: SeriesDetail;
  episode: Episode;
  initialTab: EpisodeTab;
  episodes: Episode[];
  onClose: () => void;
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const [tab, setTab] = useState(initialTab);
  return (
    <Dialog
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.close)}
      dialogClass={wide}
    >
      <div className="mb-3">
        <div className="text-sm">
          <span className="text-indigo-500">{series.title}</span>
          <span className="text-gray-500">
            {' '}
            / {episode.seasonNumber}x
            {String(episode.episodeNumber).padStart(2, '0')}
          </span>
        </div>
        <h2 className="text-xl font-bold">
          {episode.title || intl.formatMessage(messages.tba)}
        </h2>
        <div className="mt-1 flex gap-2 text-xs">
          <span className="flex items-center gap-1 rounded-full bg-gray-200 px-2 py-0.5 dark:bg-gray-700">
            <BookmarkIcon
              className={`h-3 w-3 ${episode.monitored ? '' : 'opacity-25'}`}
            />
            {intl.formatMessage(
              seriesMessages[episode.monitored ? 'monitored' : 'unmonitored']
            )}
          </span>
          <Status episode={episode} text />
        </div>
      </div>
      <div className="mb-3 flex gap-2 border-b border-gray-300 dark:border-gray-700">
        {(['details', 'history', 'search'] as EpisodeTab[]).map((name) => (
          <button
            key={name}
            type="button"
            onClick={() => setTab(name)}
            className={`px-3 py-1 text-sm ${tab === name ? 'border-b-2 border-indigo-500' : ''}`}
          >
            {intl.formatMessage(messages[name])}
          </button>
        ))}
      </div>
      {tab === 'details' && (
        <EpisodeSummary
          series={series}
          episode={episode}
          onChanged={onChanged}
        />
      )}
      {tab === 'history' && (
        <History seriesId={series.id} episodeId={episode.id} />
      )}
      {tab === 'search' && (
        <InteractiveSearch
          series={series}
          season={episode.seasonNumber}
          episode={episode}
          episodes={episodes}
          onGrabbed={onChanged}
        />
      )}
    </Dialog>
  );
};

export const ManageEpisodesDialog = ({
  seriesId,
  episodes,
  onClose,
  onChanged,
}: {
  seriesId: number;
  episodes: Episode[];
  onClose: () => void;
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [selected, setSelected] = useState<number[]>([]);
  const [confirming, setConfirming] = useState(false);
  const files = episodes.filter((e) => e.hasFile);

  const remove = async () => {
    try {
      await axios.delete(`/api/v1/series/${seriesId}/episodefiles`, {
        data: { episodeIds: selected },
      });
      setSelected([]);
      setConfirming(false);
      onChanged();
    } catch {
      addToast(intl.formatMessage(messages.actionfailed), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
  };

  return (
    <Dialog
      title={intl.formatMessage(messages.manageepisodes)}
      onCancel={confirming ? () => setConfirming(false) : onClose}
      cancelText={intl.formatMessage(
        confirming ? messages.cancel : messages.close
      )}
      onOk={() => (confirming ? remove() : setConfirming(true))}
      okText={intl.formatMessage(
        confirming ? messages.delete : messages.deleteselected
      )}
      okButtonType="danger"
      okDisabled={!selected.length}
      dialogClass={wide}
    >
      {confirming ? (
        <p>
          {intl.formatMessage(messages.deleteconfirm, {
            count: selected.length,
          })}
        </p>
      ) : !files.length ? (
        <p>{intl.formatMessage(messages.nofiles)}</p>
      ) : (
        <div className="max-h-96 overflow-auto">
          <table className={table}>
            <thead>
              <tr className={row}>
                <th className="p-2">
                  <input
                    type="checkbox"
                    aria-label="all"
                    checked={selected.length === files.length}
                    onChange={(e) =>
                      setSelected(
                        e.target.checked ? files.map((f) => f.id) : []
                      )
                    }
                  />
                </th>
                {[
                  messages.episode,
                  messages.relativepath,
                  messages.quality,
                  messages.size,
                ].map((m) => (
                  <th key={m.id} className="p-2">
                    {intl.formatMessage(m)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {files.map((f) => (
                <tr key={f.id} className={row}>
                  <td className="p-2">
                    <input
                      type="checkbox"
                      aria-label={code(f.seasonNumber, f.episodeNumber)}
                      checked={selected.includes(f.id)}
                      onChange={(e) =>
                        setSelected(
                          e.target.checked
                            ? [...selected, f.id]
                            : selected.filter((id) => id !== f.id)
                        )
                      }
                    />
                  </td>
                  <td className="p-2">
                    {code(f.seasonNumber, f.episodeNumber)}
                  </td>
                  <td className="break-all p-2">{f.path}</td>
                  <td className="p-2">{f.quality}</td>
                  <td className="whitespace-nowrap p-2">
                    {formatBytes(f.size)}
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
