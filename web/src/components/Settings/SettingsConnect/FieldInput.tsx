import Button from '@app/components/Common/Button';
import { TermInput } from '@app/components/Settings/SettingsProfiles/fields';
import usePlexLogin from '@app/hooks/usePlexLogin';
import useToasts from '@app/hooks/useToasts';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import messages from './messages';
import type { Connection, Field, Settings } from './types';

const input = 'w-full rounded-md';

interface PlexServer {
  name: string;
  host: string;
  port: number;
  useSsl: boolean;
  local: boolean;
}

export const errorText = (e: unknown, fallback: string) =>
  (axios.isAxiosError(e) && e.response?.data?.message) || fallback;

// The servers of the signed-in Plex account; choosing one fills in its address.
const PlexServerSelect = ({
  connection,
  onSettings,
}: {
  connection: Connection;
  onSettings: (settings: Settings) => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [servers, setServers] = useState<PlexServer[]>();

  const load = async () => {
    try {
      const { data } = await axios.post<PlexServer[]>(
        '/api/v1/settings/connect/plex/servers',
        { id: connection.id, authToken: connection.settings.authToken ?? '' }
      );
      setServers(data);
    } catch (e) {
      addToast(errorText(e, intl.formatMessage(messages.failed)), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
  };

  return (
    <div className="flex gap-2">
      <select
        aria-label="Server"
        className={input}
        value=""
        onChange={(e) => {
          const server = servers?.[Number(e.target.value)];
          if (server) {
            onSettings({
              host: server.host,
              port: server.port,
              useSsl: server.useSsl,
            });
          }
        }}
      >
        <option value="">{intl.formatMessage(messages.selectserver)}</option>
        {servers?.map((s, i) => (
          <option key={`${s.name} ${s.host} ${s.port}`} value={i}>
            {`${s.name} (${s.useSsl ? 'https' : 'http'}://${s.host}:${s.port})`}
          </option>
        ))}
      </select>
      <Button type="button" onClick={load}>
        {intl.formatMessage(messages.loadservers)}
      </Button>
    </div>
  );
};

const PlexSignIn = ({
  label,
  onSettings,
}: {
  label: string;
  onSettings: (settings: Settings) => void;
}) => {
  const intl = useIntl();
  const [done, setDone] = useState(false);
  const { loading, login } = usePlexLogin({
    onAuthToken: (authToken) => {
      onSettings({ authToken });
      setDone(true);
    },
  });
  return (
    <div>
      <Button type="button" onClick={login} disabled={loading}>
        {label}
      </Button>
      {done && (
        <p className="mt-1 text-xs text-green-500">
          {intl.formatMessage(messages.signedin)}
        </p>
      )}
    </div>
  );
};

// SignIn is the sign-in of Trakt (a code typed at Trakt) and Twitter (a PIN
// typed back here).
const SignIn = ({
  label,
  connection,
  onSettings,
}: {
  label: string;
  connection: Connection;
  onSettings: (settings: Settings) => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const [auth, setAuth] = useState<{
    url: string;
    code?: string;
    pin?: boolean;
    state: string;
  }>();
  const [pin, setPin] = useState('');
  const [done, setDone] = useState(false);

  const attempt = async (action: () => Promise<void>) => {
    try {
      await action();
    } catch (e) {
      addToast(errorText(e, intl.formatMessage(messages.failed)), {
        appearance: 'error',
        autoDismiss: true,
      });
    }
  };

  const start = () =>
    attempt(async () => {
      setDone(false);
      const { data } = await axios.post(
        '/api/v1/settings/connect/auth/start',
        connection
      );
      setAuth(data);
    });

  const finish = () =>
    attempt(async () => {
      const { data } = await axios.post<Settings>(
        '/api/v1/settings/connect/auth/finish',
        { connection, state: auth?.state, pin }
      );
      onSettings(data);
      setAuth(undefined);
      setDone(true);
    });

  return (
    <div>
      <Button type="button" onClick={start}>
        {label}
      </Button>
      {auth && (
        <div className="mt-2 flex flex-col gap-2">
          <p>
            <a
              href={auth.url}
              target="_blank"
              rel="noreferrer"
              className="text-indigo-500 hover:underline"
            >
              {intl.formatMessage(messages.opensignin, { url: auth.url })}
            </a>{' '}
            {auth.code &&
              intl.formatMessage(messages.signincode, { code: auth.code })}
          </p>
          {auth.pin && (
            <input
              type="text"
              aria-label={intl.formatMessage(messages.pin)}
              placeholder={intl.formatMessage(messages.pin)}
              className={input}
              value={pin}
              onChange={(e) => setPin(e.target.value)}
            />
          )}
          <div>
            <Button type="button" buttonType="primary" onClick={finish}>
              {intl.formatMessage(messages.finishsignin)}
            </Button>
          </div>
        </div>
      )}
      {done && (
        <p className="mt-1 text-xs text-green-500">
          {intl.formatMessage(messages.signedin)}
        </p>
      )}
    </div>
  );
};

const FieldInput = ({
  field,
  connection,
  onSettings,
}: {
  field: Field;
  connection: Connection;
  onSettings: (settings: Settings) => void;
}) => {
  const value = connection.settings[field.name];
  const set = (v: unknown) => onSettings({ [field.name]: v });
  const list = Array.isArray(value) ? (value as string[]) : [];

  switch (field.type) {
    case 'checkbox':
      return (
        <input
          type="checkbox"
          aria-label={field.label}
          className="mt-2"
          checked={!!value}
          onChange={(e) => set(e.target.checked)}
        />
      );
    case 'select':
      return (
        <select
          aria-label={field.label}
          className={input}
          value={String(value ?? '')}
          onChange={(e) =>
            set(
              field.options?.find((o) => String(o.value) === e.target.value)
                ?.value ?? e.target.value
            )
          }
        >
          {field.options?.map((o) => (
            <option key={o.value} value={o.value}>
              {o.label}
            </option>
          ))}
        </select>
      );
    case 'multiselect':
      return (
        <div
          role="group"
          aria-label={field.label}
          className="flex flex-wrap gap-x-4 gap-y-1 pt-2"
        >
          {field.options?.map((o) => (
            <label key={o.value} className="flex items-center gap-1">
              <input
                type="checkbox"
                checked={list.includes(String(o.value))}
                onChange={(e) =>
                  set(
                    e.target.checked
                      ? [...list, String(o.value)]
                      : list.filter((v) => v !== String(o.value))
                  )
                }
              />
              {o.label}
            </label>
          ))}
        </div>
      );
    case 'tags':
      return <TermInput name={field.label} terms={list} onChange={set} />;
    case 'keyvalue':
      return (
        <textarea
          aria-label={field.label}
          className={input}
          rows={3}
          placeholder="Name: value"
          value={list.join('\n')}
          onChange={(e) => set(e.target.value.split('\n'))}
        />
      );
    case 'plexServer':
      return (
        <PlexServerSelect connection={connection} onSettings={onSettings} />
      );
    case 'plexAuth':
      return <PlexSignIn label={field.label} onSettings={onSettings} />;
    case 'auth':
      return (
        <SignIn
          label={field.label}
          connection={connection}
          onSettings={onSettings}
        />
      );
    default:
      return (
        <input
          type={
            field.type === 'number' || field.type === 'password'
              ? field.type
              : 'text'
          }
          aria-label={field.label}
          autoComplete={field.type === 'password' ? 'new-password' : 'off'}
          className={input}
          placeholder={field.placeholder}
          value={String(value ?? '')}
          onChange={(e) =>
            set(
              field.type === 'number' && e.target.value !== ''
                ? Number(e.target.value)
                : e.target.value
            )
          }
        />
      );
  }
};

export default FieldInput;
