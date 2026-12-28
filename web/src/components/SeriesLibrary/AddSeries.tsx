// Sonarr's Add Series dialog, ported from Sonarr (GPL-3.0), commit f8e9c8e:
// frontend/src/AddSeries/{addSeriesOptionsStore.ts,AddNewSeries/}.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import useDebouncedState from '@app/hooks/useDebouncedState';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import {
  Check,
  Dialog,
  Row,
  TagPicker,
  inputClass,
  monitorModes,
} from './Dialogs';
import messages from './messages';
import type { Tag } from './types';
import { posterUrl } from './utils';

interface SearchResult {
  id: number;
  mediaType: string;
  name?: string;
  posterPath?: string;
}

interface RootFolder {
  path: string;
  mediaType: string;
}

const storageKey = 'castrarium-add-series';

const initialOptions = {
  rootFolder: '',
  monitor: 'all',
  seriesType: 'standard',
  seasonFolder: true,
  searchForMissingEpisodes: false,
  searchForCutoffUnmetEpisodes: false,
  qualityProfileId: 0,
  tags: [] as number[],
};

// The last choices are offered again, as Sonarr does.
const readStored = (): Partial<typeof initialOptions> => {
  try {
    return JSON.parse(window.localStorage.getItem(storageKey) ?? '{}');
  } catch {
    return {};
  }
};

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
  const { data: rootFolders } = useSWR<RootFolder[]>('/api/v1/rootfolder');
  const { data: allTags } = useSWR<Tag[]>('/api/v1/tag');
  const [query, debouncedQuery, setQuery] = useDebouncedState('');
  const [results, setResults] = useState<SearchResult[]>([]);
  const [searching, setSearching] = useState(false);
  const [addingId, setAddingId] = useState<number>();
  const [options, setOptions] = useState(() => ({
    ...initialOptions,
    ...readStored(),
  }));

  const change = (changed: Partial<typeof initialOptions>) => {
    const next = { ...options, ...changed };
    setOptions(next);
    window.localStorage.setItem(storageKey, JSON.stringify(next));
  };

  // A remembered profile or tag may since have been deleted.
  const profileId =
    profiles?.find((p) => p.id === options.qualityProfileId)?.id ??
    profiles?.[0]?.id;
  const tags = options.tags.filter((id) => allTags?.some((t) => t.id === id));

  // Series folders; without any, those not set aside for something else.
  const seriesFolders = rootFolders?.filter((f) => f.mediaType === 'tv');
  const folders = seriesFolders?.length
    ? seriesFolders
    : rootFolders?.filter(
        (f) => f.mediaType !== 'movie' && f.mediaType !== 'download'
      );
  const rootFolder = folders?.some((f) => f.path === options.rootFolder)
    ? options.rootFolder
    : (folders?.[0]?.path ?? '');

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
        ...options,
        rootFolder,
        tmdbId: result.id,
        qualityProfileId: profileId,
        tags,
      });
      onAdded();
      addToast(
        intl.formatMessage(messages.seriesadded, { title: result.name }),
        { appearance: 'success', autoDismiss: true }
      );
    } catch (e) {
      const conflict = axios.isAxiosError(e) && e.response?.status === 409;
      // A refusal, such as a folder another title uses, says why.
      const reason =
        !conflict && axios.isAxiosError(e) && e.response?.data?.message;
      addToast(
        reason ||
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
        className={`${inputClass} mb-3`}
        placeholder={intl.formatMessage(messages.searchplaceholder)}
        value={query}
        onChange={(e) => setQuery(e.target.value)}
        autoFocus
      />
      <Row label={intl.formatMessage(messages.rootfolder)}>
        <select
          className={inputClass}
          value={rootFolder}
          onChange={(e) => change({ rootFolder: e.target.value })}
        >
          {folders?.map((f) => (
            <option key={f.path} value={f.path}>
              {f.path}
            </option>
          ))}
        </select>
      </Row>
      <Row label={intl.formatMessage(messages.monitoring)}>
        <select
          className={inputClass}
          value={options.monitor}
          onChange={(e) => change({ monitor: e.target.value })}
        >
          {monitorModes.map((mode) => (
            <option key={mode} value={mode}>
              {intl.formatMessage(messages[`monitor_${mode}`])}
            </option>
          ))}
        </select>
      </Row>
      <Row label={intl.formatMessage(messages.qualityprofile)}>
        <select
          className={inputClass}
          value={profileId}
          onChange={(e) =>
            change({ qualityProfileId: Number(e.target.value) })
          }
        >
          {profiles?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </Row>
      <Row label={intl.formatMessage(messages.seriestype)}>
        <select
          className={inputClass}
          value={options.seriesType}
          onChange={(e) => change({ seriesType: e.target.value })}
        >
          {(['standard', 'daily', 'anime'] as const).map((type) => (
            <option key={type} value={type}>
              {intl.formatMessage(messages[type])}
            </option>
          ))}
        </select>
      </Row>
      <Check
        label={intl.formatMessage(messages.useseasonfolder)}
        checked={options.seasonFolder}
        onChange={(seasonFolder) => change({ seasonFolder })}
      />
      <Row label={intl.formatMessage(messages.tags)}>
        <TagPicker
          tags={allTags ?? []}
          selected={tags}
          onChange={(next) => change({ tags: next })}
        />
      </Row>
      <Check
        label={intl.formatMessage(messages.startsearchmissing)}
        checked={options.searchForMissingEpisodes}
        onChange={(searchForMissingEpisodes) =>
          change({ searchForMissingEpisodes })
        }
      />
      <Check
        label={intl.formatMessage(messages.startsearchcutoff)}
        checked={options.searchForCutoffUnmetEpisodes}
        onChange={(searchForCutoffUnmetEpisodes) =>
          change({ searchForCutoffUnmetEpisodes })
        }
      />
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
