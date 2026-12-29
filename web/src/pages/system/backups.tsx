import SystemBackups from '@app/components/System/SystemBackups';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const SystemBackupsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SystemBackups />;
};

export default SystemBackupsPage;
