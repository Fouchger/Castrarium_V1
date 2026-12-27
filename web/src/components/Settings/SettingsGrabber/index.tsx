import DownloaderControls from '@app/components/DownloaderControls';
import Button from '@app/components/Common/Button';
import PageTitle from '@app/components/Common/PageTitle';
import SensitiveInput from '@app/components/Common/SensitiveInput';
import defineMessages from '@app/utils/defineMessages';
import { ClipboardDocumentIcon, PlusIcon, TrashIcon } from '@heroicons/react/24/outline';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { mutate } from 'swr';

const messages = defineMessages('components.Settings.SettingsGrabber', {
  grabber: 'Grabber',
  grabberSettings: 'Grabber Settings',
  grabberSettingsDescription:
    'Combines real-time IRC instant-grab, cross-seeding and share-limit management into one module, auto-wired to every indexer already configured under Settings > Indexers \u2014 no separate setup per tool.',
  torznab: 'Torznab',
  torznabDescription:
    'One Torznab-compatible URL covering every indexer configured under Settings > Indexers \u2014 point cross-seed, or any other Torznab client, at this instead of setting each indexer up a second time.',
  torznabUrl: 'Torznab URL',
  torznabApiKey: 'API Key',
  crossSeed: 'Cross-seed',
  crossSeedDescription:
    'Checks every finished download against your other indexers and seeds it there too with no re-download, when a confident match is found. Runs automatically; nothing to configure.',
  crossSeedEmpty: 'No cross-seed attempts yet.',
  crossSeedStatusGrabbed: 'Grabbed',
  crossSeedStatusNoMatch: 'No match',
  crossSeedStatusRejected: 'Rejected',
  ircTrackers: 'IRC Trackers',
  ircTrackersDescription:
    'Connects to a tracker\u2019s announce channel and grabs a release the instant a filter matches, instead of waiting on a periodic search. Add a tracker using the announce-bot format it documents for its own users.',
  ircTrackersEmpty: 'No IRC trackers configured yet.',
  ircAddTracker: 'Add Tracker',
  ircName: 'Name',
  ircServer: 'Server',
  ircPort: 'Port',
  ircTls: 'Use TLS',
  ircChannel: 'Channel',
  ircNick: 'Nickname',
  ircInviteCommand: 'Invite Command (optional)',
  ircAnnouncePattern: 'Announce Pattern (regex, named groups: title, url, size)',
  ircSave: 'Save',
  ircCancel: 'Cancel',
  ircFilters: 'Filters',
  ircAddFilter: 'Add Filter',
  ircFilterName: 'Name',
  ircFilterMatchPattern: 'Match Pattern (regex, optional)',
  ircFilterCategory: 'Category',
  ircFilterMinSize: 'Min Size (bytes, optional)',
  ircFilterMaxSize: 'Max Size (bytes, optional)',
  ircFiltersEmpty: 'No filters yet \u2014 nothing will be grabbed from this tracker.',
});

interface GrabberTorznabSettings {
  apiKey: string;
  port: number;
}

interface CrossSeedMatch {
  id: number;
  sourceTorrentHash: string;
  matchedIndexerId?: number;
  status: 'grabbed' | 'no_match' | 'rejected';
  createdAt: string;
}

const statusMessageKey: Record<CrossSeedMatch['status'], keyof typeof messages> = {
  grabbed: 'crossSeedStatusGrabbed',
  no_match: 'crossSeedStatusNoMatch',
  rejected: 'crossSeedStatusRejected',
};

interface IrcDefinition {
  id: number;
  name: string;
  server: string;
  port: number;
  tls: boolean;
  channel: string;
  nick: string;
  inviteCommand?: string;
  announcePattern: string;
  enabled: boolean;
}

interface IrcFilter {
  id: number;
  ircDefinitionId: number;
  name: string;
  matchPattern?: string;
  minSizeBytes?: number;
  maxSizeBytes?: number;
  category: string;
  enabled: boolean;
}

