// Ported from Sonarr's and Radarr's Naming.tsx: the episode and movie name
// formats, with the two options both apps have shown once.
import { CodeBracketIcon } from '@heroicons/react/24/solid';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import { Check, Field, Group, Input, Select } from './fields';
import messages from './messages';
import NamingModal from './NamingModal';
import type { TokenOptions } from './tokens';
import type { FormatField, NamingConfig, NamingExamples } from './types';

const tokenOptions: Record<FormatField, TokenOptions> = {
  standardEpisodeFormat: {
    media: 'series',
    season: true,
    episode: true,
    file: true,
  },
  dailyEpisodeFormat: {
    media: 'series',
    season: true,
    episode: true,
    daily: true,
    file: true,
  },
  animeEpisodeFormat: {
    media: 'series',
    season: true,
    episode: true,
    anime: true,
    file: true,
  },
  seriesFolderFormat: { media: 'series' },
  seasonFolderFormat: { media: 'series', season: true },
  specialsFolderFormat: { media: 'series', season: true },
  standardMovieFormat: { media: 'movie', file: true },
  movieFolderFormat: { media: 'movie' },
};

const Naming = ({
  config,
  examples,
  errors,
  onChange,
}: {
  config: NamingConfig;
  examples?: NamingExamples;
  errors: Record<string, string>;
  onChange: (change: Partial<NamingConfig>) => void;
}) => {
  const intl = useIntl();
  const [editing, setEditing] = useState<FormatField>();
  const text = (key: keyof typeof messages) =>
    intl.formatMessage(messages[key]);

  // An example line, or "Invalid Format" when the format names nothing.
  const example = (
    message: 'singleepisode' | 'multiepisode' | 'example' | 'movieexample',
    value?: string
  ) =>
    examples &&
    (value
      ? intl.formatMessage(messages[message], { example: value })
      : text('invalidformat'));

  const format = (
    field: FormatField,
    label: keyof typeof messages,
    ...lines: (string | undefined)[]
  ) => (
    <Field
      label={text(label)}
      errors={[errors[field]]}
      help={lines.filter(Boolean).map((line) => (
        <span key={line} className="block break-all">
          {line}
        </span>
      ))}
    >
      <div className="flex">
        <input
          type="text"
          className="w-full rounded-l-md font-mono text-sm"
          aria-label={text(label)}
          value={config[field]}
          onChange={(e) => onChange({ [field]: e.target.value })}
        />
        <button
          type="button"
          className="rounded-r-md border border-l-0 border-gray-500 px-3"
          aria-label={intl.formatMessage(messages.tokens, {
            name: text(label),
          })}
          onClick={() => setEditing(field)}
        >
          <CodeBracketIcon className="h-5 w-5" />
        </button>
      </div>
    </Field>
  );

  return (
    <>
      <Group title={text('naming')} caption={text('namingcaption')}>
        <Field label={text('replaceillegal')} help={text('replaceillegalhelp')}>
          <Check
            name={text('replaceillegal')}
            checked={config.replaceIllegalCharacters}
            onChange={(replaceIllegalCharacters) =>
              onChange({ replaceIllegalCharacters })
            }
          />
        </Field>
        {config.replaceIllegalCharacters && (
          <Field
            label={text('colonreplacement')}
            help={text('colonreplacementhelp')}
          >
            <Select
              name={text('colonreplacement')}
              value={config.colonReplacementFormat}
              options={[
                [0, text('colondelete')],
                [1, text('colondash')],
                [2, text('colonspacedash')],
                [3, text('colonspacedashspace')],
                [4, text('colonsmart')],
                [5, text('coloncustom')],
              ]}
              onChange={(colonReplacementFormat) =>
                onChange({ colonReplacementFormat })
              }
            />
          </Field>
        )}
        {config.replaceIllegalCharacters &&
          config.colonReplacementFormat === 5 && (
            <Field
              label={text('customcolon')}
              help={text('customcolonhelp')}
              errors={[errors.customColonReplacementFormat]}
            >
              <Input
                name={text('customcolon')}
                value={config.customColonReplacementFormat}
                onChange={(customColonReplacementFormat) =>
                  onChange({ customColonReplacementFormat })
                }
              />
            </Field>
          )}
      </Group>

      <Group
        title={text('episodenaming')}
        caption={text('episodenamingcaption')}
      >
        <Field label={text('renameepisodes')} help={text('renamehelp')}>
          <Check
            name={text('renameepisodes')}
            checked={config.renameEpisodes}
            onChange={(renameEpisodes) => onChange({ renameEpisodes })}
          />
        </Field>
        {config.renameEpisodes && (
          <>
            {format(
              'standardEpisodeFormat',
              'standardepisodeformat',
              example('singleepisode', examples?.singleEpisodeExample),
              example('multiepisode', examples?.multiEpisodeExample)
            )}
            {format(
              'dailyEpisodeFormat',
              'dailyepisodeformat',
              example('example', examples?.dailyEpisodeExample)
            )}
            {format(
              'animeEpisodeFormat',
              'animeepisodeformat',
              example('singleepisode', examples?.animeEpisodeExample),
              example('multiepisode', examples?.animeMultiEpisodeExample)
            )}
          </>
        )}
        {format(
          'seriesFolderFormat',
          'seriesfolderformat',
          text('seriesfolderformathelp'),
          example('example', examples?.seriesFolderExample)
        )}
        {format(
          'seasonFolderFormat',
          'seasonfolderformat',
          example('example', examples?.seasonFolderExample)
        )}
        {format(
          'specialsFolderFormat',
          'specialsfolderformat',
          example('example', examples?.specialsFolderExample)
        )}
        {config.renameEpisodes && (
          <Field label={text('multiepisodestyle')}>
            <Select
              name={text('multiepisodestyle')}
              value={config.multiEpisodeStyle}
              options={[
                [0, `${text('extend')} (S01E01-02-03)`],
                [1, `${text('duplicate')} (S01E01.S01E02)`],
                [2, `${text('repeat')} (S01E01E02E03)`],
                [3, `${text('scene')} (S01E01-E02-E03)`],
                [4, `${text('range')} (S01E01-03)`],
                [5, `${text('prefixedrange')} (S01E01-E03)`],
              ]}
              onChange={(multiEpisodeStyle) => onChange({ multiEpisodeStyle })}
            />
          </Field>
        )}
      </Group>

      <Group title={text('movienaming')} caption={text('movienamingcaption')}>
        <Field label={text('renamemovies')} help={text('renamehelp')}>
          <Check
            name={text('renamemovies')}
            checked={config.renameMovies}
            onChange={(renameMovies) => onChange({ renameMovies })}
          />
        </Field>
        {config.renameMovies &&
          format(
            'standardMovieFormat',
            'standardmovieformat',
            example('movieexample', examples?.movieExample)
          )}
        {format(
          'movieFolderFormat',
          'moviefolderformat',
          text('moviefolderformathelp'),
          example('example', examples?.movieFolderExample)
        )}
      </Group>

      {editing && (
        <NamingModal
          value={config[editing]}
          options={tokenOptions[editing]}
          onChange={(value) => onChange({ [editing]: value })}
          onClose={() => setEditing(undefined)}
        />
      )}
    </>
  );
};

export default Naming;
