// Ported from Radarr's MovieHistoryModalContent.tsx, MovieHistoryRow.tsx,
// HistoryEventTypeCell.tsx and HistoryDetails.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import movieMessages from '@app/components/MovieLibrary/messages';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { formatBytes } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import {
  ArrowDownTrayIcon,
  FolderArrowDownIcon,
  InformationCircleIcon,
  PencilSquareIcon,
  TrashIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { row, table, wide } from './Dialogs';
import { LanguagesLabel, QualityLabel } from './FileFields';
import { formatAge } from './fileUtils';
import messages from './messages';
import type { HistoryEntry, MovieDetail } from './types';

type Event = HistoryEntry['eventType'];

const events: Record<
  Event,
  {
    icon: typeof TrashIcon;
    tooltip: keyof typeof messages;
    title: keyof typeof messages;
  }
> = {
  grabbed: {
    icon: ArrowDownTrayIcon,
    tooltip: 'grabbedtooltip',
    title: 'grabbed',
  },
  imported: {
    icon: FolderArrowDownIcon,
    tooltip: 'importedtooltip',
    title: 'movieimported',
  },
  failed: {
    icon: ArrowDownTrayIcon,
    tooltip: 'failedtooltip',
    title: 'downloadfailed',
  },
  deleted: {
    icon: TrashIcon,
    tooltip: 'deletedtooltip',
    title: 'filedeleted',
  },
  renamed: {
    icon: PencilSquareIcon,
    tooltip: 'renamedtooltip',
    title: 'filerenamed',
  },
};

const Details = ({ entry }: { entry: HistoryEntry }) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const data = entry.data ?? {};
  const published = data.publishedDate;
  const sources: Record<string, string> = {
    Search: t('search'),
    UserInvokedSearch: t('userinvokedsearch'),
    InteractiveSearch: t('interactivesearch'),
  };
  const fields: Record<Event, [keyof typeof messages, React.ReactNode][]> = {
    grabbed: [
      ['name', entry.sourceTitle],
      ['indexer', entry.indexerName],
      ['releasegroup', data.releaseGroup],
      ['releasesource', sources[data.releaseSource ?? '']],
      [
        'infourl',
        data.infoUrl && /^https?:/.test(data.infoUrl) && (
          <a
            href={data.infoUrl}
            target="_blank"
            rel="noreferrer"
            className="text-indigo-400"
          >
            {data.infoUrl}
          </a>
        ),
      ],
      ['downloadclient', data.downloadClient],
      ['grabid', entry.torrentHash],
      [
        'agewhengrabbed',
        published &&
          formatAge(
            intl,
            Math.max(
              Math.floor(
                (Date.parse(entry.createdAt) - Date.parse(published)) / 60000
              ),
              0
            )
          ),
      ],
      ['publisheddate', published && new Date(published).toLocaleString()],
      ['size', !!data.size && formatBytes(data.size)],
    ],
    failed: [
      ['name', entry.sourceTitle],
      ['grabid', entry.torrentHash],
      ['indexer', entry.indexerName],
      ['message', data.message],
    ],
    imported: [
      ['name', entry.sourceTitle],
      ['source', data.droppedPath],
      ['importedto', data.importedPath],
      ['filesize', !!data.size && formatBytes(data.size)],
    ],
    deleted: [
      ['name', entry.sourceTitle],
      ['reason', data.reason === 'Manual' && t('deletedmanual')],
      ['filesize', !!data.size && formatBytes(data.size)],
    ],
    renamed: [
      ['sourcepath', data.sourcePath],
      ['sourcerelativepath', data.sourceRelativePath],
      ['destinationpath', data.path],
      ['destinationrelativepath', data.relativePath],
    ],
  };
  return (
    <dl className="grid gap-2 text-sm sm:grid-cols-4">
      {fields[entry.eventType]
        .filter(([, value]) => value)
        .map(([label, value]) => (
          <div key={label} className="contents">
            <dt className="font-semibold">{t(label)}</dt>
            <dd className="break-all sm:col-span-3">{value}</dd>
          </div>
        ))}
    </dl>
  );
};

