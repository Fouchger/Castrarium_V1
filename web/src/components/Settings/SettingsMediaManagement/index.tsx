// Sonarr's Settings > Media Management, with Radarr's options for movies.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md and radarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import PageTitle from '@app/components/Common/PageTitle';
import useDebouncedState from '@app/hooks/useDebouncedState';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useEffect, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import { Check, Field, Group, Input, Select } from './fields';
import messages from './messages';
import Naming from './Naming';
import RootFolders from './RootFolders';
import type {
  MediaManagementSettings,
  NamingConfig,
  NamingExamples,
} from './types';

const settingsUrl = '/api/v1/settings/mediamanagement';
const namingUrl = '/api/v1/settings/naming';

type BooleanKey = {
  [
    K in keyof MediaManagementSettings
  ]: MediaManagementSettings[K] extends boolean ? K : never;
}[keyof MediaManagementSettings];

const SettingsMediaManagement = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const saved = useSWR<MediaManagementSettings>(settingsUrl, {
    revalidateOnFocus: false,
  });
  const savedNaming = useSWR<NamingConfig>(namingUrl, {
    revalidateOnFocus: false,
  });
  // Changes not yet saved.
  const [changes, setChanges] = useState<Partial<MediaManagementSettings>>({});
  const [naming, setNaming] = useState<Partial<NamingConfig>>({});
  const [errors, setErrors] = useState<Record<string, string>>({});
  const [advanced, setAdvanced] = useState(false);
  const [saving, setSaving] = useState(false);
  const [, previewed, setPreview] = useDebouncedState('', 300);

  const config = savedNaming.data && { ...savedNaming.data, ...naming };
  const preview = config
    ? new URLSearchParams(
        Object.entries(config).map(([k, v]) => [k, String(v)])
      ).toString()
    : '';
  useEffect(() => setPreview(preview), [preview, setPreview]);
  const { data: examples } = useSWR<NamingExamples>(
    previewed ? `${namingUrl}/examples?${previewed}` : null,
    { keepPreviousData: true }
  );

  const text = (key: keyof typeof messages) =>
    intl.formatMessage(messages[key]);
  const dirty =
    Object.keys(changes).length > 0 || Object.keys(naming).length > 0;

  const save = async () => {
    setSaving(true);
    setErrors({});
    try {
      if (Object.keys(naming).length > 0) {
        const { data } = await axios.put<NamingConfig>(namingUrl, naming);
        await savedNaming.mutate(data, false);
        setNaming({});
      }
      if (Object.keys(changes).length > 0) {
        const { data } = await axios.put<MediaManagementSettings>(
          settingsUrl,
          changes
        );
        await saved.mutate(data, false);
        setChanges({});
      }
      addToast(text('saved'), { appearance: 'success', autoDismiss: true });
    } catch (e) {
      const response = axios.isAxiosError(e) ? e.response?.data : undefined;
      setErrors(response?.errors ?? {});
      addToast(response?.message || text('savefailed'), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
    setSaving(false);
  };

  if (saved.error || savedNaming.error) return <p>{text('loaderror')}</p>;
  if (!saved.data || !config) return <LoadingSpinner />;
  const s = { ...saved.data, ...changes };
  const set = (change: Partial<MediaManagementSettings>) =>
    setChanges((current) => ({ ...current, ...change }));

  const check = (
    key: BooleanKey,
    label: keyof typeof messages,
    help: keyof typeof messages,
    options: { warning?: keyof typeof messages; advanced?: boolean } = {}
  ) =>
    (!options.advanced || advanced) && (
      <Field
        label={text(label)}
        help={text(help)}
        warning={options.warning && text(options.warning)}
        advanced={options.advanced}
      >
        <Check
          name={text(label)}
          checked={s[key]}
          onChange={(value) => set({ [key]: value })}
        />
      </Field>
    );

  const select = (
    key:
      | 'episodeTitleRequired'
      | 'seasonPackUpgrade'
      | 'downloadPropersAndRepacks'
      | 'rescanAfterRefresh'
      | 'fileDate'
      | 'movieFileDate',
    label: keyof typeof messages,
    help: keyof typeof messages,
    options: [string, keyof typeof messages][],
    extra: { warning?: string; advanced?: boolean } = {}
  ) =>
    (!extra.advanced || advanced) && (
      <Field
        label={text(label)}
        help={text(help)}
        warning={extra.warning}
        advanced={extra.advanced}
        errors={[errors[key]]}
      >
        <Select
          name={text(label)}
          value={s[key]}
          options={options.map(([value, name]) => [value, text(name)])}
          onChange={(value) => set({ [key]: value })}
        />
      </Field>
    );

  const input = (
    key:
      | 'scriptImportPath'
      | 'extraFileExtensions'
      | 'userRejectedExtensions'
      | 'recycleBin'
      | 'chmodFolder'
      | 'chownGroup',
    label: keyof typeof messages,
    help: keyof typeof messages,
    isAdvanced?: boolean
  ) =>
    (!isAdvanced || advanced) && (
      <Field
        label={text(label)}
        help={text(help)}
        advanced={isAdvanced}
        errors={[errors[key]]}
      >
        <Input
          name={text(label)}
          value={s[key]}
          onChange={(value) => set({ [key]: value })}
        />
      </Field>
    );

  const number = (
    key:
      | 'minimumFreeSpaceWhenImporting'
      | 'seasonPackUpgradeThreshold'
      | 'recycleBinCleanupDays',
    label: keyof typeof messages,
    help: keyof typeof messages,
    unit?: string
  ) => (
    <Field label={text(label)} help={text(help)} errors={[errors[key]]}>
      <Input
        name={text(label)}
        type="number"
        unit={unit}
        value={s[key]}
        onChange={(value) => set({ [key]: Number(value) })}
      />
    </Field>
  );

  return (
    <>
      <PageTitle title={text('mediamanagement')} />
      <div className="mb-6 flex justify-end gap-2">
        <Button aria-pressed={advanced} onClick={() => setAdvanced(!advanced)}>
          {text(advanced ? 'hideadvanced' : 'showadvanced')}
        </Button>
        <Button buttonType="primary" disabled={!dirty || saving} onClick={save}>
          {text(saving ? 'saving' : dirty ? 'savechanges' : 'nochanges')}
        </Button>
      </div>

      <Naming
        config={config}
        examples={examples}
        errors={errors}
        onChange={(change) =>
          setNaming((current) => ({ ...current, ...change }))
        }
      />

      <Group title={text('folders')} caption={text('folderscaption')}>
        {check(
          'createEmptySeriesFolders',
          'createseriesfolders',
          'createseriesfoldershelp'
        )}
        {check(
          'createEmptyMovieFolders',
          'createmoviefolders',
          'createmoviefoldershelp'
        )}
        {check(
          'deleteEmptyFolders',
          'deleteemptyfolders',
          'deleteemptyfoldershelp'
        )}
      </Group>

      <Group title={text('importing')} caption={text('importingcaption')}>
        {select(
          'episodeTitleRequired',
          'episodetitlerequired',
          'episodetitlerequiredhelp',
          [
            ['always', 'always'],
            ['bulkSeasonReleases', 'bulkseason'],
            ['never', 'never'],
          ]
        )}
        {check(
          'skipFreeSpaceCheckWhenGrabbing',
          'skipspacegrab',
          'skipspacegrabhelp',
          { advanced: true }
        )}
        {check(
          'skipFreeSpaceCheckWhenImporting',
          'skipspaceimport',
          'skipspaceimporthelp',
          { advanced: true }
        )}
        {number(
          'minimumFreeSpaceWhenImporting',
          'minimumfreespace',
          'minimumfreespacehelp',
          'MB'
        )}
        {check('copyUsingHardlinks', 'hardlinks', 'hardlinkshelp', {
          warning: 'hardlinkswarning',
        })}
        {check('useScriptImport', 'usescript', 'usescripthelp', {
          advanced: true,
        })}
        {s.useScriptImport &&
          input('scriptImportPath', 'scriptpath', 'scriptpathhelp', true)}
        {check('importExtraFiles', 'extrafiles', 'extrafileshelp')}
        {s.importExtraFiles &&
          input('extraFileExtensions', 'extrafiles', 'extensionshelp')}
        {input(
          'userRejectedExtensions',
          'rejectedextensions',
          'rejectedextensionshelp'
        )}
        {select(
          'seasonPackUpgrade',
          'seasonpack',
          'seasonpackhelp',
          [
            ['all', 'all'],
            ['threshold', 'threshold'],
            ['any', 'any'],
          ],
          {
            warning:
              s.seasonPackUpgrade === 'any'
                ? text('seasonpackanywarning')
                : undefined,
          }
        )}
        {s.seasonPackUpgrade === 'threshold' &&
          number(
            'seasonPackUpgradeThreshold',
            'seasonpackthreshold',
            'seasonpackthresholdhelp',
            '%'
          )}
      </Group>

      <Group
        title={text('filemanagement')}
        caption={text('filemanagementcaption')}
      >
        {check(
          'autoUnmonitorPreviouslyDownloadedEpisodes',
          'unmonitorepisodes',
          'unmonitorepisodeshelp'
        )}
        {check(
          'autoUnmonitorPreviouslyDownloadedMovies',
          'unmonitormovies',
          'unmonitormovieshelp'
        )}
        {select('downloadPropersAndRepacks', 'propers', 'propershelp', [
          ['preferAndUpgrade', 'preferandupgrade'],
          ['doNotUpgrade', 'donotupgrade'],
          ['doNotPrefer', 'donotprefer'],
        ])}
        {check('enableMediaInfo', 'analyse', 'analysehelp', {
          advanced: true,
        })}
        {select(
          'rescanAfterRefresh',
          'rescan',
          'rescanhelp',
          [
            ['always', 'always'],
            ['afterManual', 'aftermanual'],
            ['never', 'never'],
          ],
          { advanced: true, warning: text('rescanwarning') }
        )}
        {select('fileDate', 'filedate', 'filedatehelp', [
          ['none', 'none'],
          ['localAirDate', 'localairdate'],
          ['utcAirDate', 'utcairdate'],
        ])}
        {select('movieFileDate', 'moviefiledate', 'filedatehelp', [
          ['none', 'none'],
          ['cinemas', 'cinemasdate'],
          ['release', 'releasedate'],
        ])}
        {input('recycleBin', 'recyclebin', 'recyclebinhelp')}
        {number(
          'recycleBinCleanupDays',
          'recyclecleanup',
          'recyclecleanuphelp'
        )}
      </Group>

      {advanced && (
        <Group title={text('permissions')} caption={text('permissionscaption')}>
          {check(
            'setPermissionsLinux',
            'setpermissions',
            'setpermissionshelp',
            { advanced: true }
          )}
          {input('chmodFolder', 'chmod', 'chmodhelp', true)}
          {input('chownGroup', 'chown', 'chownhelp', true)}
        </Group>
      )}

      <RootFolders />
    </>
  );
};

export default SettingsMediaManagement;
