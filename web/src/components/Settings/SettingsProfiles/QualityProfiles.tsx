// Sonarr's Quality Profiles section and editor.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import SlideCheckbox from '@app/components/Common/SlideCheckbox';
import { DocumentDuplicateIcon } from '@heroicons/react/24/outline';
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
} from './fields';
import messages from './messages';
import QualityItems, { type Mode } from './QualityItems';
import { label, type MediaType, type QualityProfile } from './types';

const CHIPS = 6;

const ProfileCard = ({
  profile,
  onEdit,
  onClone,
}: {
  profile: QualityProfile;
  onEdit: () => void;
  onClone: () => void;
}) => {
  const intl = useIntl();
  const [all, setAll] = useState(false);
  const allowed = profile.items.filter((i) => i.allowed).reverse();
  return (
    <div className={card} data-testid="quality-profile">
      <div className="flex items-start justify-between gap-2">
        <button
          type="button"
          onClick={onEdit}
          className="truncate text-lg font-bold hover:text-indigo-400"
        >
          {profile.name}
        </button>
        <button
          type="button"
          onClick={onClone}
          title={intl.formatMessage(messages.cloneprofile)}
          aria-label={intl.formatMessage(messages.cloneprofile)}
        >
          <DocumentDuplicateIcon className="h-5 w-5" />
        </button>
      </div>
      <div className="text-xs text-gray-500">
        {profile.upgradeAllowed
          ? `${intl.formatMessage(messages.upgradeson)} · ${intl.formatMessage(messages.cutoffname, { name: profile.cutoff })}`
          : intl.formatMessage(messages.upgradesoff)}
      </div>
      <div className="flex flex-wrap gap-1">
        {(all ? allowed : allowed.slice(0, CHIPS)).map((item) => (
          <span
            key={label(item)}
            title={item.items?.map((m) => m.quality).join(', ')}
            className={
              profile.upgradeAllowed && label(item) === profile.cutoff
                ? `${chip} bg-indigo-600 text-white`
                : plainChip
            }
          >
            {label(item)}
            {item.items && ` +${item.items.length}`}
          </span>
        ))}
        {!all && allowed.length > CHIPS && (
          <button
            type="button"
            className={plainChip}
            onClick={() => setAll(true)}
          >
            {intl.formatMessage(messages.showmore, {
              count: allowed.length - CHIPS,
            })}
          </button>
        )}
      </div>
    </div>
  );
};

