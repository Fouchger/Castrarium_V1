// Ported from Radarr's Edit, Delete, Tags, Organize and view option dialogs.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import type { Tag } from '@app/components/SeriesLibrary/types';
import { formatBytes } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import { FolderIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { EditMovieDialog } from './EditMovie';
import messages from './messages';
import type { CustomFilter, FilterRule, Movie, Options } from './types';
import { COLUMNS, FILTER_FIELDS, OPERATORS } from './utils';

export const inputClass =
  'w-full rounded-md border border-gray-500 bg-white px-2 py-1.5 text-sm text-gray-900 dark:bg-gray-700 dark:text-white';

export interface RootFolder {
  id: number;
  path: string;
  mediaType: string;
}

export const availabilities = [
  ['announced', 'announced'],
  ['inCinemas', 'incinemas'],
  ['released', 'released'],
] as const;

export const Row = ({
  label,
  help,
  children,
}: {
  label: string;
  help?: string;
  children: React.ReactNode;
}) => (
  <label className="mb-3 grid gap-1 text-sm sm:grid-cols-3">
    <span className="font-semibold">{label}</span>
    <span className="sm:col-span-2">
      {children}
      {help && <span className="block text-xs text-gray-500">{help}</span>}
    </span>
  </label>
);

const Check = ({
  label,
  checked,
  onChange,
  help,
}: {
  label: string;
  checked: boolean;
  onChange: (value: boolean) => void;
  help?: string;
}) => (
  <Row label={label} help={help}>
    <input
      type="checkbox"
      checked={checked}
      onChange={(e) => onChange(e.target.checked)}
    />
  </Row>
);

export const useT = () => {
  const intl = useIntl();
  return (
    m: keyof typeof messages,
    values?: Record<string, string | number>
  ) => intl.formatMessage(messages[m], values);
};

export const useAction = (onDone: () => void) => {
  const t = useT();
  const { addToast } = useToasts();
  const [busy, setBusy] = useState(false);
  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await action();
      onDone();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          t('actionfailed'),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setBusy(false);
    }
  };
  return { busy, run };
};

interface Common {
  movies: Movie[];
  onClose: () => void;
  onDone: () => void;
}

export const TagPicker = ({
  selected,
  onChange,
}: {
  selected: number[];
  onChange: (ids: number[]) => void;
}) => {
  const t = useT();
  const [label, setLabel] = useState('');
  const { data: tags, mutate } = useSWR<Tag[]>('/api/v1/tag');
  const add = async () => {
    if (!label.trim()) return;
    const { data } = await axios.post<Tag>('/api/v1/tag', { label });
    await mutate();
    setLabel('');
    onChange([...selected.filter((id) => id !== data.id), data.id]);
  };
  return (
    <span className="block">
      <span className="flex flex-wrap gap-2">
        {tags?.map((tag) => (
          <button
            key={tag.id}
            type="button"
            aria-pressed={selected.includes(tag.id)}
            onClick={() =>
              onChange(
                selected.includes(tag.id)
                  ? selected.filter((id) => id !== tag.id)
                  : [...selected, tag.id]
              )
            }
            className={`rounded px-2 py-0.5 ${selected.includes(tag.id) ? 'bg-indigo-600 text-white' : 'bg-gray-200 dark:bg-gray-700'}`}
          >
            {tag.label}
          </button>
        ))}
      </span>
      <span className="mt-2 flex gap-2">
        <input
          type="text"
          className={inputClass}
          placeholder={t('newtag')}
          value={label}
          onChange={(e) => setLabel(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter') {
              e.preventDefault();
              add();
            }
          }}
        />
        <button type="button" className="px-2 text-indigo-500" onClick={add}>
          {t('add')}
        </button>
      </span>
    </span>
  );
};

/** Edit one movie, or with several the fields to change in all of them. */
export const EditDialog = ({
  movies,
  onClose,
  onDone,
  onDelete,
}: Common & { onDelete: () => void }) =>
  movies.length === 1 ? (
    <EditMovieDialog
      movie={movies[0]}
      onClose={onClose}
      onDone={onDone}
      onDelete={onDelete}
    />
  ) : (
    <EditMoviesDialog movies={movies} onClose={onClose} onDone={onDone} />
  );

