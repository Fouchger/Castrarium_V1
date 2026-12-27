import ImportSeries from '@app/components/SeriesLibraryImport/ImportSeries';
import useRouteGuard from '@app/hooks/useRouteGuard';
import { Permission } from '@app/hooks/useUser';
import type { NextPage } from 'next';
import { useRouter } from 'next/router';

// A root folder id, or "all" for the Scan button's every-series-folder view.
const ImportSeriesPage: NextPage = () => {
  useRouteGuard(Permission.ADMIN);
  const { rootFolderId } = useRouter().query;
  return typeof rootFolderId === 'string' ? (
    <ImportSeries key={rootFolderId} rootFolderId={rootFolderId} />
  ) : null;
};

export default ImportSeriesPage;
