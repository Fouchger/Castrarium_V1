import Modal from '@app/components/Common/Modal';
import { Field } from '@app/components/Settings/SettingsMediaManagement/fields';
import { TagPicker } from '@app/components/Settings/SettingsProfiles/fields';
import useToasts from '@app/hooks/useToasts';
import { Transition } from '@headlessui/react';
import axios from 'axios';
import { Fragment, useState } from 'react';
import { useIntl } from 'react-intl';
import FieldInput, { errorText } from './FieldInput';
import messages from './messages';
import { triggers, type Connection, type Provider } from './types';

const ConnectionDialog = ({
  initial,
  provider,
  advanced,
  onToggleAdvanced,
  onClose,
}: {
  initial: Connection;
  provider: Provider;
  advanced: boolean;
  onToggleAdvanced: () => void;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [connection, setConnection] = useState(initial);
  const [busy, setBusy] = useState(false);
  const [testing, setTesting] = useState(false);
  const [confirming, setConfirming] = useState(false);

  const change = (changes: Partial<Connection>) =>
    setConnection((c) => ({ ...c, ...changes }));

  const run = async (action: () => Promise<unknown>) => {
    setBusy(true);
    try {
      await action();
      onClose();
    } catch (e) {
      addToast(errorText(e, intl.formatMessage(messages.failed)), {
        appearance: 'error',
        autoDismiss: true,
      });
      setBusy(false);
    }
  };

  const save = () =>
    run(() =>
      connection.id
        ? axios.put(`/api/v1/settings/connect/${connection.id}`, connection)
        : axios.post('/api/v1/settings/connect', connection)
    );

  const test = async () => {
    setTesting(true);
    try {
      await axios.post('/api/v1/settings/connect/test', connection);
      addToast(intl.formatMessage(messages.testsuccess), {
        appearance: 'success',
        autoDismiss: true,
      });
    } catch (e) {
      addToast(errorText(e, intl.formatMessage(messages.failed)), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
    setTesting(false);
  };

  const shown = triggers.filter(
    (t) =>
      provider.supports.includes(t.key) &&
      (!('only' in t) || connection[t.only]) &&
      (!('needs' in t) || connection.triggers.includes(t.needs))
  );
  const title = intl.formatMessage(
    initial.id ? messages.editconnectionnamed : messages.addconnectionnamed,
    { name: provider.name }
  );

  return (
    <Transition
      as={Fragment}
      show
      appear
      enter="transition-opacity duration-300"
      enterFrom="opacity-0"
      enterTo="opacity-100"
    >
      <Modal
        title={confirming ? intl.formatMessage(messages.deletetitle) : title}
        onCancel={confirming ? () => setConfirming(false) : onClose}
        cancelText={intl.formatMessage(messages.cancel)}
        onOk={
          confirming
            ? () =>
                run(() =>
                  axios.delete(`/api/v1/settings/connect/${connection.id}`)
                )
            : save
        }
        okText={intl.formatMessage(
          confirming ? messages.delete : messages.save
        )}
        okButtonType={confirming ? 'danger' : 'primary'}
        okDisabled={busy}
        onSecondary={confirming ? undefined : test}
        secondaryText={intl.formatMessage(
          testing ? messages.testing : messages.test
        )}
        secondaryDisabled={testing}
        onTertiary={
          initial.id && !confirming ? () => setConfirming(true) : undefined
        }
        tertiaryText={intl.formatMessage(messages.delete)}
        tertiaryButtonType="danger"
        backgroundClickable={false}
        dialogClass="!max-w-3xl"
      >
        {confirming ? (
          <p>
            {intl.formatMessage(messages.deleteconfirm, { name: initial.name })}
          </p>
        ) : (
          <div className="text-left">
            <div className="mb-3 flex justify-between">
              <a
                href={provider.infoLink}
                target="_blank"
                rel="noreferrer"
                className="text-indigo-500 hover:underline"
              >
                {intl.formatMessage(messages.moreinfo)}
              </a>
              <button
                type="button"
                className="text-sm text-amber-500 hover:underline"
                onClick={onToggleAdvanced}
              >
                {intl.formatMessage(
                  advanced ? messages.hideadvanced : messages.showadvanced
                )}
              </button>
            </div>
            <Field label={intl.formatMessage(messages.name)}>
              <input
                type="text"
                aria-label={intl.formatMessage(messages.name)}
                className="w-full rounded-md"
                value={connection.name}
                onChange={(e) => change({ name: e.target.value })}
              />
            </Field>
            <Field label={intl.formatMessage(messages.usefor)}>
              <div className="flex gap-4 pt-2">
                {(['movies', 'series'] as const).map((kind) => (
                  <label key={kind} className="flex items-center gap-1">
                    <input
                      type="checkbox"
                      checked={connection[kind]}
                      onChange={(e) => change({ [kind]: e.target.checked })}
                    />
                    {intl.formatMessage(messages[kind])}
                  </label>
                ))}
              </div>
            </Field>
            <Field label={intl.formatMessage(messages.triggers)}>
              <div
                role="group"
                aria-label={intl.formatMessage(messages.triggers)}
                className="flex flex-col gap-1 pt-2"
              >
                {shown.map(({ key }) => (
                  <label key={key} className="flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={connection.triggers.includes(key)}
                      onChange={(e) =>
                        change({
                          triggers: e.target.checked
                            ? [...connection.triggers, key]
                            : connection.triggers.filter((t) => t !== key),
                        })
                      }
                    />
                    {intl.formatMessage(messages[key])}
                  </label>
                ))}
                {connection.triggers.includes('onHealthIssue') && (
                  <label className="ml-6 flex items-center gap-2">
                    <input
                      type="checkbox"
                      checked={connection.includeHealthWarnings}
                      onChange={(e) =>
                        change({ includeHealthWarnings: e.target.checked })
                      }
                    />
                    {intl.formatMessage(messages.includehealthwarnings)}
                  </label>
                )}
              </div>
            </Field>
            <Field
              label={intl.formatMessage(messages.tags)}
              help={intl.formatMessage(messages.tagshelp)}
            >
              <TagPicker
                name={intl.formatMessage(messages.tags)}
                selected={connection.tags}
                onChange={(tags) => change({ tags })}
              />
            </Field>
            {provider.fields
              .filter((f) => f.type !== 'hidden' && (advanced || !f.advanced))
              .map((field) => (
                <Field
                  key={field.name}
                  label={
                    field.type === 'auth' || field.type === 'plexAuth'
                      ? ''
                      : field.label
                  }
                  advanced={field.advanced}
                  help={
                    (field.helpText || field.helpLink) && (
                      <>
                        {field.helpText}{' '}
                        {field.helpLink && (
                          <a
                            href={field.helpLink}
                            target="_blank"
                            rel="noreferrer"
                            className="text-indigo-500 hover:underline"
                          >
                            {intl.formatMessage(messages.moreinfo)}
                          </a>
                        )}
                      </>
                    )
                  }
                >
                  <FieldInput
                    field={field}
                    connection={connection}
                    onSettings={(settings) =>
                      setConnection((c) => ({
                        ...c,
                        settings: { ...c.settings, ...settings },
                      }))
                    }
                  />
                </Field>
              ))}
          </div>
        )}
      </Modal>
    </Transition>
  );
};

export default ConnectionDialog;
