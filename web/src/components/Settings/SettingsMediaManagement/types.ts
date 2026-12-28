export interface NamingConfig {
  replaceIllegalCharacters: boolean;
  colonReplacementFormat: number;
  customColonReplacementFormat: string;
  renameEpisodes: boolean;
  multiEpisodeStyle: number;
  standardEpisodeFormat: string;
  dailyEpisodeFormat: string;
  animeEpisodeFormat: string;
  seriesFolderFormat: string;
  seasonFolderFormat: string;
  specialsFolderFormat: string;
  renameMovies: boolean;
  standardMovieFormat: string;
  movieFolderFormat: string;
}

export type FormatField = Exclude<
  Extract<keyof NamingConfig, `${string}Format`>,
  `${string}olonReplacementFormat`
>;

export type NamingExamples = Partial<
  Record<
    | 'singleEpisodeExample'
    | 'multiEpisodeExample'
    | 'dailyEpisodeExample'
    | 'animeEpisodeExample'
    | 'animeMultiEpisodeExample'
    | 'seriesFolderExample'
    | 'seasonFolderExample'
    | 'specialsFolderExample'
    | 'movieExample'
    | 'movieFolderExample',
    string
  >
>;

export interface MediaManagementSettings {
  createEmptySeriesFolders: boolean;
  createEmptyMovieFolders: boolean;
  deleteEmptyFolders: boolean;
  episodeTitleRequired: string;
  skipFreeSpaceCheckWhenGrabbing: boolean;
  skipFreeSpaceCheckWhenImporting: boolean;
  minimumFreeSpaceWhenImporting: number;
  copyUsingHardlinks: boolean;
  useScriptImport: boolean;
  scriptImportPath: string;
  importExtraFiles: boolean;
  extraFileExtensions: string;
  userRejectedExtensions: string;
  seasonPackUpgrade: string;
  seasonPackUpgradeThreshold: number;
  autoUnmonitorPreviouslyDownloadedEpisodes: boolean;
  autoUnmonitorPreviouslyDownloadedMovies: boolean;
  downloadPropersAndRepacks: string;
  enableMediaInfo: boolean;
  rescanAfterRefresh: string;
  fileDate: string;
  movieFileDate: string;
  recycleBin: string;
  recycleBinCleanupDays: number;
  setPermissionsLinux: boolean;
  chmodFolder: string;
  chownGroup: string;
}
