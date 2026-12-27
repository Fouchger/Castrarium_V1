// Radarr's Manage Files: its Interactive Import of one movie's folder.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import movieMessages from '@app/components/MovieLibrary/messages';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { formatBytes } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { FlagIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { row, table, wide } from './Dialogs';
import {
  Field,
  IndexerFlagsField,
  inputClass,
  LanguagesField,
  LanguagesLabel,
  QualityFields,
  QualityLabel,
} from './FileFields';
import { naturalCompare } from './fileUtils';
import messages from './messages';
import type { FileOptions, ManualImportItem, MovieDetail } from './types';

type Select = 'quality' | 'releaseGroup' | 'language' | 'indexerFlags';
type SortKey = 'relativePath' | 'quality' | 'languages' | 'size';
type Change = Partial<
  Pick<
    ManualImportItem,
    | 'quality'
    | 'proper'
    | 'real'
    | 'languages'
    | 'releaseGroup'
    | 'indexerFlags'
  >
>;

/** Radarr's "Set …" modals, applied to the chosen rows. */
const SelectDialog = ({
  kind,
  options,
  onSelect,
  onClose,
}: {
  kind: Select;
  options: FileOptions;
  onSelect: (change: Change) => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const [quality, setQuality] = useState({
    quality: options.qualities[0],
    proper: false,
    real: false,
  });
  const [languages, setLanguages] = useState<number[]>([0]);
  const [releaseGroup, setReleaseGroup] = useState('');
  const [indexerFlags, setIndexerFlags] = useState(0);
  const [title, ok] = {
    quality: [messages.selectquality, messages.selectquality],
    releaseGroup: [messages.setreleasegroup, messages.setreleasegroup],
    language: [messages.selectlanguage, messages.selectlanguages],
    indexerFlags: [messages.setindexerflags, messages.setindexerflags],
  }[kind];

  return (
    <Dialog
      title={`${intl.formatMessage(messages.managefiles)} - ${intl.formatMessage(title)}`}
      onCancel={onClose}
      cancelText={intl.formatMessage(movieMessages.cancel)}
      onOk={() =>
        onSelect(
          {
            quality,
            releaseGroup: { releaseGroup },
            language: {
              languages: options.languages.filter((l) =>
                languages.includes(l.id)
              ),
            },
            indexerFlags: { indexerFlags },
          }[kind]
        )
      }
      okText={intl.formatMessage(ok)}
      okButtonType="success"
      okDisabled={kind === 'language' && !languages.length}
    >
      {kind === 'quality' && (
        <QualityFields
          value={quality}
          options={options}
          onChange={setQuality}
        />
      )}
      {kind === 'releaseGroup' && (
        <Field title={intl.formatMessage(messages.releasegroup)}>
          <input
            type="text"
            autoFocus
            aria-label={intl.formatMessage(messages.releasegroup)}
            className={inputClass}
            value={releaseGroup}
            onChange={(e) => setReleaseGroup(e.target.value)}
          />
        </Field>
      )}
      {kind === 'language' && (
        <LanguagesField
          value={languages}
          options={options}
          onChange={setLanguages}
        />
      )}
      {kind === 'indexerFlags' && (
        <IndexerFlagsField
          value={indexerFlags}
          options={options}
          onChange={setIndexerFlags}
        />
      )}
    </Dialog>
  );
};

export const ManageFilesDialog = ({
  movie,
  onClose,
  onChanged,
}: {
  movie: MovieDetail;
  onClose: () => void;
  onChanged: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data: options } = useSWR<FileOptions>('/api/v1/movies/fileoptions');
  const { data, error } = useSWR<ManualImportItem[]>(
    `/api/v1/movies/${movie.id}/manualimport`,
    { revalidateOnFocus: false, revalidateOnReconnect: false }
  );
  // What has been chosen but not yet imported, by path.
  const [changes, setChanges] = useState<Record<string, Change>>({});
  const [selected, setSelected] = useState<string[]>([]);
  const [select, setSelect] = useState<{ kind: Select; paths: string[] }>();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);
  const [sort, setSort] = useState<{ key: SortKey; descending: boolean }>({
    key: 'relativePath',
    descending: false,
  });

  const items = (data ?? []).map((item) => ({
    ...item,
    ...changes[item.relativePath],
  }));
  const rank = (quality: string) => options?.qualities.indexOf(quality) ?? 0;
  items.sort((a, b) => {
    const order =
      sort.key === 'size'
        ? a.size - b.size
        : sort.key === 'quality'
          ? rank(a.quality) - rank(b.quality)
          : sort.key === 'languages'
            ? naturalCompare(
                a.languages.map((l) => l.name).join(),
                b.languages.map((l) => l.name).join()
              )
            : naturalCompare(a.relativePath, b.relativePath);
    return sort.descending ? -order : order;
  });
  const chosen = items.filter((i) => selected.includes(i.relativePath));
  const showFlags = items.some((i) => i.indexerFlags);
  const childOpen = !!select || confirming;

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await action();
      onClose();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          intl.formatMessage(movieMessages.actionfailed),
        { appearance: 'error', autoDismiss: true }
      );
      setBusy(false);
    } finally {
      onChanged();
    }
  };

  const importSelected = () =>
    run(async () => {
      const values = (i: ManualImportItem) => ({
        quality: i.quality,
        proper: i.proper,
        real: i.real,
        languages: i.languages.map((l) => l.id),
        releaseGroup: i.releaseGroup,
        indexerFlags: i.indexerFlags,
      });
      // Recorded files are updated; the others are imported.
      const recorded = chosen.filter((i) => i.movieFileId);
      const others = chosen.filter((i) => !i.movieFileId);
      if (recorded.length) {
        await axios.put(`/api/v1/movies/${movie.id}/moviefiles`, {
          files: recorded.map((i) => ({ id: i.movieFileId, ...values(i) })),
        });
      }
      if (others.length) {
        await axios.post(`/api/v1/movies/${movie.id}/manualimport`, {
          files: others.map((i) => ({
            relativePath: i.relativePath,
            ...values(i),
          })),
        });
      }
    });

  const apply = (change: Change) => {
    const paths = select?.paths ?? [];
    setChanges((current) => {
      const next = { ...current };
      paths.forEach((p) => (next[p] = { ...next[p], ...change }));
      return next;
    });
    setSelected((current) => [...new Set([...current, ...paths])]);
    setSelect(undefined);
  };

  const header = (key: SortKey, title: string) => (
    <th className="p-2">
      <button
        type="button"
        className="font-bold"
        onClick={() =>
          setSort({ key, descending: sort.key === key && !sort.descending })
        }
      >
        {title}
        {sort.key === key && (sort.descending ? ' ▼' : ' ▲')}
      </button>
    </th>
  );
  const editable = (
    path: string,
    kind: Select,
    title: string,
    children: React.ReactNode
  ) => (
    <td className="p-1">
      <button
        type="button"
        title={title}
        disabled={!options}
        className="min-h-6 w-full rounded p-1 text-left hover:bg-gray-500/20"
        onClick={() => setSelect({ kind, paths: [path] })}
      >
        {children}
      </button>
    </td>
  );

  return (
    <>
      <Dialog
        title={`${intl.formatMessage(messages.managefiles)} - ${movie.title}`}
        onCancel={onClose}
        cancelText={intl.formatMessage(movieMessages.cancel)}
        onOk={importSelected}
        okText={intl.formatMessage(messages.import)}
        okButtonType="success"
        okDisabled={busy || !chosen.length}
        onTertiary={() => setConfirming(true)}
        tertiaryText={intl.formatMessage(movieMessages.delete)}
        tertiaryButtonType="danger"
        tertiaryDisabled={
          busy || !chosen.length || chosen.some((i) => !i.movieFileId)
        }
        backgroundClickable={!childOpen}
        dialogClass={wide}
      >
        {error ? (
          <p className="text-red-500">
            {intl.formatMessage(messages.manualimportloaderror)}
          </p>
        ) : !data ? (
          <p>{intl.formatMessage(messages.loading)}</p>
        ) : !items.length ? (
          <p>{intl.formatMessage(messages.nofilesfound)}</p>
        ) : (
          <>
            <div className="max-h-96 overflow-auto">
              <table className={table}>
                <thead>
                  <tr className={row}>
                    <th className="p-2">
                      <input
                        type="checkbox"
                        aria-label={intl.formatMessage(movieMessages.all)}
                        checked={selected.length === items.length}
                        onChange={(e) =>
                          setSelected(
                            e.target.checked
                              ? items.map((i) => i.relativePath)
                              : []
                          )
                        }
                      />
                    </th>
                    {header(
                      'relativePath',
                      intl.formatMessage(messages.relativepath)
                    )}
                    <th className="p-2">
                      {intl.formatMessage(messages.releasegroup)}
                    </th>
                    {header('quality', intl.formatMessage(messages.quality))}
                    {header(
                      'languages',
                      intl.formatMessage(messages.languages)
                    )}
                    {header('size', intl.formatMessage(messages.size))}
                    {showFlags && (
                      <th
                        className="p-2"
                        title={intl.formatMessage(messages.indexerflags)}
                      >
                        <FlagIcon
                          className="h-4 w-4"
                          aria-label={intl.formatMessage(messages.indexerflags)}
                        />
                      </th>
                    )}
                  </tr>
                </thead>
                <tbody>
                  {items.map((i) => (
                    <tr key={i.relativePath} className={row}>
                      <td className="p-2">
                        <input
                          type="checkbox"
                          aria-label={i.relativePath}
                          checked={selected.includes(i.relativePath)}
                          onChange={(e) =>
                            setSelected(
                              e.target.checked
                                ? [...selected, i.relativePath]
                                : selected.filter((p) => p !== i.relativePath)
                            )
                          }
                        />
                      </td>
                      <td className="break-all p-2">{i.relativePath}</td>
                      {editable(
                        i.relativePath,
                        'releaseGroup',
                        intl.formatMessage(messages.changereleasegroup),
                        i.releaseGroup
                      )}
                      {editable(
                        i.relativePath,
                        'quality',
                        intl.formatMessage(messages.changequality),
                        <QualityLabel
                          quality={i.quality}
                          proper={i.proper}
                          real={i.real}
                        />
                      )}
                      {editable(
                        i.relativePath,
                        'language',
                        intl.formatMessage(messages.changelanguage),
                        <LanguagesLabel languages={i.languages} />
                      )}
                      <td className="whitespace-nowrap p-2">
                        {formatBytes(i.size)}
                      </td>
                      {showFlags &&
                        editable(
                          i.relativePath,
                          'indexerFlags',
                          intl.formatMessage(messages.setindexerflags),
                          !!i.indexerFlags && <FlagIcon className="h-4 w-4" />
                        )}
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
            <select
              aria-label={intl.formatMessage(messages.select)}
              className={`${inputClass} mt-3 !w-auto`}
              value=""
              disabled={!chosen.length || !options}
              onChange={(e) =>
                setSelect({
                  kind: e.target.value as Select,
                  paths: chosen.map((i) => i.relativePath),
                })
              }
            >
              <option value="" disabled>
                {intl.formatMessage(messages.select)}
              </option>
              <option value="quality">
                {intl.formatMessage(messages.selectquality)}
              </option>
              <option value="releaseGroup">
                {intl.formatMessage(messages.selectreleasegroup)}
              </option>
              <option value="language">
                {intl.formatMessage(messages.selectlanguage)}
              </option>
              <option value="indexerFlags">
                {intl.formatMessage(messages.selectindexerflags)}
              </option>
            </select>
          </>
        )}
      </Dialog>
      {select && options && (
        <SelectDialog
          kind={select.kind}
          options={options}
          onSelect={apply}
          onClose={() => setSelect(undefined)}
        />
      )}
      {confirming && (
        <Dialog
          title={intl.formatMessage(messages.deleteselectedfiles)}
          onCancel={() => setConfirming(false)}
          cancelText={intl.formatMessage(movieMessages.cancel)}
          onOk={() => {
            setConfirming(false);
            run(() =>
              axios.delete(`/api/v1/movies/${movie.id}/moviefiles`, {
                data: { ids: chosen.map((i) => i.movieFileId) },
              })
            );
          }}
          okText={intl.formatMessage(movieMessages.delete)}
          okButtonType="danger"
        >
          <p>{intl.formatMessage(messages.deleteselectedfileshelp)}</p>
        </Dialog>
      )}
    </>
  );
};
