import Header from '@app/components/Common/Header';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { BookmarkIcon as BookmarkOutlineIcon } from '@heroicons/react/24/outline';
import { BookmarkIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

// Groups the library's own movies by their TMDB collection, showing each
// collection's poster plus how many of its other member movies aren't in
// the library yet (internal/httpapi.handleListCollections does the
// grouping from each movie's own TMDB details — nothing new is stored).
const messages = defineMessages('components.MovieCollections', {
  collections: 'Collections',
  empty: "None of the library's movies belong to a TMDB collection yet.",
  owned: '{owned} / {total} owned',
  complete: 'Complete',
  monitored: 'Monitored',
  unmonitored: 'Unmonitored',
});

interface Collection {
  id: number;
  name: string;
  posterPath?: string;
  totalParts: number;
  ownedParts: number;
  missingParts: number;
  monitored: boolean;
}

const posterUrl = (path?: string) =>
  path
    ? `https://image.tmdb.org/t/p/w300_and_h450_face${path}`
    : '/images/castrarium_poster_not_found.png';

const MovieCollections = () => {
  const intl = useIntl();
  const { hasPermission } = useUser();
  const { data: collections, mutate } = useSWR<Collection[]>(
    '/api/v1/collections'
  );

  const toggle = async (c: Collection) => {
    await axios.put(`/api/v1/collections/${c.id}/monitor`, {
      monitored: !c.monitored,
    });
    mutate();
  };
  const title = intl.formatMessage(messages.collections);

  return (
    <>
      <PageTitle title={title} />
      <Header>{title}</Header>
      <div className="mt-4">
        {!collections ? (
          <LoadingSpinner />
        ) : collections.length === 0 ? (
          <p className="text-gray-600 dark:text-gray-400">{intl.formatMessage(messages.empty)}</p>
        ) : (
          <div className="grid grid-cols-2 gap-4 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-6">
            {collections.map((c) => (
              <div key={c.id} className="overflow-hidden rounded-lg bg-gray-100 dark:bg-gray-800">
                {/* eslint-disable-next-line @next/next/no-img-element */}
                <img src={posterUrl(c.posterPath)} alt={c.name} className="w-full" />
                <div className="p-2">
                  <div className="flex items-center gap-1 text-sm text-gray-900 dark:text-white">
                    <button
                      type="button"
                      title={intl.formatMessage(
                        c.monitored ? messages.monitored : messages.unmonitored
                      )}
                      aria-pressed={c.monitored}
                      onClick={() => toggle(c)}
                      hidden={!hasPermission(Permission.ADMIN)}
                    >
                      {c.monitored ? (
                        <BookmarkIcon className="h-4 w-4" />
                      ) : (
                        <BookmarkOutlineIcon className="h-4 w-4" />
                      )}
                    </button>
                    <span className="truncate">{c.name}</span>
                  </div>
                  <div className="text-xs text-gray-600 dark:text-gray-400">
                    {c.missingParts === 0
                      ? intl.formatMessage(messages.complete)
                      : intl.formatMessage(messages.owned, {
                          owned: c.ownedParts,
                          total: c.totalParts,
                        })}
                  </div>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>
    </>
  );
};

export default MovieCollections;
