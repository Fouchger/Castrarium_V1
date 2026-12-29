import Badge from '@app/components/Common/Badge';
import VersionStatus from '@app/components/Layout/VersionStatus';
import useClickOutside from '@app/hooks/useClickOutside';
import { Permission, useUser } from '@app/hooks/useUser';
import defineMessages from '@app/utils/defineMessages';
import { Transition, TransitionChild } from '@headlessui/react';
import {
  AdjustmentsHorizontalIcon,
  FolderOpenIcon,
  ArchiveBoxIcon,
  ArrowDownTrayIcon,
  ArrowUpTrayIcon,
  BellAlertIcon,
  BellIcon,
  BoltIcon,
  ChartBarIcon,
  CalendarIcon,
  CircleStackIcon,
  ClockIcon,
  CloudArrowDownIcon,
  CogIcon,
  ComputerDesktopIcon,
  CpuChipIcon,
  DocumentTextIcon,
  EyeSlashIcon,
  FilmIcon,
  FolderIcon,
  GlobeAltIcon,
  InformationCircleIcon,
  KeyIcon,
  MagnifyingGlassIcon,
  PaintBrushIcon,
  PlayCircleIcon,
  QueueListIcon,
  RectangleGroupIcon,
  RectangleStackIcon,
  ServerStackIcon,
  ShieldCheckIcon,
  SparklesIcon,
  Square3Stack3DIcon,
  TvIcon,
  UsersIcon,
  XMarkIcon,
} from '@heroicons/react/24/outline';
import Image from 'next/image';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { Fragment, useRef, useState } from 'react';
import { useIntl } from 'react-intl';

export const menuMessages = defineMessages('components.Layout.Sidebar', {
  dashboard: 'Discover',
  browsemovies: 'Movies',
  browsetv: 'Series',
  requests: 'Requests',
  blocklist: 'Blocklist',
  users: 'Users',
  settings: 'Settings',
  discoverandrequest: 'Discover & Request',
  downloaders: 'Downloaders',
  gluetun: 'Gluetun',
  qbittorrent: 'qBittorrent',
  grabber: 'Grabber',
  dockerhub: 'Docker Hub',
  indexers: 'Indexers',
  indexersstats: 'Stats',
  indexerssearch: 'Search',
  indexershistory: 'History',
  indexersproxies: 'Proxies',
  docker: 'Docker',
  settingsgeneral: 'General',
  settingsusers: 'Users',
  settingsplex: 'Plex',
  settingsjellyfin: 'Jellyfin',
  settingsemby: 'Emby',
  settingsmetadata: 'Metadata Providers',
  settingsui: 'UI',
  settingsnotifications: 'Notifications',
  settingslogs: 'Logs',
  settingsabout: 'About',
  settingsjobs: 'Jobs & Cache',
  movies: 'Movies',
  movieslibrary: 'Library',
  movieslibraryimport: 'Library Import',
  moviescollections: 'Collections',
  moviesqueue: 'Queue',
  movieshistory: 'History',
  movieswantedmissing: 'Missing',
  movieswantedcutoffunmet: 'Cutoff Unmet',
  series: 'Series',
  calendar: 'Calendar',
  serieslibrary: 'Library',
  serieslibraryimport: 'Library Import',
  serieswantedmissing: 'Missing',
  serieswantedcutoffunmet: 'Cutoff Unmet',
  settingsrootfolders: 'Folders',
  settingsprofiles: 'Profiles',
  settingsmediamanagement: 'Media Management',
  settingsconnect: 'Connect',
  system: 'System',
  systembackups: 'Backups',
});

interface SidebarProps {
  open?: boolean;
  setClosed: () => void;
  pendingRequestsCount: number;
}

interface SidebarLinkProps {
  href: string;
  svgIcon: React.ReactNode;
  messagesKey: keyof typeof menuMessages;
  activeRegExp: RegExp;
  requiredPermission?: Permission | Permission[];
  permissionType?: 'and' | 'or';
}

