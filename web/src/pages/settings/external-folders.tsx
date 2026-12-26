import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';
import { useRouter } from 'next/router';
import { useEffect } from 'react';

// External Folders and Root Folders merged into one Settings > Folders
// page (#337) — this route stays so old links/bookmarks still work.
const ExternalFoldersSettingsPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  const router = useRouter();

  useEffect(() => {
    router.replace('/settings/rootfolders');
  }, [router]);

  return <LoadingSpinner />;
};

export default ExternalFoldersSettingsPage;
