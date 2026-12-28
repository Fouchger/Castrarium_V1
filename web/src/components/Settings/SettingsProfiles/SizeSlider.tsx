// Sonarr's QualityProfileItemSize.tsx.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import { useState } from 'react';
import { useIntl } from 'react-intl';
import messages from './messages';
import type { QualityItem } from './types';

const MAX = 1000;
const GAP = 5;
// The slider is finer at the low end, where the sizes are.
const toSlider = (size: number) => Math.pow(size, 1 / 1.1);
const toSize = (value: number) => Math.round(Math.pow(value, 1.1) * 10) / 10;
const SLIDER_MAX = Math.round(toSlider(MAX) * 10) / 10;

type Sizes = Pick<QualityItem, 'minSize' | 'preferredSize' | 'maxSize'>;

// Keeps minimum <= preferred - 5 <= maximum - 10. The top of the range is
// unlimited.
const adjust = ({ minSize, preferredSize, maxSize }: Sizes): Sizes => {
  const max = maxSize ?? MAX;
  const min = Math.max(0, Math.min(minSize ?? 0, max - 2 * GAP));
  const preferred =
    preferredSize === undefined
      ? undefined
      : Math.max(min + GAP, Math.min(preferredSize, max - GAP));
  return {
    minSize: min > 0 ? min : undefined,
    preferredSize:
      preferred !== undefined && preferred < MAX - GAP ? preferred : undefined,
    maxSize: max < MAX ? Math.max(max, 2 * GAP) : undefined,
  };
};

const thumb =
  'pointer-events-none absolute h-2 w-full appearance-none bg-transparent [&::-moz-range-thumb]:pointer-events-auto [&::-webkit-slider-thumb]:pointer-events-auto [&::-webkit-slider-thumb]:h-4 [&::-webkit-slider-thumb]:w-4 [&::-webkit-slider-thumb]:cursor-pointer [&::-webkit-slider-thumb]:appearance-none [&::-webkit-slider-thumb]:rounded-full';

const SizeSlider = ({
  name,
  sizes,
  onChange,
}: {
  name: string;
  sizes: Sizes;
  onChange: (sizes: Sizes) => void;
}) => {
  const intl = useIntl();
  // What is being typed, until the box is left.
  const [typed, setTyped] = useState<{ key: keyof Sizes; text: string }>();

  const fields: {
    key: keyof Sizes;
    title: string;
    color: string;
    shown: number;
  }[] = [
    {
      key: 'minSize',
      title: intl.formatMessage(messages.minimumsize),
      color: '[&::-webkit-slider-thumb]:bg-gray-400',
      shown: sizes.minSize ?? 0,
    },
    {
      key: 'preferredSize',
      title: intl.formatMessage(messages.preferredsize),
      color: '[&::-webkit-slider-thumb]:bg-green-500',
      shown: sizes.preferredSize ?? MAX,
    },
    {
      key: 'maxSize',
      title: intl.formatMessage(messages.maximumsize),
      color: '[&::-webkit-slider-thumb]:bg-indigo-500',
      shown: sizes.maxSize ?? MAX,
    },
  ];

  return (
    <div className="w-full">
      <div className="relative my-3 h-2 rounded-full bg-gray-300 dark:bg-gray-600">
        {fields.map((f) => (
          <input
            key={f.key}
            type="range"
            aria-label={`${name} ${f.title}`}
            min={0}
            max={SLIDER_MAX}
            step={0.1}
            value={
              f.key === 'preferredSize' && sizes.preferredSize === undefined
                ? SLIDER_MAX - 20
                : toSlider(f.shown)
            }
            onChange={(e) => {
              const size = toSize(Number(e.target.value));
              onChange(
                adjust({
                  ...sizes,
                  [f.key]: size >= MAX - 1 ? undefined : size,
                })
              );
            }}
            className={`${thumb} ${f.color}`}
          />
        ))}
      </div>
      <div className="grid grid-cols-3 gap-2">
        {fields.map((f) => {
          const value = sizes[f.key];
          return (
            <label key={f.key} className="text-xs">
              <span className="block text-gray-500">{f.title}</span>
              <span className="flex items-center gap-1">
                <input
                  type="number"
                  min={0}
                  max={MAX}
                  step={0.1}
                  aria-label={`${name} ${f.title} (${intl.formatMessage(messages.persize)})`}
                  value={typed?.key === f.key ? typed.text : (value ?? '')}
                  onChange={(e) =>
                    setTyped({ key: f.key, text: e.target.value })
                  }
                  onBlur={() => {
                    if (typed?.key !== f.key) return;
                    onChange(
                      adjust({
                        ...sizes,
                        [f.key]:
                          typed.text === ''
                            ? undefined
                            : Math.min(MAX, Number(typed.text)),
                      })
                    );
                    setTyped(undefined);
                  }}
                  className="w-20 rounded-md !py-0.5 text-xs"
                />
                {intl.formatMessage(messages.persize)}
              </span>
              <span className="text-gray-500">
                {value === undefined && f.key !== 'minSize'
                  ? intl.formatMessage(messages.unlimited)
                  : intl.formatMessage(messages.perhour, {
                      size: (((value ?? 0) * 60) / 1024).toFixed(1),
                    })}
              </span>
            </label>
          );
        })}
      </div>
    </div>
  );
};

export default SizeSlider;
