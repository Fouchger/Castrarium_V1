import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import useDebouncedState from '@app/hooks/useDebouncedState';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { Dialog } from './Dialogs';
import messages from './messages';
import { posterUrl } from './utils';

interface SearchResult {
  id: number;
  mediaType: string;
  name?: string;
  posterPath?: string;
}

const AddSeries = ({
  onAdded,
  onClose,
}: {
  onAdded: () => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data: profiles } =
    useSWR<{ id: number; name: string }[]>('/api/v1/qualityprofile?type=series');
  const [query, debouncedQuery, setQuery] = useDebouncedState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [addingId, setAddingId] = useState<number>();
  const [profileId, setProfileId] = useState<number>();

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
            (r) => r.mediaType === 'tv'
          )
        )
      )
      .finally(() => setSearching(false));
  }, [debouncedQuery]);

  const add = async (result: SearchResult) => {
    setAddingId(result.id);
    try {
      await axios.post('/api/v1/series', {
        tmdbId: result.id,
        qualityProfileId: profileId,
      });
      onAdded();
      addToast(
        intl.formatMessage(messages.seriesadded, { title: result.name }),
        { appearance: 'success', autoDismiss: true }
      );
    } catch (e) {
      const conflict = axios.isAxiosError(e) && e.response?.status === 409;
      addToast(
        intl.formatMessage(
          conflict ? messages.alreadyadded : messages.addfailed
        ),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setAddingId(undefined);
    }
  };

  return (
    <Dialog
      title={intl.formatMessage(messages.addseries)}
      onCancel={onClose}
      cancelText={intl.formatMessage(messages.close)}
    >
      <input
        type="text"
        className="w-full rounded-md border border-gray-600 bg-gray-700 px-3 py-2 text-white"
        placeholder={intl.formatMessage(messages.searchplaceholder)}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        autoFocus
      />
      <label className="mt-3 flex items-center gap-2 text-sm">
        {intl.formatMessage(messages.qualityprofile)}
        <select
          className="rounded-md border border-gray-600 bg-gray-700 px-2 py-1 text-white"
          value={profileId}
          onChange={(e) => setProfileId(Number(e.target.value))}
        >
          {profiles?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </label>
      <div className="mt-4 max-h-96 space-y-2 overflow-y-auto">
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
                alt={result.name ?? ''}
                width={40}
                height={60}
                style={{ objectFit: 'cover' }}
              />
              <span>{result.name}</span>
            </div>
            <Button
              buttonType="primary"
              buttonSize="sm"
              disabled={addingId === result.id}
              onClick={() => add(result)}
            >
              {intl.formatMessage(messages.addseries)}
            </Button>
          </div>
        ))}
      </div>
    </Dialog>
  );
};

export default AddSeries;
