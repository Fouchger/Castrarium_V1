// Radarr's Files table of a movie: MovieFileEditorTable, FileEditModal,
// FileDetailsModal and MediaInfo, and ExtraFileTable.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import movieMessages from '@app/components/MovieLibrary/messages';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { formatBytes, formatDate } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { Menu, MenuButton, MenuItems } from '@headlessui/react';
import {
  Cog6ToothIcon,
  FlagIcon,
  InformationCircleIcon,
  PencilSquareIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { row, table } from './Dialogs';
import {
  Field,
  IndexerFlagsField,
  inputClass,
  LanguagesField,
  LanguagesLabel,
  QualityFields,
  QualityLabel,
} from './FileFields';
import { formatBitrate, mediaInfoTitle, naturalCompare } from './fileUtils';
import messages from './messages';
import type {
  FileOptions,
  MediaInfo,
  MovieDetail,
  MovieFile,
  MovieFileRecord,
} from './types';

const COLUMNS = [
  ['relativePath', messages.relativepath, true],
  ['videoCodec', messages.videocodec, true],
  ['videoDynamicRangeType', messages.videodynamicrange, false],
  ['audioInfo', messages.audioinfo, true],
  ['audioLanguages', messages.audiolanguages, false],
  ['subtitleLanguages', messages.subtitlelanguages, false],
  ['size', messages.size, true],
  ['languages', messages.languages, true],
  ['quality', messages.quality, true],
  ['releaseGroup', messages.releasegroup, true],
  ['indexerFlags', messages.indexerflags, false],
  ['dateAdded', messages.added, false],
] as const;

type Column = (typeof COLUMNS)[number][0];
const SORTABLE: Column[] = ['relativePath', 'size', 'dateAdded'];
const STORAGE = 'movie-file-table';

interface TableOptions {
  columns: Partial<Record<Column, boolean>>;
  sortKey: Column;
  descending: boolean;
}

const storedOptions = (): TableOptions => {
  const defaults: TableOptions = {
    columns: {},
    sortKey: 'relativePath',
    descending: false,
  };
  try {
    return {
      ...defaults,
      ...JSON.parse(window.localStorage.getItem(STORAGE) ?? '{}'),
    };
  } catch {
    return defaults;
  }
};

const useLanguageNames = () => {
  const intl = useIntl();
  return (code: string) => {
    if (code === 'und') return intl.formatMessage(messages.unknown);
    try {
      return (
        intl.formatDisplayName(code, { type: 'language', fallback: 'code' }) ??
        code
      );
    } catch {
      return code;
    }
  };
};

/** The languages of a set of streams, the third and later counted. */
const StreamLanguages = ({ codes }: { codes: string[] }) => {
  const intl = useIntl();
  const name = useLanguageNames();
  const names = [...new Set(codes)].map((c) => name(c.split('_')[0]));
  return names.length > 3 ? (
    <span title={names.join(', ')}>
      {intl.formatMessage(messages.andmore, {
        languages: names.slice(0, 2).join(', '),
        count: names.length - 2,
      })}
    </span>
  ) : (
    <span>{names.join(', ')}</span>
  );
};

const MediaInfoList = ({ info }: { info: MediaInfo }) => {
  const intl = useIntl();
  const name = useLanguageNames();
  const unknown = intl.formatMessage(messages.unknown);
  const entries: [string, React.ReactNode][] = [];
  for (const [key, value] of Object.entries(info)) {
    if (!value || key === 'audioStreams' || key === 'subtitleStreams') continue;
    entries.push([
      mediaInfoTitle(key),
      key === 'videoBitrate' ? formatBitrate(value as number) : String(value),
    ]);
  }
  info.audioStreams.forEach((s, i) => {
    const language = name(s.language);
    entries.push([
      intl.formatMessage(messages.audiostream, { number: i + 1 }),
      [
        language,
        s.title && s.title !== language ? s.title : undefined,
        s.codec || unknown,
        `${s.channels}ch`,
        s.channelPositions || unknown,
        formatBitrate(s.bitrate),
      ]
        .filter((part) => part !== undefined)
        .join(' / '),
    ]);
  });
  entries.push([
    intl.formatMessage(messages.subtitles),
    info.subtitleStreams.length
      ? info.subtitleStreams.map((s, i) => {
          const language = name(s.language);
          return (
            <span
              key={i}
              title={[
                s.format?.toUpperCase() || unknown,
                s.title && s.title !== language ? s.title : '',
                s.forced ? intl.formatMessage(messages.forced) : '',
                s.hearingImpaired
                  ? intl.formatMessage(messages.hearingimpaired)
                  : '',
              ]
                .filter(Boolean)
                .join(' | ')}
            >
              {i > 0 && ' / '}
              {language}
            </span>
          );
        })
      : intl.formatMessage(messages.none),
  ]);
  return (
    <dl className="text-sm">
      {entries.map(([title, data]) => (
        <div key={title} className="grid gap-1 py-0.5 sm:grid-cols-3">
          <dt className="font-semibold">{title}</dt>
          <dd className="sm:col-span-2">{data}</dd>
        </div>
      ))}
    </dl>
  );
};

const useFailure = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  return (e: unknown) =>
    addToast(
      (axios.isAxiosError(e) && e.response?.data?.message) ||
        intl.formatMessage(movieMessages.actionfailed),
      { appearance: 'error', autoDismiss: true }
    );
};

