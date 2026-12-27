// Ported from Sonarr's page toolbar and its View, Sort and Filter menus.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import { Menu, MenuButton, MenuItem, MenuItems } from '@headlessui/react';
import { CheckIcon } from '@heroicons/react/24/outline';
import type { ComponentType, SVGProps } from 'react';

type Icon = ComponentType<SVGProps<SVGSVGElement>>;

export const ToolbarButton = ({
  label,
  icon: IconComponent,
  onClick,
  disabled,
  spinning,
}: {
  label: string;
  icon: Icon;
  onClick: () => void;
  disabled?: boolean;
  spinning?: boolean;
}) => (
  <button
    type="button"
    onClick={onClick}
    disabled={disabled}
    className="flex min-w-16 flex-col items-center gap-1 px-2 py-1 text-xs text-gray-700 hover:text-indigo-500 disabled:opacity-40 dark:text-gray-300"
  >
    <IconComponent className={`h-5 w-5 ${spinning ? 'animate-spin' : ''}`} />
    <span className="whitespace-nowrap">{label}</span>
  </button>
);

export const ToolbarMenu = ({
  label,
  icon: IconComponent,
  disabled,
  items,
}: {
  label: string;
  icon: Icon;
  disabled?: boolean;
  items: ({
    key: string;
    label: string;
    selected?: boolean;
    mark?: string;
    onClick: () => void;
  } | null)[];
}) => (
  <Menu>
    <MenuButton
      disabled={disabled}
      className="flex min-w-16 flex-col items-center gap-1 px-2 py-1 text-xs text-gray-700 hover:text-indigo-500 disabled:opacity-40 dark:text-gray-300"
    >
      <IconComponent className="h-5 w-5" />
      <span>{label}</span>
    </MenuButton>
    <MenuItems
      anchor="bottom end"
      className="z-40 max-h-96 w-56 rounded-md bg-white py-1 text-sm shadow-lg ring-1 ring-gray-200 focus:outline-none dark:bg-gray-700 dark:ring-gray-600"
    >
      {items.map((item, i) =>
        item === null ? (
          <div
            key={`divider-${i}`}
            className="my-1 border-t border-gray-200 dark:border-gray-600"
          />
        ) : (
          <MenuItem key={item.key}>
            <button
              type="button"
              onClick={item.onClick}
              className="flex w-full items-center justify-between px-3 py-1.5 text-left text-gray-800 data-[focus]:bg-indigo-600 data-[focus]:text-white dark:text-gray-200"
            >
              <span>{item.label}</span>
              {item.selected &&
                (item.mark ? (
                  <span>{item.mark}</span>
                ) : (
                  <CheckIcon className="h-4 w-4" />
                ))}
            </button>
          </MenuItem>
        )
      )}
    </MenuItems>
  </Menu>
);
