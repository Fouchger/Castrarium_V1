// Labels and help texts of Sonarr's Settings > Media Management, with
// Radarr's for movies. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import defineMessages from '@app/utils/defineMessages';

export default defineMessages('components.Settings.SettingsMediaManagement', {
  mediamanagement: 'Media Management',
  showadvanced: 'Show Advanced',
  hideadvanced: 'Hide Advanced',
  savechanges: 'Save Changes',
  nochanges: 'No Changes',
  saving: 'Saving…',
  saved: 'Media management settings saved.',
  savefailed: 'Unable to save these settings.',
  loaderror: 'Unable to load Media Management settings',
  close: 'Close',

  episodenaming: 'Episode Naming',
  episodenamingcaption: 'Configure how episode files and folders are named',
  movienaming: 'Movie Naming',
  movienamingcaption: 'Configure how movie files and folders are named',
  naming: 'Naming',
  namingcaption: 'Applies to both episode and movie names',
  renameepisodes: 'Rename Episodes',
  renamemovies: 'Rename Movies',
  renamehelp:
    'Castrarium will use the existing file name if renaming is disabled',
  replaceillegal: 'Replace Illegal Characters',
  replaceillegalhelp:
    'Replace illegal characters. If unchecked, Castrarium will remove them instead',
  colonreplacement: 'Colon Replacement',
  colonreplacementhelp: 'Change how Castrarium handles colon replacement',
  customcolon: 'Custom Colon Replacement',
  customcolonhelp: 'Characters to be used as a replacement for colons',
  colondelete: 'Delete',
  colondash: 'Replace with Dash',
  colonspacedash: 'Replace with Space Dash',
  colonspacedashspace: 'Replace with Space Dash Space',
  colonsmart: 'Smart Replace (Dash or Space Dash depending on name)',
  coloncustom: 'Custom',
  standardepisodeformat: 'Standard Episode Format',
  dailyepisodeformat: 'Daily Episode Format',
  animeepisodeformat: 'Anime Episode Format',
  seriesfolderformat: 'Series Folder Format',
  seriesfolderformathelp:
    'Used when adding a new series or moving series via the series editor',
  seasonfolderformat: 'Season Folder Format',
  specialsfolderformat: 'Specials Folder Format',
  multiepisodestyle: 'Multi Episode Style',
  extend: 'Extend',
  duplicate: 'Duplicate',
  repeat: 'Repeat',
  scene: 'Scene',
  range: 'Range',
  prefixedrange: 'Prefixed Range',
  standardmovieformat: 'Standard Movie Format',
  moviefolderformat: 'Movie Folder Format',
  moviefolderformathelp:
    'Used when adding a new movie or moving movies via the movie editor',
  singleepisode: 'Single Episode: {example}',
  multiepisode: 'Multi Episode: {example}',
  example: 'Example: {example}',
  movieexample: 'Movie: {example}',
  invalidformat: 'Invalid Format',
  tokens: 'Tokens for {name}',

  filenametokens: 'File Name Tokens',
  foldernametokens: 'Folder Name Tokens',
  separator: 'Separator',
  capitalization: 'Capitalization',
  space: 'Space ( )',
  period: 'Period (.)',
  underscore: 'Underscore (_)',
  dash: 'Dash (-)',
  defaultcase: 'Default Case',
  lowercase: 'Lowercase',
  uppercase: 'Uppercase',
  tokenhelp: 'Select a token to add it to the name at your cursor.',
  presets: 'Presets',
  presetshelp: 'Selecting a preset replaces the entire name.',
  series: 'Series',
  seriesid: 'Series ID',
  season: 'Season',
  episode: 'Episode',
  airdate: 'Air Date',
  episodetitle: 'Episode Title',
  movie: 'Movie',
  movieid: 'Movie ID',
  quality: 'Quality',
  mediainfo: 'Media Info',
  releasegroup: 'Release Group',
  edition: 'Edition',
  other: 'Other',
  original: 'Original',
  seriesfootnote:
    "Optionally control truncation to a maximum number of bytes including ellipsis (`...`). Truncating from the end (e.g. `'{Series Title:30}'`) or the beginning (e.g. `'{Series Title:-30}'`) are both supported.",
  moviefootnote:
    "Optionally control truncation to a maximum number of bytes including ellipsis (`...`). Truncating from the end (e.g. `'{Movie Title:30}'`) or the beginning (e.g. `'{Movie Title:-30}'`) are both supported.",
  episodetitlefootnote:
    "Optionally control truncation to a maximum number of bytes including ellipsis (`...`). Truncating from the end (e.g. `'{Episode Title:30}'`) or the beginning (e.g. `'{Episode Title:-30}'`) are both supported. Episode titles will be automatically truncated to file system limitations if necessary.",
  releasegroupfootnote:
    "Optionally control truncation to a maximum number of bytes including ellipsis (`...`). Truncating from the end (e.g. `'{Release Group:30}'`) or the beginning (e.g. `'{Release Group:-30}'`) are both supported.",
  editionfootnote:
    "Optionally control truncation to a maximum number of bytes including ellipsis (`...`). Truncating from the end (e.g. `'{Edition Tags:30}'`) or the beginning (e.g. `'{Edition Tags:-30}'`) are both supported.",
  mediainfofootnote:
    "MediaInfo Full/AudioLanguages/SubtitleLanguages support a `:EN+DE` suffix allowing you to filter the languages included in the filename. Use `-DE` to exclude specific languages. Appending `+` (eg `:EN+`) will output `[EN]`/`[EN+--]`/`[--]` depending on excluded languages. For example `'{MediaInfo Full:EN+DE}'`. MediaInfo AudioLanguages excludes English if it is the only language. Use MediaInfo AudioLanguagesAll to include English-only",

  folders: 'Folders',
  folderscaption: 'Configure series, season and movie folder creation',
  createseriesfolders: 'Create Empty Series Folders',
  createseriesfoldershelp: 'Create missing series folders during disk scan',
  createmoviefolders: 'Create empty movie folders',
  createmoviefoldershelp: 'Create missing movie folders during disk scan',
  deleteemptyfolders: 'Delete Empty Folders',
  deleteemptyfoldershelp:
    'Delete empty series, season and movie folders during disk scan and when files are deleted',

  importing: 'Importing',
  importingcaption: 'Control how downloaded files are imported',
  episodetitlerequired: 'Episode Title Required',
  episodetitlerequiredhelp:
    'Prevent importing for up to 48 hours if the episode title is in the naming format and the episode title is TBA',
  always: 'Always',
  bulkseason: 'Only for Bulk Season Releases',
  never: 'Never',
  skipspacegrab: 'Skip Free Space Check When Grabbing',
  skipspacegrabhelp:
    "Skip checking the root folder for enough free space for the release's reported size before grabbing",
  skipspaceimport: 'Skip Free Space Check When Importing',
  skipspaceimporthelp:
    'Skip checking the root folder for enough free space for the downloaded files before importing, useful when Castrarium is unable to detect free space',
  minimumfreespace: 'Minimum Free Space',
  minimumfreespacehelp:
    'Prevent import if it would leave less than this amount of disk space available',
  hardlinks: 'Use Hardlinks instead of Copy',
  hardlinkshelp:
    'Hardlinks allow Castrarium to import seeding torrents to the series or movie folder without taking extra disk space or copying the entire contents of the file. Hardlinks will only work if the source and destination are on the same volume',
  hardlinkswarning:
    "Occasionally, file locks may prevent renaming files that are being seeded. You may temporarily disable seeding and use Castrarium's rename function as a work around.",
  usescript: 'Import Using Script',
  usescripthelp:
    'Copy files for importing using a script (ex. for transcoding)',
  scriptpath: 'Import Script Path',
  scriptpathhelp: 'The path to the script to use for importing',
  extrafiles: 'Import Extra Files',
  extrafileshelp:
    'Import matching extra files (subtitles, nfo, etc) after importing a file',
  extensionshelp:
    "Comma separated list of extra files to import (.nfo will be imported as .nfo-orig). Examples: '.sub, .nfo' or 'sub,nfo'",
  rejectedextensions: 'Additional Rejected File Extensions',
  rejectedextensionshelp:
    "Comma separated list of files extensions to fail. Examples: '.ext, .xyz' or 'ext,xyz'",
  seasonpack: 'Allow Season Pack Upgrades',
  seasonpackhelp:
    'Require a season pack to be a quality or custom format upgrade for all episodes',
  seasonpackanywarning:
    'Allow a season pack if it upgrades any episode. This applies to all sources of automatic grabs.',
  all: 'All',
  threshold: 'Threshold',
  any: 'Any',
  seasonpackthreshold: 'Season Pack Upgrade Threshold',
  seasonpackthresholdhelp:
    'Require a season pack to be an upgrade for at least X percent of episodes.',

  filemanagement: 'File Management',
  filemanagementcaption:
    'Control how Castrarium handles and organizes episode and movie files',
  unmonitorepisodes: 'Unmonitor Deleted Episodes',
  unmonitorepisodeshelp:
    'Episodes deleted from disk are automatically unmonitored in Castrarium',
  unmonitormovies: 'Unmonitor Deleted Movies',
  unmonitormovieshelp:
    'Movies deleted from disk are automatically unmonitored in Castrarium',
  propers: 'Propers and Repacks',
  propershelp: 'Whether or not to automatically upgrade to Propers/Repacks',
  preferandupgrade: 'Prefer and Upgrade',
  donotupgrade: 'Do not Upgrade Automatically',
  donotprefer: 'Do not Prefer',
  analyse: 'Analyse video files',
  analysehelp:
    'Extract video information such as resolution, runtime and codec information from files. This requires Castrarium to read parts of the file which may cause high disk or network activity during scans.',
  rescan: 'Rescan Folder after Refresh',
  rescanhelp:
    'Rescan the series or movie folder after refreshing the series or movie',
  rescanwarning:
    "Castrarium will not automatically detect changes to files when not set to 'Always'",
  aftermanual: 'After Manual Refresh',
  filedate: 'Change Episode File Date',
  moviefiledate: 'Change Movie File Date',
  filedatehelp: 'Change file date on import/rescan',
  none: 'None',
  localairdate: 'Local Air Date',
  utcairdate: 'UTC Air Date',
  cinemasdate: 'In Cinemas Date',
  releasedate: 'Physical Release Date',
  recyclebin: 'Recycling Bin',
  recyclebinhelp:
    'Files will go here when deleted instead of being permanently deleted',
  recyclecleanup: 'Recycling Bin Cleanup',
  recyclecleanuphelp:
    'Set to 0 to disable automatic cleanup. Files in the recycle bin older than the selected number of days will be cleaned up automatically',

  permissions: 'Permissions',
  permissionscaption: 'Set permissions applied to imported files and folders',
  setpermissions: 'Set Permissions',
  setpermissionshelp:
    'Should chmod be run when files are imported/renamed? If you’re unsure what these settings do, do not alter them.',
  chmod: 'chmod Folder',
  chmodhelp:
    'Octal, applied during import/rename to media folders and files (without execute bits). This only works if the user running Castrarium is the owner of the file.',
  chown: 'chown Group',
  chownhelp:
    'Group name or gid. Use gid for remote file systems. This only works if the user running Castrarium is the owner of the file.',

  rootfolders: 'Root Folders',
  rootfolderscaption:
    'Manage the root folders where your series and movies are stored. These are the folders of Settings > Folders.',
  path: 'Path',
  type: 'Type',
  freespace: 'Free Space',
  unmappedfolders: 'Unmapped Folders',
  typeseries: 'Series',
  typemovie: 'Movies',
  unavailable: 'Unavailable',
  addseriesfolder: 'Add Series Root Folder',
  addmoviefolder: 'Add Movie Root Folder',
  removefolder: 'Remove root folder {path}',
  remove: 'Remove',
  folderfailed: 'Unable to update the root folders.',
});