const EditFileDialog = ({
  movieId,
  file,
  onClose,
  onSaved,
}: {
  movieId: number;
  file: MovieFileRecord;
  onClose: () => void;
  onSaved: () => void;
}) => {
  const intl = useIntl();
  const failed = useFailure();
  const { data: options, error } = useSWR<FileOptions>(
    '/api/v1/movies/fileoptions'
  );
  const [value, setValue] = useState({
    quality: file.quality,
    proper: file.proper,
    real: file.real,
    languages: file.languages.map((l) => l.id),
    indexerFlags: file.indexerFlags,
    edition: file.edition,
    releaseGroup: file.releaseGroup,
  });
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setSaving(true);
    try {
      await axios.put(`/api/v1/movies/${movieId}/moviefiles`, {
        files: [{ id: file.id, ...value }],
      });
      onSaved();
      onClose();
    } catch (e) {
      failed(e);
      setSaving(false);
    }
  };

  return (
    <Dialog
      title={`${intl.formatMessage(messages.editmoviefile)} - ${file.relativePath}`}
      onCancel={onClose}
      cancelText={intl.formatMessage(movieMessages.cancel)}
      onOk={save}
      okText={intl.formatMessage(messages.save)}
      okButtonType="success"
      okDisabled={!options || saving || !value.languages.length}
    >
      {error ? (
        <p className="text-red-500">
          {intl.formatMessage(messages.qualitiesloaderror)}
        </p>
      ) : options ? (
        <>
          <QualityFields
            value={value}
            options={options}
            onChange={(q) => setValue({ ...value, ...q })}
          />
          <LanguagesField
            value={value.languages}
            options={options}
            onChange={(languages) => setValue({ ...value, languages })}
          />
          <IndexerFlagsField
            value={value.indexerFlags}
            options={options}
            onChange={(indexerFlags) => setValue({ ...value, indexerFlags })}
          />
          {(
            [
              ['edition', messages.edition],
              ['releaseGroup', messages.releasegroup],
            ] as const
          ).map(([key, title]) => (
            <Field key={key} title={intl.formatMessage(title)}>
              <input
                type="text"
                aria-label={intl.formatMessage(title)}
                className={inputClass}
                value={value[key]}
                onChange={(e) =>
                  setValue({ ...value, [key]: e.target.value })
                }
              />
            </Field>
          ))}
        </>
      ) : null}
    </Dialog>
  );
};

type Open = { name: 'edit' | 'details' | 'delete'; file: MovieFileRecord };

