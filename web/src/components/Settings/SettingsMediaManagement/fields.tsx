import type { ReactNode } from 'react';

export const Field = ({
  label,
  help,
  warning,
  errors,
  advanced,
  children,
}: {
  label: string;
  help?: ReactNode;
  warning?: string;
  errors?: (string | undefined)[];
  // Shown only with Show Advanced, and marked as upstream marks it.
  advanced?: boolean;
  children: ReactNode;
}) => (
  <div className="mb-4 sm:grid sm:grid-cols-4 sm:gap-4">
    <div className={`pt-2 font-bold ${advanced ? 'text-amber-500' : ''}`}>
      {label}
    </div>
    <div className="sm:col-span-3">
      {children}
      {help && <p className="mt-1 text-xs text-gray-500">{help}</p>}
      {warning && <p className="mt-1 text-xs text-amber-500">{warning}</p>}
      {errors?.filter(Boolean).map((error) => (
        <p key={error} className="mt-1 text-xs text-red-500">
          {error}
        </p>
      ))}
    </div>
  </div>
);

export const Group = ({
  title,
  caption,
  children,
}: {
  title: string;
  caption?: string;
  children: ReactNode;
}) => (
  <section className="mb-10" aria-label={title}>
    <h3 className="heading border-b border-gray-300 pb-2 dark:border-gray-700">
      {title}
    </h3>
    {caption && <p className="description mb-4">{caption}</p>}
    {children}
  </section>
);

export const Check = ({
  name,
  checked,
  onChange,
}: {
  name: string;
  checked: boolean;
  onChange: (checked: boolean) => void;
}) => (
  <input
    type="checkbox"
    className="mt-2"
    aria-label={name}
    checked={checked}
    onChange={(e) => onChange(e.target.checked)}
  />
);

export function Select<T extends string | number>({
  name,
  value,
  options,
  onChange,
}: {
  name: string;
  value: T;
  options: [T, string][];
  onChange: (value: T) => void;
}) {
  return (
    <select
      className="w-full rounded-md"
      aria-label={name}
      value={value}
      onChange={(e) => {
        const chosen = options.find(([key]) => String(key) === e.target.value);
        if (chosen) onChange(chosen[0]);
      }}
    >
      {options.map(([key, label]) => (
        <option key={key} value={key}>
          {label}
        </option>
      ))}
    </select>
  );
}

export const Input = ({
  name,
  value,
  type = 'text',
  unit,
  onChange,
}: {
  name: string;
  value: string | number;
  type?: 'text' | 'number';
  unit?: string;
  onChange: (value: string) => void;
}) => (
  <div className="flex items-center gap-2">
    <input
      type={type}
      min={type === 'number' ? 0 : undefined}
      className="w-full rounded-md"
      aria-label={name}
      value={value}
      onChange={(e) => onChange(e.target.value)}
    />
    {unit && <span className="text-sm text-gray-500">{unit}</span>}
  </div>
);