const Editor = ({
  initial,
  onClose,
  onChanged,
}: {
  initial: QualityProfile;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) => {
  const intl = useIntl();
  const [profile, setProfile] = useState(initial);
  const [mode, setMode] = useState<Mode>('qualities');
  const allowed = profile.items.filter((i) => i.allowed);
  // Upgrading stops at a wanted item; else at the first of them.
  const cutoff = allowed.some((i) => label(i) === profile.cutoff)
    ? profile.cutoff
    : allowed[0]
      ? label(allowed[0])
      : '';

  return (
    <ProfileDialog
      wide
      title={intl.formatMessage(
        profile.id ? messages.editqualityprofile : messages.addqualityprofile
      )}
      onClose={onClose}
      onSave={async () => {
        const body = { ...profile, cutoff };
        if (profile.id) {
          await axios.put(`/api/v1/qualityprofile/${profile.id}`, body);
        } else {
          await axios.post('/api/v1/qualityprofile', body);
        }
        await onChanged();
      }}
      onDelete={
        profile.id
          ? async () => {
              await axios.delete(`/api/v1/qualityprofile/${profile.id}`);
              await onChanged();
            }
          : undefined
      }
      deleteTitle={intl.formatMessage(messages.deletequalityprofile)}
      deleteMessage={intl.formatMessage(messages.deletequalityprofilemessage, {
        name: initial.name,
      })}
      deleteDisabledReason={
        profile.id && profile.inUse
          ? intl.formatMessage(messages.inuse)
          : undefined
      }
    >
      <div className="grid gap-6 md:grid-cols-2">
        <div>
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
            label={intl.formatMessage(messages.upgradesallowed)}
            help={intl.formatMessage(messages.upgradesallowedhelp)}
          >
            <SlideCheckbox
              checked={profile.upgradeAllowed}
              onClick={() =>
                setProfile({
                  ...profile,
                  upgradeAllowed: !profile.upgradeAllowed,
                })
              }
            />
          </Row>
          {profile.upgradeAllowed && (
            <Row
              label={intl.formatMessage(messages.upgradeuntil)}
              help={intl.formatMessage(
                profile.mediaType === 'movie'
                  ? messages.upgradeuntilmovieshelp
                  : messages.upgradeuntilserieshelp
              )}
            >
              <select
                aria-label={intl.formatMessage(messages.upgradeuntil)}
                value={cutoff}
                onChange={(e) =>
                  setProfile({ ...profile, cutoff: e.target.value })
                }
                className="w-full rounded-md"
              >
                {[...allowed].reverse().map((item) => (
                  <option key={label(item)} value={label(item)}>
                    {label(item)}
                  </option>
                ))}
              </select>
            </Row>
          )}
        </div>
        <div>
          <div className="font-bold">
            {intl.formatMessage(messages.qualities)}
          </div>
          <p className="mb-2 text-xs text-gray-500">
            {intl.formatMessage(messages.qualitieshelp)}
          </p>
          <div className="mb-2 flex gap-2">
            <Button
              buttonSize="sm"
              onClick={() =>
                setMode(mode === 'groups' ? 'qualities' : 'groups')
              }
            >
              {intl.formatMessage(
                mode === 'groups'
                  ? messages.doneeditinggroups
                  : messages.editgroups
              )}
            </Button>
            <Button
              buttonSize="sm"
              onClick={() => setMode(mode === 'sizes' ? 'qualities' : 'sizes')}
            >
              {intl.formatMessage(
                mode === 'sizes'
                  ? messages.doneeditingsizes
                  : messages.editsizes
              )}
            </Button>
          </div>
          <div className="max-h-96 overflow-y-auto pr-1">
            <QualityItems
              items={profile.items}
              mode={mode}
              onChange={(items, renamed) =>
                setProfile({
                  ...profile,
                  items,
                  cutoff:
                    renamed && renamed.from === profile.cutoff
                      ? renamed.to
                      : cutoff,
                })
              }
            />
          </div>
        </div>
      </div>
    </ProfileDialog>
  );
};

const QualityProfiles = ({ type }: { type: MediaType }) => {
  const intl = useIntl();
  const { data, mutate } = useSWR<QualityProfile[]>(
    `/api/v1/qualityprofile?type=${type}`
  );
  const [editing, setEditing] = useState<QualityProfile>();

  const add = async () => {
    const { data: schema } = await axios.get<QualityProfile>(
      `/api/v1/qualityprofile/schema?type=${type}`
    );
    setEditing({ ...schema, upgradeAllowed: true });
  };

  return (
    <Section
      title={intl.formatMessage(messages.qualityprofiles)}
      description={intl.formatMessage(messages.qualityprofilesdescription)}
    >
      {!data ? (
        <LoadingSpinner />
      ) : (
        <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
          {data.map((profile) => (
            <ProfileCard
              key={profile.id}
              profile={profile}
              onEdit={() => setEditing(profile)}
              onClone={() =>
                setEditing({
                  ...profile,
                  id: undefined,
                  inUse: 0,
                  name: intl.formatMessage(messages.clonename, {
                    name: profile.name,
                  }),
                })
              }
            />
          ))}
          <AddCard
            text={intl.formatMessage(messages.addqualityprofile)}
            onClick={add}
          />
        </div>
      )}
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

export default QualityProfiles;
