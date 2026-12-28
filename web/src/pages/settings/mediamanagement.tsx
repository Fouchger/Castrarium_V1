import SettingsLayout from '@app/components/Settings/SettingsLayout';
import SettingsMediaManagement from '@app/components/Settings/SettingsMediaManagement';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const MediaManagementSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return (
    <SettingsLayout>
      <SettingsMediaManagement />
    </SettingsLayout>
  );
};

export default MediaManagementSettingsPage;
