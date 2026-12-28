// The add options follow Radarr's AddNewMovieModalContent.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { posterUrl } from '@app/components/SeriesLibrary/utils';
import useDebouncedState from '@app/hooks/useDebouncedState';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { Row, availabilities, type RootFolder } from './Dialogs';
import messages from './messages';

interface SearchResult {
  id: number;
  mediaType: string;
  title?: string;
  posterPath?: string;
  releaseDate?: string;
}

const inputClass =
  'w-full rounded-md border border-gray-500 bg-white px-2 py-1.5 text-sm text-gray-900 dark:bg-gray-700 dark:text-white';

const AddMovie = ({
  onAdded,
  onClose,
}: {
  onAdded: () => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const t = (m: keyof typeof messages) => intl.formatMessage(messages[m]);
  const { addToast } = useToasts();
  const { data: profiles } =
    useSWR<{ id: number; name: string; isDefault: boolean }[]>(
      '/api/v1/qualityprofile?type=movie'
    );
  const { data: allRoots } = useSWR<RootFolder[]>('/api/v1/rootfolder');
  const roots = allRoots?.filter((r) => r.mediaType === 'movie');
  const [query, debouncedQuery, setQuery] = useDebouncedState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [addingId, setAddingId] = useState<number>();
  const [profileId, setProfileId] = useState<number>();
  const [rootFolder, setRootFolder] = useState<string>();
  const [monitor, setMonitor] = useState('movieAndCollection');
  const [minimumAvailability, setMinimumAvailability] = useState('released');

  useEffect(() => {
    if (!debouncedQuery) {
      setResults([]);
      return;
    }
    setSearching(true);
    axios
      .get('/api/v1/search', { params: { query: debouncedQuery } })
      .then((response) =>
        setResults(
          (response.data.results as SearchResult[]).filter(
            (r) => r.mediaType === 'movie'
          )
        )
      )
      .finally(() => setSearching(false));
  }, [debouncedQuery]);

  const add = async (result: SearchResult) => {
    setAddingId(result.id);
    try {
      await axios.post('/api/v1/movies', {
        tmdbId: result.id,
        qualityProfileId: profileId,
        rootFolder: rootFolder ?? roots?.[0]?.path,
        monitor,
        minimumAvailability,
      });
      onAdded();
      addToast(
        intl.formatMessage(messages.movieadded, { title: result.title }),
        { appearance: 'success', autoDismiss: true }
      );
    } catch (e) {
      const conflict = axios.isAxiosError(e) && e.response?.status === 409;
      addToast(
        (!conflict && axios.isAxiosError(e) && e.response?.data?.message) ||
          t(conflict ? 'alreadyadded' : 'addfailed'),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setAddingId(undefined);
    }
  };

  return (
    <Dialog
      title={t('addmovie')}
      onCancel={onClose}
      cancelText={t('close')}
    >
      <input
        type="text"
        className="mb-3 w-full rounded-md border border-gray-600 bg-gray-700 px-3 py-2 text-white"
        placeholder={t('searchplaceholder')}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        autoFocus
      />
      <Row label={t('rootfolder')}>
        <select
          className={inputClass}
          value={rootFolder}
          onChange={(e) => setRootFolder(e.target.value)}
        >
          {roots?.map((r) => (
            <option key={r.id} value={r.path}>
              {r.path}
            </option>
          ))}
        </select>
      </Row>
      <Row label={t('monitor')}>
        <select
          className={inputClass}
          value={monitor}
          onChange={(e) => setMonitor(e.target.value)}
        >
          <option value="movieOnly">{t('movieonly')}</option>
          <option value="movieAndCollection">{t('movieandcollection')}</option>
          <option value="none">{t('none')}</option>
        </select>
      </Row>
      <Row
        label={t('minimumavailability')}
        help={t('minimumavailabilityhelp')}
      >
        <select
          className={inputClass}
          value={minimumAvailability}
          onChange={(e) => setMinimumAvailability(e.target.value)}
        >
          {availabilities.map(([value, message]) => (
            <option key={value} value={value}>
              {t(message)}
            </option>
          ))}
        </select>
      </Row>
      <Row label={t('qualityprofile')}>
        <select
          className={inputClass}
          value={profileId ?? profiles?.find((p) => p.isDefault)?.id}
          onChange={(e) => setProfileId(Number(e.target.value))}
        >
          {profiles?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </Row>
      <div className="mt-4 max-h-72 space-y-2 overflow-y-auto">
        {searching && <LoadingSpinner />}
        {results.map((result) => (
          <div
            key={result.id}
            className="flex items-center justify-between rounded-md bg-gray-100 p-2 dark:bg-gray-800"
          >
            <div className="flex items-center gap-3">
              <CachedImage
                type="tmdb"
                src={posterUrl(result.posterPath)}
                alt={result.title ?? ''}
                width={40}
                height={60}
                style={{ objectFit: 'cover' }}
              />
              <span>
                {result.title}
                {result.releaseDate && ` (${result.releaseDate.slice(0, 4)})`}
              </span>
            </div>
            <Button
              buttonType="primary"
              buttonSize="sm"
              disabled={addingId === result.id}
              onClick={() => add(result)}
            >
              {t('addmovie')}
            </Button>
          </div>
        ))}
      </div>
    </Dialog>
  );
};

export default AddMovie;
