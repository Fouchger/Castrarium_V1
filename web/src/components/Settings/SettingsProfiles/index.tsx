// Sonarr's Settings > Profiles, kept separately for movies and for series.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import PageTitle from '@app/components/Common/PageTitle';
import { useRouter } from 'next/router';
import { useIntl } from 'react-intl';
import DelayProfiles from './DelayProfiles';
import messages from './messages';
import QualityProfiles from './QualityProfiles';
import ReleaseProfiles from './ReleaseProfiles';
import type { MediaType } from './types';

const SettingsProfiles = () => {
  const intl = useIntl();
  const router = useRouter();
  const type: MediaType = router.query.type === 'series' ? 'series' : 'movie';

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.profiles),
          intl.formatMessage(messages[type === 'movie' ? 'movies' : 'series']),
        ]}
      />
      <div className="mb-6 flex gap-2 border-b border-gray-300 dark:border-gray-700">
        {(['movie', 'series'] as MediaType[]).map((media) => (
          <button
            key={media}
            type="button"
            aria-pressed={type === media}
            onClick={() =>
              router.replace(
                { pathname: router.pathname, query: { type: media } },
                undefined,
                { shallow: true }
              )
            }
            className={`px-4 py-2 text-sm font-medium ${type === media ? 'border-b-2 border-indigo-500 text-indigo-500' : ''}`}
          >
            {intl.formatMessage(
              messages[media === 'movie' ? 'movies' : 'series']
            )}
          </button>
        ))}
      </div>
      {/* Keyed so an open editor never carries over to the other library. */}
      <div key={type}>
        <QualityProfiles type={type} />
        <DelayProfiles type={type} />
        <ReleaseProfiles type={type} />
      </div>
    </>
  );
};

export default SettingsProfiles;
