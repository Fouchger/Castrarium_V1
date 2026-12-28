import Modal from '@app/components/Common/Modal';
import useToasts from '@app/hooks/useToasts';
import { XMarkIcon } from '@heroicons/react/24/outline';
import { PlusCircleIcon } from '@heroicons/react/24/solid';
import { Transition } from '@headlessui/react';
import axios from 'axios';
import { Fragment, useState, type ReactNode } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import messages from './messages';

export const card =
  'flex flex-col gap-2 rounded-lg bg-gray-100 p-4 text-left ring-1 ring-gray-300 dark:bg-gray-800 dark:ring-gray-700';
export const chip = 'rounded px-2 py-0.5 text-xs';
export const plainChip = `${chip} bg-gray-200 text-gray-700 dark:bg-gray-700 dark:text-gray-200`;

export const Section = ({
  title,
  description,
  children,
}: {
  title: string;
  description: string;
  children: ReactNode;
}) => (
  <section className="mb-10" aria-label={title}>
    <h3 className="heading">{title}</h3>
    <p className="description mb-4">{description}</p>
    {children}
  </section>
);

export const AddCard = ({
  text,
  onClick,
}: {
  text: string;
  onClick: () => void;
}) => (
  <button
    type="button"
    onClick={onClick}
    aria-label={text}
    title={text}
    className="flex min-h-24 items-center justify-center rounded-lg border-2 border-dashed border-gray-300 text-gray-400 hover:border-indigo-500 hover:text-indigo-500 dark:border-gray-600"
  >
    <PlusCircleIcon className="h-10 w-10" />
  </button>
);

export const Row = ({
  label,
  help,
  children,
}: {
  label: string;
  help?: string;
  children: ReactNode;
}) => (
  <div className="mb-3 sm:grid sm:grid-cols-4 sm:gap-4">
    <div className="pt-1 font-bold">{label}</div>
    <div className="sm:col-span-3">
      {children}
      {help && <p className="mt-1 text-xs text-gray-500">{help}</p>}
    </div>
  </div>
);

// TermInput edits a list of terms. A term may hold commas (a regular
// expression), so only Enter or leaving the box adds it.
export const TermInput = ({
  name,
  terms,
  onChange,
}: {
  name: string;
  terms: string[];
  onChange: (terms: string[]) => void;
}) => {
  const intl = useIntl();
  const [value, setValue] = useState('');
  const add = () => {
    const term = value.trim();
    if (term && !terms.includes(term)) onChange([...terms, term]);
    setValue('');
  };
  return (
    <div>
      {terms.length > 0 && (
        <div className="mb-2 flex flex-wrap gap-1">
          {terms.map((term) => (
            <button
              key={term}
              type="button"
              className={`${plainChip} flex items-center gap-1`}
              aria-label={intl.formatMessage(messages.remove, { name: term })}
              onClick={() => onChange(terms.filter((t) => t !== term))}
            >
              {term}
              <XMarkIcon className="h-3 w-3" />
            </button>
          ))}
        </div>
      )}
      <input
        type="text"
        aria-label={name}
        value={value}
        placeholder={intl.formatMessage(messages.addterm)}
        onChange={(e) => setValue(e.target.value)}
        onBlur={add}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            add();
          }
        }}
        className="w-full rounded-md"
      />
    </div>
  );
};

export interface Tag {
  id: number;
  label: string;
}

export const useTags = () => useSWR<Tag[]>('/api/v1/tag');

export const tagNames = (ids: number[], tags?: Tag[]) =>
  ids.map((id) => tags?.find((t) => t.id === id)?.label ?? String(id));

export const TagPicker = ({
  name,
  selected,
  onChange,
}: {
  name: string;
  selected: number[];
  onChange: (ids: number[]) => void;
}) => {
  const intl = useIntl();
  const { data: tags, mutate } = useTags();
  const [value, setValue] = useState('');
  const add = async () => {
    const wanted = value.trim();
    if (!wanted) return;
    const { data } = await axios.post<Tag>('/api/v1/tag', { label: wanted });
    await mutate();
    if (!selected.includes(data.id)) onChange([...selected, data.id]);
    setValue('');
  };
  return (
    <div>
      <div className="mb-2 flex flex-wrap gap-2">
        {tags?.map((tag) => (
          <label key={tag.id} className="flex items-center gap-1">
            <input
              type="checkbox"
              checked={selected.includes(tag.id)}
              onChange={(e) =>
                onChange(
                  e.target.checked
                    ? [...selected, tag.id]
                    : selected.filter((id) => id !== tag.id)
                )
              }
            />
            {tag.label}
          </label>
        ))}
      </div>
      <input
        type="text"
        aria-label={`${name}: ${intl.formatMessage(messages.addtag)}`}
        placeholder={intl.formatMessage(messages.addtag)}
        value={value}
        onChange={(e) => setValue(e.target.value)}
        onKeyDown={(e) => {
          if (e.key === 'Enter') {
            e.preventDefault();
            add();
          }
        }}
        className="w-full rounded-md"
      />
    </div>
  );
};

// ProfileDialog is the editor's frame. Deleting is confirmed in place, as a
// second dialog over this one would close both.
export const ProfileDialog = ({
  title,
  onClose,
  onSave,
  onDelete,
  deleteTitle,
  deleteMessage,
  deleteDisabledReason,
  wide,
  children,
}: {
  title: string;
  onClose: () => void;
  onSave: () => Promise<unknown>;
  onDelete?: () => Promise<unknown>;
  deleteTitle?: string;
  deleteMessage?: string;
  deleteDisabledReason?: string;
  wide?: boolean;
  children: ReactNode;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [confirming, setConfirming] = useState(false);
  const [busy, setBusy] = useState(false);

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await action();
      onClose();
    } catch (e) {
      addToast(
        (axios.isAxiosError(e) && e.response?.data?.message) ||
          intl.formatMessage(messages.failed),
        { appearance: 'error', autoDismiss: true }
      );
      setBusy(false);
    }
  };

  return (
    <Transition
      as={Fragment}
      show
      appear
      enter="transition-opacity duration-300"
      enterFrom="opacity-0"
      enterTo="opacity-100"
    >
      <Modal
        title={confirming ? deleteTitle : title}
        onCancel={confirming ? () => setConfirming(false) : onClose}
        cancelText={intl.formatMessage(messages.cancel)}
        onOk={() => run(confirming && onDelete ? onDelete : onSave)}
        okText={intl.formatMessage(
          confirming ? messages.delete : messages.save
        )}
        okButtonType={confirming ? 'danger' : 'primary'}
        okDisabled={busy}
        onTertiary={
          onDelete && !confirming && !deleteDisabledReason
            ? () => setConfirming(true)
            : undefined
        }
        tertiaryText={intl.formatMessage(messages.delete)}
        tertiaryButtonType="danger"
        backgroundClickable={false}
        dialogClass={wide ? '!max-w-5xl' : undefined}
      >
        {confirming ? (
          <p>{deleteMessage}</p>
        ) : (
          <>
            {children}
            {deleteDisabledReason && (
              <p className="mt-3 text-xs text-yellow-600">
                {deleteDisabledReason}
              </p>
            )}
          </>
        )}
      </Modal>
    </Transition>
  );
};
