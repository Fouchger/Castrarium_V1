// Ported from Sonarr's Edit, Delete, Tags, Monitoring, Organize and view
// option dialogs. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import Modal from '@app/components/Common/Modal';
import useToasts from '@app/hooks/useToasts';
import { Transition } from '@headlessui/react';
import axios from 'axios';
import { Fragment, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';
import type { CustomFilter, FilterRule, Options, Series, Tag } from './types';
import { COLUMNS, FILTER_FIELDS, OPERATORS, formatBytes } from './utils';

export const inputClass =
  'w-full rounded-md border border-gray-500 bg-white px-2 py-1.5 text-sm text-gray-900 dark:bg-gray-700 dark:text-white';

export const Dialog = (props: React.ComponentProps<typeof Modal>) => (
  <Transition
    as={Fragment}
    show
    appear
    enter="transition-opacity duration-300"
    enterFrom="opacity-0"
    enterTo="opacity-100"
  >
    <Modal {...props} />
  </Transition>
);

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

export const Check = ({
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

const useAction = (onDone: () => void) => {
  const intl = useIntl();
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
          intl.formatMessage(messages.actionfailed),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setBusy(false);
    }
  };
  return { busy, run };
};

interface Common {
  series: Series[];
  onClose: () => void;
  onDone: () => void;
}

/** Edit one series, or with several the fields to change in all of them. */
export const EditDialog = ({
  series,
  onClose,
  onDone,
  onDelete,
}: Common & { onDelete: () => void }) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const bulk = series.length > 1;
  const first = series[0];
  const { data: profiles } =
    useSWR<{ id: number; name: string }[]>('/api/v1/qualityprofile?type=series');
  const { data: roots } =
    useSWR<{ id: number; path: string; mediaType: string }[]>(
      '/api/v1/rootfolder'
    );
  const { data: tags } = useSWR<Tag[]>('/api/v1/tag');

  // '' is "No Change", used when editing several.
  const initial = (value: unknown) => (bulk ? '' : String(value));
  const [form, setForm] = useState({
    monitored: initial(first.monitored),
    monitorNewItems: initial(first.monitorNewItems),
    seasonFolder: initial(first.seasonFolder),
    qualityProfileId: initial(first.qualityProfileId),
    seriesType: initial(first.seriesType),
    language: initial(first.language),
    rootFolderPath: initial(first.rootFolder),
    path: bulk ? '' : first.path,
  });
  const [seriesTags, setSeriesTags] = useState<number[]>(
    bulk ? [] : first.tags
  );
  const [askMove, setAskMove] = useState(false);
  const field = (name: keyof typeof form) => ({
    className: inputClass,
    value: form[name],
    onChange: (
      e: React.ChangeEvent<HTMLInputElement | HTMLSelectElement>
    ) => setForm({ ...form, [name]: e.target.value }),
  });
  const { busy, run } = useAction(onDone);

  const moved = bulk
    ? form.rootFolderPath !== ''
    : form.path !== first.path ||
      form.rootFolderPath !== String(first.rootFolder);

  const save = (moveFiles: boolean) =>
    run(() => {
      const body: Record<string, unknown> = {
        seriesIds: series.map((s) => s.id),
        moveFiles,
      };
      const bool = (v: string) => v === 'true';
      if (form.monitored) body.monitored = bool(form.monitored);
      if (form.seasonFolder) body.seasonFolder = bool(form.seasonFolder);
      if (form.monitorNewItems) body.monitorNewItems = form.monitorNewItems;
      if (form.qualityProfileId)
        body.qualityProfileId = Number(form.qualityProfileId);
      if (form.seriesType) body.seriesType = form.seriesType;
      if (form.language) body.language = form.language;
      if (
        form.rootFolderPath &&
        (bulk || form.rootFolderPath !== first.rootFolder)
      ) {
        body.rootFolderPath = form.rootFolderPath;
      } else if (!bulk && form.path !== first.path) {
        body.path = form.path;
      }
      if (!bulk) {
        body.tags = seriesTags;
        body.applyTags = 'replace';
      }
      return axios.put('/api/v1/series/editor', body);
    });

  const noChange = bulk && <option value="">{t('nochange')}</option>;
  const yesNo = (
    <>
      {noChange}
      <option value="true">{t('yes')}</option>
      <option value="false">{t('no')}</option>
    </>
  );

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
        {intl.formatMessage(messages.movefiles, {
          from: bulk ? series.map((s) => s.rootFolder)[0] : first.path,
          to:
            form.rootFolderPath !== first.rootFolder || bulk
              ? form.rootFolderPath
              : form.path,
        })}
      </Dialog>
    );
  }

  return (
    <Dialog
      title={
        bulk
          ? t('editselected')
          : intl.formatMessage(messages.editmodalheader, {
              title: first.title,
            })
      }
      onCancel={onClose}
      cancelText={t('cancel')}
      onOk={() => (moved ? setAskMove(true) : save(false))}
      okText={t('save')}
      okDisabled={busy}
      {...(bulk
        ? {}
        : {
            onTertiary: onDelete,
            tertiaryText: t('delete'),
            tertiaryButtonType: 'danger' as const,
          })}
    >
      <Row label={t('monitored')} help={bulk ? undefined : t('monitoredhelp')}>
        <select {...field('monitored')}>{yesNo}</select>
      </Row>
      <Row label={t('monitornewseasons')} help={t('monitornewhelp')}>
        <select {...field('monitorNewItems')}>
          {noChange}
          <option value="all">{t('monitorall')}</option>
          <option value="none">{t('monitornone')}</option>
        </select>
      </Row>
      <Row label={t('useseasonfolder')} help={t('useseasonfolderhelp')}>
        <select {...field('seasonFolder')}>{yesNo}</select>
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
      <Row label={t('seriestype')} help={t('seriestypehelp')}>
        <select {...field('seriesType')}>
          {noChange}
          <option value="standard">{t('standard')}</option>
          <option value="daily">{t('daily')}</option>
          <option value="anime">{t('anime')}</option>
        </select>
      </Row>
      {!bulk && (
        <>
          <Row label={t('language')} help={t('languagehelp')}>
            <input type="text" maxLength={5} {...field('language')} />
          </Row>
          <Row label={t('seasontype')} help={t('seasontypehelp')}>
            <select className={inputClass} disabled>
              <option>{t('airedorder')}</option>
            </select>
          </Row>
          <Row label={t('path')}>
            <input type="text" {...field('path')} />
          </Row>
        </>
      )}
      <Row label={t('rootfolder')}>
        <select {...field('rootFolderPath')}>
          {noChange}
          {!bulk && !roots?.some((r) => r.path === first.rootFolder) && (
            <option value={first.rootFolder}>{first.rootFolder}</option>
          )}
          {roots
            ?.filter((r) => r.mediaType === 'tv')
            .map((r) => (
              <option key={r.id} value={r.path}>
                {r.path}
              </option>
            ))}
        </select>
      </Row>
      {!bulk && (
        <Row label={t('tags')}>
          <TagPicker
            tags={tags ?? []}
            selected={seriesTags}
            onChange={setSeriesTags}
          />
        </Row>
      )}
    </Dialog>
  );
};