const emptyIrcForm = {
  name: '',
  server: '',
  port: 6697,
  tls: true,
  channel: '',
  nick: '',
  inviteCommand: '',
  announcePattern: '',
};

const emptyFilterForm = {
  name: '',
  matchPattern: '',
  category: '',
  minSizeBytes: '',
  maxSizeBytes: '',
};

const IrcFilterList = ({ definitionId }: { definitionId: number }) => {
  const intl = useIntl();
  const filtersKey = `/api/v1/settings/grabber/irc/${definitionId}/filters`;
  const { data: filters } = useSWR<IrcFilter[]>(filtersKey);
  const [showForm, setShowForm] = useState(false);
  const [form, setForm] = useState(emptyFilterForm);

  const addFilter = async () => {
    await axios.post(filtersKey, {
      name: form.name,
      matchPattern: form.matchPattern || undefined,
      category: form.category,
      minSizeBytes: form.minSizeBytes ? Number(form.minSizeBytes) : undefined,
      maxSizeBytes: form.maxSizeBytes ? Number(form.maxSizeBytes) : undefined,
    });
    setForm(emptyFilterForm);
    setShowForm(false);
    mutate(filtersKey);
  };

  const removeFilter = async (id: number) => {
    await axios.delete(`/api/v1/settings/grabber/irc/${definitionId}/filters/${id}`);
    mutate(filtersKey);
  };

  return (
    <div className="mt-3 border-t border-gray-700 pt-3">
      <h4 className="text-sm font-bold text-gray-300">{intl.formatMessage(messages.ircFilters)}</h4>
      {!filters || filters.length === 0 ? (
        <p className="mt-1 text-sm text-gray-400">{intl.formatMessage(messages.ircFiltersEmpty)}</p>
      ) : (
        <ul className="mt-2 space-y-1">
          {filters.map((f) => (
            <li key={f.id} className="flex items-center justify-between text-sm text-gray-300">
              <span>
                {f.name} &rarr; {f.category}
                {f.matchPattern ? ` (${f.matchPattern})` : ''}
              </span>
              <button type="button" onClick={() => removeFilter(f.id)}>
                <TrashIcon className="h-4 w-4 text-gray-400 hover:text-red-400" />
              </button>
            </li>
          ))}
        </ul>
      )}
      {showForm ? (
        <div className="mt-2 space-y-2">
          <input
            className="w-full"
            placeholder={intl.formatMessage(messages.ircFilterName)}
            value={form.name}
            onChange={(e) => setForm({ ...form, name: e.target.value })}
          />
          <input
            className="w-full"
            placeholder={intl.formatMessage(messages.ircFilterMatchPattern)}
            value={form.matchPattern}
            onChange={(e) => setForm({ ...form, matchPattern: e.target.value })}
          />
          <input
            className="w-full"
            placeholder={intl.formatMessage(messages.ircFilterCategory)}
            value={form.category}
            onChange={(e) => setForm({ ...form, category: e.target.value })}
          />
          <div className="flex space-x-2">
            <input
              className="w-full"
              placeholder={intl.formatMessage(messages.ircFilterMinSize)}
              value={form.minSizeBytes}
              onChange={(e) => setForm({ ...form, minSizeBytes: e.target.value })}
            />
            <input
              className="w-full"
              placeholder={intl.formatMessage(messages.ircFilterMaxSize)}
              value={form.maxSizeBytes}
              onChange={(e) => setForm({ ...form, maxSizeBytes: e.target.value })}
            />
          </div>
          <div className="flex space-x-2">
            <Button buttonType="primary" buttonSize="sm" onClick={addFilter}>
              {intl.formatMessage(messages.ircSave)}
            </Button>
            <Button buttonSize="sm" onClick={() => setShowForm(false)}>
              {intl.formatMessage(messages.ircCancel)}
            </Button>
          </div>
        </div>
      ) : (
        <Button buttonSize="sm" className="mt-2" onClick={() => setShowForm(true)}>
          <PlusIcon className="h-4 w-4" />
          <span>{intl.formatMessage(messages.ircAddFilter)}</span>
        </Button>
      )}
    </div>
  );
};

