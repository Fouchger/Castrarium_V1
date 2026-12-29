// Trimmed the same way as MovieDetails — see its header comment for the
// Rotten Tomatoes/IMDb rating approach. TV has no budget/revenue/
// collection, otherwise every upstream link (genres, networks, crew names
// -> person page, "View Full Crew", keywords -> keyword-filtered discover)
// is wired up here too.
import Spinner from '@app/assets/spinner.svg';
import Badge from '@app/components/Common/Badge';
import Button from '@app/components/Common/Button';
import CachedImage from '@app/components/Common/CachedImage';
import ErrorPage from '@app/components/Common/ErrorPage';
import ExternalLinkBlock from '@app/components/ExternalLinkBlock';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import StatusBadgeMini from '@app/components/Common/StatusBadgeMini';
import MediaSlider from '@app/components/MediaSlider';
import PersonCard from '@app/components/PersonCard';
import RequestModal from '@app/components/RequestModal';
import Slider from '@app/components/Slider';
import Season from '@app/components/TvDetails/Season';
import TvdbAttribution from '@app/components/TvdbAttribution';
import useToasts from '@app/hooks/useToasts';
import { Permission, useUser, UserType } from '@app/hooks/useUser';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import {
  Disclosure,
  DisclosureButton,
  DisclosurePanel,
  Transition,
} from '@headlessui/react';
import {
  ArrowDownTrayIcon,
  ArrowRightCircleIcon,
  ChevronDownIcon,
  FilmIcon,
  MinusCircleIcon,
  StarIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { countries } from 'country-flag-icons';
import { MediaStatus, MediaType } from '@server/constants/media';
import type Media from '@server/entity/Media';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.TvDetails', {
  overview: 'Overview',
  overviewunavailable: 'Overview unavailable.',
  cast: 'Cast',
  recommendations: 'Recommendations',
  similar: 'Similar Series',
  seasons: '{seasonCount, plural, one {# Season} other {# Seasons}}',
  seasonstitle: 'Seasons',
  seasonnumber: 'Season {seasonNumber}',
  episodecount: '{episodeCount, plural, one {# Episode} other {# Episodes}}',
  watchtrailer: 'Watch Trailer',
  status: 'Status',
  firstairdate: 'First Air Date',
  nextairdate: 'Next Air Date',
  originallanguage: 'Original Language',
  productioncountries:
    'Production {countryCount, plural, one {Country} other {Countries}}',
  studio: 'Network',
  streamingproviders: 'Currently Streaming On',
  tmdbuserscore: 'TMDB User Score',
  rtcriticsscore: 'Rotten Tomatoes Tomatometer',
  rtaudiencescore: 'Rotten Tomatoes Audience Score',
  imdbuserscore: 'IMDb User Score ({formattedCount} votes)',
  viewfullcrew: 'View Full Crew',
  addtowatchlist: 'Add To Watchlist',
  removefromwatchlist: 'Remove From Watchlist',
  watchlistSuccess: '<strong>{title}</strong> added to watchlist successfully!',
  watchlistDeleted: '<strong>{title}</strong> removed from watchlist successfully!',
  watchlistError: 'Something went wrong. Please try again.',
});

interface Genre {
  id: number;
  name: string;
}

interface Cast {
  id: number;
  name: string;
  character: string;
  profilePath?: string;
}

interface Crew {
  id: number;
  name: string;
  job: string;
}

interface Keyword {
  id: number;
  name: string;
}

interface ProductionCompany {
  id: number;
  name: string;
  logoPath?: string;
}

interface WatchProvider {
  id: number;
  name: string;
  logoPath?: string;
}

interface RTRating {
  url: string;
  criticsRating: 'Certified Fresh' | 'Fresh' | 'Rotten';
  criticsScore: number;
  audienceRating?: 'Upright' | 'Spilled';
  audienceScore?: number;
}

interface IMDbRating {
  url: string;
  criticsScore: number;
  criticsScoreCount: number;
}

interface RatingResponse {
  rt?: RTRating;
  imdb?: IMDbRating;
}

interface TvDetailsType {
  id: number;
  name: string;
  overview: string;
  tagline?: string;
  status: string;
  posterPath?: string;
  backdropPath?: string;
  firstAirDate?: string;
  originalLanguage: string;
  productionCountries: { iso_3166_1: string; name: string }[];
  voteAverage: number;
  genres: Genre[];
  networks: ProductionCompany[];
  seasons: { seasonNumber: number; episodeCount: number }[];
  metadataSource?: 'tvdb';
  credits: { cast: Cast[]; crew: Crew[] };
  keywords: Keyword[];
  certification?: string;
  trailerKey?: string;
  watchProviders: WatchProvider[];
  imdbId?: string;
  tvdbId?: number;
  nextAirDate?: string;
  mediaInfo?: Media;
  onUserWatchlist?: boolean;
}

