import ImportMovies from '@app/components/MovieLibraryImport/ImportMovies';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';
import { useRouter } from 'next/router';

// A root folder id, or "all" for the Scan button's every-movie-folder view.
const ImportMoviesPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  const { rootFolderId } = useRouter().query;
  return typeof rootFolderId === 'string' ? (
    <ImportMovies key={rootFolderId} rootFolderId={rootFolderId} />
  ) : null;
};

export default ImportMoviesPage;