const EditMoviesDialog = ({ movies, onClose, onDone }: Common) => {
  const t = useT();
  const { data: profiles } =
    useSWR<{ id: number; name: string }[]>('/api/v1/qualityprofile?type=movie');
  const { data: roots } = useSWR<RootFolder[]>('/api/v1/rootfolder');

  // '' is "No Change".
  const [form, setForm] = useState({
    monitored: '',
    minimumAvailability: '',
    qualityProfileId: '',
    rootFolderPath: '',
  });
  const [askMove, setAskMove] = useState(false);
  const field = (name: keyof typeof form) => ({
    className: inputClass,
    value: form[name],
    onChange: (e: React.ChangeEvent<HTMLSelectElement>) =>
      setForm({ ...form, [name]: e.target.value }),
  });
  const { busy, run } = useAction(onDone);

  const save = (moveFiles: boolean) =>
    run(() => {
      const body: Record<string, unknown> = {
        movieIds: movies.map((m) => m.id),
        moveFiles,
      };
      if (form.monitored) body.monitored = form.monitored === 'true';
      if (form.minimumAvailability)
        body.minimumAvailability = form.minimumAvailability;
      if (form.qualityProfileId)
        body.qualityProfileId = Number(form.qualityProfileId);
      if (form.rootFolderPath) body.rootFolderPath = form.rootFolderPath;
      return axios.put('/api/v1/movies/editor', body);
    });

  const noChange = <option value="">{t('nochange')}</option>;

  if (askMove) {
    return (
      <Dialog
        title={t('movefilestitle')}
        onCancel={() => setAskMove(false)}
        cancelText={t('cancel')}
        onSecondary={() => save(false)}
        secondaryText={t('moveno')}
        onOk={() => save(true)}
        okText={t('moveyes')}
        okButtonType="danger"
        okDisabled={busy}
      >
        {t('movefolders', { to: form.rootFolderPath })}
      </Dialog>
    );
  }

  return (
    <Dialog
      title={t('editselected')}
      onCancel={onClose}
      cancelText={t('cancel')}
      onOk={() => (form.rootFolderPath ? setAskMove(true) : save(false))}
      okText={t('save')}
      okDisabled={busy}
    >
      <Row label={t('monitored')}>
        <select {...field('monitored')}>
          {noChange}
          <option value="true">{t('yes')}</option>
          <option value="false">{t('no')}</option>
        </select>
      </Row>
      <Row
        label={t('minimumavailability')}
        help={t('minimumavailabilityhelp')}
      >
        <select {...field('minimumAvailability')}>
          {noChange}
          {availabilities.map(([value, message]) => (
            <option key={value} value={value}>
              {t(message)}
            </option>
          ))}
        </select>
      </Row>
      <Row label={t('qualityprofile')}>
        <select {...field('qualityProfileId')}>
          {noChange}
          {profiles?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </Row>
      <Row label={t('rootfolder')} help={t('rootfolderhelp')}>
        <select {...field('rootFolderPath')}>
          {noChange}
          {roots
            ?.filter((r) => r.mediaType === 'movie')
            .map((r) => (
              <option key={r.id} value={r.path}>
                {r.path}
              </option>
            ))}
        </select>
      </Row>
    </Dialog>
  );
};

const exclusionKey = 'movie_delete_add_exclusion';

export const DeleteDialog = ({ movies, onClose, onDone }: Common) => {
  const t = useT();
  const intl = useIntl();
  const [deleteFiles, setDeleteFiles] = useState(false);
  // Remembered between deletions, as Radarr does.
  const [exclude, setExclude] = useState(
    () => localStorage.getItem(exclusionKey) === 'true'
  );
  const { busy, run } = useAction(onDone);
  const bulk = movies.length > 1;
  // Every file of one movie is counted, as the folder goes with all of them.
  const { data: records, error } = useSWR<{ size: number }[]>(
    bulk ? null : `/api/v1/movies/${movies[0].id}/moviefiles`
  );
  const files = records
    ? records.length
    : movies.filter((m) => m.hasFile).length;
  const size = records
    ? records.reduce((n, f) => n + f.size, 0)
    : movies.reduce((n, m) => n + m.sizeOnDisk, 0);
  return (
    <Dialog
      title={
        bulk
          ? t('deleteselected')
          : t('deletemodalheader', { title: movies[0].title })
      }
      onCancel={onClose}
      cancelText={t('close')}
      okText={t('delete')}
      okButtonType="danger"
      okDisabled={busy}
      loading={!bulk && !records && !error}
      onOk={() =>
        run(() => {
          localStorage.setItem(exclusionKey, String(exclude));
          return axios.delete('/api/v1/movies/editor', {
            data: {
              movieIds: movies.map((m) => m.id),
              deleteFiles,
              addImportExclusion: exclude,
            },
          });
        })
      }
    >
      <ul className="mb-3 max-h-40 overflow-y-auto font-mono text-sm">
        {movies.map((m) => (
          <li key={m.id} className="flex items-center gap-2 break-all">
            <FolderIcon className="h-4 w-4 shrink-0 text-indigo-400" />
            {m.path}
          </li>
        ))}
      </ul>
      <Check
        label={t('addexclusion')}
        help={t('addexclusionhelp')}
        checked={exclude}
        onChange={setExclude}
      />
      <Check
        label={
          bulk
            ? t('deletefolders')
            : files
              ? t('deletemoviefiles', { count: files })
              : t('deletefolder')
        }
        help={t(
          bulk
            ? 'deletefoldershelp'
            : files
              ? 'deletemoviefileshelp'
              : 'deletefolderhelp'
        )}
        checked={deleteFiles}
        onChange={setDeleteFiles}
      />
      {deleteFiles && (
        <div className="text-sm text-red-500">
          {movies.map((m) => (
            <p key={m.id}>
              {intl.formatMessage(messages.deleteconfirmation, {
                path: <code className="break-all">{m.path}</code>,
              })}
            </p>
          ))}
          {files > 0 && (
            <p>
              {t('deletecount', { count: files, size: formatBytes(size) })}
            </p>
          )}
        </div>
      )}
    </Dialog>
  );
};

export const TagsDialog = ({ movies, onClose, onDone }: Common) => {
  const t = useT();
  const [selected, setSelected] = useState<number[]>([]);
  const [apply, setApply] = useState('add');
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={t('tags')}
      onCancel={onClose}
      cancelText={t('cancel')}
      okText={t('applytags')}
      okDisabled={busy}
      onOk={() =>
        run(() =>
          axios.put('/api/v1/movies/editor', {
            movieIds: movies.map((m) => m.id),
            tags: selected,
            applyTags: apply,
          })
        )
      }
    >
      <Row label={t('tags')}>
        <TagPicker selected={selected} onChange={setSelected} />
      </Row>
      <Row label={t('applytags')}>
        <select
          className={inputClass}
          value={apply}
          onChange={(e) => setApply(e.target.value)}
        >
          <option value="add">{t('add')}</option>
          <option value="remove">{t('remove')}</option>
          <option value="replace">{t('replace')}</option>
        </select>
      </Row>
    </Dialog>
  );
};

