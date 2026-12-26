import IndexersStats from '@app/components/Indexers/Stats';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const IndexersStatsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <IndexersStats />;
};

export default IndexersStatsPage;
