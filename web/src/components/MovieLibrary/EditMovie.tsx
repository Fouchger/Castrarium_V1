// Ported from Radarr's Movie/Edit/EditMovieModalContent.tsx,
// Edit/RootFolder/RootFolderModalContent.tsx, MoveMovie/MoveMovieModal.tsx and
// Components/FileBrowser/FileBrowserModalContent.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import {
  ArrowUturnLeftIcon,
  FolderIcon,
  FolderOpenIcon,
  InformationCircleIcon,
  RectangleStackIcon,
} from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import useSWR from 'swr';
import {
  availabilities,
  inputClass,
  Row,
  TagPicker,
  useAction,
  useT,
  type RootFolder,
} from './Dialogs';
import type { Movie } from './types';

interface Listing {
  path: string;
  parent: string | null;
  directories: string[];
}

const join = (dir: string, name: string) =>
  name.startsWith('/') ? name : `${dir.replace(/\/$/, '')}/${name}`;

/** The folders of a path, within the movie root folders only. */
const useFolders = (path: string) =>
  useSWR<Listing>(
    `/api/v1/settings/filesystem/browse?root=movies&path=${encodeURIComponent(path)}`,
    { shouldRetryOnError: false, revalidateOnFocus: false }
  );

// What a typed path lists: itself once it ends in "/", else its parent.
const listed = (value: string) =>
  value.slice(0, value.lastIndexOf('/')) || '/';

const PathInput = ({
  value,
  onChange,
  label,
  placeholder,
}: {
  value: string;
  onChange: (value: string) => void;
  label: string;
  placeholder?: string;
}) => {
  const { data } = useFolders(listed(value));
  return (
    <>
      <input
        type="text"
        className={inputClass}
        aria-label={label}
        placeholder={placeholder}
        list="movie-path-suggestions"
        value={value}
        onChange={(e) => onChange(e.target.value)}
      />
      <datalist id="movie-path-suggestions">
        {data?.directories.map((name) => (
          <option key={name} value={join(data.path, name)} />
        ))}
      </datalist>
    </>
  );
};

const FileBrowser = ({
  value,
  onOk,
  onCancel,
}: {
  value: string;
  onOk: (path: string) => void;
  onCancel: () => void;
}) => {
  const t = useT();
  const [current, setCurrent] = useState(value);
  const [shown, setShown] = useState(value);
  const found = useFolders(shown);
  // A folder that is not there yet, or is outside them: list the roots.
  const roots = useFolders('/');
  const data = found.error ? roots.data : found.data;
  const open = (path: string) => {
    setCurrent(path);
    setShown(path);
  };
  const line = (
    key: string,
    Icon: typeof FolderIcon,
    name: string,
    path: string
  ) => (
    <tr
      key={key}
      className="border-b border-gray-200 hover:bg-gray-100 dark:border-gray-700 dark:hover:bg-gray-700"
    >
      <td className="w-16 p-2">
        <Icon className="h-4 w-4 text-indigo-400" />
      </td>
      <td>
        <button
          type="button"
          className="w-full p-2 text-left"
          onClick={() => open(path)}
        >
          {name}
        </button>
      </td>
    </tr>
  );

  return (
    <Dialog
      title={t('filebrowser')}
      onCancel={onCancel}
      cancelText={t('cancel')}
      okText={t('ok')}
      onOk={() => onOk(current)}
    >
      <PathInput
        label={t('path')}
        placeholder={t('filebrowserplaceholder')}
        value={current}
        onChange={(next) => {
          setCurrent(next);
          setShown(listed(next));
        }}
      />
      <div className="mt-3 h-80 overflow-auto">
        {roots.error && found.error ? (
          <p>{t('errorloadingcontents')}</p>
        ) : (
          <table className="w-full text-left text-sm">
            <thead>
              <tr className="border-b border-gray-200 dark:border-gray-700">
                <th className="p-2">{t('type')}</th>
                <th className="p-2">{t('name')}</th>
              </tr>
            </thead>
            <tbody>
              {data?.parent != null &&
                line('..', ArrowUturnLeftIcon, '...', data.parent)}
              {data?.directories.map((name) =>
                line(name, FolderIcon, name, join(data.path, name))
              )}
            </tbody>
          </table>
        )}
      </div>
    </Dialog>
  );
};

const UpdatePath = ({
  movie,
  onUpdate,
  onCancel,
}: {
  movie: Movie;
  onUpdate: (path: string) => void;
  onCancel: () => void;
}) => {
  const t = useT();
  const [root, setRoot] = useState(movie.rootFolder);
  const { data } = useSWR<{ folder: string }>(
    `/api/v1/movies/${movie.id}/folder`
  );
  const { data: roots } = useSWR<RootFolder[]>('/api/v1/rootfolder');
  const paths = (roots ?? [])
    .filter((r) => r.mediaType !== 'tv')
    .map((r) => r.path);
  const selected = paths.includes(root) ? root : (paths[0] ?? '');
  return (
    <Dialog
      title={t('updatemoviepath')}
      onCancel={onCancel}
      cancelText={t('cancel')}
      okText={t('updatepath')}
      okDisabled={!data?.folder || !selected}
      onOk={() => data && onUpdate(join(selected, data.folder))}
    >
      <Row label={t('rootfolder')} help={t('rootfolderhelp')}>
        <select
          className={inputClass}
          value={selected}
          onChange={(e) => setRoot(e.target.value)}
        >
          {paths.map((path) => (
            <option key={path} value={path}>
              {data ? join(path, data.folder) : path}
            </option>
          ))}
        </select>
      </Row>
    </Dialog>
  );
};