// Discover/Movies/Series/Requests/Blocklist are nested under a single
// collapsible "Discover & Request" group (not an upstream Seerr pattern —
// a deliberate local sidebar restructure), so the top level reads just
// Discover & Request / Users / Settings when the group is collapsed.
const discoverGroupLinks: SidebarLinkProps[] = [
  {
    href: '/',
    messagesKey: 'dashboard',
    svgIcon: <SparklesIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/(discover\/?)?$/,
  },
  {
    href: '/discover/movies',
    messagesKey: 'browsemovies',
    svgIcon: <FilmIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/discover\/movies$/,
  },
  {
    href: '/discover/tv',
    messagesKey: 'browsetv',
    svgIcon: <TvIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/discover\/tv$/,
  },
  {
    href: '/requests',
    messagesKey: 'requests',
    svgIcon: <ClockIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/requests/,
  },
  {
    href: '/blocklist',
    messagesKey: 'blocklist',
    svgIcon: <EyeSlashIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/blocklist/,
    requiredPermission: [Permission.MANAGE_BLOCKLIST, Permission.VIEW_BLOCKLIST],
    permissionType: 'or',
  },
];

// Castrarium's own Radarr-equivalent library (see issues #195/#200) — a
// separate module from Discover & Request's browsemovies (TMDB discovery
// for filing a request). Grouped the same way Radarr's own left nav groups
// Movies/Activity/Wanted, just folded under one "Movies" group
// here instead of four separate top-level entries.
const moviesGroupLinks: SidebarLinkProps[] = [
  {
    href: '/movies',
    messagesKey: 'movieslibrary',
    svgIcon: <Square3Stack3DIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/movies(\/\[movieId\])?$/,
  },
  {
    href: '/movies/libraryimport',
    messagesKey: 'movieslibraryimport',
    svgIcon: <ArrowUpTrayIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/movies\/libraryimport/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/movies/collections',
    messagesKey: 'moviescollections',
    svgIcon: <RectangleGroupIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/movies\/collections/,
  },
  {
    href: '/activity/queue',
    messagesKey: 'moviesqueue',
    svgIcon: <QueueListIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/activity\/queue/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/activity/history',
    messagesKey: 'movieshistory',
    svgIcon: <ClockIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/activity\/history/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/wanted/missing',
    messagesKey: 'movieswantedmissing',
    svgIcon: <CloudArrowDownIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/wanted(\/missing)?$/,
  },
  {
    href: '/wanted/cutoff-unmet',
    messagesKey: 'movieswantedcutoffunmet',
    svgIcon: <ArrowDownTrayIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/wanted\/cutoff-unmet/,
  },
];

// Castrarium's own Sonarr-equivalent library (see issue #250), the TV
// counterpart to moviesGroupLinks above. Episode-level pages added by
// issue #251: Library Import, Wanted > Missing/Cutoff Unmet.
// No Queue/History yet -- those
// need automation (#252), not just library/episode data.
const seriesGroupLinks: SidebarLinkProps[] = [
  {
    href: '/series',
    messagesKey: 'serieslibrary',
    svgIcon: <TvIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/series(\/\[seriesId\])?$/,
  },
  {
    href: '/series/libraryimport',
    messagesKey: 'serieslibraryimport',
    svgIcon: <ArrowUpTrayIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/series\/libraryimport/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/wanted/episodes-missing',
    messagesKey: 'serieswantedmissing',
    svgIcon: <CloudArrowDownIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/wanted\/episodes-missing/,
  },
  {
    href: '/wanted/episodes-cutoff-unmet',
    messagesKey: 'serieswantedcutoffunmet',
    svgIcon: <ArrowDownTrayIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/wanted\/episodes-cutoff-unmet/,
  },
];

// New to Castrarium, no upstream Seerr equivalent: lets an admin manage the
// gluetun VPN and qbittorrent containers from the app itself. Grouped the
// same way as Discover & Request above.
const downloadersGroupLinks: SidebarLinkProps[] = [
  {
    href: '/downloaders/gluetun',
    messagesKey: 'gluetun',
    svgIcon: <ShieldCheckIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/downloaders\/gluetun/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/downloaders/qbittorrent',
    messagesKey: 'qbittorrent',
    svgIcon: <CloudArrowDownIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/downloaders\/qbittorrent/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/downloaders/grabber',
    messagesKey: 'grabber',
    svgIcon: <BoltIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/downloaders\/grabber/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/downloaders/dockerhub',
    messagesKey: 'dockerhub',
    svgIcon: <KeyIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/downloaders\/dockerhub/,
    requiredPermission: Permission.ADMIN,
  },
];

