// Sonarr's Delay Profiles section and editor.
// See THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import Button from '@app/components/Common/Button';
import useToasts from '@app/hooks/useToasts';
import {
  ChevronDownIcon,
  ChevronUpIcon,
  PencilIcon,
} from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import {
  plainChip,
  ProfileDialog,
  Row,
  Section,
  TagPicker,
  tagNames,
  useTags,
} from './fields';
import messages from './messages';
import type { DelayProfile, MediaType } from './types';

const protocolOf = (p: DelayProfile) => {
  if (!p.enableTorrent) return 'onlyusenet';
  if (!p.enableUsenet) return 'onlytorrent';
  return p.preferredProtocol === 'usenet' ? 'preferusenet' : 'prefertorrent';
};

const protocols = {
  preferusenet: {
    enableUsenet: true,
    enableTorrent: true,
    preferredProtocol: 'usenet',
  },
  prefertorrent: {
    enableUsenet: true,
    enableTorrent: true,
    preferredProtocol: 'torrent',
  },
  onlyusenet: {
    enableUsenet: true,
    enableTorrent: false,
    preferredProtocol: 'usenet',
  },
  onlytorrent: {
    enableUsenet: false,
    enableTorrent: true,
    preferredProtocol: 'torrent',
  },
} as const;

type ProtocolKey = keyof typeof protocols;

const Editor = ({
  initial,
  onClose,
  onChanged,
}: {
  initial: DelayProfile;
  onClose: () => void;
  onChanged: () => Promise<unknown>;
}) => {
  const intl = useIntl();
  const [profile, setProfile] = useState(initial);
  const movies = profile.mediaType === 'movie';
  const delay = (key: 'usenetDelay' | 'torrentDelay') => (
    <input
      type="number"
      min={0}
      aria-label={intl.formatMessage(
        key === 'usenetDelay' ? messages.usenetdelay : messages.torrentdelay
      )}
      value={profile[key]}
      onChange={(e) =>
        setProfile({
          ...profile,
          [key]: Math.max(0, Number(e.target.value) || 0),
        })
      }
      className="w-32 rounded-md"
    />
  );

  return (
    <ProfileDialog
      title={intl.formatMessage(
        profile.id ? messages.editdelayprofile : messages.adddelayprofile
      )}
      onClose={onClose}
      onSave={async () => {
        if (profile.id) {
          await axios.put(`/api/v1/delayprofile/${profile.id}`, profile);
        } else {
          await axios.post('/api/v1/delayprofile', profile);
        }
        await onChanged();
      }}
      onDelete={
        profile.id && !profile.isDefault
          ? async () => {
              await axios.delete(`/api/v1/delayprofile/${profile.id}`);
              await onChanged();
            }
          : undefined
      }
      deleteTitle={intl.formatMessage(messages.deletedelayprofile)}
      deleteMessage={intl.formatMessage(messages.deletedelayprofilemessage)}
    >
      {profile.isDefault && (
        <p className="mb-3 rounded-md bg-indigo-500/10 p-2">
          {intl.formatMessage(
            movies ? messages.defaultdelaymovies : messages.defaultdelayseries
          )}
        </p>
      )}
      <Row
        label={intl.formatMessage(messages.protocol)}
        help={intl.formatMessage(messages.protocolhelp)}
      >
        <select
          aria-label={intl.formatMessage(messages.protocol)}
          value={protocolOf(profile)}
          onChange={(e) =>
            setProfile({
              ...profile,
              ...protocols[e.target.value as ProtocolKey],
            })
          }
          className="w-full rounded-md"
        >
          {(Object.keys(protocols) as ProtocolKey[]).map((key) => (
            <option key={key} value={key}>
              {intl.formatMessage(messages[key])}
            </option>
          ))}
        </select>
      </Row>
      {profile.enableUsenet && (
        <Row
          label={intl.formatMessage(messages.usenetdelay)}
          help={intl.formatMessage(messages.usenetdelayhelp)}
        >
          {delay('usenetDelay')}
        </Row>
      )}
      {profile.enableTorrent && (
        <Row
          label={intl.formatMessage(messages.torrentdelay)}
          help={intl.formatMessage(messages.torrentdelayhelp)}
        >
          {delay('torrentDelay')}
        </Row>
      )}
      <Row
        label={intl.formatMessage(messages.bypasshighest)}
        help={intl.formatMessage(messages.bypasshighesthelp)}
      >
        <input
          type="checkbox"
          aria-label={intl.formatMessage(messages.bypasshighest)}
          checked={profile.bypassIfHighestQuality}
          onChange={(e) =>
            setProfile({
              ...profile,
              bypassIfHighestQuality: e.target.checked,
            })
          }
        />
      </Row>
      {!profile.isDefault && (
        <Row
          label={intl.formatMessage(messages.tags)}
          help={intl.formatMessage(
            movies ? messages.delaytagsmovieshelp : messages.delaytagsserieshelp
          )}
        >
          <TagPicker
            name={intl.formatMessage(messages.tags)}
            selected={profile.tags}
            onChange={(tags) => setProfile({ ...profile, tags })}
          />
        </Row>
      )}
    </ProfileDialog>
  );
};

