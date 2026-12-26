// Prowlarr's page chrome -- toolbar, menus, labels, sortable headers, modals,
// jump bar -- restyled with Castrarium's Tailwind theme.
import type { Column, Sort } from '@app/components/Indexers/shared';
import defineMessages from '@app/utils/defineMessages';
import {
  Dialog,
  DialogPanel,
  Menu,
  MenuButton,
  MenuItem,
  MenuItems,
  Popover,
  PopoverButton,
  PopoverPanel,
} from '@headlessui/react';
import {
  ArrowPathIcon,
  Bars3Icon,
  CheckIcon,
  ChevronDownIcon,
  ChevronUpIcon,
  XMarkIcon,
} from '@heroicons/react/24/solid';
import { useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers.ui', {
  close: 'Close',
  public: 'Public',
  semiPrivate: 'Semi-Private',
  private: 'Private',
  none: 'None',
  any: 'Any',
  selected: '{count} selected',
  tableOptions: 'Table Options',
  columns: 'Columns',
  columnsHelp: 'Choose which columns are visible and which order they appear in',
  pageSize: 'Page Size',
  pageSizeHelp: 'Number of items to show on each page',
  moveUp: 'Move up',
  moveDown: 'Move down',
});

export const Toolbar = ({ children }: { children: React.ReactNode }) => (
  <div className="sticky top-16 z-[5] -mx-4 flex min-h-[3.75rem] flex-wrap items-stretch justify-between bg-gray-600 text-white dark:bg-gray-800">
    {children}
  </div>
);

export const ToolbarSection = ({ children }: { children: React.ReactNode }) => (
  <div className="flex items-stretch">{children}</div>
);

export const ToolbarSeparator = () => (
  <span className="mx-3 my-3 w-px bg-white/30" />
);

const toolbarClass =
  'flex min-w-[3.75rem] flex-col items-center justify-center px-1 py-1 text-[11px] leading-tight transition hover:text-indigo-300 focus:outline-none disabled:cursor-not-allowed disabled:opacity-50';

export const ToolbarButton = ({
  label,
  icon: Icon,
  spinning,
  ...props
}: {
  label: string;
  icon: React.ElementType;
  spinning?: boolean;
} & React.ButtonHTMLAttributes<HTMLButtonElement>) => (
  <button type="button" className={toolbarClass} {...props}>
    {spinning ? (
      <ArrowPathIcon className="h-5 w-5 animate-spin" />
    ) : (
      <Icon className="h-5 w-5" />
    )}
    <span className="mt-1 max-w-[4.5rem] !whitespace-normal">{label}</span>
  </button>
);

export interface MenuOption {
  key: string;
  label: string;
}

// ToolbarMenu is Prowlarr's Sort and Filter dropdown.
export const ToolbarMenu = ({
  label,
  icon: Icon,
  options,
  selected,
  ascending,
  disabled,
  onSelect,
}: {
  label: string;
  icon: React.ElementType;
  options: MenuOption[];
  selected: string;
  ascending?: boolean;
  disabled?: boolean;
  onSelect: (key: string) => void;
}) => (
  <Menu as="div" className="relative flex">
    <MenuButton className={toolbarClass} disabled={disabled}>
      <Icon className="h-5 w-5" />
      <span className="mt-1 flex items-center">
        {label}
        <ChevronDownIcon className="ml-0.5 h-3 w-3" />
      </span>
    </MenuButton>
    <MenuItems className="absolute right-0 top-full z-20 max-h-96 w-48 overflow-y-auto rounded-md bg-white py-1 text-sm text-gray-800 shadow-lg ring-1 ring-gray-300 focus:outline-none dark:bg-gray-700 dark:text-gray-100 dark:ring-gray-600">
      {options.map((o) => (
        <MenuItem key={o.key}>
          <button
            type="button"
            onClick={() => onSelect(o.key)}
            className="flex w-full items-center justify-between px-3 py-2 text-left data-[focus]:bg-indigo-600 data-[focus]:text-white"
          >
            {o.label}
            {o.key === selected &&
              (ascending === undefined ? (
                <CheckIcon className="h-4 w-4" />
              ) : ascending ? (
                <ChevronUpIcon className="h-4 w-4" />
              ) : (
                <ChevronDownIcon className="h-4 w-4" />
              ))}
          </button>
        </MenuItem>
      ))}
    </MenuItems>
  </Menu>
);