interface Rename {
  movieId: number;
  movieFileId: number;
  path: string;
  existingPath: string;
  newPath: string;
}

export const OrganizeDialog = ({ movies, onClose, onDone }: Common) => {
  const t = useT();
  const { data } = useSWR<Rename[]>(
    `/api/v1/movies/rename?ids=${movies.map((m) => m.id).join(',')}`,
    { revalidateOnFocus: false }
  );
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={t('renameheader')}
      onCancel={onClose}
      cancelText={t('cancel')}
      okText={t('organize')}
      okDisabled={busy || !data?.length}
      loading={!data}
      onOk={() =>
        run(async () => {
          for (const id of new Set(data?.map((r) => r.movieId))) {
            await axios.post(`/api/v1/movies/${id}/rename`);
          }
        })
      }
    >
      {data && !data.length ? (
        <p>{t('renamenothing')}</p>
      ) : (
        <>
          <p className="mb-2">{t('renameintro')}</p>
          <ul className="max-h-80 space-y-2 overflow-y-auto font-mono text-xs">
            {data?.map((r) => (
              <li key={r.movieFileId}>
                <div className="text-red-500">
                  - {r.path}/{r.existingPath}
                </div>
                <div className="text-green-500">
                  + {r.path}/{r.newPath}
                </div>
              </li>
            ))}
          </ul>
        </>
      )}
    </Dialog>
  );
};

