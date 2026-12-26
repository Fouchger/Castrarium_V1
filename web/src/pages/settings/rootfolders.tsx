import SettingsFolders from '@app/components/Settings/SettingsFolders';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const FoldersSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsFolders />;
};

export default FoldersSettingsPage;
