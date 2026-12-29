// Trimmed from upstream: a single confirm dialog that creates a request in
// our own database and reports back the new status. The full AdvancedRequester
// (Radarr/Sonarr server & quality-profile targeting) and per-user quota
// display are follow-up work — they only matter once download automation is
// wired up, which this rewrite doesn't have yet. The "approved automatically"
// banner mirrors upstream's MANAGE_REQUESTS/AUTO_APPROVE check — the backend
// auto-approves (and skips straight to PROCESSING) under the same rule.
import Alert from '@app/components/Common/Alert';
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import TvdbAttribution from '@app/components/TvdbAttribution';
import { Permission, useUser } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { useLockBodyScroll } from '@app/hooks/useLockBodyScroll';
import useToasts from '@app/hooks/useToasts';
import { MediaStatus } from '@server/constants/media';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';

interface MovieDetails {
  title: string;
  backdropPath?: string;
}
interface TvDetails {
  name: string;
  backdropPath?: string;
  seasons: { seasonNumber: number; name: string; episodeCount: number }[];
  metadataSource?: 'tvdb';
}

interface RequestModalProps {
  show: boolean;
  type: 'movie' | 'tv' | 'collection';
  tmdbId: number;
  onComplete?: (newStatus: MediaStatus) => void;
  onCancel?: () => void;
  onUpdating?: (isUpdating: boolean) => void;
}

const messages = defineMessages('components.RequestModal', {
  requestmovietitle: 'Request Movie',
  requesttvtitle: 'Request Series',
  selectseasonshint: 'Select the seasons you would like to request.',
  allseasons: 'All Seasons',
  requestadmin: 'This request will be approved automatically.',
  requestduplicate: 'A request for this already exists.',
  requesterror: 'Something went wrong while submitting the request.',
});

const RequestModal = ({
  show,
  type,
  tmdbId,
  onComplete,
  onCancel,
  onUpdating,
}: RequestModalProps) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { hasPermission } = useUser();
  const [movie, setMovie] = useState<MovieDetails | null>(null);
  const [tv, setTv] = useState<TvDetails | null>(null);
  const [selectedSeasons, setSelectedSeasons] = useState<number[]>([]);
  const [isSubmitting, setIsSubmitting] = useState(false);
  useLockBodyScroll(show);

  const hasAutoApprove = hasPermission(
    [
      Permission.MANAGE_REQUESTS,
      Permission.AUTO_APPROVE,
      type === 'tv' ? Permission.AUTO_APPROVE_TV : Permission.AUTO_APPROVE_MOVIE,
    ],
    { type: 'or' }
  );

  useEffect(() => {
    if (!show || type === 'collection') {
      return;
    }
    if (type === 'movie') {
      axios.get<MovieDetails>(`/api/v1/movie/${tmdbId}`).then((r) => setMovie(r.data));
    } else {
      axios.get<TvDetails>(`/api/v1/tv/${tmdbId}`).then((r) => {
        setTv(r.data);
        setSelectedSeasons(
          r.data.seasons.filter((s) => s.seasonNumber > 0).map((s) => s.seasonNumber)
        );
      });
    }
  }, [show, type, tmdbId]);

  if (!show) {
    return null;
  }

  const title = type === 'movie' ? movie?.title : tv?.name;
  const backdropPath = type === 'movie' ? movie?.backdropPath : tv?.backdropPath;
  const isLoading = type === 'tv' ? !tv : !movie;

  const submit = async () => {
    setIsSubmitting(true);
    onUpdating?.(true);
    try {
      const response = await axios.post('/api/v1/request', {
        mediaType: type,
        mediaId: tmdbId,
        seasons: type === 'tv' ? selectedSeasons : undefined,
      });
      onComplete?.(response.data?.media?.status ?? MediaStatus.PENDING);
    } catch (e) {
      const isDuplicate =
        axios.isAxiosError(e) && e.response?.status === 409;
      addToast(
        intl.formatMessage(
          isDuplicate ? messages.requestduplicate : messages.requesterror
        ),
        { appearance: 'error', autoDismiss: true }
      );
      onCancel?.();
    } finally {
      setIsSubmitting(false);
      onUpdating?.(false);
    }
  };

  return (
    <div
      className="fixed inset-0 z-50 flex h-full w-full items-center justify-center bg-gray-800/70"
      onClick={(e) => e.target === e.currentTarget && onCancel?.()}
    >
      {isLoading ? (
        <LoadingSpinner />
      ) : (
        <div className="hide-scrollbar relative inline-block w-full max-w-md overflow-auto rounded-lg bg-gray-800 px-4 pb-4 pt-4 text-left align-bottom shadow-xl ring-1 ring-gray-700">
          {backdropPath && (
            <div className="absolute left-0 right-0 top-0 z-0 h-64 max-h-full w-full overflow-hidden rounded-t-lg">
              <CachedImage
                type="tmdb"
                alt=""
                src={`https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${backdropPath}`}
                style={{ width: '100%', height: '100%', objectFit: 'cover' }}
                fill
                priority
              />
              <div
                className="absolute inset-0"
                style={{
                  backgroundImage:
                    'linear-gradient(180deg, rgba(31, 41, 55, 0.75) 0%, rgba(31, 41, 55, 1) 100%)',
                }}
              />
            </div>
          )}
          <div className="relative flex flex-col space-y-1 pt-0.5">
            <span className="text-2xl font-bold leading-6 text-white">
              {intl.formatMessage(
                type === 'movie' ? messages.requestmovietitle : messages.requesttvtitle
              )}
            </span>
            {title && (
              <span className="truncate text-lg font-semibold leading-6 text-gray-200">
                {title}
              </span>
            )}
          </div>

          {hasAutoApprove && (
            <div className="relative mt-4">
              <Alert title={intl.formatMessage(messages.requestadmin)} type="info" />
            </div>
          )}

          {type === 'tv' && tv && (
            <div className="relative mt-4 text-sm leading-5 text-gray-300">
              <p className="mb-2">{intl.formatMessage(messages.selectseasonshint)}</p>
              <div className="max-h-48 space-y-1 overflow-y-auto">
                {tv.seasons
                  .filter((s) => s.seasonNumber > 0)
                  .map((s) => (
                    <label
                      key={s.seasonNumber}
                      className="flex items-center space-x-2 text-sm text-gray-200"
                    >
                      <input
                        type="checkbox"
                        checked={selectedSeasons.includes(s.seasonNumber)}
                        onChange={(e) =>
                          setSelectedSeasons((prev) =>
                            e.target.checked
                              ? [...prev, s.seasonNumber]
                              : prev.filter((n) => n !== s.seasonNumber)
                          )
                        }
                      />
                      <span>{s.name}</span>
                    </label>
                  ))}
              </div>
              {tv.metadataSource === 'tvdb' && <TvdbAttribution />}
            </div>
          )}

          <div className="relative mt-5 flex flex-row-reverse justify-center sm:mt-4 sm:justify-start">
            <Button
              buttonType="primary"
              className="ml-3"
              disabled={isSubmitting || (type === 'tv' && selectedSeasons.length === 0)}
              onClick={submit}
            >
              {isSubmitting
                ? intl.formatMessage(globalMessages.requesting)
                : intl.formatMessage(globalMessages.request)}
            </Button>
            <Button buttonType="default" onClick={() => onCancel?.()}>
              {intl.formatMessage(globalMessages.cancel)}
            </Button>
          </div>
        </div>
      )}
    </div>
  );
};

export default RequestModal;
