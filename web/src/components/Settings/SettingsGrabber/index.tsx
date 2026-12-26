import DownloaderControls from '@app/components/DownloaderControls';
import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Settings.SettingsGrabber', {
  grabber: 'Grabber',
  grabberSettings: 'Grabber Settings',
  grabberSettingsDescription:
    'Combines real-time IRC instant-grab, cross-seeding and share-limit management into one module, auto-wired to every indexer already configured under Settings > Indexers \u2014 no separate setup per tool.',
});

const SettingsGrabber = () => {
  const intl = useIntl();

  return (
    <>
      <PageTitle title={[intl.formatMessage(messages.grabber), intl.formatMessage(messages.grabberSettings)]} />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.grabberSettings)}</h3>
        <p className="description">{intl.formatMessage(messages.grabberSettingsDescription)}</p>
      </div>
      <div className="space-y-6">
        <DownloaderControls service="grabber" />
      </div>
    </>
  );
};

export default SettingsGrabber;
