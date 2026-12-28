// Indexer Proxies list page, following Prowlarr's Settings > Indexers >
// Proxies (frontend/src/Settings/Indexers/Proxies in
// https://github.com/Prowlarr/Prowlarr, GPL-3.0 -- see
// THIRD_PARTY_LICENSES/prowlarr/NOTICE.md) over Castrarium's own
// /api/v1/indexerproxy backend (#349/#211): a named HTTP/Socks5 proxy an
// indexer opts into by sharing one of its own tags with it, for an
// indexer whose Cloudflare IP-reputation score blocks every datacenter
// egress IP regardless of browser-fingerprint stealth (#211).
import Button from '@app/components/Common/Button';
import LoadingSpinner from '@app/components/Common/LoadingSpinner';
import { ConfirmModal } from '@app/components/Indexers/IndexerModals';
import IndexersLayout from '@app/components/Indexers/IndexersLayout';
import { compare, errorText } from '@app/components/Indexers/shared';
import {
  cellClass,
  DataTable,
  FormRow,
  iconClass,
  Label,
  PModal,
  rowClass,
  Toolbar,
  ToolbarButton,
  ToolbarSection,
} from '@app/components/Indexers/ui';
import useToasts from '@app/hooks/useToasts';
import globalMessages from '@app/i18n/globalMessages';
import defineMessages from '@app/utils/defineMessages';
import { PlusIcon, TrashIcon, WrenchIcon } from '@heroicons/react/24/solid';
import axios from 'axios';
import { useState } from 'react';
import { useIntl } from 'react-intl';
import useSWR, { useSWRConfig } from 'swr';

const messages = defineMessages('components.Indexers.Proxies', {
  title: 'Indexer Proxies',
  addProxy: 'Add Proxy',
  addNewProxy: 'Add New Proxy',
  editProxy: 'Edit Proxy',
  name: 'Name',
  type: 'Type',
  host: 'Host',
  port: 'Port',
  username: 'Username',
  password: 'Password',
  tags: 'Tags',
  actions: 'Actions',
  tagsHelp:
    'Comma-separated. An indexer that shares one of these tags routes its requests through this proxy.',
  noProxies:
    "No indexer proxies configured yet. An indexer blocked by a Cloudflare IP-reputation check (such as 1337x) needs a residential or mobile-carrier proxy here, tagged to match it.",
  loadFailed: 'Unable to load indexer proxies',
  saveFailed: 'Unable to save the proxy: {error}',
  deleteProxy: 'Delete Proxy',
  deleteConfirm: 'Are you sure you want to delete the proxy "{name}"?',
  deleteFailure: 'Unable to delete the proxy.',
});

interface IndexerProxy {
  id: number;
  name: string;
  type: string;
  host: string;
  port: number;
  username?: string;
  password?: string;
  tags: string[];
}

const useProxyRefresh = () => {
  const { mutate } = useSWRConfig();
  return () => mutate('/api/v1/indexerproxy');
};

const ProxyFormModal = ({
  proxy,
  onClose,
}: {
  proxy?: IndexerProxy;
  onClose: () => void;
}) => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const refresh = useProxyRefresh();
  const [name, setName] = useState(proxy?.name ?? '');
  const [type, setType] = useState(proxy?.type ?? 'http');
  const [host, setHost] = useState(proxy?.host ?? '');
  const [port, setPort] = useState(String(proxy?.port ?? ''));
  const [username, setUsername] = useState(proxy?.username ?? '');
  const [password, setPassword] = useState(proxy?.password ?? '');
  const [tags, setTags] = useState((proxy?.tags ?? []).join(', '));
  const [saving, setSaving] = useState(false);

  const save = async () => {
    setSaving(true);
    try {
      const body = {
        name,
        type,
        host,
        port: Number(port),
        username,
        password,
        tags: tags
          .split(',')
          .map((t) => t.trim())
          .filter(Boolean),
      };
      if (proxy) {
        await axios.put(`/api/v1/indexerproxy/${proxy.id}`, body);
      } else {
        await axios.post('/api/v1/indexerproxy', body);
      }
      await refresh();
      onClose();
    } catch (e) {
      addToast(
        intl.formatMessage(messages.saveFailed, { error: errorText(e) }),
        { appearance: 'error', autoDismiss: true }
      );
    } finally {
      setSaving(false);
    }
  };

  return (
    <PModal
      title={intl.formatMessage(
        proxy ? messages.editProxy : messages.addNewProxy
      )}
      onClose={onClose}
      footer={
        <>
          <Button onClick={onClose}>
            {intl.formatMessage(globalMessages.cancel)}
          </Button>
          <Button
            buttonType="primary"
            disabled={saving || !name || !host || !port}
            onClick={save}
          >
            {intl.formatMessage(globalMessages.save)}
          </Button>
        </>
      }
    >
      <FormRow label={intl.formatMessage(messages.name)} htmlFor="proxyName">
        <input
          id="proxyName"
          type="text"
          value={name}
          onChange={(e) => setName(e.target.value)}
        />
      </FormRow>
      <FormRow label={intl.formatMessage(messages.type)} htmlFor="proxyType">
        <select
          id="proxyType"
          value={type}
          onChange={(e) => setType(e.target.value)}
        >
          <option value="http">HTTP</option>
          <option value="socks5">Socks5</option>
        </select>
      </FormRow>
      <FormRow label={intl.formatMessage(messages.host)} htmlFor="proxyHost">
        <input
          id="proxyHost"
          type="text"
          value={host}
          onChange={(e) => setHost(e.target.value)}
        />
      </FormRow>
      <FormRow label={intl.formatMessage(messages.port)} htmlFor="proxyPort">
        <input
          id="proxyPort"
          type="number"
          min={1}
          max={65535}
          value={port}
          onChange={(e) => setPort(e.target.value)}
        />
      </FormRow>
      <FormRow
        label={intl.formatMessage(messages.username)}
        htmlFor="proxyUsername"
      >
        <input
          id="proxyUsername"
          type="text"
          autoComplete="off"
          value={username}
          onChange={(e) => setUsername(e.target.value)}
        />
      </FormRow>
      <FormRow
        label={intl.formatMessage(messages.password)}
        htmlFor="proxyPassword"
      >
        <input
          id="proxyPassword"
          type="password"
          autoComplete="new-password"
          value={password}
          onChange={(e) => setPassword(e.target.value)}
        />
      </FormRow>
      <FormRow
        label={intl.formatMessage(messages.tags)}
        htmlFor="proxyTags"
        help={intl.formatMessage(messages.tagsHelp)}
      >
        <input
          id="proxyTags"
          type="text"
          value={tags}
          onChange={(e) => setTags(e.target.value)}
        />
      </FormRow>
    </PModal>
  );
};