export const TagPicker = ({
  tags,
  selected,
  onChange,
}: {
  tags: Tag[];
  selected: number[];
  onChange: (ids: number[]) => void;
}) => {
  const intl = useIntl();
  const [label, setLabel] = useState('');
  const { mutate } = useSWR<Tag[]>('/api/v1/tag');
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
        {tags.map((tag) => (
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
          placeholder={intl.formatMessage(messages.newtag)}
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
          {intl.formatMessage(messages.add)}
        </button>
      </span>
    </span>
  );
};

export const DeleteDialog = ({ series, onClose, onDone }: Common) => {
  const intl = useIntl();
  const [deleteFiles, setDeleteFiles] = useState(false);
  const { busy, run } = useAction(onDone);
  const files = series.reduce((n, s) => n + s.statistics.episodeFileCount, 0);
  const size = series.reduce((n, s) => n + s.statistics.sizeOnDisk, 0);
  return (
    <Dialog
      title={
        series.length > 1
          ? intl.formatMessage(messages.deleteselected)
          : intl.formatMessage(messages.deletemodalheader, {
              title: series[0].title,
            })
      }
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.close)}
      okText={intl.formatMessage(messages.delete)}
      okButtonType="danger"
      okDisabled={busy}
      onOk={() =>
        run(() =>
          axios.delete('/api/v1/series/editor', {
            data: { seriesIds: series.map((s) => s.id), deleteFiles },
          })
        )
      }
    >
      <ul className="mb-3 max-h-40 overflow-y-auto font-mono text-sm">
        {series.map((s) => (
          <li key={s.id}>{s.path}</li>
        ))}
      </ul>
      <Check
        label={
          files
            ? intl.formatMessage(messages.deleteepisodefiles, { count: files })
            : intl.formatMessage(messages.deletefolder)
        }
        help={intl.formatMessage(
          files ? messages.deleteepisodefileshelp : messages.deletefolderhelp
        )}
        checked={deleteFiles}
        onChange={setDeleteFiles}
      />
      {deleteFiles && (
        <div className="text-sm text-red-500">
          {series.map((s) => (
            <p key={s.id}>
              {intl.formatMessage(messages.deleteconfirmation, {
                path: s.path,
              })}
            </p>
          ))}
          {files > 0 && (
            <p>
              {intl.formatMessage(messages.deletecount, {
                count: files,
                size: formatBytes(size),
              })}
            </p>
          )}
        </div>
      )}
    </Dialog>
  );
};

