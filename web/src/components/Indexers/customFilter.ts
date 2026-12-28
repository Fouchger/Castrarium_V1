// Generic custom-filter model shared by the Indexers, Search and History
// pages, matching Prowlarr's own Filter Builder (frontend/src/Components/
// Filter in https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md): pick a field, an operator and a
// value, AND any number of those together, name and save the result. Each
// page supplies its own row type and field list; this module only knows how
// to evaluate one against a saved filter.

export type FilterFieldType = 'string' | 'number' | 'boolean' | 'date';

// A field's identity and how to label/type it in the builder UI -- the same
// for every row of a page, so it carries no row-specific value getter.
export interface FilterFieldDef {
  name: string;
  label: string;
  type: FilterFieldType;
}

// A field as a page actually filters with it: the UI definition plus how to
// pull the raw value for one row out of that page's own row type.
export interface FilterField<T> extends FilterFieldDef {
  value: (row: T) => unknown;
}

export type FilterOperator =
  | 'equals'
  | 'notEquals'
  | 'contains'
  | 'notContains'
  | 'greaterThan'
  | 'greaterThanOrEqual'
  | 'lessThan'
  | 'lessThanOrEqual'
  | 'before'
  | 'after'
  | 'isTrue'
  | 'isFalse';

export const operatorsForType = (type: FilterFieldType): FilterOperator[] => {
  switch (type) {
    case 'string':
      return ['contains', 'notContains', 'equals', 'notEquals'];
    case 'number':
      return [
        'equals',
        'notEquals',
        'greaterThan',
        'greaterThanOrEqual',
        'lessThan',
        'lessThanOrEqual',
      ];
    case 'boolean':
      return ['isTrue', 'isFalse'];
    case 'date':
      return ['before', 'after'];
  }
};

// Operators that compare against a typed-in value; the rest (isTrue/isFalse)
// need none.
export const operatorNeedsValue = (operator: FilterOperator) =>
  operator !== 'isTrue' && operator !== 'isFalse';

export interface FilterCondition {
  field: string;
  operator: FilterOperator;
  value: string;
}

export interface CustomFilter {
  id: string;
  name: string;
  conditions: FilterCondition[];
}

export const customFilterKey = (id: string) => `custom:${id}`;

export const isCustomFilterKey = (key: string) => key.startsWith('custom:');

const matchString = (raw: unknown, operator: FilterOperator, value: string) => {
  const s = String(raw ?? '').toLowerCase();
  const v = value.toLowerCase();
  switch (operator) {
    case 'contains':
      return s.includes(v);
    case 'notContains':
      return !s.includes(v);
    case 'equals':
      return s === v;
    case 'notEquals':
      return s !== v;
    default:
      return true;
  }
};

const matchNumber = (raw: unknown, operator: FilterOperator, value: string) => {
  const n = Number(raw);
  const v = Number(value);
  if (Number.isNaN(n) || Number.isNaN(v)) {
    return false;
  }
  switch (operator) {
    case 'equals':
      return n === v;
    case 'notEquals':
      return n !== v;
    case 'greaterThan':
      return n > v;
    case 'greaterThanOrEqual':
      return n >= v;
    case 'lessThan':
      return n < v;
    case 'lessThanOrEqual':
      return n <= v;
    default:
      return true;
  }
};

const matchBoolean = (raw: unknown, operator: FilterOperator) => {
  const b = !!raw;
  return operator === 'isFalse' ? !b : b;
};

const matchDate = (raw: unknown, operator: FilterOperator, value: string) => {
  const d = raw ? Date.parse(String(raw)) : NaN;
  const v = Date.parse(value);
  if (Number.isNaN(d) || Number.isNaN(v)) {
    return false;
  }
  return operator === 'after' ? d > v : d < v;
};

export const evaluateCondition = <T,>(
  row: T,
  field: FilterField<T>,
  condition: FilterCondition
): boolean => {
  const raw = field.value(row);
  switch (field.type) {
    case 'string':
      return matchString(raw, condition.operator, condition.value);
    case 'number':
      return matchNumber(raw, condition.operator, condition.value);
    case 'boolean':
      return matchBoolean(raw, condition.operator);
    case 'date':
      return matchDate(raw, condition.operator, condition.value);
  }
};

// All conditions must hold, matching Prowlarr's own AND-only filter builder.
export const evaluateFilter = <T,>(
  row: T,
  fields: FilterField<T>[],
  filter: CustomFilter
): boolean =>
  filter.conditions.every((condition) => {
    const field = fields.find((f) => f.name === condition.field);
    return field ? evaluateCondition(row, field, condition) : true;
  });

export const newFilterId = () =>
  typeof crypto !== 'undefined' && crypto.randomUUID
    ? crypto.randomUUID()
    : `${Date.now()}-${Math.random().toString(36).slice(2)}`;