export const DeleteFilesDialog = ({ movies, onClose, onDone }: Common) => {
  const t = useT();
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={t('deletefilesheader')}
      onCancel={onClose}
      cancelText={t('cancel')}
      okText={t('delete')}
      okButtonType="danger"
      okDisabled={busy}
      onOk={() =>
        run(() =>
          axios.post('/api/v1/movies/commands', {
            name: 'DeleteMovieFiles',
            movieIds: movies.map((m) => m.id),
          })
        )
      }
    >
      {t('deletefilesconfirm', { count: movies.length })}
    </Dialog>
  );
};

const toggleLabels: Record<string, keyof typeof messages> = {
  detailedProgressBar: 'detailedprogressbar',
  showTitle: 'showtitle',
  showMonitored: 'showmonitored',
  showQualityProfile: 'showqualityprofile',
  showCinemaRelease: 'showcinemarelease',
  showDigitalRelease: 'showdigitalrelease',
  showPhysicalRelease: 'showphysicalrelease',
  showReleaseDate: 'showreleasedate',
  showTmdbRating: 'showtmdbrating',
  showTags: 'showtags',
  showSearchAction: 'showsearch',
  showStudio: 'showstudio',
  showAdded: 'showadded',
  showPath: 'showpath',
  showSizeOnDisk: 'showsizeondisk',
};

/** Poster, Overview or Table options, whichever view is showing. */
export const OptionsDialog = ({
  options,
  update,
  onClose,
}: {
  options: Options;
  update: (patch: Partial<Options>) => void;
  onClose: () => void;
}) => {
  const t = useT();
  const key =
    options.view === 'posters'
      ? 'posterOptions'
      : options.view === 'overview'
        ? 'overviewOptions'
        : 'tableOptions';
  const current = options[key] as Record<string, unknown>;
  const set = (name: string, value: unknown) =>
    update({ [key]: { ...current, [name]: value } });
  const columns = [
    ...options.columns,
    ...COLUMNS.filter(
      ([name]) => !options.columns.some((c) => c.name === name)
    ).map(([name, , visible]) => ({ name, visible })),
  ];
  const move = (i: number, by: number) => {
    const next = [...columns];
    [next[i], next[i + by]] = [next[i + by], next[i]];
    update({ columns: next });
  };

  return (
    <Dialog
      title={t(
        options.view === 'posters'
          ? 'posteroptions'
          : options.view === 'overview'
            ? 'overviewoptions'
            : 'tableoptions'
      )}
      onCancel={onClose}
      cancelText={t('close')}
    >
      {Object.entries(current).map(([name, value]) =>
        name === 'size' ? (
          <Row key={name} label={t('postersize')}>
            <select
              className={inputClass}
              value={String(value)}
              onChange={(e) => set(name, e.target.value)}
            >
              <option value="small">{t('small')}</option>
              <option value="medium">{t('medium')}</option>
              <option value="large">{t('large')}</option>
            </select>
          </Row>
        ) : (
          <Check
            key={name}
            label={t(toggleLabels[name])}
            checked={Boolean(value)}
            onChange={(v) => set(name, v)}
          />
        )
      )}
      {options.view === 'table' && (
        <>
          <h4 className="mb-2 font-semibold">{t('columns')}</h4>
          <ul className="max-h-72 overflow-y-auto text-sm">
            {columns.map((c, i) => {
              const fixed = ['status', 'sortTitle', 'actions'].includes(c.name);
              const label = COLUMNS.find(([name]) => name === c.name)?.[1];
              return (
                <li key={c.name} className="flex items-center gap-2 py-0.5">
                  <label className="flex flex-1 items-center gap-2">
                    <input
                      type="checkbox"
                      disabled={fixed}
                      checked={c.visible}
                      onChange={(e) =>
                        update({
                          columns: columns.map((x) =>
                            x.name === c.name
                              ? { ...x, visible: e.target.checked }
                              : x
                          ),
                        })
                      }
                    />
                    {t(label as keyof typeof messages)}
                  </label>
                  <button
                    type="button"
                    disabled={i === 0}
                    title={t('moveup')}
                    onClick={() => move(i, -1)}
                  >
                    ▲
                  </button>
                  <button
                    type="button"
                    disabled={i === columns.length - 1}
                    title={t('movedown')}
                    onClick={() => move(i, 1)}
                  >
                    ▼
                  </button>
                </li>
              );
            })}
          </ul>
        </>
      )}
    </Dialog>
  );
};