export const TagsDialog = ({ series, onClose, onDone }: Common) => {
  const intl = useIntl();
  const { data: tags } = useSWR<Tag[]>('/api/v1/tag');
  const [selected, setSelected] = useState<number[]>([]);
  const [apply, setApply] = useState('add');
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={intl.formatMessage(messages.tags)}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.cancel)}
      okText={intl.formatMessage(messages.applytags)}
      okDisabled={busy}
      onOk={() =>
        run(() =>
          axios.put('/api/v1/series/editor', {
            seriesIds: series.map((s) => s.id),
            tags: selected,
            applyTags: apply,
          })
        )
      }
    >
      <Row label={intl.formatMessage(messages.tags)}>
        <TagPicker
          tags={tags ?? []}
          selected={selected}
          onChange={setSelected}
        />
      </Row>
      <Row label={intl.formatMessage(messages.applytags)}>
        <select
          className={inputClass}
          value={apply}
          onChange={(e) => setApply(e.target.value)}
        >
          <option value="add">{intl.formatMessage(messages.add)}</option>
          <option value="remove">{intl.formatMessage(messages.remove)}</option>
          <option value="replace">
            {intl.formatMessage(messages.replace)}
          </option>
        </select>
      </Row>
    </Dialog>
  );
};

export const monitorModes = [
  'all',
  'future',
  'missing',
  'existing',
  'recent',
  'pilot',
  'firstSeason',
  'lastSeason',
  'none',
] as const;

export const MonitoringDialog = ({ series, onClose, onDone }: Common) => {
  const intl = useIntl();
  const [monitor, setMonitor] = useState('all');
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={intl.formatMessage(messages.updatemonitoring)}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.cancel)}
      okText={intl.formatMessage(messages.save)}
      okDisabled={busy}
      onOk={() =>
        run(() =>
          axios.post('/api/v1/series/monitor', {
            seriesIds: series.map((s) => s.id),
            monitor,
          })
        )
      }
    >
      <Row label={intl.formatMessage(messages.monitoring)}>
        <select
          className={inputClass}
          value={monitor}
          onChange={(e) => setMonitor(e.target.value)}
        >
          {monitorModes.map((mode) => (
            <option key={mode} value={mode}>
              {intl.formatMessage(messages[`monitor_${mode}`])}
            </option>
          ))}
        </select>
      </Row>
    </Dialog>
  );
};

interface Rename {
  seriesId: number;
  seasonNumber: number;
  episodeNumber: number;
  existingPath: string;
  newPath: string;
}