export const Label = ({
  children,
  tone = 'default',
  title,
}: {
  children: React.ReactNode;
  tone?:
    | 'default'
    | 'success'
    | 'danger'
    | 'warning'
    | 'info'
    | 'torrent'
    | 'usenet';
  title?: string;
}) => (
  <span
    title={title}
    className={`mr-1 inline-block whitespace-nowrap rounded-sm px-1.5 py-0.5 text-xs font-semibold leading-4 text-white ${
      {
        default: 'bg-gray-500',
        success: 'bg-green-600',
        danger: 'bg-red-500',
        warning: 'bg-orange-500',
        info: 'bg-cyan-600',
        torrent: 'bg-green-700',
        usenet: 'bg-cyan-600',
      }[tone]
    }`}
  >
    {children}
  </span>
);

export const ProtocolLabel = ({ protocol }: { protocol: string }) => (
  <Label tone={protocol === 'usenet' ? 'usenet' : 'torrent'}>
    {protocol === 'usenet' ? 'nzb' : 'torrent'}
  </Label>
);

export const PrivacyLabel = ({ privacy }: { privacy: string }) => {
  const intl = useIntl();
  if (privacy === 'private') {
    return <Label tone="info">{intl.formatMessage(messages.private)}</Label>;
  }
  if (privacy.startsWith('semi')) {
    return (
      <Label tone="warning">{intl.formatMessage(messages.semiPrivate)}</Label>
    );
  }
  return <Label tone="danger">{intl.formatMessage(messages.public)}</Label>;
};

export const CategoryLabels = ({
  categories,
}: {
  categories: { id: number; name: string }[];
}) => {
  const intl = useIntl();
  return (
    <>
      {categories.map((c) => (
        <Label key={c.id} title={`${c.id}`}>
          {c.name}
        </Label>
      ))}
      {categories.length === 0 && (
        <Label>{intl.formatMessage(messages.none)}</Label>
      )}
    </>
  );
};

export const SortHeader = ({
  name,
  sort,
  onSort,
  children,
  className = '',
}: {
  name?: string;
  sort?: Sort;
  onSort?: (key: string) => void;
  children?: React.ReactNode;
  className?: string;
}) => (
  <th
    className={`whitespace-nowrap px-3 py-3 text-left text-sm font-bold ${className}`}
    aria-sort={
      name && sort?.key === name
        ? sort.ascending
          ? 'ascending'
          : 'descending'
        : undefined
    }
  >
    {name && onSort ? (
      <button
        type="button"
        className="inline-flex items-center font-bold hover:text-indigo-400"
        onClick={() => onSort(name)}
      >
        {children}
        {sort?.key === name &&
          (sort.ascending ? (
            <ChevronUpIcon className="ml-1 h-3.5 w-3.5" />
          ) : (
            <ChevronDownIcon className="ml-1 h-3.5 w-3.5" />
          ))}
      </button>
    ) : (
      children
    )}
  </th>
);

export const DataTable = ({
  head,
  children,
}: {
  head: React.ReactNode;
  children: React.ReactNode;
}) => (
  <div className="overflow-x-auto">
    <table className="min-w-full text-sm">
      <thead>
        <tr>{head}</tr>
      </thead>
      <tbody className="divide-y divide-gray-200 border-t border-gray-200 dark:divide-gray-700 dark:border-gray-700">
        {children}
      </tbody>
    </table>
  </div>
);

export const rowClass = 'hover:bg-white dark:hover:bg-gray-800';
export const cellClass = 'px-3 py-2 align-middle';
export const linkClass = 'text-left hover:text-indigo-400 hover:underline';
export const iconClass =
  'inline-flex items-center rounded p-1.5 text-gray-500 hover:text-indigo-500 disabled:opacity-40 dark:text-gray-300 dark:hover:text-white';

