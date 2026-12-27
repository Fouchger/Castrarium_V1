import IndexerProxies from '@app/components/Indexers/Proxies';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const IndexerProxiesPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <IndexerProxies />;
};

export default IndexerProxiesPage;
