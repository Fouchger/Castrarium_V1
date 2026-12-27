// Ported from Radarr's ImportMovie (GPL-3.0),
// https://github.com/Radarr/Radarr:
// frontend/src/AddMovie/ImportMovie/Import/ and
// frontend/src/Store/Actions/importMovieActions.js.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import SelectMovie from '@app/components/MovieLibraryImport/SelectMovie';
import type {
  ImportFolder,
  ImportOptions,
  LookupResult,
} from '@app/components/MovieLibraryImport/types';
import useToasts from '@app/hooks/useToasts';
import defineMessages from '@app/utils/defineMessages';
import { ArrowPathIcon, InformationCircleIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useCallback, useEffect, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';

const messages = defineMessages('components.MovieLibraryImport.ImportMovies', {
  importmovies: 'Import Movies',
  folder: 'Folder',
  movie: 'Movie',
  monitor: 'Monitor',
  minimumavailability: 'Minimum Availability',
  minimumavailabilityhelp:
    'Announced: considered available as soon as added. In Cinemas: available once in cinemas. Released: available once the physical or web release is out.',
  qualityprofile: 'Quality Profile',
  movieonly: 'Movie Only',
  movieandcollection: 'Movie and Collection',
  none: 'None',
  announced: 'Announced',
  incinemas: 'In Cinemas',
  released: 'Released',
  mixed: 'Mixed',
  selectall: 'Select all',
  import: 'Import {count} {count, plural, one {Movie} other {Movies}}',
  cancelprocessing: 'Cancel Processing',
  startprocessing: 'Start Processing',
  processingfolders: 'Processing Folders',
  allimported: 'All movies in {path} have been imported',
  importfailed: '{folder}: {error}',
  imported: '{count} {count, plural, one {movie} other {movies}} imported.',
  loaderror: 'Unable to load root folders',
  importerror: 'Unable to import the selected movies.',
});

interface Row extends ImportOptions {
  key: string;
  rootFolderId: number;
  label: string;
  folderName: string;
  relativePath: string;
  results: LookupResult[];
  selected?: LookupResult;
  isFetching: boolean;
  isPopulated: boolean;
  hasError: boolean;
  isChecked: boolean;
}

const selectClass =
  'h-9 w-full rounded border border-gray-300 bg-white py-0 pl-4 text-sm dark:border-gray-600 dark:bg-gray-800 disabled:opacity-60';

const gridClass =
  'grid min-w-[1100px] grid-cols-[2.5rem_minmax(200px,1fr)_minmax(300px,400px)_minmax(185px,200px)_minmax(170px,250px)_minmax(170px,250px)] items-center gap-x-4';

const OptionSelects = ({
  value,
  isMixed,
  disabled,
  profiles,
  labelled,
  onChange,
}: {
  value: ImportOptions;
  isMixed?: Partial<Record<keyof ImportOptions, boolean>>;
  disabled?: boolean;
  profiles: { id: number; name: string }[];
  labelled?: boolean;
  onChange: (change: Partial<ImportOptions>) => void;
}) => {
  const intl = useIntl();
  const select = (
    name: keyof ImportOptions,
    label: string,
    options: [string | number, string][]
  ) => {
    const element = (
      <select
        aria-label={label}
        className={selectClass}
        disabled={disabled}
        value={isMixed?.[name] ? 'mixed' : value[name]}
        onChange={(e) =>
          onChange({
            [name]:
              name === 'qualityProfileId'
                ? Number(e.target.value)
                : e.target.value,
          })
        }
      >
        {isMixed?.[name] && (
          <option value="mixed" disabled>
            {intl.formatMessage(messages.mixed)}
          </option>
        )}
        {options.map(([id, text]) => (
          <option key={id} value={id}>
            {text}
          </option>
        ))}
      </select>
    );
    return labelled ? (
      <label className="w-44">
        <span className="mb-2 block font-bold">{label}</span>
        {element}
      </label>
    ) : (
      element
    );
  };

  return (
    <>
      {select('monitor', intl.formatMessage(messages.monitor), [
        ['movieOnly', intl.formatMessage(messages.movieonly)],
        ['movieAndCollection', intl.formatMessage(messages.movieandcollection)],
        ['none', intl.formatMessage(messages.none)],
      ])}
      {select(
        'minimumAvailability',
        intl.formatMessage(messages.minimumavailability),
        [
          ['announced', intl.formatMessage(messages.announced)],
          ['inCinemas', intl.formatMessage(messages.incinemas)],
          ['released', intl.formatMessage(messages.released)],
        ]
      )}
      {select(
        'qualityProfileId',
        intl.formatMessage(messages.qualityprofile),
        profiles.map((p) => [p.id, p.name])
      )}
    </>
  );
};

const ImportMovies = ({ rootFolderId }: { rootFolderId: string }) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data: folders, error } = useSWR<ImportFolder[]>(
    '/api/v1/libraryimport/folders',
    { revalidateOnFocus: false }
  );
  const { data: profiles } =
    useSWR<{ id: number; name: string }[]>('/api/v1/qualityprofile');

  const [rows, setRows] = useState<Row[]>();
  const [defaults, setDefaults] = useState<ImportOptions>();
  const [isLookingUp, setIsLookingUp] = useState(false);
  const [isImporting, setIsImporting] = useState(false);

  // Lookups run one at a time, in folder order; a manual search jumps the
  // queue.
  const queue = useRef<{ key: string; term: string }[]>([]);
  const isRunning = useRef(false);
  const isMounted = useRef(true);

  const updateRow = useCallback((key: string, change: Partial<Row>) => {
    setRows((prev) =>
      prev?.map((row) => (row.key === key ? { ...row, ...change } : row))
    );
  }, []);

  const processQueue = useCallback(async () => {
    if (isRunning.current) return;
    isRunning.current = true;
    setIsLookingUp(true);
    let next;
    while (isMounted.current && (next = queue.current.shift())) {
      const { key, term } = next;
      updateRow(key, { isFetching: true, hasError: false });
      try {
        const results = (
          await axios.get<LookupResult[]>('/api/v1/libraryimport/lookup', {
            params: { term },
          })
        ).data;
        setRows((prev) =>
          prev?.map((row) => {
            if (row.key !== key) return row;
            const selected = row.selected ?? results[0];
            return {
              ...row,
              results,
              selected,
              isFetching: false,
              isPopulated: true,
              isChecked: !!selected && !selected.isExisting,
            };
          })
        );
      } catch {
        updateRow(key, { isFetching: false, hasError: true });
      }
    }
    isRunning.current = false;
    setIsLookingUp(false);
  }, [updateRow]);

  useEffect(() => {
    isMounted.current = true;
    return () => {
      isMounted.current = false;
      queue.current = [];
    };
  }, []);

  const roots = folders?.filter(
    (f) => rootFolderId === 'all' || String(f.id) === rootFolderId
  );

  useEffect(() => {
    if (rows || !roots || !profiles?.length) return;
    const options: ImportOptions = {
      monitor: 'movieOnly',
      minimumAvailability: 'released',
      qualityProfileId: profiles[0].id,
    };
    const next: Row[] = roots.flatMap((root) =>
      root.unmappedFolders.map((folder) => ({
        ...options,
        key: folder.path,
        rootFolderId: root.id,
        // Name the root too when Scan lists more than one folder.
        label: roots.length > 1 ? folder.path : folder.relativePath,
        folderName: folder.name,
        relativePath: folder.relativePath,
        results: [],
        isFetching: false,
        isPopulated: false,
        hasError: false,
        isChecked: false,
      }))
    );
    setDefaults(options);
    setRows(next);
    queue.current = next.map((row) => ({
      key: row.key,
      term: row.folderName,
    }));
    processQueue();
  }, [rows, roots, profiles, processQueue]);

  const search = (row: Row, term: string) => {
    queue.current = queue.current.filter((item) => item.key !== row.key);
    queue.current.unshift({ key: row.key, term });
    updateRow(row.key, { selected: undefined, isChecked: false });
    processQueue();
  };

  const startProcessing = () => {
    queue.current = (rows ?? [])
      .filter((row) => !row.isPopulated)
      .map((row) => ({ key: row.key, term: row.folderName }));
    processQueue();
  };

  const isExisting = (row: Row) => !!row.selected?.isExisting;
  const canCheck = (row: Row) => !!row.selected && !isExisting(row);
  const checked = (rows ?? []).filter((row) => row.isChecked && canCheck(row));
  const checkable = (rows ?? []).filter(canCheck);

  const changeSelected = (change: Partial<ImportOptions>) => {
    setDefaults((prev) => prev && { ...prev, ...change });
    setRows((prev) =>
      prev?.map((row) => (row.isChecked ? { ...row, ...change } : row))
    );
  };

  const runImport = async () => {
    // The same movie is only added once.
    const seen = new Set<number>();
    const sent = checked.filter((row) => {
      const id = row.selected!.tmdbId;
      if (seen.has(id)) return false;
      seen.add(id);
      return true;
    });
    setIsImporting(true);
    try {
      const { data } = await axios.post<
        {
          rootFolderId: number;
          relativePath: string;
          imported: boolean;
          error?: string;
        }[]
      >('/api/v1/libraryimport', {
        items: sent.map((row) => ({
          rootFolderId: row.rootFolderId,
          relativePath: row.relativePath,
          tmdbId: row.selected!.tmdbId,
          qualityProfileId: row.qualityProfileId,
          monitored: row.monitor !== 'none',
          monitorCollection: row.monitor === 'movieAndCollection',
          minimumAvailability: row.minimumAvailability,
        })),
      });
      const done = new Set<string>();
      data.forEach((result, i) => {
        if (result.imported) {
          done.add(sent[i].key);
        } else {
          addToast(
            intl.formatMessage(messages.importfailed, {
              folder: result.relativePath,
              error: result.error,
            }),
            { appearance: 'error', autoDismiss: true }
          );
        }
      });
      if (done.size > 0) {
        addToast(
          intl.formatMessage(messages.imported, { count: done.size }),
          { appearance: 'success', autoDismiss: true }
        );
      }
      setRows((prev) => prev?.filter((row) => !done.has(row.key)));
    } catch {
      addToast(intl.formatMessage(messages.importerror), {
        appearance: 'error',
        autoDismiss: true,
      });
    } finally {
      setIsImporting(false);
    }
  };

  const title = intl.formatMessage(messages.importmovies);

  if (error) {
    return (
      <p className="mt-6 text-red-500">
        {intl.formatMessage(messages.loaderror)}
      </p>
    );
  }
  if (!rows || !defaults || !profiles) {
    return <LoadingSpinner />;
  }
  if (rows.length === 0) {
    return (
      <p className="mt-6 rounded border border-blue-400 p-4 text-gray-700 dark:text-gray-300">
        {intl.formatMessage(messages.allimported, {
          path: roots?.map((r) => r.path).join(', '),
        })}
      </p>
    );
  }

  const isMixed = {
    monitor: checked.some((r) => r.monitor !== defaults.monitor),
    minimumAvailability: checked.some(
      (r) => r.minimumAvailability !== defaults.minimumAvailability
    ),
    qualityProfileId: checked.some(
      (r) => r.qualityProfileId !== defaults.qualityProfileId
    ),
  };
  const buttonClass =
    'h-9 rounded px-4 text-sm text-white disabled:cursor-default disabled:opacity-60';

  return (
    <>
      <PageTitle title={title} />
      <div className="flex min-h-[calc(100vh-6rem)] flex-col">
      <div className="mt-4 flex-1 overflow-x-auto pb-48 text-sm text-gray-700 dark:text-gray-300">
        <div
          className={`${gridClass} border-b border-gray-300 py-3 font-bold dark:border-gray-700`}
        >
          <input
            type="checkbox"
            className="ml-2"
            aria-label={intl.formatMessage(messages.selectall)}
            checked={
              checkable.length > 0 && checkable.every((r) => r.isChecked)
            }
            onChange={(e) =>
              setRows((prev) =>
                prev?.map((row) => ({
                  ...row,
                  isChecked: e.target.checked && canCheck(row),
                }))
              )
            }
          />
          <span>{intl.formatMessage(messages.folder)}</span>
          <span>{intl.formatMessage(messages.movie)}</span>
          <span>{intl.formatMessage(messages.monitor)}</span>
          <span className="flex items-center gap-2">
            {intl.formatMessage(messages.minimumavailability)}
            <span
              title={intl.formatMessage(messages.minimumavailabilityhelp)}
            >
              <InformationCircleIcon className="h-4 w-4" />
            </span>
          </span>
          <span>{intl.formatMessage(messages.qualityprofile)}</span>
        </div>

        {rows.map((row) => (
          <div
            key={row.key}
            className={`${gridClass} h-[52px] border-b border-gray-200 hover:bg-gray-500/10 dark:border-gray-800`}
          >
            <input
              type="checkbox"
              className="ml-2 disabled:opacity-40"
              aria-label={row.label}
              checked={row.isChecked && canCheck(row)}
              disabled={!canCheck(row)}
              onChange={(e) =>
                updateRow(row.key, { isChecked: e.target.checked })
              }
            />
            <span className="truncate" title={row.label}>
              {row.label}
            </span>
            <SelectMovie
              initialTerm={row.folderName}
              selected={row.selected}
              results={row.results}
              isExisting={isExisting(row)}
              isFetching={row.isFetching}
              isPopulated={row.isPopulated}
              hasError={row.hasError}
              onSearch={(term) => search(row, term)}
              onSelect={(movie) =>
                updateRow(row.key, {
                  selected: movie,
                  isPopulated: true,
                  isChecked: !movie.isExisting,
                })
              }
            />
            <OptionSelects
              value={row}
              profiles={profiles}
              onChange={(change) => updateRow(row.key, change)}
            />
          </div>
        ))}
      </div>

      <div className="sticky bottom-0 z-30 flex flex-wrap items-end gap-5 border-t border-gray-300 bg-gray-100 p-4 text-sm text-gray-700 dark:border-gray-700 dark:bg-gray-900 dark:text-gray-300">
        <OptionSelects
          labelled
          value={defaults}
          isMixed={isMixed}
          disabled={checked.length === 0}
          profiles={profiles}
          onChange={changeSelected}
        />
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            className={`${buttonClass} bg-[#5d9cec]`}
            disabled={checked.length === 0 || isLookingUp || isImporting}
            onClick={runImport}
          >
            {intl.formatMessage(messages.import, { count: checked.length })}
          </button>
          {isLookingUp ? (
            <>
              <button
                type="button"
                className={`${buttonClass} bg-[#ff902b]`}
                onClick={() => {
                  queue.current = [];
                }}
              >
                {intl.formatMessage(messages.cancelprocessing)}
              </button>
              <ArrowPathIcon className="h-6 w-6 animate-spin" />
              <span>{intl.formatMessage(messages.processingfolders)}</span>
            </>
          ) : (
            rows.some((row) => !row.isPopulated) && (
              <button
                type="button"
                className={`${buttonClass} bg-[#27c24c]`}
                onClick={startProcessing}
              >
                {intl.formatMessage(messages.startprocessing)}
              </button>
            )
          )}
        </div>
      </div>
      </div>
    </>
  );
};

export default ImportMovies;
