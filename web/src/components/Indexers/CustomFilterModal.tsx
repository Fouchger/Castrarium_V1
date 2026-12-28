// The builder behind Prowlarr's "Custom Filter" (#348): pick a field, an
// operator and a value, add as many conditions as needed (all must match),
// name the result and save it. Shared by the Indexers, Search and History
// pages -- each only supplies its own row's field list via customFilter.ts.
import Button from '@app/components/Common/Button';
import {
  type CustomFilter,
  type FilterCondition,
  type FilterFieldDef,
  type FilterOperator,
  newFilterId,
  operatorNeedsValue,
  operatorsForType,
} from '@app/components/Indexers/customFilter';
import { FormRow, PModal } from '@app/components/Indexers/ui';
import defineMessages from '@app/utils/defineMessages';
import globalMessages from '@app/i18n/globalMessages';
import { PlusIcon, TrashIcon } from '@heroicons/react/24/solid';
import { useState } from 'react';
import { useIntl } from 'react-intl';

const messages = defineMessages('components.Indexers.CustomFilterModal', {
  addTitle: 'New Custom Filter',
  editTitle: 'Edit Custom Filter',
  name: 'Filter Name',
  conditions: 'Conditions',
  addCondition: 'Add Condition',
  removeCondition: 'Remove condition',
  save: 'Save',
  delete: 'Delete',
  field_equals: 'is',
  field_notEquals: 'is not',
  field_contains: 'contains',
  field_notContains: 'does not contain',
  field_greaterThan: 'is greater than',
  field_greaterThanOrEqual: 'is greater than or equal to',
  field_lessThan: 'is less than',
  field_lessThanOrEqual: 'is less than or equal to',
  field_before: 'is before',
  field_after: 'is after',
  field_isTrue: 'is true',
  field_isFalse: 'is false',
});

const operatorLabelKeys: Record<FilterOperator, keyof typeof messages> = {
  equals: 'field_equals',
  notEquals: 'field_notEquals',
  contains: 'field_contains',
  notContains: 'field_notContains',
  greaterThan: 'field_greaterThan',
  greaterThanOrEqual: 'field_greaterThanOrEqual',
  lessThan: 'field_lessThan',
  lessThanOrEqual: 'field_lessThanOrEqual',
  before: 'field_before',
  after: 'field_after',
  isTrue: 'field_isTrue',
  isFalse: 'field_isFalse',
};

const emptyCondition = (fields: FilterFieldDef[]): FilterCondition => ({
  field: fields[0]?.name ?? '',
  operator: operatorsForType(fields[0]?.type ?? 'string')[0],
  value: '',
});

export const CustomFilterModal = ({
  fields,
  filter,
  onSave,
  onDelete,
  onClose,
}: {
  fields: FilterFieldDef[];
  filter?: CustomFilter;
  onSave: (filter: CustomFilter) => void;
  onDelete?: () => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const [name, setName] = useState(filter?.name ?? '');
  const [conditions, setConditions] = useState<FilterCondition[]>(
    filter?.conditions.length ? filter.conditions : [emptyCondition(fields)]
  );

  const updateCondition = (index: number, patch: Partial<FilterCondition>) =>
    setConditions(
      conditions.map((c, i) => (i === index ? { ...c, ...patch } : c))
    );

  const changeField = (index: number, fieldName: string) => {
    const field = fields.find((f) => f.name === fieldName);
    updateCondition(index, {
      field: fieldName,
      operator: operatorsForType(field?.type ?? 'string')[0],
      value: '',
    });
  };

  const valid =
    name.trim().length > 0 &&
    conditions.length > 0 &&
    conditions.every((c) => !operatorNeedsValue(c.operator) || c.value !== '');

  const save = () => {
    if (!valid) {
      return;
    }
    onSave({
      id: filter?.id ?? newFilterId(),
      name: name.trim(),
      conditions,
    });
  };

  return (
    <PModal
      title={intl.formatMessage(filter ? messages.editTitle : messages.addTitle)}
      onClose={onClose}
      footerLeft={
        filter &&
        onDelete && (
          <Button buttonType="danger" onClick={onDelete}>
            {intl.formatMessage(messages.delete)}
          </Button>
        )
      }
      footer={
        <>
          <Button onClick={onClose}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button buttonType="primary" disabled={!valid} onClick={save}>
            {intl.formatMessage(messages.save)}
          </Button>
        </>
      }
    >
      <FormRow label={intl.formatMessage(messages.name)} htmlFor="filterName">
        <input
          id="filterName"
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </FormRow>
      <FormRow label={intl.formatMessage(messages.conditions)}>
        <div className="w-full space-y-2">
          {conditions.map((condition, index) => {
            const field = fields.find((f) => f.name === condition.field);
            const type = field?.type ?? 'string';
            return (
              <div key={index} className="flex items-center gap-2">
                <select
                  className="min-w-0 flex-1"
                  value={condition.field}
                  onChange={(e) => changeField(index, e.target.value)}
                >
                  {fields.map((f) => (
                    <option key={f.name} value={f.name}>
                      {f.label}
                    </option>
                  ))}
                </select>
                <select
                  className="min-w-0 flex-1"
                  value={condition.operator}
                  onChange={(e) =>
                    updateCondition(index, {
                      operator: e.target.value as FilterOperator,
                      value: operatorNeedsValue(
                        e.target.value as FilterOperator
                      )
                        ? condition.value
                        : '',
                    })
                  }
                >
                  {operatorsForType(type).map((op) => (
                    <option key={op} value={op}>
                      {intl.formatMessage(messages[operatorLabelKeys[op]])}
                    </option>
                  ))}
                </select>
                {operatorNeedsValue(condition.operator) && (
                  <input
                    className="min-w-0 flex-1"
                    type={
                      type === 'number'
                        ? 'number'
                        : type === 'date'
                          ? 'date'
                          : 'text'
                    }
                    value={condition.value}
                    onChange={(e) =>
                      updateCondition(index, { value: e.target.value })
                    }
                  />
                )}
                <button
                  type="button"
                  className="flex-shrink-0 text-gray-400 hover:text-red-500 disabled:cursor-not-allowed disabled:opacity-40"
                  aria-label={intl.formatMessage(messages.removeCondition)}
                  disabled={conditions.length === 1}
                  onClick={() =>
                    setConditions(conditions.filter((_, i) => i !== index))
                  }
                >
                  <TrashIcon className="h-4 w-4" />
                </button>
              </div>
            );
          })}
          <button
            type="button"
            className="flex items-center gap-1 text-sm text-indigo-500 hover:text-indigo-400"
            onClick={() => setConditions([...conditions, emptyCondition(fields)])}
          >
            <PlusIcon className="h-4 w-4" />
            {intl.formatMessage(messages.addCondition)}
          </button>
        </div>
      </FormRow>
    </PModal>
  );
};

export default CustomFilterModal;
