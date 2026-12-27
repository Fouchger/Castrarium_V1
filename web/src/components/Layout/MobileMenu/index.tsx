import Badge from '@app/components/Common/Badge';
import { menuMessages } from '@app/components/Layout/Sidebar';
import { Permission, useUser } from '@app/hooks/useUser';
import {
  CalendarIcon,
  ClockIcon,
  CogIcon,
  FilmIcon,
  SparklesIcon,
  TvIcon,
  UsersIcon,
} from '@heroicons/react/24/outline';
import {
  CalendarIcon as FilledCalendarIcon,
  ClockIcon as FilledClockIcon,
  CogIcon as FilledCogIcon,
  FilmIcon as FilledFilmIcon,
  SparklesIcon as FilledSparklesIcon,
  TvIcon as FilledTvIcon,
  UsersIcon as FilledUsersIcon,
} from '@heroicons/react/24/solid';
import Link from 'next/link';
import { useRouter } from 'next/router';
import { cloneElement, type JSX } from 'react';
import { useIntl } from 'react-intl';

interface MobileMenuProps {
  pendingRequestsCount: number;
}

interface MenuLink {
  href: string;
  svgIcon: JSX.Element;
  svgIconSelected: JSX.Element;
  messagesKey: keyof typeof menuMessages;
  activeRegExp: RegExp;
  requiredPermission?: Permission | Permission[];
  permissionType?: 'and' | 'or';
}

// Trimmed from upstream: no Blocklist/Issues entries (those subsystems
// aren't part of this rewrite yet) and no expandable "more" overflow panel,
// since the bar fits all of its links.
const MobileMenu = ({ pendingRequestsCount }: MobileMenuProps) => {
  const intl = useIntl();
  const { hasPermission } = useUser();
  const router = useRouter();

  const menuLinks: MenuLink[] = [
    {
      href: '/',
      messagesKey: 'dashboard',
      svgIcon: <SparklesIcon className="h-6 w-6" />,
      svgIconSelected: <FilledSparklesIcon className="h-6 w-6" />,
      activeRegExp: /^\/(discover\/?)?$/,
    },
    {
      href: '/calendar',
      messagesKey: 'calendar',
      svgIcon: <CalendarIcon className="h-6 w-6" />,
      svgIconSelected: <FilledCalendarIcon className="h-6 w-6" />,
      activeRegExp: /^\/calendar/,
    },
    {
      href: '/discover/movies',
      messagesKey: 'browsemovies',
      svgIcon: <FilmIcon className="h-6 w-6" />,
      svgIconSelected: <FilledFilmIcon className="h-6 w-6" />,
      activeRegExp: /^\/discover\/movies$/,
    },
    {
      href: '/discover/tv',
      messagesKey: 'browsetv',
      svgIcon: <TvIcon className="h-6 w-6" />,
      svgIconSelected: <FilledTvIcon className="h-6 w-6" />,
      activeRegExp: /^\/discover\/tv$/,
    },
    {
      href: '/requests',
      messagesKey: 'requests',
      svgIcon: <ClockIcon className="h-6 w-6" />,
      svgIconSelected: <FilledClockIcon className="h-6 w-6" />,
      activeRegExp: /^\/requests/,
    },
    {
      href: '/users',
      messagesKey: 'users',
      svgIcon: <UsersIcon className="h-6 w-6" />,
      svgIconSelected: <FilledUsersIcon className="h-6 w-6" />,
      activeRegExp: /^\/users/,
      requiredPermission: Permission.MANAGE_USERS,
    },
    {
      href: '/settings',
      messagesKey: 'settings',
      svgIcon: <CogIcon className="h-6 w-6" />,
      svgIconSelected: <FilledCogIcon className="h-6 w-6" />,
      activeRegExp: /^\/settings/,
      requiredPermission: Permission.ADMIN,
    },
  ];

  const filteredLinks = menuLinks.filter(
    (link) =>
      !link.requiredPermission ||
      hasPermission(link.requiredPermission, {
        type: link.permissionType ?? 'and',
      })
  );

  return (
    <div className="fixed bottom-0 left-0 right-0 z-50">
      <div className="padding-bottom-safe border-t border-gray-300 bg-white/90 backdrop-blur dark:border-gray-600 dark:bg-gray-800/90">
        <div className="flex h-full items-center justify-between px-6 py-4 text-gray-700 dark:text-gray-100">
          {filteredLinks.map((link) => {
            const isActive = router.pathname.match(link.activeRegExp);
            return (
              <Link
                key={`mobile-menu-link-${link.href}`}
                href={link.href}
                className={`relative flex flex-col items-center space-y-1 ${
                  isActive ? 'text-indigo-500' : ''
                }`}
              >
                {cloneElement(isActive ? link.svgIconSelected : link.svgIcon, {
                  className: 'h-6 w-6',
                })}
                {link.href === '/requests' &&
                  pendingRequestsCount > 0 &&
                  hasPermission(Permission.MANAGE_REQUESTS) && (
                    <div className="absolute bottom-3 left-3">
                      <Badge
                        className={`flex ${
                          pendingRequestsCount > 99 ? 'w-6' : 'w-4'
                        } h-4 items-center justify-center !px-[5px] !py-[7px] text-[8px] ${
                          isActive
                            ? 'border-indigo-600 bg-gradient-to-br from-indigo-700 to-purple-700'
                            : 'border-indigo-500 bg-gradient-to-br from-indigo-600 to-purple-600'
                        }`}
                      >
                        {pendingRequestsCount > 99 ? '99+' : pendingRequestsCount}
                      </Badge>
                    </div>
                  )}
                <span className="text-[10px]">
                  {intl.formatMessage(menuMessages[link.messagesKey])}
                </span>
              </Link>
            );
          })}
        </div>
      </div>
    </div>
  );
};

export default MobileMenu;