export const JumpBar = ({
  characters,
  onJump,
}: {
  characters: string[];
  onJump: (c: string) => void;
}) => (
  <nav className="sticky top-32 ml-2 flex max-h-[calc(100vh-9rem)] w-9 flex-shrink-0 flex-col self-start overflow-y-auto border-l border-gray-200 dark:border-gray-700">
    {characters.map((c) => (
      <button
        key={c}
        type="button"
        onClick={() => onJump(c)}
        className="border-b border-gray-200 py-2 text-center text-sm font-bold hover:text-indigo-400 dark:border-gray-700"
      >
        {c}
      </button>
    ))}
  </nav>
);

export const PModal = ({
  title,
  onClose,
  children,
  footerLeft,
  footer,
  wide,
}: {
  title: string;
  onClose: () => void;
  children: React.ReactNode;
  footerLeft?: React.ReactNode;
  footer?: React.ReactNode;
  wide?: boolean;
}) => {
  const intl = useIntl();
  return (
    <Dialog open onClose={onClose} className="relative z-50">
      <div className="fixed inset-0 bg-gray-900/70" aria-hidden="true" />
      <div className="fixed inset-0 flex items-center justify-center p-2 sm:p-4">
        <DialogPanel
          className={`flex max-h-full w-full flex-col rounded-lg bg-white text-sm text-gray-800 shadow-xl ring-1 ring-gray-300 dark:bg-gray-800 dark:text-gray-200 dark:ring-gray-700 ${
            wide ? 'max-w-5xl' : 'max-w-2xl'
          }`}
        >
          <div className="flex items-center justify-between border-b border-gray-200 px-6 py-4 dark:border-gray-700">
            <h2 className="truncate text-lg font-semibold">{title}</h2>
            <button
              type="button"
              className={iconClass}
              onClick={onClose}
              aria-label={intl.formatMessage(messages.close)}
            >
              <XMarkIcon className="h-5 w-5" />
            </button>
          </div>
          <div className="min-h-0 flex-1 overflow-y-auto px-6 py-4">
            {children}
          </div>
          {(footer || footerLeft) && (
            <div className="flex flex-wrap items-center justify-between gap-2 border-t border-gray-200 px-6 py-4 dark:border-gray-700">
              <div className="flex items-center gap-2">{footerLeft}</div>
              <div className="ml-auto flex items-center gap-2">{footer}</div>
            </div>
          )}
        </DialogPanel>
      </div>
    </Dialog>
  );
};

export const FormRow = ({
  label,
  help,
  htmlFor,
  children,
}: {
  label: string;
  help?: string;
  htmlFor?: string;
  children: React.ReactNode;
}) => (
  <div className="mb-4 sm:grid sm:grid-cols-3 sm:gap-4">
    <label htmlFor={htmlFor} className="font-semibold sm:pt-2 sm:text-right">
      {label}
    </label>
    <div className="sm:col-span-2">
      <div className="flex">{children}</div>
      {help && (
        <p className="mt-1 text-xs text-gray-500 dark:text-gray-400">{help}</p>
      )}
    </div>
  </div>
);

// MultiSelect is Prowlarr's checkbox dropdown, used for filters and for the
// Search page's indexer and category pickers.
export const MultiSelect = ({
  label,
  options,
  value,
  onChange,
  placeholder,
  up,
}: {
  label: string;
  options: { key: string | number; label: string; child?: boolean }[];
  value: (string | number)[];
  onChange: (value: (string | number)[]) => void;
  placeholder?: string;
  up?: boolean;
}) => {
  const intl = useIntl();
  const names = options
    .filter((o) => value.includes(o.key))
    .map((o) => o.label);
  return (
    <Popover className="relative w-full">
      <PopoverButton
        aria-label={label}
        className="flex w-full items-center justify-between rounded-md border border-gray-300 bg-white px-3 py-2 text-left text-sm dark:border-gray-500 dark:bg-gray-700"
      >
        <span className="truncate">
          {names.length > 3
            ? intl.formatMessage(messages.selected, { count: names.length })
            : names.join(', ') ||
              (placeholder ?? intl.formatMessage(messages.any))}
        </span>
        <ChevronDownIcon className="ml-2 h-4 w-4 flex-shrink-0" />
      </PopoverButton>
      <PopoverPanel
        className={`absolute left-0 z-30 max-h-64 w-full min-w-48 overflow-y-auto rounded-md bg-white py-1 shadow-lg ring-1 ring-gray-300 dark:bg-gray-700 dark:ring-gray-600 ${
          up ? 'bottom-full mb-1' : 'mt-1'
        }`}
      >
        {options.map((o) => (
          <label
            key={o.key}
            className={`flex cursor-pointer items-center gap-2 px-3 py-1.5 hover:bg-indigo-600 hover:text-white ${
              o.child ? 'pl-8' : ''
            }`}
          >
            <input
              type="checkbox"
              checked={value.includes(o.key)}
              onChange={() =>
                onChange(
                  value.includes(o.key)
                    ? value.filter((v) => v !== o.key)
                    : [...value, o.key]
                )
              }
            />
            {o.label}
          </label>
        ))}
      </PopoverPanel>
    </Popover>
  );
};