// Matches upstream's sortCrewPriority (src/utils/creditHelpers.ts).
const CREW_JOB_PRIORITY = [
  'Director',
  'Creator',
  'Screenplay',
  'Writer',
  'Composer',
  'Editor',
  'Producer',
  'Co-Producer',
  'Executive Producer',
  'Animation',
];

function sortCrewPriority(crew: Crew[]): Crew[] {
  return crew
    .filter((person) => CREW_JOB_PRIORITY.includes(person.job))
    .sort(
      (a, b) =>
        CREW_JOB_PRIORITY.indexOf(a.job) - CREW_JOB_PRIORITY.indexOf(b.job)
    );
}

const TvDetails = () => {
  const intl = useIntl();
  const router = useRouter();
  const { addToast } = useToasts();
  const { hasPermission, user } = useUser();
  const [showRequestModal, setShowRequestModal] = useState(false);
  const [isWatchlistUpdating, setIsWatchlistUpdating] = useState(false);

  const { data: tv, error } = useSWR<TvDetailsType>(
    router.query.tvId ? `/api/v1/tv/${router.query.tvId}` : null
  );
  const { data: ratingData } = useSWR<RatingResponse>(
    router.query.tvId ? `/api/v1/tv/${router.query.tvId}/ratingscombined` : null
  );
  const [toggleWatchlist, setToggleWatchlist] = useState<boolean>(
    !tv?.onUserWatchlist
  );

  // `tv` is still undefined on the first render (before useSWR's data
  // arrives), so the useState initializer above always seeds this from
  // `!undefined`, i.e. "show Add", no matter what onUserWatchlist turns
  // out to be — resync once the real value loads (#292).
  useEffect(() => {
    setToggleWatchlist(!tv?.onUserWatchlist);
  }, [tv?.onUserWatchlist]);

  if (!tv && !error) {
    return <LoadingSpinner />;
  }

  if (!tv) {
    return <ErrorPage statusCode={404} />;
  }

  const onClickWatchlistBtn = async (): Promise<void> => {
    setIsWatchlistUpdating(true);
    try {
      await axios.post('/api/v1/watchlist', {
        tmdbId: tv.id,
        mediaType: MediaType.TV,
        title: tv.name,
      });
      mutate('/api/v1/discover/watchlist');
      addToast(
        <span>
          {intl.formatMessage(messages.watchlistSuccess, {
            title: tv.name,
            strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
          })}
        </span>,
        { appearance: 'success', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(messages.watchlistError), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setIsWatchlistUpdating(false);
      setToggleWatchlist((prevState) => !prevState);
    }
  };

  const onClickDeleteWatchlistBtn = async (): Promise<void> => {
    setIsWatchlistUpdating(true);
    try {
      await axios.delete(`/api/v1/watchlist/${tv.id}?mediaType=${MediaType.TV}`);
      mutate('/api/v1/discover/watchlist');
      addToast(
        <span>
          {intl.formatMessage(messages.watchlistDeleted, {
            title: tv.name,
            strong: (msg: React.ReactNode) => <strong>{msg}</strong>,
          })}
        </span>,
        { appearance: 'info', autoDismiss: true }
      );
    } catch {
      addToast(intl.formatMessage(messages.watchlistError), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setIsWatchlistUpdating(false);
      setToggleWatchlist((prevState) => !prevState);
    }
  };

  const showRequestButton = hasPermission(
    [Permission.REQUEST, Permission.REQUEST_TV],
    { type: 'or' }
  );

  const seasonCount = tv.seasons.filter((s) => s.seasonNumber !== 0).length;
  const sortedCrew = sortCrewPriority(tv.credits.crew ?? []);

  return (
    <div>
      <PageTitle title={tv.name} />
      <RequestModal
        show={showRequestModal}
        type="tv"
        tmdbId={tv.id}
        onCancel={() => setShowRequestModal(false)}
        onComplete={() => setShowRequestModal(false)}
      />
      {tv.backdropPath && (
        <div className="absolute left-0 right-0 top-0 -z-10 h-96">
          <div className="absolute inset-0">
            <CachedImage
              type="tmdb"
              alt=""
              src={`https://image.tmdb.org/t/p/w1920_and_h800_multi_faces${tv.backdropPath}`}
              style={{ width: '100%', height: '100%', objectFit: 'cover' }}
              fill
            />
          </div>
          <div
            className="absolute inset-0"
            style={{
              backgroundImage:
                'linear-gradient(180deg, rgba(17, 24, 39, 0.47) 0%, rgb(17, 24, 39) 100%)',
            }}
          />
        </div>
      )}
      <div className="mt-4 flex flex-col items-center pt-4 lg:flex-row lg:items-start">
        <div className="relative mb-6 mr-0 w-32 flex-shrink-0 overflow-hidden rounded shadow md:mb-0 md:mr-6 md:w-44">
          <CachedImage
            type="tmdb"
            src={
              tv.posterPath
                ? `https://image.tmdb.org/t/p/w600_and_h900_bestv2${tv.posterPath}`
                : '/images/castrarium_poster_not_found_logo_top.png'
            }
            alt=""
            sizes="100vw"
            style={{ width: '100%', height: 'auto' }}
            width={600}
            height={900}
          />
        </div>
        <div className="text-center text-gray-300 lg:text-left">
          <h1 className="text-3xl text-white md:text-4xl">
            {tv.name}{' '}
            {tv.firstAirDate && (
              <span className="text-2xl text-gray-400">
                ({tv.firstAirDate.slice(0, 4)})
              </span>
            )}
          </h1>
          <div className="mt-1 mb-2 flex flex-wrap items-center justify-center gap-2 text-sm lg:justify-start">
            {tv.certification && (
              <span className="rounded-md border border-gray-400 px-1 py-0 text-gray-300">
                {tv.certification}
              </span>
            )}
            {tv.genres.map((g) => (
              <Link
                href={`/discover/tv?genre=${g.id}`}
                key={g.id}
                className="rounded-full bg-gray-700 px-3 py-1 hover:bg-gray-600"
              >
                {g.name}
              </Link>
            ))}
            {seasonCount > 0 && (
              <span>
                {intl.formatMessage(messages.seasons, { seasonCount })}
              </span>
            )}
          </div>
          <div className="mb-4 flex flex-wrap items-center justify-center gap-2 lg:justify-start">
            {tv.mediaInfo && tv.mediaInfo.status !== MediaStatus.UNKNOWN && (
              <StatusBadgeMini status={tv.mediaInfo.status} />
            )}
            {tv.trailerKey && (
              <Button
                as="a"
                href={`https://www.youtube.com/watch?v=${tv.trailerKey}`}
                target="_blank"
                rel="noreferrer"
                buttonType="ghost"
              >
                <FilmIcon />
                <span>{intl.formatMessage(messages.watchtrailer)}</span>
              </Button>
            )}
            {showRequestButton &&
              (!tv.mediaInfo || tv.mediaInfo.status === MediaStatus.UNKNOWN) && (
                <Button buttonType="primary" onClick={() => setShowRequestModal(true)}>
                  <ArrowDownTrayIcon />
                  <span>{intl.formatMessage(globalMessages.request)}</span>
                </Button>
              )}
            {tv.mediaInfo?.status !== MediaStatus.BLOCKLISTED &&
              user?.userType !== UserType.PLEX &&
              (toggleWatchlist ? (
                <Button buttonType="ghost" onClick={onClickWatchlistBtn}>
                  {isWatchlistUpdating ? (
                    <Spinner />
                  ) : (
                    <StarIcon className="text-amber-300" />
                  )}
                  <span>{intl.formatMessage(messages.addtowatchlist)}</span>
                </Button>
              ) : (
                <Button onClick={onClickDeleteWatchlistBtn}>
                  {isWatchlistUpdating ? <Spinner /> : <MinusCircleIcon />}
                  <span>{intl.formatMessage(messages.removefromwatchlist)}</span>
                </Button>
              ))}
          </div>
        </div>
      </div>

      <div className="media-overview">
        <div className="media-overview-left">
          {tv.tagline && <div className="tagline">{tv.tagline}</div>}
          <h2>{intl.formatMessage(messages.overview)}</h2>
          <p>{tv.overview || intl.formatMessage(messages.overviewunavailable)}</p>
          {sortedCrew.length > 0 && (
            <>
              <ul className="media-crew">
                {sortedCrew.slice(0, 6).map((person) => (
                  <li key={`crew-${person.job}-${person.id}`}>
                    <span>{person.job}</span>
                    <Link
                      href={`/person/${person.id}`}
                      className="font-normal text-gray-600 hover:underline dark:text-gray-400"
                    >
                      {person.name}
                    </Link>
                  </li>
                ))}
              </ul>
              <div className="mt-4 flex justify-end">
                <Link
                  href={`/tv/${tv.id}/crew`}
                  className="flex items-center text-gray-600 transition duration-300 hover:text-gray-900 dark:text-gray-400 dark:hover:text-gray-100"
                >
                  <span>{intl.formatMessage(messages.viewfullcrew)}</span>
                  <ArrowRightCircleIcon className="ml-1.5 inline-block h-5 w-5" />
                </Link>
              </div>
            </>
          )}
          {tv.keywords.length > 0 && (
            <div className="mt-6">
              {tv.keywords.map((keyword) => (
                <Link
                  href={`/discover/tv?keywords=${keyword.id}`}
                  key={`keyword-id-${keyword.id}`}
                  className="mb-2 mr-2 inline-flex items-center rounded-full border border-gray-300 px-3 py-1 text-xs text-gray-700 last:mr-0 hover:bg-gray-200 dark:border-gray-600 dark:text-gray-300 dark:hover:bg-gray-700"
                >
                  {keyword.name}
                </Link>
              ))}
            </div>
          )}
          {tv.seasons.filter((s) => s.episodeCount > 0).length > 0 && (
            <>
              <h2 className="py-4">
                {intl.formatMessage(messages.seasonstitle)}
              </h2>
              <div className="flex w-full flex-col space-y-2">
                {tv.seasons
                  .filter((s) => s.episodeCount > 0)
                  .slice()
                  .reverse()
                  .map((season) => (
                    <Disclosure key={`season-disclosure-${season.seasonNumber}`}>
                      {({ open }) => (
                        <>
                          <DisclosureButton
                            className={`mt-2 flex w-full items-center justify-between space-x-2 border-gray-700 bg-gray-800 px-4 py-2 text-gray-200 ${
                              open
                                ? 'rounded-t-md border-l border-r border-t'
                                : 'rounded-md border'
                            }`}
                          >
                            <div className="flex flex-1 items-center space-x-2 text-lg">
                              <span>
                                {season.seasonNumber === 0
                                  ? intl.formatMessage(globalMessages.specials)
                                  : intl.formatMessage(
                                      messages.seasonnumber,
                                      { seasonNumber: season.seasonNumber }
                                    )}
                              </span>
                              <Badge badgeType="dark">
                                {intl.formatMessage(messages.episodecount, {
                                  episodeCount: season.episodeCount,
                                })}
                              </Badge>
                              {(() => {
                                const mSeason = tv.mediaInfo?.seasons?.find(
                                  (s) => s.seasonNumber === season.seasonNumber
                                );
                                const seasonStatus =
                                  mSeason?.status ??
                                  (tv.mediaInfo?.status === MediaStatus.AVAILABLE
                                    ? MediaStatus.AVAILABLE
                                    : undefined);
                                if (
                                  seasonStatus === undefined ||
                                  seasonStatus === MediaStatus.UNKNOWN
                                ) {
                                  return null;
                                }
                                type BadgeType =
                                  | 'default'
                                  | 'primary'
                                  | 'danger'
                                  | 'warning'
                                  | 'success'
                                  | 'dark'
                                  | 'light';
                                const badgeTypeAndText: Record<
                                  number,
                                  [BadgeType, string]
                                > = {
                                  [MediaStatus.PENDING]: [
                                    'warning',
                                    intl.formatMessage(globalMessages.pending),
                                  ],
                                  [MediaStatus.PROCESSING]: [
                                    'primary',
                                    intl.formatMessage(globalMessages.requested),
                                  ],
                                  [MediaStatus.PARTIALLY_AVAILABLE]: [
                                    'success',
                                    intl.formatMessage(
                                      globalMessages.partiallyavailable
                                    ),
                                  ],
                                  [MediaStatus.AVAILABLE]: [
                                    'success',
                                    intl.formatMessage(globalMessages.available),
                                  ],
                                  [MediaStatus.DELETED]: [
                                    'danger',
                                    intl.formatMessage(globalMessages.deleted),
                                  ],
                                };
                                const entry = badgeTypeAndText[seasonStatus];
                                if (!entry) {
                                  return null;
                                }
                                const [badgeType, text] = entry;
                                return (
                                  <>
                                    <div className="hidden md:flex">
                                      <Badge badgeType={badgeType}>{text}</Badge>
                                    </div>
                                    <div className="flex md:hidden">
                                      <StatusBadgeMini status={seasonStatus} />
                                    </div>
                                  </>
                                );
                              })()}
                            </div>
                            <ChevronDownIcon
                              className={`${
                                open ? 'rotate-180' : ''
                              } h-6 w-6 text-gray-500`}
                            />
                          </DisclosureButton>
                          <Transition
                            as="div"
                            show={open}
                            enter="transition-opacity duration-100 ease-out"
                            enterFrom="opacity-0"
                            enterTo="opacity-100"
                            leave="transition-opacity duration-75 ease-out"
                            leaveFrom="opacity-100"
                            leaveTo="opacity-0"
                            style={{ margin: '0px' }}
                          >
                            <DisclosurePanel className="w-full rounded-b-md border-b border-l border-r border-gray-700 px-4 pb-2">
                              <Season
                                attributed={tv.metadataSource === 'tvdb'}
                                tvId={tv.id}
                                seasonNumber={season.seasonNumber}
                              />
                            </DisclosurePanel>
                          </Transition>
                        </>
                      )}
                    </Disclosure>
                  ))}
              </div>
            </>
          )}
          {tv.metadataSource === 'tvdb' && <TvdbAttribution />}
        </div>
        <div className="media-overview-right">
          <div className="media-facts">
            {(!!tv.voteAverage || ratingData?.rt || ratingData?.imdb) && (
              <div className="media-ratings">
                {ratingData?.rt &&
                  typeof ratingData.rt.criticsScore === 'number' && (
                    <a
                      href={ratingData.rt.url}
                      target="_blank"
                      rel="noreferrer"
                      className="media-rating"
                      title={intl.formatMessage(messages.rtcriticsscore)}
                    >
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={
                          ratingData.rt.criticsRating === 'Rotten'
                            ? '/rt_rotten.svg'
                            : '/rt_fresh.svg'
                        }
                        alt="Rotten Tomatoes"
                        className="w-6"
                      />
                      <span>{ratingData.rt.criticsScore}%</span>
                    </a>
                  )}
                {ratingData?.rt?.audienceRating &&
                  !!ratingData.rt.audienceScore && (
                    <a
                      href={ratingData.rt.url}
                      target="_blank"
                      rel="noreferrer"
                      className="media-rating"
                      title={intl.formatMessage(messages.rtaudiencescore)}
                    >
                      {/* eslint-disable-next-line @next/next/no-img-element */}
                      <img
                        src={
                          ratingData.rt.audienceRating === 'Spilled'
                            ? '/rt_aud_rotten.svg'
                            : '/rt_aud_fresh.svg'
                        }
                        alt="Rotten Tomatoes Audience"
                        className="w-6"
                      />
                      <span>{ratingData.rt.audienceScore}%</span>
                    </a>
                  )}
                {ratingData?.imdb && (
                  <a
                    href={ratingData.imdb.url}
                    target="_blank"
                    rel="noreferrer"
                    className="media-rating"
                    title={intl.formatMessage(messages.imdbuserscore, {
                      formattedCount: intl.formatNumber(
                        ratingData.imdb.criticsScoreCount,
                        {
                          notation: 'compact',
                          compactDisplay: 'short',
                          maximumFractionDigits: 1,
                        }
                      ),
                    })}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img
                      src="/imdb_logo.svg"
                      alt="IMDb"
                      className="mr-1 w-6"
                    />
                    <span>{ratingData.imdb.criticsScore}</span>
                  </a>
                )}
                {!!tv.voteAverage && (
                  <a
                    href={`https://www.themoviedb.org/tv/${tv.id}`}
                    target="_blank"
                    rel="noreferrer"
                    className="media-rating"
                    title={intl.formatMessage(messages.tmdbuserscore)}
                  >
                    {/* eslint-disable-next-line @next/next/no-img-element */}
                    <img src="/tmdb_logo.svg" alt="TMDB" className="mr-1 w-6" />
                    <span>{Math.round(tv.voteAverage * 10)}%</span>
                  </a>
                )}
              </div>
            )}
            <div className="media-fact">
              <span>{intl.formatMessage(messages.status)}</span>
              <span className="media-fact-value">{tv.status}</span>
            </div>
            {tv.firstAirDate && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.firstairdate)}</span>
                <span className="media-fact-value">
                  {intl.formatDate(tv.firstAirDate, {
                    year: 'numeric',
                    month: 'long',
                    day: 'numeric',
                    timeZone: 'UTC',
                  })}
                </span>
              </div>
            )}
            {tv.nextAirDate && tv.nextAirDate !== tv.firstAirDate && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.nextairdate)}</span>
                <span className="media-fact-value">
                  {intl.formatDate(tv.nextAirDate, {
                    year: 'numeric',
                    month: 'long',
                    day: 'numeric',
                    timeZone: 'UTC',
                  })}
                </span>
              </div>
            )}
            {tv.originalLanguage && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.originallanguage)}</span>
                <span className="media-fact-value">
                  {intl.formatDisplayName(tv.originalLanguage, {
                    type: 'language',
                    fallback: 'none',
                  }) ?? tv.originalLanguage}
                </span>
              </div>
            )}
            {tv.productionCountries.length > 0 && (
              <div className="media-fact">
                <span>
                  {intl.formatMessage(messages.productioncountries, {
                    countryCount: tv.productionCountries.length,
                  })}
                </span>
                <span className="media-fact-value">
                  {tv.productionCountries.map((c) => (
                    <span
                      className="flex items-center justify-end"
                      key={`prodcountry-${c.iso_3166_1}`}
                    >
                      {countries.includes(c.iso_3166_1) && (
                        <span
                          className={`mr-1.5 text-xs leading-5 flag:${c.iso_3166_1}`}
                        />
                      )}
                      <span>
                        {intl.formatDisplayName(c.iso_3166_1, {
                          type: 'region',
                          fallback: 'none',
                        }) ?? c.name}
                      </span>
                    </span>
                  ))}
                </span>
              </div>
            )}
            {tv.networks.length > 0 && (
              <div className="media-fact">
                <span>{intl.formatMessage(messages.studio)}</span>
                <span className="media-fact-value">
                  {tv.networks.map((s) => (
                    <Link
                      href={`/discover/tv/network/${s.id}`}
                      className="block hover:underline"
                      key={`network-${s.id}`}
                    >
                      {s.name}
                    </Link>
                  ))}
                </span>
              </div>
            )}
            {tv.watchProviders.length > 0 && (
              <div className="media-fact flex-col gap-1">
                <span>{intl.formatMessage(messages.streamingproviders)}</span>
                <span className="media-fact-value flex flex-row flex-wrap gap-5">
                  {tv.watchProviders.map((p) => (
                    <span
                      className="opacity-50 transition duration-300 hover:opacity-100"
                      key={`provider-${p.id}`}
                      title={p.name}
                    >
                      <CachedImage
                        type="tmdb"
                        src={`https://image.tmdb.org/t/p/w45${p.logoPath}`}
                        alt={p.name}
                        width={32}
                        height={32}
                        className="rounded-md"
                      />
                    </span>
                  ))}
                </span>
              </div>
            )}
            <div className="media-fact">
              <ExternalLinkBlock
                mediaType="tv"
                tmdbId={tv.id}
                tvdbId={tv.tvdbId}
                imdbId={tv.imdbId}
                rtUrl={ratingData?.rt?.url}
              />
            </div>
          </div>
        </div>
      </div>

      {tv.credits.cast.length > 0 && (
        <>
          <div className="slider-header">
            <Link href={`/tv/${tv.id}/cast`} className="slider-title">
              <span>{intl.formatMessage(messages.cast)}</span>
              <ArrowRightCircleIcon />
            </Link>
          </div>
          <Slider
            sliderKey="cast"
            isLoading={false}
            items={tv.credits.cast.slice(0, 20).map((person) => (
              <PersonCard
                key={`cast-${person.id}`}
                personId={person.id}
                name={person.name}
                subName={person.character}
                profilePath={person.profilePath}
              />
            ))}
          />
        </>
      )}

      <MediaSlider
        sliderKey="tv-recommendations"
        title={intl.formatMessage(messages.recommendations)}
        url={`/api/v1/tv/${tv.id}/recommendations`}
        linkUrl={`/tv/${tv.id}/recommendations`}
        hideWhenEmpty
      />
      <MediaSlider
        sliderKey="tv-similar"
        title={intl.formatMessage(messages.similar)}
        url={`/api/v1/tv/${tv.id}/similar`}
        linkUrl={`/tv/${tv.id}/similar`}
        hideWhenEmpty
      />
    </div>
  );
};

export default TvDetails;