// Settings' own subpages, grouped the same way as Discover & Request and
// Downloaders above instead of behind SettingsLayout's own top tab strip
// (removed in favour of this). Only the tabs that strip actually showed
// (not hidden) are listed here — Settings > Docker stays its own
// top-level entry below, not nested here, same as before this change.
const settingsGroupLinks: SidebarLinkProps[] = [
  {
    href: '/settings',
    messagesKey: 'settingsgeneral',
    svgIcon: <AdjustmentsHorizontalIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings(\/main)?$/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/users',
    messagesKey: 'settingsusers',
    svgIcon: <UsersIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/users/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/plex',
    messagesKey: 'settingsplex',
    svgIcon: <PlayCircleIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/plex/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/jellyfin',
    messagesKey: 'settingsjellyfin',
    svgIcon: <TvIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/jellyfin/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/emby',
    messagesKey: 'settingsemby',
    svgIcon: <TvIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/emby/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/metadata',
    messagesKey: 'settingsmetadata',
    svgIcon: <RectangleStackIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/metadata/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/ui',
    messagesKey: 'settingsui',
    svgIcon: <PaintBrushIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/ui/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/notifications/email',
    messagesKey: 'settingsnotifications',
    svgIcon: <BellIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/notifications/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/jobs',
    messagesKey: 'settingsjobs',
    svgIcon: <CircleStackIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/jobs/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/mediamanagement',
    messagesKey: 'settingsmediamanagement',
    svgIcon: <FolderOpenIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/mediamanagement/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/connect',
    messagesKey: 'settingsconnect',
    svgIcon: <BellAlertIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/connect/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/profiles',
    messagesKey: 'settingsprofiles',
    svgIcon: <AdjustmentsHorizontalIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/profiles/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/rootfolders',
    messagesKey: 'settingsrootfolders',
    svgIcon: <FolderIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/(rootfolders|external-folders)/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/logs',
    messagesKey: 'settingslogs',
    svgIcon: <DocumentTextIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/logs/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/settings/about',
    messagesKey: 'settingsabout',
    svgIcon: <InformationCircleIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/about/,
    requiredPermission: Permission.ADMIN,
  },
];

// Sonarr's System menu. Status, Tasks, Updates, Events and Log files join it
// as they are built (#740).
const systemGroupLinks: SidebarLinkProps[] = [
  {
    href: '/system/backups',
    messagesKey: 'systembackups',
    svgIcon: <ArchiveBoxIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/system\/backups?/,
    requiredPermission: Permission.ADMIN,
  },
];

interface SidebarGroup {
  key: string;
  titleKey: keyof typeof menuMessages;
  icon: React.ReactNode;
  links: SidebarLinkProps[];
}

// A single top-level nav slot: either a collapsible group or a standalone
// link, kept in one ordered list (navItems, below) so the two can be
// interleaved in whatever order the sidebar should actually read top to
// bottom, instead of every group rendering before every standalone link.
type NavItem =
  | { type: 'group'; group: SidebarGroup }
  | { type: 'link'; link: SidebarLinkProps };

// Indexers' own sub-nav (its page used a SettingsTabs top strip for these —
// Indexers/Search/History — same as Settings did before that moved into
// this sidebar's own collapsible group; mirrored here for the same reason).
const indexersGroupLinks: SidebarLinkProps[] = [
  {
    href: '/indexers',
    messagesKey: 'indexers',
    svgIcon: <ServerStackIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/indexers\/?$/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/indexers/stats',
    messagesKey: 'indexersstats',
    svgIcon: <ChartBarIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/indexers\/stats/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/indexers/search',
    messagesKey: 'indexerssearch',
    svgIcon: <MagnifyingGlassIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/indexers\/search/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/indexers/history',
    messagesKey: 'indexershistory',
    svgIcon: <ClockIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/indexers\/history/,
    requiredPermission: Permission.ADMIN,
  },
  {
    href: '/indexers/proxies',
    messagesKey: 'indexersproxies',
    svgIcon: <GlobeAltIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/indexers\/proxies/,
    requiredPermission: Permission.ADMIN,
  },
];