export const TableOptionsModal = ({
  columns,
  labels,
  onChange,
  onClose,
  pageSize,
  onPageSize,
}: {
  columns: Column[];
  labels: Record<string, string>;
  onChange: (columns: Column[]) => void;
  onClose: () => void;
  pageSize?: number;
  onPageSize?: (size: number) => void;
}) => {
  const intl = useIntl();
  const [dragging, setDragging] = useState<number | null>(null);
  const move = (from: number, to: number) => {
    if (to < 0 || to >= columns.length || from === to) {
      return;
    }
    const next = [...columns];
    next.splice(to, 0, ...next.splice(from, 1));
    onChange(next);
  };
  return (
    <PModal
      title={intl.formatMessage(messages.tableOptions)}
      onClose={onClose}
      footer={
        <button
          type="button"
          className="rounded-md border border-gray-300 px-4 py-2 dark:border-gray-600"
          onClick={onClose}
        >
          {intl.formatMessage(messages.close)}
        </button>
      }
    >
      {onPageSize && (
        <FormRow
          label={intl.formatMessage(messages.pageSize)}
          help={intl.formatMessage(messages.pageSizeHelp)}
          htmlFor="pageSize"
        >
          <input
            id="pageSize"
            type="number"
            min={5}
            max={250}
            defaultValue={pageSize}
            onBlur={(e) =>
              onPageSize(
                Math.min(250, Math.max(5, Number(e.target.value) || 25))
              )
            }
          />
        </FormRow>
      )}
      <FormRow
        label={intl.formatMessage(messages.columns)}
        help={intl.formatMessage(messages.columnsHelp)}
      >
        <ul className="w-full">
          {columns.map((column, i) => (
            <li
              key={column.name}
              draggable
              onDragStart={() => setDragging(i)}
              onDragOver={(e) => e.preventDefault()}
              onDrop={() => dragging !== null && move(dragging, i)}
              className="mb-1 flex cursor-grab items-center gap-2 rounded border border-gray-300 px-2 py-1 dark:border-gray-600"
            >
              <label className="flex flex-1 items-center gap-2">
                <input
                  type="checkbox"
                  checked={column.visible}
                  onChange={() =>
                    onChange(
                      columns.map((c) =>
                        c.name === column.name
                          ? { ...c, visible: !c.visible }
                          : c
                      )
                    )
                  }
                />
                {labels[column.name]}
              </label>
              <button
                type="button"
                className={iconClass}
                aria-label={intl.formatMessage(messages.moveUp)}
                disabled={i === 0}
                onClick={() => move(i, i - 1)}
              >
                <ChevronUpIcon className="h-4 w-4" />
              </button>
              <button
                type="button"
                className={iconClass}
                aria-label={intl.formatMessage(messages.moveDown)}
                disabled={i === columns.length - 1}
                onClick={() => move(i, i + 1)}
              >
                <ChevronDownIcon className="h-4 w-4" />
              </button>
              <Bars3Icon className="h-4 w-4 text-gray-400" />
            </li>
          ))}
        </ul>
      </FormRow>
    </PModal>
  );
};
