// Ported from Radarr's Organize/OrganizePreviewModalContent.tsx and
// OrganizePreviewRow.tsx. See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import { useT } from '@app/components/MovieLibrary/Dialogs';
import messages from '@app/components/MovieLibrary/messages';
import type { Movie } from '@app/components/MovieLibrary/types';
import { Dialog } from '@app/components/SeriesLibrary/Dialogs';
import { MinusIcon, PlusIcon } from '@heroicons/react/24/solid';
import { useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

interface Preview {
  movieFileId: number;
  existingPath: string;
  newPath: string;
}

// The app's naming pattern, which is not configurable.
const namingPattern = '{Movie Title} ({Release Year})';

export const PreviewRenameDialog = ({
  movie,
  onClose,
  onOrganize,
}: {
  movie: Movie;
  onClose: () => void;
  onOrganize: (files: number[]) => void;
}) => {
  const t = useT();
  const intl = useIntl();
  const { data, error } = useSWR<Preview[]>(
    `/api/v1/movies/rename?ids=${movie.id}`,
    { revalidateOnFocus: false, shouldRetryOnError: false }
  );
  // Every file is selected until it is unticked.
  const [unselected, setUnselected] = useState<number[]>([]);
  const all = useRef<HTMLInputElement>(null);
  const selected = (data ?? [])
    .map((r) => r.movieFileId)
    .filter((id) => !unselected.includes(id));
  const allSelected = selected.length === data?.length;
  useEffect(() => {
    if (all.current) {
      all.current.indeterminate = !allSelected && selected.length > 0;
    }
  });
  const code = (text: string) => <code className="break-all">{text}</code>;

  return (
    <Dialog
      title={t('organizeheader')}
      onCancel={onClose}
      cancelText={t('cancel')}
      okText={t('organize')}
      okDisabled={!selected.length}
      loading={!data && !error}
      onOk={() => onOrganize(selected)}
    >
      {error ? (
        <p className="text-red-500">{t('organizeloaderror')}</p>
      ) : data && !data.length ? (
        <p>{t('renamenothing')}</p>
      ) : (
        <>
          <div className="mb-3 rounded-md border border-indigo-500 p-3">
            <p>
              {intl.formatMessage(messages.organizerelative, {
                path: code(movie.path),
              })}
            </p>
            <p>
              {intl.formatMessage(messages.organizepattern, {
                pattern: code(
                  (movie.version ?? 1) > 1
                    ? `${namingPattern} (Version ${movie.version})`
                    : namingPattern
                ),
              })}
            </p>
          </div>
          <ul className="max-h-80 overflow-y-auto font-mono text-xs">
            {data?.map((r) => (
              <li
                key={r.movieFileId}
                className="flex items-start gap-3 border-b border-gray-200 py-2 dark:border-gray-700"
              >
                <input
                  type="checkbox"
                  aria-label={r.existingPath}
                  checked={!unselected.includes(r.movieFileId)}
                  onChange={(e) =>
                    setUnselected(
                      e.target.checked
                        ? unselected.filter((id) => id !== r.movieFileId)
                        : [...unselected, r.movieFileId]
                    )
                  }
                />
                <div className="break-all">
                  <div>
                    <MinusIcon className="mr-1 inline h-3 w-3 text-red-500" />
                    {r.existingPath}
                  </div>
                  <div>
                    <PlusIcon className="mr-1 inline h-3 w-3 text-green-500" />
                    {r.newPath}
                  </div>
                </div>
              </li>
            ))}
          </ul>
          <label className="mt-3 flex items-center gap-3">
            <input
              ref={all}
              type="checkbox"
              checked={allSelected}
              onChange={(e) =>
                setUnselected(
                  e.target.checked
                    ? []
                    : (data ?? []).map((r) => r.movieFileId)
                )
              }
            />
            {t('selectall')}
          </label>
        </>
      )}
    </Dialog>
  );
};
