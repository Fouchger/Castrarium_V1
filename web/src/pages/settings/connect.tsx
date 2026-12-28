import SettingsConnect from '@app/components/Settings/SettingsConnect';
import SettingsLayout from '@app/components/Settings/SettingsLayout';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const ConnectSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return (
    <SettingsLayout>
      <SettingsConnect />
    </SettingsLayout>
  );
};

export default ConnectSettingsPage;
