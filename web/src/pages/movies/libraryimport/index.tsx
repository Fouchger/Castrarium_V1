import MovieLibraryImport from '@app/components/MovieLibraryImport';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';

const LibraryImportPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  return <MovieLibraryImport />;
};

export default LibraryImportPage;
