// Sonarr's own wording for Settings > Profiles.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import defineMessages from '@app/utils/defineMessages';

const messages = defineMessages('components.Settings.SettingsProfiles', {
  profiles: 'Profiles',
  movies: 'Movies',
  series: 'Series',
  loaderror: 'Unable to load profiles',
  failed: 'Unable to save the changes.',
  save: 'Save',
  cancel: 'Cancel',
  delete: 'Delete',
  edit: 'Edit',
  any: 'Any',
  default: 'Default',
  unnamed: 'Unnamed',
  tags: 'Tags',
  addtag: 'Add a tag',
  remove: 'Remove {name}',
  moveup: 'Move {name} up',
  movedown: 'Move {name} down',

  qualityprofiles: 'Quality Profiles',
  qualityprofilesdescription:
    'Controls which video qualities are acceptable and when to upgrade.',
  addqualityprofile: 'Add Quality Profile',
  editqualityprofile: 'Edit Quality Profile',
  deletequalityprofile: 'Delete Quality Profile',
  deletequalityprofilemessage:
    'Are you sure you want to delete the quality profile ‘{name}’?',
  inuse:
    'Can’t delete a quality profile that is attached to a series, list, or collection',
  cloneprofile: 'Clone Profile',
  clonename: '{name} - Copy',
  upgradeson: 'Upgrades On',
  upgradesoff: 'Upgrades Off',
  cutoffname: 'Cutoff {name}',
  showmore: '+{count} more',
  name: 'Name',
  upgradesallowed: 'Upgrades Allowed',
  upgradesallowedhelp: 'If disabled qualities will not be upgraded',
  upgradeuntil: 'Upgrade Until',
  upgradeuntilserieshelp:
    'Once this quality is reached Castrarium will no longer download episodes',
  upgradeuntilmovieshelp:
    'Once this quality is reached Castrarium will no longer download movies',
  qualities: 'Qualities',
  qualitieshelp:
    'Qualities higher in the list are more preferred (even when not checked). Qualities within the same group are equal. Only checked qualities are wanted',
  editgroups: 'Edit Groups',
  doneeditinggroups: 'Done Editing Groups',
  editsizes: 'Edit Sizes',
  doneeditingsizes: 'Done Editing Sizes',
  creategroup: 'Create Group',
  ungroup: 'Ungroup',
  groupname: 'Group name',
  wanted: 'Wanted: {name}',
  minimumsize: 'Minimum Size',
  preferredsize: 'Preferred Size',
  maximumsize: 'Maximum Size',
  unlimited: 'Unlimited',
  persize: 'MiB/min',
  perhour: '{size} GiB/h',

  delayprofiles: 'Delay Profiles',
  delayprofilesdescription:
    'Set per-protocol download delays to allow preferred releases to appear first.',
  adddelayprofile: 'Add Delay Profile',
  editdelayprofile: 'Edit Delay Profile',
  deletedelayprofile: 'Delete Delay Profile',
  deletedelayprofilemessage:
    'Are you sure you want to delete this delay profile?',
  preferredprotocol: 'Preferred Protocol',
  protocol: 'Protocol',
  protocolhelp:
    'Choose which protocol(s) to use and which one is preferred when choosing between otherwise equal releases',
  preferusenet: 'Prefer Usenet',
  prefertorrent: 'Prefer Torrent',
  onlyusenet: 'Only Usenet',
  onlytorrent: 'Only Torrent',
  usenetdelay: 'Usenet Delay',
  usenetdelayhelp:
    'Delay in minutes to wait before grabbing a release from Usenet',
  torrentdelay: 'Torrent Delay',
  torrentdelayhelp: 'Delay in minutes to wait before grabbing a torrent',
  nodelay: 'No Delay',
  delayminutes: '{delay, plural, one {# Minute} other {# Minutes}}',
  bypasshighest: 'Bypass if Highest Quality',
  bypasshighesthelp:
    'Bypass delay when release has the highest enabled quality in the quality profile with the preferred protocol',
  defaultdelayseries:
    'This is the default profile. It applies to all series that don’t have an explicit profile.',
  defaultdelaymovies:
    'This is the default profile. It applies to all movies that don’t have an explicit profile.',
  delaytagsserieshelp: 'Applies to series with at least one matching tag',
  delaytagsmovieshelp: 'Applies to movies with at least one matching tag',

  releaseprofiles: 'Release Profiles',
  releaseprofilesdescription:
    'Filter releases by required or unwanted terms, tags, and indexers.',
  addreleaseprofile: 'Add Release Profile',
  editreleaseprofile: 'Edit Release Profile',
  deletereleaseprofile: 'Delete Release Profile',
  deletereleaseprofilemessage:
    'Are you sure you want to delete the release profile ‘{name}’?',
  enabled: 'Enabled',
  disabled: 'Disabled',
  enableprofile: 'Enable Profile',
  enableprofilehelp: 'Check to enable release profile',
  mustcontain: 'Must Contain',
  mustcontainhelp:
    'The release must contain at least one of these terms (case insensitive)',
  mustnotcontain: 'Must Not Contain',
  mustnotcontainhelp:
    'The release will be rejected if it contains one or more of terms (case insensitive)',
  addterm: 'Type a term and press Enter',
  airdaterestriction: 'Reject Unaired Releases',
  airdaterestrictionhelp:
    'Prevents Castrarium from grabbing releases that contain episodes that have not yet aired.',
  graceperiod: 'Air Date Grace Period',
  graceperiodhelp:
    'Negative values allow grabbing before the air date, positive values prevent grabbing after the air date.',
  seasonpack: 'Allow Season Pack Before All Episodes Have Aired',
  seasonpackhelp:
    'Allow season pack releases matching this profile to be grabbed even if not all episodes in the season have aired yet, or if an episode has no air date at all. Note: if another Release Profile also applies to this series with this option disabled, the more restrictive setting wins and the season pack will still be blocked.',
  indexer: 'Indexer',
  indexerhelp: 'Specify what indexer the profile applies to',
  indexerwarning:
    'Setting a specific indexer on a release profile will cause this profile to only apply to releases from that indexer.',
  releasetagsserieshelp:
    'Release profiles will apply to series with at least one matching tag. Leave blank to apply to all series',
  releasetagsmovieshelp:
    'Release profiles will apply to movies with at least one matching tag. Leave blank to apply to all movies',
  excludedtags: 'Excluded Tags',
  excludedserieshelp:
    'Release profiles will not apply to series with at least one matching tag.',
  excludedmovieshelp:
    'Release profiles will not apply to movies with at least one matching tag.',
});

export default messages;