/** Radarr's custom filter builder. */
export const CustomFilterDialog = ({
  filter,
  fields = FILTER_FIELDS,
  fieldChoices,
  onSave,
  onRemove,
  onClose,
}: {
  filter?: CustomFilter;
  /** Another page's fields; their labels are this component's messages. */
  fields?: typeof FILTER_FIELDS;
  fieldChoices?: Record<string, string[][]>;
  onSave: (filter: CustomFilter) => void;
  onRemove: (key: string) => void;
  onClose: () => void;
}) => {
  const t = useT();
  const blank: FilterRule = { field: 'monitored', op: 'is', value: 'true' };
  const [label, setLabel] = useState(filter?.label ?? '');
  const [rules, setRules] = useState<FilterRule[]>(filter?.rules ?? [blank]);
  const setRule = (i: number, patch: Partial<FilterRule>) =>
    setRules(rules.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  const typeOf = (field: string) =>
    fields.find(([f]) => f === field)?.[2] ?? 'string';
  const choices: Record<string, [string, string][]> = {
    bool: [
      ['true', t('yes')],
      ['false', t('no')],
    ],
    availability: availabilities.map(([value, message]) => [value, t(message)]),
  };

  return (
    <Dialog
      title={t('addcustomfilter')}
      onCancel={onClose}
      cancelText={t('cancel')}
      okText={t('save')}
      okDisabled={!label.trim() || !rules.length}
      onOk={() =>
        onSave({
          key: filter?.key ?? `custom-${Date.now()}`,
          label: label.trim(),
          rules,
        })
      }
      {...(filter
        ? {
            onTertiary: () => onRemove(filter.key),
            tertiaryText: t('remove'),
            tertiaryButtonType: 'danger' as const,
          }
        : {})}
    >
      <Row label={t('label')}>
        <input
          type="text"
          className={inputClass}
          value={label}
          onChange={(e) => setLabel(e.target.value)}
        />
      </Row>
      <h4 className="mb-2 font-semibold">{t('filters')}</h4>
      {rules.map((rule, i) => {
        const type = typeOf(rule.field);
        const options = fieldChoices?.[rule.field] ?? choices[type];
        return (
          <div key={i} className="mb-2 flex gap-2">
            <select
              aria-label={t('filter')}
              className={inputClass}
              value={rule.field}
              onChange={(e) => {
                const next = typeOf(e.target.value);
                setRule(i, {
                  field: e.target.value,
                  op: OPERATORS[next][0],
                  value:
                    fieldChoices?.[e.target.value]?.[0]?.[0] ??
                    choices[next]?.[0][0] ??
                    '',
                });
              }}
            >
              {fields.map(([field, message]) => (
                <option key={field} value={field}>
                  {t(message as keyof typeof messages)}
                </option>
              ))}
            </select>
            <select
              className={inputClass}
              value={rule.op}
              onChange={(e) => setRule(i, { op: e.target.value })}
            >
              {OPERATORS[type].map((op) => (
                <option key={op} value={op}>
                  {t(op as keyof typeof messages)}
                </option>
              ))}
            </select>
            {options ? (
              <select
                className={inputClass}
                value={rule.value}
                onChange={(e) => setRule(i, { value: e.target.value })}
              >
                {options.map(([value, text]) => (
                  <option key={value} value={value}>
                    {text}
                  </option>
                ))}
              </select>
            ) : (
              <input
                className={inputClass}
                type={
                  type === 'number' || rule.op.startsWith('in')
                    ? 'number'
                    : type === 'date'
                      ? 'date'
                      : 'text'
                }
                value={rule.value}
                onChange={(e) => setRule(i, { value: e.target.value })}
              />
            )}
            <button
              type="button"
              title={t('remove')}
              onClick={() => setRules(rules.filter((_, j) => j !== i))}
            >
              ×
            </button>
          </div>
        );
      })}
      <button
        type="button"
        className="text-sm text-indigo-500"
        onClick={() => setRules([...rules, blank])}
      >
        {t('addrule')}
      </button>
    </Dialog>
  );
};
