// Sonarr's Settings > Connect, for movies and series. See
// THIRD_PARTY_LICENSES/sonarr/NOTICE.md.
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import Modal from '@app/components/Common/Modal';
import PageTitle from '@app/components/Common/PageTitle';
import {
  AddCard,
  Section,
  card,
  plainChip,
  tagNames,
  useTags,
} from '@app/components/Settings/SettingsProfiles/fields';
import { Transition } from '@headlessui/react';
import { Fragment, useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR from 'swr';
import ConnectionDialog from './ConnectionDialog';
import messages from './messages';
import { triggers, type Connection, type Provider } from './types';

const newConnection = (provider: Provider): Connection => ({
  id: 0,
  name: provider.name,
  implementation: provider.implementation,
  movies: true,
  series: true,
  triggers: [],
  includeHealthWarnings: false,
  tags: [],
  settings: Object.fromEntries(
    provider.fields
      .filter((f) => f.default !== undefined)
      .map((f) => [f.name, f.default])
  ),
});

const SettingsConnect = () => {
  const intl = useIntl();
  const { data, error, mutate } = useSWR<Connection[]>(
    '/api/v1/settings/connect',
    { revalidateOnFocus: false }
  );
  const { data: providers, error: schemaError } = useSWR<Provider[]>(
    '/api/v1/settings/connect/schema',
    { revalidateOnFocus: false }
  );
  const { data: tags } = useTags();
  const [adding, setAdding] = useState(false);
  const [editing, setEditing] = useState<Connection>();
  const [advanced, setAdvanced] = useState(false);

  if (error || schemaError) {
    return <p>{intl.formatMessage(messages.loaderror)}</p>;
  }
  if (!data || !providers) {
    return <LoadingSpinner />;
  }
  const find = (implementation: string) =>
    providers.find((p) => p.implementation === implementation);
  const provider = editing && find(editing.implementation);

  return (
    <>
      <PageTitle
        title={[
          intl.formatMessage(messages.connect),
          intl.formatMessage({
            id: 'i18n.settings',
            defaultMessage: 'Settings',
          }),
        ]}
      />
      <div className="mb-4 flex justify-end">
        <button
          type="button"
          className="text-sm text-amber-500 hover:underline"
          onClick={() => setAdvanced(!advanced)}
        >
          {intl.formatMessage(
            advanced ? messages.hideadvanced : messages.showadvanced
          )}
        </button>
      </div>
      <Section
        title={intl.formatMessage(messages.connections)}
        description={intl.formatMessage(messages.connectionscaption)}
      >
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3">
          {data.map((connection) => {
            const supports = find(connection.implementation)?.supports ?? [];
            const on = triggers.filter(
              (t) =>
                connection.triggers.includes(t.key) &&
                supports.includes(t.key) &&
                (!('only' in t) || connection[t.only])
            );
            return (
              <button
                key={connection.id}
                type="button"
                className={`${card} hover:ring-indigo-500`}
                onClick={() => setEditing(connection)}
              >
                <span className="text-lg font-bold">{connection.name}</span>
                <span className="text-xs text-gray-500">
                  {[
                    find(connection.implementation)?.name,
                    connection.movies && intl.formatMessage(messages.movies),
                    connection.series && intl.formatMessage(messages.series),
                  ]
                    .filter(Boolean)
                    .join(' · ')}
                </span>
                <span className="flex flex-wrap gap-1">
                  {on.length ? (
                    on.map(({ key }) => (
                      <span
                        key={key}
                        className="rounded bg-green-600 px-2 py-0.5 text-xs text-white"
                      >
                        {intl.formatMessage(messages[key])}
                      </span>
                    ))
                  ) : (
                    <span className={plainChip}>
                      {intl.formatMessage(messages.disabled)}
                    </span>
                  )}
                </span>
                {connection.tags.length > 0 && (
                  <span className="flex flex-wrap gap-1">
                    {tagNames(connection.tags, tags).map((tag) => (
                      <span key={tag} className={plainChip}>
                        {tag}
                      </span>
                    ))}
                  </span>
                )}
              </button>
            );
          })}
          <AddCard
            text={intl.formatMessage(messages.addconnection)}
            onClick={() => setAdding(true)}
          />
        </div>
      </Section>
      {adding && (
        <Transition
          as={Fragment}
          show
          appear
          enter="transition-opacity duration-300"
          enterFrom="opacity-0"
          enterTo="opacity-100"
        >
          <Modal
            title={intl.formatMessage(messages.addconnection)}
            onCancel={() => setAdding(false)}
            cancelText={intl.formatMessage(messages.cancel)}
            dialogClass="!max-w-4xl"
          >
            <div className="grid grid-cols-2 gap-3 md:grid-cols-3">
              {providers.map((p) => (
                <div key={p.implementation} className={card}>
                  <button
                    type="button"
                    className="text-left text-base font-bold hover:text-indigo-500"
                    onClick={() => {
                      setAdding(false);
                      setEditing(newConnection(p));
                    }}
                  >
                    {p.name}
                  </button>
                  <a
                    href={p.infoLink}
                    target="_blank"
                    rel="noreferrer"
                    className="text-xs text-indigo-500 hover:underline"
                  >
                    {intl.formatMessage(messages.moreinfo)}
                  </a>
                </div>
              ))}
            </div>
          </Modal>
        </Transition>
      )}
      {editing && provider && (
        <ConnectionDialog
          initial={editing}
          provider={provider}
          advanced={advanced}
          onToggleAdvanced={() => setAdvanced(!advanced)}
          onClose={() => {
            setEditing(undefined);
            mutate();
          }}
        />
      )}
    </>
  );
};

export default SettingsConnect;
