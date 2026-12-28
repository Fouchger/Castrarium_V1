import SettingsLayout from '@app/components/Settings/SettingsLayout';
import SettingsProfiles from '@app/components/Settings/SettingsProfiles';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const ProfilesSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return (
    <SettingsLayout>
      <SettingsProfiles />
    </SettingsLayout>
  );
};

export default ProfilesSettingsPage;
