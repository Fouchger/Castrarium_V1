import PageTitle from '@app/components/Common/PageTitle';
import defineMessages from '@app/utils/defineMessages';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers.IndexersLayout', {
  indexers: 'Indexers',
});

// Indexers/Stats/Search/History live in the sidebar's collapsible Indexers
// group (web/src/components/Layout/Sidebar). Each page starts with its own
// Prowlarr-style toolbar, so there is no margin above the content.
const IndexersLayout = ({
  title,
  children,
}: {
  title?: string;
  children: React.ReactNode;
}) => {
  const intl = useIntl();

  return (
    <>
      <PageTitle title={title ?? intl.formatMessage(messages.indexers)} />
      <div className="text-gray-900 dark:text-white">{children}</div>
    </>
  );
};

export default IndexersLayout;
