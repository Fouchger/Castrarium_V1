// The labels and inputs Radarr's movie file table and its editors share.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import { useIntl } from 'react-intl';
import messages from './messages';
import type { FileOptions, Language } from './types';

export const inputClass =
  'w-full rounded-md border border-gray-500 bg-white px-2 py-1.5 text-sm text-gray-900 dark:bg-gray-700 dark:text-white';

const label =
  'inline-block whitespace-nowrap rounded border px-1.5 text-xs font-semibold';

export const QualityLabel = ({
  quality,
  proper,
  real,
  cutoffNotMet,
}: {
  quality: string;
  proper?: boolean;
  real?: boolean;
  cutoffNotMet?: boolean;
}) => {
  const intl = useIntl();
  const title = [
    quality,
    real ? '[REAL]' : '',
    proper ? '[PROPER]' : '',
    cutoffNotMet ? `[${intl.formatMessage(messages.cutoffnotmet)}]` : '',
  ]
    .filter(Boolean)
    .join(' ');
  return (
    <span
      title={title}
      className={`${label} ${cutoffNotMet ? 'border-yellow-500 text-yellow-600 dark:text-yellow-400' : 'border-gray-400'}`}
    >
      {quality}
    </span>
  );
};

export const LanguagesLabel = ({ languages }: { languages: Language[] }) => {
  const intl = useIntl();
  if (!languages.length) return null;
  return (
    <span
      className={`${label} border-gray-400`}
      title={languages.map((l) => l.name).join(', ')}
    >
      {languages.length === 1
        ? languages[0].name
        : intl.formatMessage(messages.multilanguage)}
    </span>
  );
};

export const Field = ({
  title,
  children,
}: {
  title: string;
  children: React.ReactNode;
}) => (
  <div className="mb-3 grid gap-1 text-sm sm:grid-cols-3">
    <span className="font-semibold">{title}</span>
    <span className="sm:col-span-2">{children}</span>
  </div>
);

export interface QualityValue {
  quality: string;
  proper: boolean;
  real: boolean;
}

export const QualityFields = ({
  value,
  options,
  onChange,
}: {
  value: QualityValue;
  options: FileOptions;
  onChange: (value: QualityValue) => void;
}) => {
  const intl = useIntl();
  return (
    <>
      <Field title={intl.formatMessage(messages.quality)}>
        <select
          aria-label={intl.formatMessage(messages.quality)}
          className={inputClass}
          value={value.quality}
          onChange={(e) => onChange({ ...value, quality: e.target.value })}
        >
          {options.qualities.map((q) => (
            <option key={q} value={q}>
              {q}
            </option>
          ))}
        </select>
      </Field>
      {(['proper', 'real'] as const).map((key) => (
        <Field key={key} title={intl.formatMessage(messages[key])}>
          <input
            type="checkbox"
            aria-label={intl.formatMessage(messages[key])}
            checked={value[key]}
            onChange={(e) => onChange({ ...value, [key]: e.target.checked })}
          />
        </Field>
      ))}
    </>
  );
};

const CheckList = ({
  title,
  options,
  selected,
  onToggle,
}: {
  title: string;
  options: { id: number; name: string }[];
  selected: (id: number) => boolean;
  onToggle: (id: number, on: boolean) => void;
}) => (
  <Field title={title}>
    <span className="block max-h-40 overflow-auto rounded-md border border-gray-500 p-2">
      {options.map((o) => (
        <label key={o.id} className="flex items-center gap-2">
          <input
            type="checkbox"
            checked={selected(o.id)}
            onChange={(e) => onToggle(o.id, e.target.checked)}
          />
          {o.name}
        </label>
      ))}
    </span>
  </Field>
);

export const LanguagesField = ({
  value,
  options,
  onChange,
}: {
  value: number[];
  options: FileOptions;
  onChange: (value: number[]) => void;
}) => {
  const intl = useIntl();
  return (
    <CheckList
      title={intl.formatMessage(messages.languages)}
      options={options.languages}
      selected={(id) => value.includes(id)}
      onToggle={(id, on) =>
        onChange(on ? [...value, id] : value.filter((v) => v !== id))
      }
    />
  );
};

export const IndexerFlagsField = ({
  value,
  options,
  onChange,
}: {
  value: number;
  options: FileOptions;
  onChange: (value: number) => void;
}) => {
  const intl = useIntl();
  return (
    <CheckList
      title={intl.formatMessage(messages.indexerflags)}
      options={options.indexerFlags}
      selected={(id) => (value & id) === id}
      onToggle={(id, on) => onChange(on ? value | id : value & ~id)}
    />
  );
};