const AvailabilityHelp = () => {
  const t = useT();
  return (
    <span className="group relative ml-1 inline-block align-middle">
      <button type="button" aria-label={t('minimumavailability')}>
        <InformationCircleIcon className="h-4 w-4 text-indigo-400" />
      </button>
      <span className="absolute left-0 top-full z-20 hidden w-64 rounded bg-gray-900 p-2 text-xs font-normal text-white group-focus-within:block group-hover:block">
        {(
          [
            ['announced', 'announcedavailability'],
            ['incinemas', 'incinemasavailability'],
            ['released', 'releasedavailability'],
          ] as const
        ).map(([name, description]) => (
          <span key={name} className="mb-1 block">
            <span className="font-semibold">{t(name)}: </span>
            {t(description)}
          </span>
        ))}
      </span>
    </span>
  );
};

/** Radarr's Edit Movie. */
export const EditMovieDialog = ({
  movie,
  onClose,
  onDone,
  onDelete,
}: {
  movie: Movie;
  onClose: () => void;
  onDone: () => void;
  onDelete: () => void;
}) => {
  const t = useT();
  const { data: profiles } =
    useSWR<{ id: number; name: string }[]>('/api/v1/qualityprofile?type=movie');
  const [monitored, setMonitored] = useState(movie.monitored);
  const [availability, setAvailability] = useState(movie.minimumAvailability);
  const [profile, setProfile] = useState(movie.qualityProfileId);
  const [path, setPath] = useState(movie.path);
  const [tags, setTags] = useState(movie.tags);
  // The other window showing instead of this one.
  const [step, setStep] = useState<'browse' | 'root' | 'move'>();
  const { busy, run } = useAction(onDone);
  const moved = path !== movie.path;

  const save = (moveFiles: boolean) =>
    run(async () => {
      try {
        await axios.put('/api/v1/movies/editor', {
          movieIds: [movie.id],
          monitored,
          minimumAvailability: availability,
          qualityProfileId: profile,
          path: moved ? path : undefined,
          moveFiles,
          tags,
          applyTags: 'replace',
        });
      } catch (e) {
        // What was refused is put right in the Edit window.
        setStep(undefined);
        throw e;
      }
    });
  const back = () => setStep(undefined);
  const choose = (next: string) => {
    setPath(next);
    back();
  };

  if (step === 'browse') {
    return <FileBrowser value={path} onOk={choose} onCancel={back} />;
  }
  if (step === 'root') {
    return <UpdatePath movie={movie} onUpdate={choose} onCancel={back} />;
  }
  if (step === 'move') {
    return (
      <Dialog
        title={t('movefilestitle')}
        backgroundClickable={false}
        onCancel={back}
        cancelText={t('cancel')}
        onSecondary={() => save(false)}
        secondaryText={t('moveno')}
        secondaryDisabled={busy}
        onOk={() => save(true)}
        okText={t('moveyes')}
        okButtonType="danger"
        okDisabled={busy}
      >
        {t('movefiles', { from: movie.path, to: path })}
      </Dialog>
    );
  }

  return (
    <Dialog
      title={t('editmodalheader', { title: movie.title })}
      onCancel={onClose}
      cancelText={t('cancel')}
      onOk={() => (moved ? setStep('move') : save(false))}
      okText={t('save')}
      okDisabled={busy || !path}
      onTertiary={onDelete}
      tertiaryText={t('delete')}
      tertiaryButtonType="danger"
    >
      <Row label={t('monitored')} help={t('monitoredhelp')}>
        <input
          type="checkbox"
          checked={monitored}
          onChange={(e) => setMonitored(e.target.checked)}
        />
      </Row>
      <div className="mb-3 grid gap-1 text-sm sm:grid-cols-3">
        <span className="font-semibold">
          {t('minimumavailability')}
          <AvailabilityHelp />
        </span>
        <span className="sm:col-span-2">
          <select
            className={inputClass}
            aria-label={t('minimumavailability')}
            value={availability}
            onChange={(e) =>
              setAvailability(e.target.value as Movie['minimumAvailability'])
            }
          >
            {availabilities.map(([value, message]) => (
              <option key={value} value={value}>
                {t(message)}
              </option>
            ))}
          </select>
        </span>
      </div>
      <Row label={t('qualityprofile')}>
        <select
          className={inputClass}
          value={profile}
          onChange={(e) => setProfile(Number(e.target.value))}
        >
          {profiles?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </Row>
      <div className="mb-3 grid gap-1 text-sm sm:grid-cols-3">
        <span className="font-semibold">{t('path')}</span>
        <span className="flex gap-1 sm:col-span-2">
          <PathInput label={t('path')} value={path} onChange={setPath} />
          {(
            [
              ['browse', 'filebrowser', FolderOpenIcon],
              ['root', 'rootfolder', RectangleStackIcon],
            ] as const
          ).map(([next, label, Icon]) => (
            <button
              key={next}
              type="button"
              className="rounded-md border border-gray-500 px-2"
              title={t(label)}
              aria-label={t(label)}
              onClick={() => setStep(next)}
            >
              <Icon className="h-4 w-4" />
            </button>
          ))}
        </span>
      </div>
      <Row label={t('tags')}>
        <TagPicker selected={tags} onChange={setTags} />
      </Row>
    </Dialog>
  );
};