export const HistoryDialog = ({
  movie,
  onClose,
  onChanged,
}: {
  movie: MovieDetail;
  onClose: () => void;
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { addToast } = useToasts();
  const { data, error, mutate } = useSWR<HistoryEntry[]>(
    `/api/v1/movies/${movie.id}/history`
  );
  const [details, setDetails] = useState<HistoryEntry>();
  const [failing, setFailing] = useState<HistoryEntry>();

  const markAsFailed = async (entry: HistoryEntry) => {
    setFailing(undefined);
    setDetails(undefined);
    try {
      await axios.post(`/api/v1/history/failed/${entry.id}`);
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          intl.formatMessage(movieMessages.actionfailed),
        { appearance: 'error', autoDismiss: true }
      );
    }
    await mutate();
    onChanged();
  };

  return (
    <Dialog
      title={t('history')}
      onCancel={onClose}
      cancelText={intl.formatMessage(movieMessages.close)}
      backgroundClickable={!details && !failing}
      dialogClass={wide}
    >
      {error ? (
        <p className="text-red-500">{t('historyloaderror')}</p>
      ) : !data ? (
        <p role="status">{t('loading')}</p>
      ) : !data.length ? (
        <p>{t('nohistory')}</p>
      ) : (
        <div className="max-h-[60vh] overflow-auto">
          <table className={table}>
            <thead>
              <tr className={row}>
                <th />
                <th className="p-2">{t('sourcetitle')}</th>
                <th className="p-2">{t('languages')}</th>
                <th className="p-2">{t('quality')}</th>
                <th className="p-2">{t('date')}</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {data.map((h) => {
                const { icon: Icon, tooltip } = events[h.eventType];
                const text = intl.formatMessage(messages[tooltip], {
                  indexer: h.indexerName,
                  client: h.data?.downloadClient ?? 'qBittorrent',
                });
                return (
                  <tr key={h.id} className={row}>
                    <td className="p-2" title={text}>
                      <Icon
                        aria-label={text}
                        className={`h-5 w-5 ${h.eventType === 'failed' ? 'text-red-500' : ''}`}
                      />
                    </td>
                    <td className="break-all p-2">{h.sourceTitle}</td>
                    <td className="p-2">
                      <LanguagesLabel languages={h.languages} />
                    </td>
                    <td className="p-2">
                      <QualityLabel
                        quality={h.quality}
                        cutoffNotMet={h.qualityCutoffNotMet}
                      />
                    </td>
                    <td className="whitespace-nowrap p-2">
                      {new Date(h.createdAt).toLocaleString()}
                    </td>
                    <td className="whitespace-nowrap p-2">
                      <button
                        type="button"
                        title={t('details')}
                        onClick={() => setDetails(h)}
                      >
                        <InformationCircleIcon className="h-5 w-5" />
                      </button>
                      {h.eventType === 'grabbed' && (
                        <button
                          type="button"
                          title={t('markasfailed')}
                          className="ml-2"
                          onClick={() => setFailing(h)}
                        >
                          <XMarkIcon className="h-5 w-5" />
                        </button>
                      )}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>
      )}
      {details && !failing && (
        <Dialog
          title={t(events[details.eventType].title)}
          onCancel={() => setDetails(undefined)}
          cancelText={intl.formatMessage(movieMessages.close)}
          backgroundClickable={false}
          {...(details.eventType === 'grabbed'
            ? {
                onOk: () => setFailing(details),
                okText: t('markasfailed'),
                okButtonType: 'danger' as const,
              }
            : {})}
        >
          <Details entry={details} />
        </Dialog>
      )}
      {failing && (
        <Dialog
          title={t('markasfailed')}
          onCancel={() => setFailing(undefined)}
          cancelText={intl.formatMessage(movieMessages.cancel)}
          okText={t('markasfailed')}
          okButtonType="danger"
          backgroundClickable={false}
          onOk={() => markAsFailed(failing)}
        >
          <p>
            {intl.formatMessage(messages.markasfailedconfirm, {
              sourceTitle: failing.sourceTitle,
            })}
          </p>
        </Dialog>
      )}
    </Dialog>
  );
};