export const MovieFileTable = ({
  movie,
  files,
  onChanged,
}: {
  movie: MovieDetail;
  files: MovieFileRecord[];
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const failed = useFailure();
  const { data: fileOptions } = useSWR<FileOptions>(
    '/api/v1/movies/fileoptions'
  );
  const [options, setOptions] = useState(storedOptions);
  const [open, setOpen] = useState<Open>();

  const update = (next: TableOptions) => {
    setOptions(next);
    try {
      window.localStorage.setItem(STORAGE, JSON.stringify(next));
    } catch {
      // Not remembered without storage.
    }
  };
  const visible = COLUMNS.filter(
    ([key, , shown]) => options.columns[key] ?? shown
  );
  const sorted = [...files].sort((a, b) => {
    const order =
      options.sortKey === 'size'
        ? a.size - b.size
        : options.sortKey === 'dateAdded'
          ? a.dateAdded.localeCompare(b.dateAdded)
          : naturalCompare(a.relativePath, b.relativePath);
    return options.descending ? -order : order;
  });

  const remove = async (file: MovieFileRecord) => {
    setOpen(undefined);
    try {
      await axios.delete(`/api/v1/movies/${movie.id}/moviefiles`, {
        data: { ids: [file.id] },
      });
    } catch (e) {
      failed(e);
    }
    onChanged();
  };

  const cell = (column: Column, f: MovieFileRecord) => {
    const info = f.mediaInfo;
    switch (column) {
      case 'relativePath':
        return <span className="break-all">{f.relativePath}</span>;
      case 'videoCodec':
        return info?.videoCodec;
      case 'videoDynamicRangeType':
        return info?.videoDynamicRangeType;
      case 'audioInfo': {
        const audio = info?.audioStreams[0];
        return [audio?.codec, audio?.channels && audio.channels.toFixed(1)]
          .filter(Boolean)
          .join(' - ');
      }
      case 'audioLanguages':
        return (
          info && (
            <StreamLanguages
              codes={info.audioStreams.map((s) => s.language)}
            />
          )
        );
      case 'subtitleLanguages':
        return (
          info && (
            <StreamLanguages
              codes={info.subtitleStreams.map((s) => s.language)}
            />
          )
        );
      case 'size':
        return <span title={String(f.size)}>{formatBytes(f.size)}</span>;
      case 'languages':
        return <LanguagesLabel languages={f.languages} />;
      case 'quality':
        return (
          <QualityLabel
            quality={f.quality}
            proper={f.proper}
            real={f.real}
            cutoffNotMet={f.qualityCutoffNotMet}
          />
        );
      case 'releaseGroup':
        return f.releaseGroup;
      case 'indexerFlags': {
        const flags = fileOptions?.indexerFlags
          .filter((flag) => (f.indexerFlags & flag.id) === flag.id)
          .map((flag) => flag.name)
          .join(', ');
        return (
          !!f.indexerFlags && (
            <span title={flags}>
              <FlagIcon className="h-4 w-4" aria-label={flags} />
            </span>
          )
        );
      }
      case 'dateAdded':
        return formatDate(f.dateAdded);
    }
  };

  return (
    <>
      {!files.length ? (
        <p className="text-sm">{intl.formatMessage(messages.nofiles)}</p>
      ) : (
        <div className="overflow-x-auto">
          <table className={table}>
            <thead>
              <tr className={row}>
                {visible.map(([key, title]) => (
                  <th key={key} className="p-2">
                    {SORTABLE.includes(key) ? (
                      <button
                        type="button"
                        className="font-bold"
                        onClick={() =>
                          update({
                            ...options,
                            sortKey: key,
                            descending:
                              options.sortKey === key && !options.descending,
                          })
                        }
                      >
                        {intl.formatMessage(title)}
                        {options.sortKey === key &&
                          (options.descending ? ' ▼' : ' ▲')}
                      </button>
                    ) : (
                      intl.formatMessage(title)
                    )}
                  </th>
                ))}
                <th className="p-2 text-right">
                  <Menu>
                    <MenuButton
                      title={intl.formatMessage(messages.tableoptions)}
                      aria-label={intl.formatMessage(messages.tableoptions)}
                    >
                      <Cog6ToothIcon className="h-4 w-4" />
                    </MenuButton>
                    <MenuItems
                      anchor="bottom end"
                      className="z-40 rounded-md bg-white p-2 text-sm text-gray-800 shadow-lg ring-1 ring-gray-200 dark:bg-gray-700 dark:text-gray-200 dark:ring-gray-600"
                    >
                      {COLUMNS.map(([key, title, shown]) => (
                        <label key={key} className="flex items-center gap-2">
                          <input
                            type="checkbox"
                            checked={options.columns[key] ?? shown}
                            onChange={(e) =>
                              update({
                                ...options,
                                columns: {
                                  ...options.columns,
                                  [key]: e.target.checked,
                                },
                              })
                            }
                          />
                          {intl.formatMessage(title)}
                        </label>
                      ))}
                    </MenuItems>
                  </Menu>
                </th>
              </tr>
            </thead>
            <tbody>
              {sorted.map((f) => (
                <tr key={f.id} className={row}>
                  {visible.map(([key]) => (
                    <td key={key} className="p-2">
                      {cell(key, f)}
                    </td>
                  ))}
                  <td className="whitespace-nowrap p-2 text-right">
                    {(
                      [
                        ['edit', messages.editmoviefile, PencilSquareIcon],
                        ['details', messages.details, InformationCircleIcon],
                        ['delete', messages.deletefile, XMarkIcon],
                      ] as const
                    )
                      .filter(([name]) => name !== 'details' || f.mediaInfo)
                      .map(([name, title, Icon]) => (
                        <button
                          key={name}
                          type="button"
                          className="ml-2 hover:text-indigo-500"
                          title={intl.formatMessage(title)}
                          aria-label={intl.formatMessage(title)}
                          onClick={() => setOpen({ name, file: f })}
                        >
                          <Icon className="h-4 w-4" />
                        </button>
                      ))}
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}
      {open?.name === 'edit' && (
        <EditFileDialog
          movieId={movie.id}
          file={open.file}
          onClose={() => setOpen(undefined)}
          onSaved={onChanged}
        />
      )}
      {open?.name === 'details' && open.file.mediaInfo && (
        <Dialog
          title={intl.formatMessage(messages.details)}
          onCancel={() => setOpen(undefined)}
          cancelText={intl.formatMessage(movieMessages.close)}
        >
          <MediaInfoList info={open.file.mediaInfo} />
        </Dialog>
      )}
      {open?.name === 'delete' && (
        <Dialog
          title={intl.formatMessage(messages.deleteselectedfiles)}
          onCancel={() => setOpen(undefined)}
          cancelText={intl.formatMessage(movieMessages.cancel)}
          onOk={() => remove(open.file)}
          okText={intl.formatMessage(movieMessages.delete)}
          okButtonType="danger"
        >
          <p>{intl.formatMessage(messages.deleteselectedfileshelp)}</p>
        </Dialog>
      )}
    </>
  );
};

export const ExtraFileTable = ({ files }: { files: MovieFile[] }) => {
  const intl = useIntl();
  if (!files.length) {
    return (
      <p className="mt-4 text-sm">{intl.formatMessage(messages.noextras)}</p>
    );
  }
  return (
    <div className="mt-4 overflow-x-auto">
      <table className={table}>
        <thead>
          <tr className={row}>
            {[messages.relativepath, messages.extension, messages.type].map(
              (m) => (
                <th key={m.id} className="p-2">
                  {intl.formatMessage(m)}
                </th>
              )
            )}
          </tr>
        </thead>
        <tbody>
          {files.map((f) => (
            <tr key={f.relativePath} className={row}>
              <td className="break-all p-2">{f.relativePath}</td>
              <td className="p-2">{/\.[^./]+$/.exec(f.relativePath)?.[0]}</td>
              <td className="p-2">
                {f.type !== 'movie' && intl.formatMessage(messages[f.type])}
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
};