const DelayProfiles = ({ type }: { type: MediaType }) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const { data, mutate } = useSWR<DelayProfile[]>(
    `/api/v1/delayprofile?type=${type}`
  );
  const { data: tags } = useTags();
  const [editing, setEditing] = useState<DelayProfile>();
  // The default is always last and does not move.
  const movable = data?.filter((p) => !p.isDefault) ?? [];

  const reorder = async (from: number, to: number) => {
    if (to < 0 || to >= movable.length) return;
    const ids = movable.map((p) => p.id);
    ids.splice(to, 0, ...ids.splice(from, 1));
    try {
      await axios.put(`/api/v1/delayprofile/order?type=${type}`, { ids });
    } catch {
      addToast(intl.formatMessage(messages.failed), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
    await mutate();
  };

  const delayText = (enabled: boolean, minutes: number) =>
    !enabled
      ? '-'
      : minutes
        ? intl.formatMessage(messages.delayminutes, { delay: minutes })
        : intl.formatMessage(messages.nodelay);

  return (
    <Section
      title={intl.formatMessage(messages.delayprofiles)}
      description={intl.formatMessage(messages.delayprofilesdescription)}
    >
      <div className="overflow-x-auto">
        <table className="w-full text-left text-sm">
          <thead>
            <tr className="border-b border-gray-300 dark:border-gray-700">
              {[
                messages.tags,
                messages.preferredprotocol,
                messages.usenetdelay,
                messages.torrentdelay,
              ].map((m) => (
                <th key={m.id} className="p-2">
                  {intl.formatMessage(m)}
                </th>
              ))}
              <th />
            </tr>
          </thead>
          <tbody>
            {data?.map((p, index) => (
              <tr
                key={p.id}
                className="border-b border-gray-200 dark:border-gray-700"
              >
                <td className="p-2">
                  {p.isDefault ? (
                    intl.formatMessage(messages.default)
                  ) : (
                    <span className="flex flex-wrap gap-1">
                      {tagNames(p.tags, tags).map((name) => (
                        <span key={name} className={plainChip}>
                          {name}
                        </span>
                      ))}
                    </span>
                  )}
                </td>
                <td className="p-2">
                  {intl.formatMessage(messages[protocolOf(p)])}
                </td>
                <td className="p-2">
                  {delayText(p.enableUsenet, p.usenetDelay)}
                </td>
                <td className="p-2">
                  {delayText(p.enableTorrent, p.torrentDelay)}
                </td>
                <td className="p-2">
                  <span className="flex justify-end gap-1">
                    {!p.isDefault && movable.length > 1 && (
                      <>
                        <button
                          type="button"
                          aria-label={intl.formatMessage(messages.moveup, {
                            name: tagNames(p.tags, tags).join(', '),
                          })}
                          onClick={() => reorder(index, index - 1)}
                        >
                          <ChevronUpIcon className="h-4 w-4" />
                        </button>
                        <button
                          type="button"
                          aria-label={intl.formatMessage(messages.movedown, {
                            name: tagNames(p.tags, tags).join(', '),
                          })}
                          onClick={() => reorder(index, index + 1)}
                        >
                          <ChevronDownIcon className="h-4 w-4" />
                        </button>
                      </>
                    )}
                    <button
                      type="button"
                      aria-label={intl.formatMessage(messages.editdelayprofile)}
                      title={intl.formatMessage(messages.edit)}
                      onClick={() => setEditing(p)}
                    >
                      <PencilIcon className="h-4 w-4" />
                    </button>
                  </span>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <div className="mt-3">
        <Button
          onClick={() =>
            setEditing({
              mediaType: type,
              ...protocols.prefertorrent,
              usenetDelay: 0,
              torrentDelay: 0,
              bypassIfHighestQuality: true,
              tags: [],
            })
          }
        >
          {intl.formatMessage(messages.adddelayprofile)}
        </Button>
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

export default DelayProfiles;
