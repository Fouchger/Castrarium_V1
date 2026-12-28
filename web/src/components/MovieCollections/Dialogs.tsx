// Ported from Radarr's Collection/Edit, AddNewMovieCollectionMovieModal and
// CollectionOverviewOptionsModal.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import CachedImage from '@app/components/Common/CachedImage';
import {
  Row,
  TagPicker,
  availabilities,
  inputClass,
  type RootFolder,
} from '@app/components/MovieLibrary/Dialogs';
import movieMessages from '@app/components/MovieLibrary/messages';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { posterUrl } from '@app/components/SeriesLibrary/utils';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';
import type {
  Collection,
  CollectionMovie,
  OverviewOptions,
  Profile,
} from './types';

export const useT = () => {
  const intl = useIntl();
  return (
    m: keyof typeof messages,
    values?: Record<string, string | number>
  ) => intl.formatMessage(messages[m], values);
};

/** The movie root folders, keeping one that is no longer configured. */
export const useMovieRoots = (current?: string) => {
  const { data } = useSWR<RootFolder[]>('/api/v1/rootfolder');
  const paths = (data ?? [])
    .filter((r) => r.mediaType === 'movie')
    .map((r) => r.path);
  return current && !paths.includes(current) ? [current, ...paths] : paths;
};

export const errorText = (e: unknown, fallback: string) =>
  (axios.isAxiosError(e) && e.response?.data?.message) || fallback;

const Availability = ({
  value,
  onChange,
}: {
  value: string;
  onChange: (value: string) => void;
}) => {
  const intl = useIntl();
  const t = useT();
  return (
    <Row label={t('minimumavailability')}>
      <select
        className={inputClass}
        value={value}
        onChange={(e) => onChange(e.target.value)}
      >
        {availabilities.map(([key, message]) => (
          <option key={key} value={key}>
            {intl.formatMessage(movieMessages[message])}
          </option>
        ))}
      </select>
    </Row>
  );
};

const Poster = ({ path, title }: { path: string; title: string }) => (
  <div className="relative hidden h-60 w-40 flex-shrink-0 overflow-hidden rounded bg-gray-700 sm:block">
    <CachedImage
      type="tmdb"
      src={posterUrl(path)}
      alt={title}
      fill
      style={{ objectFit: 'cover' }}
    />
  </div>
);

