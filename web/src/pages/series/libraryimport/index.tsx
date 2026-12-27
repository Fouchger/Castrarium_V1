import SeriesLibraryImport from '@app/components/SeriesLibraryImport';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const SeriesLibraryImportPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <SeriesLibraryImport />;
};

export default SeriesLibraryImportPage;
