// Ported from Sonarr's EpisodeSummary, EpisodeFileCard and MediaInfo.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import seriesMessages from '@app/components/SeriesLibrary/messages';
import { formatBytes, formatDate } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser } from '@app/hooks/useUser';
import {
  ClipboardDocumentIcon,
  DocumentTextIcon,
  FolderIcon,
  TrashIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';
import { aired, type Episode, type SeriesDetail } from './types';

interface MediaInfo {
  videoCodec: string;
  videoBitDepth?: number;
  videoBitrate?: number;
  videoFps?: number;
  resolution?: string;
  runTime?: string;
  audioStreams: {
    language: string;
    title?: string;
    codec: string;
    channels: string;
    bitrate?: number;
  }[];
  subtitleStreams: {
    language: string;
    title?: string;
    format: string;
    forced: boolean;
    hearingImpaired: boolean;
  }[];
}

interface EpisodeFile {
  status: 'downloaded' | 'missing' | 'unavailable' | 'none';
  path?: string;
  folder: string;
  size: number;
  quality?: string;
  cutoffUnmet: boolean;
  releaseGroup?: string;
  mediaInfo?: MediaInfo;
}

const button =
  'flex items-center gap-1 rounded border border-gray-300 px-2 py-1 text-sm hover:border-indigo-400 dark:border-gray-600';

const Chip = ({
  label,
  title,
  children,
}: {
  label: string;
  title?: string;
  children: React.ReactNode;
}) => (
  <span
    className="rounded bg-gray-200 px-2 py-1 text-xs dark:bg-gray-700"
    title={title}
  >
    <span className="text-gray-500 dark:text-gray-400">{label} </span>
    <span className="font-semibold">{children}</span>
  </span>
);

const EpisodeSummary = ({
  series,
  episode,
  onChanged,
}: {
  series: SeriesDetail;
  episode: Episode;
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const [showInfo, setShowInfo] = useState(false);
  const [confirming, setConfirming] = useState(false);
  const { data: file, mutate } = useSWR<EpisodeFile>(
    `/api/v1/series/${series.id}/episodes/${episode.id}/file`,
    {
      revalidateOnFocus: false,
      // the lookup may have just recorded the file's path and size
      onSuccess: (f) => {
        if (f.status === 'downloaded' && f.size !== episode.size) onChanged();
      },
    }
  );

  const names = new Intl.DisplayNames([intl.locale], { type: 'language' });
  const languageName = (code: string) => {
    if (code === 'und') return t('unknown');
    try {
      return names.of(code) ?? code;
    } catch {
      return code;
    }
  };
  const unique = (codes: string[]) => [...new Set(codes.map(languageName))];
  const bitrate = (n?: number) =>
    n ? `${(n / 1_000_000).toFixed(1)} Mbps` : undefined;

  const info = file?.mediaInfo;
  const video = [
    info?.videoCodec,
    info?.videoBitDepth ? `${info.videoBitDepth}-bit` : null,
  ]
    .filter(Boolean)
    .join(' ');
  const audio = [info?.audioStreams[0]?.codec, info?.audioStreams[0]?.channels]
    .filter(Boolean)
    .join(' ');
  const languages = unique(info?.audioStreams.map((a) => a.language) ?? []);
  const subtitles = unique(info?.subtitleStreams.map((s) => s.language) ?? []);
  const path = file?.path ?? '';
  const slash = path.lastIndexOf('/');

  const details: [string, string | number | undefined][] = info
    ? [
        ['Video Codec', info.videoCodec],
        ['Video Bit Depth', info.videoBitDepth],
        ['Video Bitrate', bitrate(info.videoBitrate)],
        ['Video Fps', info.videoFps],
        ['Resolution', info.resolution],
        ['Run Time', info.runTime],
        ...info.audioStreams.map((a, i): [string, string] => [
          `Audio Stream ${i + 1}`,
          [
            languageName(a.language),
            a.title,
            a.codec,
            a.channels,
            bitrate(a.bitrate),
          ]
            .filter(Boolean)
            .join(' / '),
        ]),
        [
          'Subtitles',
          info.subtitleStreams
            .map((s) =>
              [
                languageName(s.language),
                s.format.toUpperCase(),
                s.title,
                s.forced ? t('forced') : null,
                s.hearingImpaired ? 'SDH' : null,
              ]
                .filter(Boolean)
                .join(' | ')
            )
            .join(', '),
        ],
      ]
    : [];

  const remove = async () => {
    try {
      await axios.delete(`/api/v1/series/${series.id}/episodefiles`, {
        data: { episodeIds: [episode.id] },
      });
      setConfirming(false);
      mutate();
      onChanged();
    } catch {
      addToast(t('actionfailed'), { appearance: 'error', autoDismiss: true });
    }
  };

  const meta: [string, string][] = [
    [
      t(aired(episode) ? 'aired' : 'airslabel'),
      episode.airDate ? formatDate(episode.airDate) : t('tba'),
    ],
    [intl.formatMessage(seriesMessages.network), series.network ?? ''],
    [intl.formatMessage(seriesMessages.qualityprofile), series.qualityProfile],
  ];

  return (
    <div className="space-y-3 text-sm">
      <div className="flex flex-wrap gap-8">
        {meta
          .filter(([, value]) => value)
          .map(([label, value]) => (
            <div key={label}>
              <div className="text-xs text-gray-500 dark:text-gray-400">
                {label}
              </div>
              <div>{value}</div>
            </div>
          ))}
      </div>
      <p>{episode.overview || t('nooverview')}</p>

      {!file ? (
        <p>{t('checkingfile')}</p>
      ) : file.status === 'none' ? (
        <p>{t('nofile')}</p>
      ) : file.status !== 'downloaded' ? (
        <div className="rounded-md border border-red-500 p-3">
          <p className="font-semibold text-red-500">
            {t(file.status === 'missing' ? 'filemissing' : 'folderunavailable')}
          </p>
          <p className="break-all font-mono text-xs">
            {file.path || file.folder}
          </p>
        </div>
      ) : (
        <div className="space-y-3 rounded-md border border-gray-300 p-3 dark:border-gray-700">
          <div className="flex flex-wrap items-start justify-between gap-2">
            <div className="min-w-0">
              <div className="break-all font-mono">
                {path.slice(slash + 1)}
              </div>
              <div className="flex items-center gap-1 text-gray-500 dark:text-gray-400">
                <FolderIcon className="h-4 w-4 shrink-0" />
                <span className="break-all">{path.slice(0, slash)}</span>
                <button
                  type="button"
                  title={t('copypath')}
                  onClick={async () => {
                    try {
                      await navigator.clipboard.writeText(path);
                      addToast(t('copied'), {
                        appearance: 'success',
                        autoDismiss: true,
                      });
                    } catch {
                      // the clipboard needs https or localhost
                      addToast(t('copyfailed'), {
                        appearance: 'error',
                        autoDismiss: true,
                      });
                    }
                  }}
                >
                  <ClipboardDocumentIcon className="h-4 w-4" />
                </button>
              </div>
            </div>
            <div className="flex gap-2">
              {info && (
                <button
                  type="button"
                  className={button}
                  aria-expanded={showInfo}
                  onClick={() => setShowInfo(!showInfo)}
                >
                  <DocumentTextIcon className="h-4 w-4" />
                  {t('mediainfo')}
                </button>
              )}
              {hasPermission(Permission.ADMIN) && (
                <button
                  type="button"
                  className={`${button} text-red-500`}
                  title={t('deletefromdisk')}
                  aria-label={t('deletefromdisk')}
                  onClick={() => setConfirming(true)}
                >
                  <TrashIcon className="h-4 w-4" />
                </button>
              )}
            </div>
          </div>
          <div className="flex flex-wrap gap-2">
            <Chip label={t('size')}>{formatBytes(file.size)}</Chip>
            <Chip
              label={t('quality')}
              title={file.cutoffUnmet ? t('cutoffnotmet') : undefined}
            >
              {file.quality}
              {file.cutoffUnmet ? ' ↑' : ''}
            </Chip>
            {video && <Chip label={t('video')}>{video}</Chip>}
            {audio && <Chip label={t('audio')}>{audio}</Chip>}
            {!!languages.length && (
              <Chip label={t('languages')}>{languages.join(' · ')}</Chip>
            )}
            {!!subtitles.length && (
              <Chip label={t('subtitles')} title={subtitles.join(', ')}>
                {subtitles.slice(0, 3).join(' · ')}
                {subtitles.length > 3 ? ` +${subtitles.length - 3}` : ''}
              </Chip>
            )}
            {file.releaseGroup && (
              <Chip label={t('group')}>{file.releaseGroup}</Chip>
            )}
          </div>
          {confirming && (
            <div className="rounded border border-red-500 p-2">
              <p className="break-all">
                {intl.formatMessage(messages.deletefilemessage, { path })}
              </p>
              <div className="mt-2 flex justify-end gap-2">
                <button
                  type="button"
                  className={button}
                  onClick={() => setConfirming(false)}
                >
                  {t('cancel')}
                </button>
                <button
                  type="button"
                  className={`${button} bg-red-600 text-white`}
                  onClick={remove}
                >
                  {t('delete')}
                </button>
              </div>
            </div>
          )}
          {showInfo && (
            <dl className="grid gap-x-4 gap-y-1 sm:grid-cols-[auto_1fr]">
              {details
                .filter(([, value]) => value)
                .map(([label, value]) => (
                  <div key={label} className="contents">
                    <dt className="font-semibold">{label}</dt>
                    <dd className="break-words">{value}</dd>
                  </div>
                ))}
            </dl>
          )}
        </div>
      )}

    </div>
  );
};

export default EpisodeSummary;
