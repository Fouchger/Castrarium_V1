// Ported from Radarr's CollectionFooter.tsx.
// See THIRD_PARTY_LICENSES/radarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import {
  availabilities,
  inputClass,
} from '@app/components/MovieLibrary/Dialogs';
import movieMessages from '@app/components/MovieLibrary/messages';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import { useMovieRoots, useT } from './Dialogs';
import type { Profile } from './types';

// '' is "No Change".
const blank = {
  monitored: '',
  monitorMovies: '',
  qualityProfileId: '',
  minimumAvailability: '',
  rootFolderPath: '',
  searchOnAdd: '',
};

const Footer = ({
  count,
  profiles,
  onUpdate,
}: {
  count: number;
  profiles: Profile[];
  onUpdate: (changes: object) => Promise<boolean>;
}) => {
  const intl = useIntl();
  const t = useT();
  const roots = useMovieRoots();
  const [form, setForm] = useState(blank);
  const [saving, setSaving] = useState(false);

  const monitoredChoices: [string, string][] = [
    ['true', t('monitored')],
    ['false', t('unmonitored')],
  ];
  const fields: [keyof typeof blank, string, [string, string][]][] = [
    ['monitored', t('monitorcollection'), monitoredChoices],
    ['monitorMovies', t('monitormovies'), monitoredChoices],
    [
      'qualityProfileId',
      t('qualityprofile'),
      profiles.map((p) => [String(p.id), p.name]),
    ],
    [
      'minimumAvailability',
      t('minimumavailability'),
      availabilities.map(([key, message]) => [
        key,
        intl.formatMessage(movieMessages[message]),
      ]),
    ],
    ['rootFolderPath', t('rootfolder'), roots.map((path) => [path, path])],
    [
      'searchOnAdd',
      t('searchmoviesonadd'),
      [
        ['true', t('yes')],
        ['false', t('no')],
      ],
    ],
  ];

  const save = async () => {
    const changes: Record<string, string | number | boolean> = {};
    Object.entries(form).forEach(([key, value]) => {
      if (value === '') return;
      changes[key] =
        key === 'qualityProfileId'
          ? Number(value)
          : value === 'true' || value === 'false'
            ? value === 'true'
            : value;
    });
    if (!Object.keys(changes).length) return;
    setSaving(true);
    if (await onUpdate(changes)) setForm(blank);
    setSaving(false);
  };

  return (
    <div className="sticky bottom-16 z-30 mt-4 flex flex-wrap items-end gap-3 rounded-md bg-gray-100 p-3 text-gray-700 shadow-lg dark:bg-gray-800 dark:text-gray-300 lg:bottom-0">
      {fields.map(([name, label, choices]) => (
        <label key={name} className="w-40 text-xs font-semibold">
          {label}
          <select
            className={inputClass}
            disabled={!count}
            value={form[name]}
            onChange={(e) => setForm({ ...form, [name]: e.target.value })}
          >
            <option value="">{t('nochange')}</option>
            {choices.map(([value, text]) => (
              <option key={value} value={value}>
                {text}
              </option>
            ))}
          </select>
        </label>
      ))}
      <div className="ml-auto text-right text-sm">
        <div className="mb-1">{t('countselected', { count })}</div>
        <Button
          buttonType="primary"
          buttonSize="sm"
          disabled={!count || saving}
          onClick={save}
        >
          {t('updateselected')}
        </Button>
      </div>
    </div>
  );
};

export default Footer;
