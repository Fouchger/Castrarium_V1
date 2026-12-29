import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.TvdbAttribution', {
  metadataprovided:
    'Metadata provided by TheTVDB. Please consider adding missing information or subscribing.',
});

// TheTVDB requires this, with a direct link, wherever its metadata is shown
// (https://www.thetvdb.com/api-information). It must not be made optional.
const TvdbAttribution = () => {
  const intl = useIntl();

  return (
    <a
      href="https://thetvdb.com"
      target="_blank"
      rel="noreferrer"
      className="mt-4 flex items-center space-x-3 rounded-md border border-gray-700 bg-gray-800 px-4 py-3 text-sm text-gray-300 hover:text-white"
    >
      <img
        src="/service_tvdb.svg"
        alt="TheTVDB"
        className="h-6 w-auto flex-shrink-0"
      />
      <span>{intl.formatMessage(messages.metadataprovided)}</span>
    </a>
  );
};

export default TvdbAttribution;