export const OrganizeDialog = ({
  series,
  season,
  onClose,
  onDone,
}: Common & { season?: number }) => {
  const only = season === undefined ? '' : `season=${season}`;
  const intl = useIntl();
  const { data } = useSWR<Rename[]>(
    `/api/v1/series/rename?ids=${series.map((s) => s.id).join(',')}&${only}`,
    { revalidateOnFocus: false }
  );
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={intl.formatMessage(messages.renameheader)}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.cancel)}
      okText={intl.formatMessage(messages.organize)}
      okDisabled={busy || !data?.length}
      loading={!data}
      onOk={() =>
        run(async () => {
          for (const id of new Set(data?.map((r) => r.seriesId))) {
            await axios.post(`/api/v1/series/${id}/rename?${only}`);
          }
        })
      }
    >
      {data && !data.length ? (
        <p>{intl.formatMessage(messages.renamenothing)}</p>
      ) : (
        <>
          <p className="mb-2">{intl.formatMessage(messages.renameintro)}</p>
          <ul className="max-h-80 space-y-2 overflow-y-auto font-mono text-xs">
            {data?.map((r) => (
              <li key={r.existingPath}>
                <div className="text-red-500">- {r.existingPath}</div>
                <div className="text-green-500">+ {r.newPath}</div>
              </li>
            ))}
          </ul>
        </>
      )}
    </Dialog>
  );
};

export const DeleteFilesDialog = ({ series, onClose, onDone }: Common) => {
  const intl = useIntl();
  const { busy, run } = useAction(onDone);
  return (
    <Dialog
      title={intl.formatMessage(messages.deletefilesheader)}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.cancel)}
      okText={intl.formatMessage(messages.delete)}
      okButtonType="danger"
      okDisabled={busy}
      onOk={() =>
        run(() =>
          axios.post('/api/v1/series/commands', {
            name: 'DeleteSeriesFiles',
            seriesIds: series.map((s) => s.id),
          })
        )
      }
    >
      {intl.formatMessage(messages.deletefilesconfirm, {
        count: series.length,
      })}
    </Dialog>
  );
};

const toggleLabels: Record<string, keyof typeof messages> = {
  detailedProgressBar: 'detailedprogressbar',
  showTitle: 'showtitle',
  showMonitored: 'showmonitored',
  showQualityProfile: 'showqualityprofile',
  showTags: 'showtags',
  showStatus: 'showstatus',
  showSearchAction: 'showsearch',
  showNetwork: 'shownetwork',
  showPreviousAiring: 'showpreviousairing',
  showAdded: 'showadded',
  showSeasonCount: 'showseasoncount',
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
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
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

/** Sonarr's custom filter builder. */
export const CustomFilterDialog = ({
  filter,
  onSave,
  onRemove,
  onClose,
}: {
  filter?: CustomFilter;
  onSave: (filter: CustomFilter) => void;
  onRemove: (key: string) => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const blank: FilterRule = { field: 'monitored', op: 'is', value: 'true' };
  const [label, setLabel] = useState(filter?.label ?? '');
  const [rules, setRules] = useState<FilterRule[]>(filter?.rules ?? [blank]);
  const setRule = (i: number, patch: Partial<FilterRule>) =>
    setRules(rules.map((r, j) => (j === i ? { ...r, ...patch } : r)));
  const typeOf = (field: string) =>
    FILTER_FIELDS.find(([f]) => f === field)?.[2] ?? 'string';
  const choices: Record<string, [string, string][]> = {
    bool: [
      ['true', t('yes')],
      ['false', t('no')],
    ],
    status: [
      ['continuing', t('continuing')],
      ['ended', t('ended')],
      ['upcoming', t('upcoming')],
      ['deleted', t('deleted')],
    ],
    monitoredStatus: [
      ['all', t('all')],
      ['partial', t('partial')],
      ['none', t('none')],
    ],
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
        const options = choices[type];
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
                  value: choices[next]?.[0][0] ?? '',
                });
              }}
            >
              {FILTER_FIELDS.map(([field, message]) => (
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