type Dialog = { type: 'add' | 'edit' | 'delete'; id?: number } | null;

const Proxies = () => {
  const intl = useIntl();
  const { addToast } = useToasts();
  const refresh = useProxyRefresh();
  const { data, error } = useSWR<IndexerProxy[]>('/api/v1/indexerproxy');
  const [dialog, setDialog] = useState<Dialog>(null);
  const close = () => setDialog(null);

  const items = (data ?? [])
    .slice()
    .sort((a, b) => compare(a.name, b.name));
  const current = items.find((p) => p.id === dialog?.id);

  return (
    <IndexersLayout title={intl.formatMessage(messages.title)}>
      <Toolbar>
        <ToolbarSection>
          <ToolbarButton
            label={intl.formatMessage(messages.addProxy)}
            icon={PlusIcon}
            onClick={() => setDialog({ type: 'add' })}
          />
        </ToolbarSection>
      </Toolbar>

      {!data && !error && <LoadingSpinner />}
      {error && (
        <p className="mt-6 text-center text-red-500">
          {intl.formatMessage(messages.loadFailed)}
        </p>
      )}
      {data && !items.length && (
        <p className="mt-10 text-center">
          {intl.formatMessage(messages.noProxies)}
        </p>
      )}

      {items.length > 0 && (
        <DataTable
          head={
            <>
              <th className={cellClass}>
                {intl.formatMessage(messages.name)}
              </th>
              <th className={cellClass}>
                {intl.formatMessage(messages.type)}
              </th>
              <th className={cellClass}>
                {intl.formatMessage(messages.host)}
              </th>
              <th className={cellClass}>
                {intl.formatMessage(messages.port)}
              </th>
              <th className={cellClass}>
                {intl.formatMessage(messages.tags)}
              </th>
              <th className="w-px px-3 text-right">
                {intl.formatMessage(messages.actions)}
              </th>
            </>
          }
        >
          {items.map((p) => (
            <tr key={p.id} className={rowClass}>
              <td className={cellClass}>{p.name}</td>
              <td className={cellClass}>{p.type.toUpperCase()}</td>
              <td className={cellClass}>{p.host}</td>
              <td className={cellClass}>{p.port}</td>
              <td className={cellClass}>
                {p.tags.map((t) => (
                  <Label key={t} tone="info">
                    {t}
                  </Label>
                ))}
              </td>
              <td className={cellClass}>
                <span className="flex justify-end">
                  <button
                    type="button"
                    className={iconClass}
                    title={intl.formatMessage(messages.editProxy)}
                    aria-label={intl.formatMessage(messages.editProxy)}
                    onClick={() => setDialog({ type: 'edit', id: p.id })}
                  >
                    <WrenchIcon className="h-4 w-4" />
                  </button>
                  <button
                    type="button"
                    className={iconClass}
                    title={intl.formatMessage(messages.deleteProxy)}
                    aria-label={intl.formatMessage(messages.deleteProxy)}
                    onClick={() => setDialog({ type: 'delete', id: p.id })}
                  >
                    <TrashIcon className="h-4 w-4" />
                  </button>
                </span>
              </td>
            </tr>
          ))}
        </DataTable>
      )}

      {dialog?.type === 'add' && <ProxyFormModal onClose={close} />}
      {dialog?.type === 'edit' && current && (
        <ProxyFormModal proxy={current} onClose={close} />
      )}
      {dialog?.type === 'delete' && current && (
        <ConfirmModal
          title={intl.formatMessage(messages.deleteProxy)}
          message={intl.formatMessage(messages.deleteConfirm, {
            name: current.name,
          })}
          confirmLabel={intl.formatMessage(messages.deleteProxy)}
          onClose={close}
          onConfirm={async () => {
            try {
              await axios.delete(`/api/v1/indexerproxy/${current.id}`);
              close();
              await refresh();
            } catch {
              addToast(intl.formatMessage(messages.deleteFailure), {
                appearance: 'error',
                autoDismiss: true,
              });
            }
          }}
        />
      )}
    </IndexersLayout>
  );
};

export default Proxies;
