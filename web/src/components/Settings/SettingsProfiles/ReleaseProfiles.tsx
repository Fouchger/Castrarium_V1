// Sonarr's Release Profiles section and editor.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import SlideCheckbox from '@app/components/Common/SlideCheckbox';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import {
  AddCard,
  card,
  chip,
  plainChip,
  ProfileDialog,
  Row,
  Section,
  TagPicker,
  tagNames,
  TermInput,
  useTags,
} from './fields';
import messages from './messages';
import type { MediaType, ReleaseProfile } from './types';

const useIndexers = () =>
  useSWR<{ id: number; name: string }[]>('/api/v1/indexer');

const Editor = ({
  initial,
  onClose,
  onChanged,
}: {
  initial: ReleaseProfile;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) => {
  const intl = useIntl();
  const { data: indexers } = useIndexers();
  const [profile, setProfile] = useState(initial);
  const movies = profile.mediaType === 'movie';
  const toggle = (
    key:
      | 'enabled'
      | 'airDateRestriction'
      | 'allowSeasonPackWithoutAllEpisodesAired'
  ) => (
    <SlideCheckbox
      checked={profile[key]}
      onClick={() => setProfile({ ...profile, [key]: !profile[key] })}
    />
  );

  return (
    <ProfileDialog
      title={intl.formatMessage(
        profile.id ? messages.editreleaseprofile : messages.addreleaseprofile
      )}
      onClose={onClose}
      onSave={async () => {
        if (profile.id) {
          await axios.put(`/api/v1/releaseprofile/${profile.id}`, profile);
        } else {
          await axios.post('/api/v1/releaseprofile', profile);
        }
        await onChanged();
      }}
      onDelete={
        profile.id
          ? async () => {
              await axios.delete(`/api/v1/releaseprofile/${profile.id}`);
              await onChanged();
            }
          : undefined
      }
      deleteTitle={intl.formatMessage(messages.deletereleaseprofile)}
      deleteMessage={intl.formatMessage(messages.deletereleaseprofilemessage, {
        name: initial.name || intl.formatMessage(messages.unnamed),
      })}
    >
      <Row label={intl.formatMessage(messages.name)}>
        <input
          type="text"
          aria-label={intl.formatMessage(messages.name)}
          value={profile.name}
          onChange={(e) => setProfile({ ...profile, name: e.target.value })}
          className="w-full rounded-md"
        />
      </Row>
      <Row
        label={intl.formatMessage(messages.enableprofile)}
        help={intl.formatMessage(messages.enableprofilehelp)}
      >
        {toggle('enabled')}
      </Row>
      <Row
        label={intl.formatMessage(messages.mustcontain)}
        help={intl.formatMessage(messages.mustcontainhelp)}
      >
        <TermInput
          name={intl.formatMessage(messages.mustcontain)}
          terms={profile.required}
          onChange={(required) => setProfile((p) => ({ ...p, required }))}
        />
      </Row>
      <Row
        label={intl.formatMessage(messages.mustnotcontain)}
        help={intl.formatMessage(messages.mustnotcontainhelp)}
      >
        <TermInput
          name={intl.formatMessage(messages.mustnotcontain)}
          terms={profile.ignored}
          onChange={(ignored) => setProfile((p) => ({ ...p, ignored }))}
        />
      </Row>
      {!movies && (
        <>
          <Row
            label={intl.formatMessage(messages.airdaterestriction)}
            help={intl.formatMessage(messages.airdaterestrictionhelp)}
          >
            {toggle('airDateRestriction')}
          </Row>
          {profile.airDateRestriction && (
            <Row
              label={intl.formatMessage(messages.graceperiod)}
              help={intl.formatMessage(messages.graceperiodhelp)}
            >
              <input
                type="number"
                aria-label={intl.formatMessage(messages.graceperiod)}
                value={profile.airDateGracePeriod}
                onChange={(e) =>
                  setProfile({
                    ...profile,
                    airDateGracePeriod: Math.trunc(Number(e.target.value) || 0),
                  })
                }
                className="w-32 rounded-md"
              />
            </Row>
          )}
          <Row
            label={intl.formatMessage(messages.seasonpack)}
            help={intl.formatMessage(messages.seasonpackhelp)}
          >
            {toggle('allowSeasonPackWithoutAllEpisodesAired')}
          </Row>
        </>
      )}
      <Row
        label={intl.formatMessage(messages.indexer)}
        help={intl.formatMessage(
          profile.indexerIds.length
            ? messages.indexerwarning
            : messages.indexerhelp
        )}
      >
        <div className="flex flex-wrap gap-2">
          <label className="flex items-center gap-1">
            <input
              type="checkbox"
              checked={!profile.indexerIds.length}
              onChange={() => setProfile({ ...profile, indexerIds: [] })}
            />
            {intl.formatMessage(messages.any)}
          </label>
          {indexers?.map((indexer) => (
            <label key={indexer.id} className="flex items-center gap-1">
              <input
                type="checkbox"
                checked={profile.indexerIds.includes(indexer.id)}
                onChange={(e) =>
                  setProfile({
                    ...profile,
                    indexerIds: e.target.checked
                      ? [...profile.indexerIds, indexer.id]
                      : profile.indexerIds.filter((id) => id !== indexer.id),
                  })
                }
              />
              {indexer.name}
            </label>
          ))}
        </div>
      </Row>
      <Row
        label={intl.formatMessage(messages.tags)}
        help={intl.formatMessage(
          movies
            ? messages.releasetagsmovieshelp
            : messages.releasetagsserieshelp
        )}
      >
        <TagPicker
          name={intl.formatMessage(messages.tags)}
          selected={profile.tags}
          onChange={(tags) => setProfile({ ...profile, tags })}
        />
      </Row>
      <Row
        label={intl.formatMessage(messages.excludedtags)}
        help={intl.formatMessage(
          movies ? messages.excludedmovieshelp : messages.excludedserieshelp
        )}
      >
        <TagPicker
          name={intl.formatMessage(messages.excludedtags)}
          selected={profile.excludedTags}
          onChange={(excludedTags) => setProfile({ ...profile, excludedTags })}
        />
      </Row>
    </ProfileDialog>
  );
};

const ReleaseProfiles = ({ type }: { type: MediaType }) => {
  const intl = useIntl();
  const { data, mutate } = useSWR<ReleaseProfile[]>(
    `/api/v1/releaseprofile?type=${type}`
  );
  const { data: tags } = useTags();
  const { data: indexers } = useIndexers();
  const [editing, setEditing] = useState<ReleaseProfile>();

  const chips = (values: string[], className: string) =>
    values.length > 0 && (
      <span className="flex flex-wrap gap-1">
        {values.map((value) => (
          <span key={value} className={className}>
            {value}
          </span>
        ))}
      </span>
    );

  return (
    <Section
      title={intl.formatMessage(messages.releaseprofiles)}
      description={intl.formatMessage(messages.releaseprofilesdescription)}
    >
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
        {data?.map((p) => (
          <button
            key={p.id}
            type="button"
            className={card}
            data-testid="release-profile"
            onClick={() => setEditing(p)}
          >
            <span className="flex justify-between gap-2">
              <span className="truncate text-lg font-bold">
                {p.name || intl.formatMessage(messages.unnamed)}
              </span>
              <span className="text-xs text-gray-500">
                {intl.formatMessage(
                  p.enabled ? messages.enabled : messages.disabled
                )}
              </span>
            </span>
            {chips(p.required, `${chip} bg-green-600 text-white`)}
            {chips(p.ignored, `${chip} bg-red-600 text-white`)}
            {chips(tagNames(p.tags, tags), plainChip)}
            {chips(tagNames(p.excludedTags, tags), `${plainChip} line-through`)}
            {chips(
              p.indexerIds.map(
                (id) => indexers?.find((i) => i.id === id)?.name ?? String(id)
              ),
              plainChip
            )}
          </button>
        ))}
        <AddCard
          text={intl.formatMessage(messages.addreleaseprofile)}
          onClick={() =>
            setEditing({
              mediaType: type,
              name: '',
              enabled: true,
              required: [],
              ignored: [],
              airDateRestriction: false,
              airDateGracePeriod: 0,
              allowSeasonPackWithoutAllEpisodesAired: false,
              indexerIds: [],
              tags: [],
              excludedTags: [],
            })
          }
        />
      </div>
      {editing && (
        <Editor
          initial={editing}
          onClose={() => setEditing(undefined)}
          onChanged={() => mutate()}
        />
      )}
    </Section>
  );
};

export default ReleaseProfiles;
