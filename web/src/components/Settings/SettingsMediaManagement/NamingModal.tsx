// Ported from Sonarr's and Radarr's NamingModal.tsx and NamingOption.tsx.
import Modal from '@app/components/Common/Modal';
import { Transition } from '@headlessui/react';
import { Fragment, useRef, useState } from 'react';
import { useIntl } from 'react-intl';
import messages from './messages';
import { tokenGroups, type TokenOptions } from './tokens';

const separators = [
  { key: ' ', label: 'space' },
  { key: '.', label: 'period' },
  { key: '_', label: 'underscore' },
  { key: '-', label: 'dash' },
] as const;

const cases = [
  { key: 'title', label: 'defaultcase' },
  { key: 'lower', label: 'lowercase' },
  { key: 'upper', label: 'uppercase' },
] as const;

type TokenCase = (typeof cases)[number]['key'];

const inCase = (value: string, tokenCase: TokenCase) =>
  tokenCase === 'lower'
    ? value.toLowerCase()
    : tokenCase === 'upper'
      ? value.toUpperCase()
      : value;

const NamingModal = ({
  value,
  options,
  onChange,
  onClose,
}: {
  value: string;
  options: TokenOptions;
  onChange: (value: string) => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const input = useRef<HTMLInputElement>(null);
  const [separator, setSeparator] = useState<string>(' ');
  const [tokenCase, setTokenCase] = useState<TokenCase>('title');
  const [selection, setSelection] = useState<[number, number] | null>(null);
  // Footnotes hold literal braces, which react-intl must not read as values.
  const text = (key: keyof typeof messages) =>
    intl.formatMessage(messages[key]).replace(/`/g, '');

  const insert = (token: string, replaces?: boolean) => {
    const wanted = inCase(token.replace(/ /g, separator), tokenCase);
    if (replaces) {
      onChange(wanted);
      return;
    }
    const [start, end] = selection ?? [value.length, value.length];
    onChange(value.slice(0, start) + wanted + value.slice(end));
    setSelection([start + wanted.length, start + wanted.length]);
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
        title={intl.formatMessage(
          options.file || options.episode
            ? messages.filenametokens
            : messages.foldernametokens
        )}
        onCancel={onClose}
        cancelText={intl.formatMessage(messages.close)}
        backgroundClickable={false}
        dialogClass="!max-w-4xl"
      >
        <div className="sticky top-0 z-10 rounded-lg border border-gray-600 bg-gray-800 p-4">
          <input
            ref={input}
            type="text"
            value={value}
            aria-label={intl.formatMessage(messages.naming)}
            className="w-full rounded-md font-mono text-sm"
            onChange={(e) => onChange(e.target.value)}
            onSelect={(e) =>
              setSelection([
                e.currentTarget.selectionStart ?? value.length,
                e.currentTarget.selectionEnd ?? value.length,
              ])
            }
          />
          <div className="mt-3 flex flex-col gap-3 sm:flex-row">
            <label className="flex flex-1 flex-col text-xs uppercase">
              {intl.formatMessage(messages.separator)}
              <select
                className="rounded-md text-sm normal-case"
                value={separator}
                onChange={(e) => setSeparator(e.target.value)}
              >
                {separators.map((s) => (
                  <option key={s.key} value={s.key}>
                    {intl.formatMessage(messages[s.label])}
                  </option>
                ))}
              </select>
            </label>
            <label className="flex flex-1 flex-col text-xs uppercase">
              {intl.formatMessage(messages.capitalization)}
              <select
                className="rounded-md text-sm normal-case"
                value={tokenCase}
                onChange={(e) => setTokenCase(e.target.value as TokenCase)}
              >
                {cases.map((c) => (
                  <option key={c.key} value={c.key}>
                    {intl.formatMessage(messages[c.label])}
                  </option>
                ))}
              </select>
            </label>
          </div>
        </div>
        <p className="my-3 text-sm text-gray-400">
          {intl.formatMessage(messages.tokenhelp)}
        </p>
        {tokenGroups(options).map((group) => (
          <fieldset key={group.legend} className="mb-5">
            <legend className="mb-2 w-full border-b border-gray-600 pb-1 text-lg font-bold">
              {text(group.legend)}
            </legend>
            {group.caption && (
              <p className="mb-2 text-sm text-gray-400">
                {text(group.caption)}
              </p>
            )}
            <div
              className={`grid gap-x-4 gap-y-1 ${group.wide ? '' : 'sm:grid-cols-2'}`}
            >
              {group.tokens.map(({ token, example }) => (
                <button
                  key={token}
                  type="button"
                  className={`flex items-center gap-3 rounded-md px-2 py-1 text-left hover:bg-gray-700 ${group.wide ? 'flex-wrap' : ''}`}
                  onClick={() => insert(token, group.replaces)}
                >
                  <span className="min-w-0 break-all rounded border border-gray-600 bg-gray-800 px-2 py-0.5 font-mono text-xs">
                    {inCase(token.replace(/ /g, separator), tokenCase)}
                  </span>
                  <span className="min-w-[30%] flex-1 text-xs text-gray-400">
                    {inCase(example.replace(/ /g, separator), tokenCase)}
                  </span>
                </button>
              ))}
            </div>
            {group.footnote && (
              <p className="mt-2 text-xs text-gray-500">
                {text(group.footnote)}
              </p>
            )}
          </fieldset>
        ))}
      </Modal>
    </Transition>
  );
};

export default NamingModal;
