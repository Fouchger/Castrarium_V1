// The Qualities column of Sonarr's quality profile editor: order, groups and
// sizes. See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import {
  Bars3Icon,
  ChevronDownIcon,
  ChevronUpIcon,
} from '@heroicons/react/24/outline';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import messages from './messages';
import SizeSlider from './SizeSlider';
import { label, type QualityItem } from './types';

export type Mode = 'qualities' | 'groups' | 'sizes';

// Items are stored worst first and shown best first, so up is a later index.
const move = <T,>(list: T[], from: number, to: number) => {
  if (to < 0 || to >= list.length) return list;
  const out = [...list];
  out.splice(to, 0, ...out.splice(from, 1));
  return out;
};

const MoveButtons = ({
  name,
  onUp,
  onDown,
}: {
  name: string;
  onUp: () => void;
  onDown: () => void;
}) => {
  const intl = useIntl();
  return (
    <span className="ml-auto flex">
      <button
        type="button"
        aria-label={intl.formatMessage(messages.moveup, { name })}
        onClick={onUp}
      >
        <ChevronUpIcon className="h-4 w-4" />
      </button>
      <button
        type="button"
        aria-label={intl.formatMessage(messages.movedown, { name })}
        onClick={onDown}
      >
        <ChevronDownIcon className="h-4 w-4" />
      </button>
    </span>
  );
};

const QualityItems = ({
  items,
  mode,
  onChange,
}: {
  items: QualityItem[];
  mode: Mode;
  // renamed is a group whose label changed, so a cutoff can follow it.
  onChange: (
    items: QualityItem[],
    renamed?: { from: string; to: string }
  ) => void;
}) => {
  const intl = useIntl();
  const [dragged, setDragged] = useState<number>();

  const update = (index: number, item: QualityItem) =>
    onChange(items.map((old, i) => (i === index ? item : old)));

  const group = (index: number) => {
    const item = items[index];
    onChange(
      items.map((old, i) =>
        i === index
          ? {
              name: item.quality,
              allowed: item.allowed,
              items: [{ ...item, allowed: false }],
            }
          : old
      )
    );
  };

  const ungroup = (index: number) => {
    const { items: members = [], allowed } = items[index];
    onChange([
      ...items.slice(0, index),
      ...members.map((m) => ({ ...m, allowed })),
      ...items.slice(index + 1),
    ]);
  };

  // Dropping a quality on a group adds it; anything else reorders.
  const drop = (index: number) => {
    if (dragged === undefined || dragged === index) return;
    const source = items[dragged];
    const target = items[index];
    if (mode === 'groups' && source.quality && target.items) {
      onChange(
        items
          .map((item, i) =>
            i === index
              ? {
                  ...item,
                  items: [...(item.items ?? []), { ...source, allowed: false }],
                }
              : item
          )
          .filter((_, i) => i !== dragged)
      );
    } else {
      onChange(move(items, dragged, index));
    }
    setDragged(undefined);
  };

  const rows = items.map((item, index) => ({ item, index })).reverse();

  if (mode === 'sizes') {
    return (
      <ul className="space-y-3">
        {rows.flatMap(({ item, index }) =>
          (item.items ?? [item])
            .map((member, m) => ({ member, m }))
            .reverse()
            .map(({ member, m }) => (
              <li
                key={member.quality}
                className="rounded-md border border-gray-300 p-2 dark:border-gray-600"
              >
                <div className="font-semibold">{member.quality}</div>
                <SizeSlider
                  name={member.quality ?? ''}
                  sizes={member}
                  onChange={(sizes) =>
                    update(
                      index,
                      item.items
                        ? {
                            ...item,
                            items: item.items.map((old, i) =>
                              i === m ? { ...old, ...sizes } : old
                            ),
                          }
                        : { ...item, ...sizes }
                    )
                  }
                />
              </li>
            ))
        )}
      </ul>
    );
  }

  return (
    <ul className="space-y-1">
      {rows.map(({ item, index }) => (
        <li
          key={item.quality ?? item.items?.[0]?.quality}
          draggable
          onDragStart={() => setDragged(index)}
          onDragOver={(e) => e.preventDefault()}
          onDrop={() => drop(index)}
          className="rounded-md border border-gray-300 px-2 py-1 dark:border-gray-600"
        >
          <div className="flex items-center gap-2">
            {mode === 'qualities' ? (
              <input
                type="checkbox"
                aria-label={intl.formatMessage(messages.wanted, {
                  name: label(item),
                })}
                checked={item.allowed}
                onChange={(e) =>
                  update(index, { ...item, allowed: e.target.checked })
                }
              />
            ) : item.items ? (
              <Button buttonSize="sm" onClick={() => ungroup(index)}>
                {intl.formatMessage(messages.ungroup)}
              </Button>
            ) : (
              <Button buttonSize="sm" onClick={() => group(index)}>
                {intl.formatMessage(messages.creategroup)}
              </Button>
            )}
            {mode === 'groups' && item.items ? (
              <input
                type="text"
                aria-label={intl.formatMessage(messages.groupname)}
                value={item.name}
                onChange={(e) =>
                  onChange(
                    items.map((old, i) =>
                      i === index ? { ...item, name: e.target.value } : old
                    ),
                    { from: item.name ?? '', to: e.target.value }
                  )
                }
                className="rounded-md !py-0.5"
              />
            ) : (
              <span>{label(item)}</span>
            )}
            <MoveButtons
              name={label(item)}
              onUp={() => onChange(move(items, index, index + 1))}
              onDown={() => onChange(move(items, index, index - 1))}
            />
            <Bars3Icon className="h-4 w-4 cursor-move text-gray-400" />
          </div>
          {item.items && (
            <ul className="ml-6 mt-1 space-y-1">
              {item.items
                .map((member, m) => ({ member, m }))
                .reverse()
                .map(({ member, m }) => (
                  <li key={member.quality} className="flex items-center gap-2">
                    <span className="text-xs text-gray-500">
                      {member.quality}
                    </span>
                    {mode === 'groups' && (
                      <MoveButtons
                        name={member.quality ?? ''}
                        onUp={() =>
                          update(index, {
                            ...item,
                            items: move(item.items ?? [], m, m + 1),
                          })
                        }
                        onDown={() =>
                          update(index, {
                            ...item,
                            items: move(item.items ?? [], m, m - 1),
                          })
                        }
                      />
                    )}
                  </li>
                ))}
            </ul>
          )}
        </li>
      ))}
    </ul>
  );
};

export default QualityItems;