const topLevelLinks: SidebarLinkProps[] = [
  // Movies and series share one calendar (#508).
  {
    href: '/calendar',
    messagesKey: 'calendar',
    svgIcon: <CalendarIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/calendar/,
  },
  {
    href: '/users',
    messagesKey: 'users',
    svgIcon: <UsersIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/users/,
    requiredPermission: Permission.MANAGE_USERS,
  },
  // New to Castrarium, no upstream Seerr equivalent: container status and
  // updates for the whole stack (app, postgres, gluetun, qbittorrent), not
  // just the Downloaders group's gluetun/qbittorrent above. Its own
  // top-level entry, right under the Settings group, rather than nested
  // in it.
  {
    href: '/settings/docker',
    messagesKey: 'docker',
    svgIcon: <CpuChipIcon className="mr-3 h-6 w-6" />,
    activeRegExp: /^\/settings\/docker/,
    requiredPermission: Permission.ADMIN,
  },
];

const filterLinks = (
  links: SidebarLinkProps[],
  hasPermission: ReturnType<typeof useUser>['hasPermission']
) =>
  links.filter((link) =>
    link.requiredPermission
      ? hasPermission(link.requiredPermission, {
          type: link.permissionType ?? 'and',
        })
      : true
  );

const Sidebar = ({ open, setClosed, pendingRequestsCount }: SidebarProps) => {
  const navRef = useRef<HTMLDivElement>(null);
  const router = useRouter();
  const intl = useIntl();
  const { hasPermission } = useUser();
  useClickOutside(navRef, () => setClosed());

  const moviesGroup: SidebarGroup = {
    key: 'movies',
    titleKey: 'movies',
    icon: <Square3Stack3DIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(moviesGroupLinks, hasPermission),
  };
  const seriesGroup: SidebarGroup = {
    key: 'series',
    titleKey: 'series',
    icon: <TvIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(seriesGroupLinks, hasPermission),
  };
  const discoverGroup: SidebarGroup = {
    key: 'discover',
    titleKey: 'discoverandrequest',
    icon: <SparklesIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(discoverGroupLinks, hasPermission),
  };
  const indexersGroup: SidebarGroup = {
    key: 'indexers',
    titleKey: 'indexers',
    icon: <ServerStackIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(indexersGroupLinks, hasPermission),
  };
  const downloadersGroup: SidebarGroup = {
    key: 'downloaders',
    titleKey: 'downloaders',
    icon: <ArrowDownTrayIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(downloadersGroupLinks, hasPermission),
  };
  const settingsGroup: SidebarGroup = {
    key: 'settings',
    titleKey: 'settings',
    icon: <CogIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(settingsGroupLinks, hasPermission),
  };
  const systemGroup: SidebarGroup = {
    key: 'system',
    titleKey: 'system',
    icon: <ComputerDesktopIcon className="mr-3 h-6 w-6" />,
    links: filterLinks(systemGroupLinks, hasPermission),
  };
  const visibleTopLevelLinks = filterLinks(topLevelLinks, hasPermission);
  const topLevelLink = (messagesKey: SidebarLinkProps['messagesKey']) =>
    visibleTopLevelLinks.find((link) => link.messagesKey === messagesKey);

  const groupItem = (group: SidebarGroup): NavItem | null =>
    group.links.length > 0 ? { type: 'group', group } : null;
  const linkItem = (messagesKey: SidebarLinkProps['messagesKey']): NavItem | null => {
    const link = topLevelLink(messagesKey);
    return link ? { type: 'link', link } : null;
  };

  // The sidebar's actual top-to-bottom order (#324): Discover & Request,
  // Indexers, Downloaders, Calendar, Movies, Series, Users, Settings, Docker.
  const navItems: NavItem[] = [
    groupItem(discoverGroup),
    groupItem(indexersGroup),
    groupItem(downloadersGroup),
    linkItem('calendar'),
    groupItem(moviesGroup),
    groupItem(seriesGroup),
    linkItem('users'),
    groupItem(settingsGroup),
    groupItem(systemGroup),
    linkItem('docker'),
  ].filter((item): item is NavItem => item !== null);

  // Per-group manual override: undefined means "none yet", so a group just
  // follows whether one of its own pages is the active route, letting
  // landing directly on e.g. /discover/movies or /downloaders/gluetun show
  // it expanded without a click. Discover & Request starts overridden to
  // collapsed (#324) since '/' is its own active route and would otherwise
  // always auto-expand it on first load.
  const [manualExpanded, setManualExpanded] = useState<Record<string, boolean>>({
    discover: false,
  });
  const isExpanded = (group: SidebarGroup) => {
    const groupActive = group.links.some((link) => router.pathname.match(link.activeRegExp));
    return manualExpanded[group.key] ?? groupActive;
  };
  const toggleExpanded = (group: SidebarGroup) =>
    setManualExpanded((prev) => ({ ...prev, [group.key]: !isExpanded(group) }));

  const renderBadge = (link: SidebarLinkProps, isActive: boolean) =>
    link.messagesKey === 'requests' &&
    pendingRequestsCount > 0 &&
    hasPermission(Permission.MANAGE_REQUESTS) && (
      <div className="ml-auto flex">
        <Badge
          className={`rounded-md bg-gradient-to-br ${
            isActive
              ? 'border-indigo-600 from-indigo-700 to-purple-700'
              : 'border-indigo-500 from-indigo-600 to-purple-600'
          }`}
        >
          {pendingRequestsCount}
        </Badge>
      </div>
    );

  const linkClassName = (isActive: boolean, indented: boolean) =>
    `group flex items-center rounded-md py-2 text-lg font-medium leading-6 transition duration-150 ease-in-out focus:outline-none ${
      indented ? 'pl-8 pr-2' : 'px-2'
    } ${
      isActive
        ? 'bg-gradient-to-br from-indigo-600 to-purple-600 text-white hover:from-indigo-500 hover:to-purple-500'
        : 'text-gray-700 hover:bg-gray-200 focus:bg-gray-200 dark:text-white dark:hover:bg-gray-700 dark:focus:bg-gray-700'
    } `;

  const mobileLinkClassName = (isActive: boolean, indented: boolean) =>
    `flex items-center rounded-md py-2 text-base font-medium leading-6 transition duration-150 ease-in-out focus:outline-none ${
      indented ? 'pl-8 pr-2' : 'px-2'
    } ${
      isActive
        ? 'bg-gradient-to-br from-indigo-600 to-purple-600 text-white hover:from-indigo-500 hover:to-purple-500'
        : 'text-gray-700 hover:bg-gray-200 focus:bg-gray-200 dark:text-white dark:hover:bg-gray-700 dark:focus:bg-gray-700'
    } `;

  return (
    <>
      <div className="lg:hidden">
        <Transition as={Fragment} show={open}>
          <div className="fixed inset-0 z-40 flex">
            <TransitionChild
              as="div"
              enter="transition-opacity ease-linear duration-300"
              enterFrom="opacity-0"
              enterTo="opacity-100"
              leave="transition-opacity ease-linear duration-300"
              leaveFrom="opacity-100"
              leaveTo="opacity-0"
            >
              <div className="fixed inset-0">
                <div className="absolute inset-0 bg-gray-500 opacity-75 dark:bg-gray-900 dark:opacity-90" />
              </div>
            </TransitionChild>
            <TransitionChild
              as="div"
              enter="transition-transform ease-in-out duration-300"
              enterFrom="-translate-x-full"
              enterTo="translate-x-0"
              leave="transition-transform ease-in-out duration-300"
              leaveFrom="translate-x-0"
              leaveTo="-translate-x-full"
            >
              <>
                <div className="sidebar relative flex h-full w-full max-w-xs flex-1 flex-col bg-gray-50 dark:bg-gray-800">
                  <div className="sidebar-close-button absolute right-0 -mr-14 p-1">
                    <button
                      className="flex h-12 w-12 items-center justify-center rounded-full focus:bg-gray-600 focus:outline-none"
                      aria-label="Close sidebar"
                      onClick={() => setClosed()}
                    >
                      <XMarkIcon className="h-6 w-6 text-white" />
                    </button>
                  </div>
                  <div
                    ref={navRef}
                    className="flex flex-1 flex-col overflow-y-auto pb-8 pt-4 sm:pb-4"
                  >
                    <div className="flex flex-shrink-0 items-center px-2">
                      <span className="w-full px-4 text-xl text-gray-900 dark:text-gray-50">
                        <Link href="/" className="relative block h-24 w-64">
                          <Image
                            src="/logo_full_light.svg"
                            alt="Logo"
                            fill
                            className="dark:hidden"
                          />
                          <Image
                            src="/logo_full.svg"
                            alt="Logo"
                            fill
                            className="hidden dark:block"
                          />
                        </Link>
                      </span>
                    </div>
                    <nav className="mt-10 flex-1 space-y-1 px-4">
                      {navItems.map((item) => {
                        if (item.type === 'link') {
                          const sidebarLink = item.link;
                          const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                          return (
                            <Link
                              key={`mobile-${sidebarLink.messagesKey}`}
                              href={sidebarLink.href}
                              onClick={() => setClosed()}
                              className={mobileLinkClassName(isActive, false)}
                            >
                              {sidebarLink.svgIcon}
                              {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                            </Link>
                          );
                        }
                        const group = item.group;
                        const expanded = isExpanded(group);
                        return (
                          <div key={`mobile-group-${group.key}`}>
                            <button
                              type="button"
                              onClick={() => toggleExpanded(group)}
                              className={mobileLinkClassName(false, false) + 'w-full'}
                            >
                              <span className="flex items-center">
                                {group.icon}
                                {intl.formatMessage(menuMessages[group.titleKey])}
                              </span>
                            </button>
                            {expanded && (
                              <div className="space-y-1">
                                {group.links.map((sidebarLink) => {
                                  const isActive = !!router.pathname.match(
                                    sidebarLink.activeRegExp
                                  );
                                  return (
                                    <Link
                                      key={`mobile-${sidebarLink.messagesKey}`}
                                      href={sidebarLink.href}
                                      onClick={() => setClosed()}
                                      className={mobileLinkClassName(isActive, true)}
                                    >
                                      {sidebarLink.svgIcon}
                                      {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                                      {renderBadge(sidebarLink, isActive)}
                                    </Link>
                                  );
                                })}
                              </div>
                            )}
                          </div>
                        );
                      })}
                    </nav>
                    <div className="flex-shrink-0 px-2 pt-3">
                      <VersionStatus />
                    </div>
                  </div>
                </div>
                <div className="w-14 flex-shrink-0" />
              </>
            </TransitionChild>
          </div>
        </Transition>
      </div>

      <div className="fixed bottom-0 left-0 top-0 z-30 hidden lg:flex lg:flex-shrink-0">
        <div className="sidebar flex w-64 flex-col">
          <div className="flex h-0 flex-1 flex-col">
            <div className="flex flex-1 flex-col overflow-y-auto pb-4">
              <div className="flex flex-shrink-0 items-center">
                <span className="w-full px-4 py-2 text-2xl text-gray-900 dark:text-gray-50">
                  <Link href="/" className="relative block h-24">
                    <Image
                      src="/logo_full_light.svg"
                      alt="Logo"
                      fill
                      loading="eager"
                      className="dark:hidden"
                    />
                    <Image
                      src="/logo_full.svg"
                      alt="Logo"
                      fill
                      loading="eager"
                      className="hidden dark:block"
                    />
                  </Link>
                </span>
              </div>
              <nav className="mt-8 flex-1 space-y-1 px-4">
                {navItems.map((item) => {
                  if (item.type === 'link') {
                    const sidebarLink = item.link;
                    const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                    return (
                      <Link
                        key={`desktop-${sidebarLink.messagesKey}`}
                        href={sidebarLink.href}
                        className={linkClassName(isActive, false)}
                      >
                        {sidebarLink.svgIcon}
                        {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                      </Link>
                    );
                  }
                  const group = item.group;
                  const expanded = isExpanded(group);
                  return (
                    <div key={`desktop-group-${group.key}`}>
                      <button
                        type="button"
                        onClick={() => toggleExpanded(group)}
                        className={linkClassName(false, false) + 'w-full'}
                      >
                        <span className="flex items-center">
                          {group.icon}
                          {intl.formatMessage(menuMessages[group.titleKey])}
                        </span>
                      </button>
                      {expanded && (
                        <div className="space-y-1">
                          {group.links.map((sidebarLink) => {
                            const isActive = !!router.pathname.match(sidebarLink.activeRegExp);
                            return (
                              <Link
                                key={`desktop-${sidebarLink.messagesKey}`}
                                href={sidebarLink.href}
                                className={linkClassName(isActive, true)}
                              >
                                {sidebarLink.svgIcon}
                                {intl.formatMessage(menuMessages[sidebarLink.messagesKey])}
                                {renderBadge(sidebarLink, isActive)}
                              </Link>
                            );
                          })}
                        </div>
                      )}
                    </div>
                  );
                })}
              </nav>
              <div className="flex-shrink-0 px-4 pb-2 pt-3">
                <VersionStatus />
              </div>
            </div>
          </div>
        </div>
      </div>
    </>
  );
};

export default Sidebar;