const SettingsGrabber = () => {
  const intl = useIntl();
  const { data } = useSWR<GrabberTorznabSettings>('/api/v1/settings/grabber/torznab');
  const { data: matches } = useSWR<CrossSeedMatch[]>('/api/v1/settings/grabber/crossseed', {
    refreshInterval: 15000,
  });
  const { data: ircDefinitions } = useSWR<IrcDefinition[]>('/api/v1/settings/grabber/irc');
  const [showIrcForm, setShowIrcForm] = useState(false);
  const [ircForm, setIrcForm] = useState(emptyIrcForm);

  const addIrcDefinition = async () => {
    await axios.post('/api/v1/settings/grabber/irc', {
      ...ircForm,
      port: Number(ircForm.port),
      inviteCommand: ircForm.inviteCommand || undefined,
    });
    setIrcForm(emptyIrcForm);
    setShowIrcForm(false);
    mutate('/api/v1/settings/grabber/irc');
  };

  const removeIrcDefinition = async (id: number) => {
    await axios.delete(`/api/v1/settings/grabber/irc/${id}`);
    mutate('/api/v1/settings/grabber/irc');
  };

  const torznabUrl =
    data && typeof window !== 'undefined'
      ? `http://${window.location.hostname}:${data.port}/torznab/api`
      : '';

  return (
    <>
      <PageTitle title={[intl.formatMessage(messages.grabber), intl.formatMessage(messages.grabberSettings)]} />
      <div className="mb-6">
        <h3 className="heading">{intl.formatMessage(messages.grabberSettings)}</h3>
        <p className="description">{intl.formatMessage(messages.grabberSettingsDescription)}</p>
      </div>
      <div className="space-y-6">
        <DownloaderControls service="grabber" />

        <div>
          <h3 className="heading">{intl.formatMessage(messages.torznab)}</h3>
          <p className="description">{intl.formatMessage(messages.torznabDescription)}</p>
          {data && (
            <div className="mt-4 space-y-4">
              <div className="form-row">
                <label className="text-label">{intl.formatMessage(messages.torznabUrl)}</label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <input type="text" readOnly value={torznabUrl} />
                    <button
                      type="button"
                      className="input-action"
                      onClick={() => navigator.clipboard?.writeText(torznabUrl)}
                    >
                      <ClipboardDocumentIcon className="h-5 w-5" />
                    </button>
                  </div>
                </div>
              </div>
              <div className="form-row">
                <label className="text-label">{intl.formatMessage(messages.torznabApiKey)}</label>
                <div className="form-input-area">
                  <div className="form-input-field">
                    <SensitiveInput as="input" value={data.apiKey} readOnly />
                  </div>
                </div>
              </div>
            </div>
          )}
        </div>

        <div>
          <h3 className="heading">{intl.formatMessage(messages.ircTrackers)}</h3>
          <p className="description">{intl.formatMessage(messages.ircTrackersDescription)}</p>
          <div className="mt-4 space-y-4">
            {!ircDefinitions || ircDefinitions.length === 0 ? (
              <p className="text-sm text-gray-400">{intl.formatMessage(messages.ircTrackersEmpty)}</p>
            ) : (
              ircDefinitions.map((def) => (
                <div key={def.id} className="rounded-md border border-gray-700 p-4">
                  <div className="flex items-center justify-between">
                    <span className="font-bold text-gray-100">
                      {def.name} &mdash; {def.server}:{def.port} {def.channel}
                    </span>
                    <button type="button" onClick={() => removeIrcDefinition(def.id)}>
                      <TrashIcon className="h-5 w-5 text-gray-400 hover:text-red-400" />
                    </button>
                  </div>
                  <IrcFilterList definitionId={def.id} />
                </div>
              ))
            )}

            {showIrcForm ? (
              <div className="space-y-2 rounded-md border border-gray-700 p-4">
                <input
                  className="w-full"
                  placeholder={intl.formatMessage(messages.ircName)}
                  value={ircForm.name}
                  onChange={(e) => setIrcForm({ ...ircForm, name: e.target.value })}
                />
                <input
                  className="w-full"
                  placeholder={intl.formatMessage(messages.ircServer)}
                  value={ircForm.server}
                  onChange={(e) => setIrcForm({ ...ircForm, server: e.target.value })}
                />
                <input
                  className="w-full"
                  type="number"
                  placeholder={intl.formatMessage(messages.ircPort)}
                  value={ircForm.port}
                  onChange={(e) => setIrcForm({ ...ircForm, port: Number(e.target.value) })}
                />
                <label className="flex items-center space-x-2 text-sm text-gray-300">
                  <input
                    type="checkbox"
                    checked={ircForm.tls}
                    onChange={(e) => setIrcForm({ ...ircForm, tls: e.target.checked })}
                  />
                  <span>{intl.formatMessage(messages.ircTls)}</span>
                </label>
                <input
                  className="w-full"
                  placeholder={intl.formatMessage(messages.ircChannel)}
                  value={ircForm.channel}
                  onChange={(e) => setIrcForm({ ...ircForm, channel: e.target.value })}
                />
                <input
                  className="w-full"
                  placeholder={intl.formatMessage(messages.ircNick)}
                  value={ircForm.nick}
                  onChange={(e) => setIrcForm({ ...ircForm, nick: e.target.value })}
                />
                <input
                  className="w-full"
                  placeholder={intl.formatMessage(messages.ircInviteCommand)}
                  value={ircForm.inviteCommand}
                  onChange={(e) => setIrcForm({ ...ircForm, inviteCommand: e.target.value })}
                />
                <input
                  className="w-full"
                  placeholder={intl.formatMessage(messages.ircAnnouncePattern)}
                  value={ircForm.announcePattern}
                  onChange={(e) => setIrcForm({ ...ircForm, announcePattern: e.target.value })}
                />
                <div className="flex space-x-2">
                  <Button buttonType="primary" buttonSize="sm" onClick={addIrcDefinition}>
                    {intl.formatMessage(messages.ircSave)}
                  </Button>
                  <Button buttonSize="sm" onClick={() => setShowIrcForm(false)}>
                    {intl.formatMessage(messages.ircCancel)}
                  </Button>
                </div>
              </div>
            ) : (
              <Button buttonSize="sm" onClick={() => setShowIrcForm(true)}>
                <PlusIcon className="h-4 w-4" />
                <span>{intl.formatMessage(messages.ircAddTracker)}</span>
              </Button>
            )}
          </div>
        </div>

        <div>
          <h3 className="heading">{intl.formatMessage(messages.crossSeed)}</h3>
          <p className="description">{intl.formatMessage(messages.crossSeedDescription)}</p>
          <div className="mt-4 overflow-hidden rounded-md border border-gray-700">
            <table className="w-full">
              <tbody className="divide-y divide-gray-700">
                {!matches || matches.length === 0 ? (
                  <tr>
                    <td className="px-4 py-3 text-sm text-gray-400">
                      {intl.formatMessage(messages.crossSeedEmpty)}
                    </td>
                  </tr>
                ) : (
                  matches.map((m) => (
                    <tr key={m.id}>
                      <td className="px-4 py-3 font-mono text-xs text-gray-300">
                        {m.sourceTorrentHash.slice(0, 12)}
                      </td>
                      <td className="px-4 py-3 text-sm">
                        {intl.formatMessage(messages[statusMessageKey[m.status]])}
                      </td>
                      <td className="px-4 py-3 text-xs text-gray-400">
                        {intl.formatDate(m.createdAt, {
                          dateStyle: 'short',
                          timeStyle: 'short',
                        })}
                      </td>
                    </tr>
                  ))
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>
    </>
  );
};

export default SettingsGrabber;
