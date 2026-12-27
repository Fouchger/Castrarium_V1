import SettingsGrabber from '@app/components/Settings/SettingsGrabber';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const GrabberSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SettingsGrabber />;
};

export default GrabberSettingsPage;