export const EditCollectionDialog = ({
  collection,
  profiles,
  onClose,
  onSaved,
}: {
  collection: Collection;
  profiles: Profile[];
  onClose: () => void;
  onSaved: () => void;
}) => {
  const t = useT();
  const { addToast } = useToasts();
  const roots = useMovieRoots(collection.rootFolderPath);
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({
    monitored: collection.monitored,
    minimumAvailability: collection.minimumAvailability as string,
    qualityProfileId:
      collection.qualityProfileId ||
      profiles.find((p) => p.isDefault)?.id ||
      profiles[0]?.id,
    rootFolderPath: collection.rootFolderPath,
    tags: collection.tags ?? [],
    searchOnAdd: collection.searchOnAdd,
  });
  const set = (patch: Partial<typeof form>) =>
    setForm((current) => ({ ...current, ...patch }));

  const save = async () => {
    setBusy(true);
    try {
      await axios.put(`/api/v1/collections/${collection.id}`, {
        ...form,
        rootFolderPath: form.rootFolderPath || roots[0],
      });
      onSaved();
    } catch (e) {
      addToast(errorText(e, t('actionfailed')), {
        appearance: 'error',
        autoDismiss: true,
      });
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={t('editheader', { title: collection.title })}
      onCancel={onClose}
      cancelText={t('cancel')}
      okText={t('save')}
      okDisabled={busy}
      onOk={save}
    >
      <div className="flex gap-4">
        <Poster path={collection.posterPath} title={collection.title} />
        <div className="min-w-0 flex-1">
          <p className="mb-4 text-sm">{collection.overview}</p>
          <Row label={t('monitored')} help={t('monitoredhelp')}>
            <input
              type="checkbox"
              checked={form.monitored}
              onChange={(e) => set({ monitored: e.target.checked })}
            />
          </Row>
          <Availability
            value={form.minimumAvailability}
            onChange={(minimumAvailability) => set({ minimumAvailability })}
          />
          <Row label={t('qualityprofile')}>
            <select
              className={inputClass}
              value={form.qualityProfileId}
              onChange={(e) =>
                set({ qualityProfileId: Number(e.target.value) })
              }
            >
              {profiles.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </Row>
          <Row label={t('rootfolder')}>
            <select
              className={inputClass}
              value={form.rootFolderPath || roots[0]}
              onChange={(e) => set({ rootFolderPath: e.target.value })}
            >
              {roots.map((path) => (
                <option key={path} value={path}>
                  {path}
                </option>
              ))}
            </select>
          </Row>
          <div className="mb-3 grid gap-1 text-sm sm:grid-cols-3">
            <span className="font-semibold">{t('tags')}</span>
            <span className="sm:col-span-2">
              <TagPicker
                selected={form.tags}
                onChange={(tags) => set({ tags })}
              />
            </span>
          </div>
          <Row label={t('searchonadd')} help={t('searchonaddhelp')}>
            <input
              type="checkbox"
              checked={form.searchOnAdd}
              onChange={(e) => set({ searchOnAdd: e.target.checked })}
            />
          </Row>
        </div>
      </div>
    </Dialog>
  );
};

/** Radarr's Add Movie dialog for a movie the library does not have. */
export const AddCollectionMovieDialog = ({
  collection,
  movie,
  profiles,
  onClose,
  onAdded,
}: {
  collection: Collection;
  movie: CollectionMovie;
  profiles: Profile[];
  onClose: () => void;
  onAdded: () => void;
}) => {
  const t = useT();
  const { addToast } = useToasts();
  const roots = useMovieRoots(collection.rootFolderPath);
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({
    rootFolder: collection.rootFolderPath,
    monitor: collection.monitored ? 'movieOnly' : 'none',
    minimumAvailability: collection.minimumAvailability as string,
    qualityProfileId:
      collection.qualityProfileId ||
      profiles.find((p) => p.isDefault)?.id ||
      profiles[0]?.id,
    tags: collection.tags ?? [],
    searchForMovie: collection.searchOnAdd,
  });
  const set = (patch: Partial<typeof form>) =>
    setForm((current) => ({ ...current, ...patch }));

  const add = async () => {
    setBusy(true);
    try {
      await axios.post('/api/v1/movies', {
        ...form,
        rootFolder: form.rootFolder || roots[0],
        tmdbId: movie.tmdbId,
      });
      addToast(t('movieadded', { title: movie.title }), {
        appearance: 'success',
        autoDismiss: true,
      });
      onAdded();
    } catch (e) {
      const conflict = axios.isAxiosError(e) && e.response?.status === 409;
      addToast(
        conflict ? t('alreadyadded') : errorText(e, t('addfailed')),
        { appearance: 'error', autoDismiss: true }
      );
      setBusy(false);
    }
  };

  return (
    <Dialog
      title={movie.year ? `${movie.title} (${movie.year})` : movie.title}
      onCancel={onClose}
      cancelText={t('close')}
      okText={t('addmovie')}
      okButtonType="success"
      okDisabled={busy || !roots.length}
      onOk={add}
    >
      <div className="flex gap-4">
        <Poster path={movie.posterPath} title={movie.title} />
        <div className="min-w-0 flex-1">
          <p className="mb-4 text-sm">{movie.overview}</p>
          <Row
            label={t('rootfolder')}
            help={t('foldersubfolder', { folder: movie.folder })}
          >
            <select
              className={inputClass}
              value={form.rootFolder || roots[0]}
              onChange={(e) => set({ rootFolder: e.target.value })}
            >
              {roots.map((path) => (
                <option key={path} value={path}>
                  {path}
                </option>
              ))}
            </select>
          </Row>
          <Row label={t('monitor')}>
            <select
              className={inputClass}
              value={form.monitor}
              onChange={(e) => set({ monitor: e.target.value })}
            >
              <option value="movieOnly">{t('movieonly')}</option>
              <option value="movieAndCollection">
                {t('movieandcollection')}
              </option>
              <option value="none">{t('none')}</option>
            </select>
          </Row>
          <Availability
            value={form.minimumAvailability}
            onChange={(minimumAvailability) => set({ minimumAvailability })}
          />
          <a
            className="mb-3 block text-xs text-indigo-500"
            href="https://wiki.servarr.com/radarr/faq#what-is-minimum-availability"
            target="_blank"
            rel="noreferrer"
          >
            {t('availabilityhelp')}
          </a>
          <Row label={t('qualityprofile')}>
            <select
              className={inputClass}
              value={form.qualityProfileId}
              onChange={(e) =>
                set({ qualityProfileId: Number(e.target.value) })
              }
            >
              {profiles.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </Row>
          <div className="mb-3 grid gap-1 text-sm sm:grid-cols-3">
            <span className="font-semibold">{t('tags')}</span>
            <span className="sm:col-span-2">
              <TagPicker
                selected={form.tags}
                onChange={(tags) => set({ tags })}
              />
            </span>
          </div>
          <Row label={t('startsearch')}>
            <input
              type="checkbox"
              checked={form.searchForMovie}
              onChange={(e) => set({ searchForMovie: e.target.checked })}
            />
          </Row>
        </div>
      </div>
    </Dialog>
  );
};

export const CollectionOptionsDialog = ({
  options,
  onChange,
  onClose,
}: {
  options: OverviewOptions;
  onChange: (options: OverviewOptions) => void;
  onClose: () => void;
}) => {
  const t = useT();
  const checks = [
    ['detailedProgressBar', 'detailedprogressbar', 'detailedprogressbarhelp'],
    ['showDetails', 'showdetails', 'showdetailshelp'],
    ['showOverview', 'showoverview', 'showoverviewhelp'],
    ['showPosters', 'showposters', 'showpostershelp'],
  ] as const;
  return (
    <Dialog
      title={t('collectionoptions')}
      onCancel={onClose}
      cancelText={t('close')}
    >
      <Row label={t('postersize')}>
        <select
          className={inputClass}
          value={options.size}
          onChange={(e) =>
            onChange({
              ...options,
              size: e.target.value as OverviewOptions['size'],
            })
          }
        >
          {(['small', 'medium', 'large'] as const).map((size) => (
            <option key={size} value={size}>
              {t(size)}
            </option>
          ))}
        </select>
      </Row>
      {checks.map(([key, label, help]) => (
        <Row key={key} label={t(label)} help={t(help)}>
          <input
            type="checkbox"
            checked={options[key]}
            onChange={(e) =>
              onChange({ ...options, [key]: e.target.checked })
            }
          />
        </Row>
      ))}
    </Dialog>
  );
};
