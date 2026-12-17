import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { apiDelete, apiPost, apiPut, ApiError } from '../api/client'
import type {
  AboutInfo,
  GeneralSettings,
  MetadataProvidersInfo,
  NetworkSettingsInfo,
  NotificationAgentConfig,
  NotificationAgentType,
  PlexSettingsInfo,
  RadarrServer,
  SonarrServer,
  TestResult,
} from '../api/types'
import {
  PermissionCreateIssues,
  PermissionRequest,
  PermissionRequestMovie,
  PermissionRequestTV,
  PermissionViewIssues,
} from '../auth/permissions'
import { useApiGet } from '../hooks/useApiGet'

type Tab = 'general' | 'users' | 'services' | 'notifications' | 'metadataProviders' | 'plex' | 'network' | 'about'

const TAB_LABELS: Record<Tab, string> = {
  general: 'General',
  users: 'Users',
  services: 'Services',
  notifications: 'Notifications',
  metadataProviders: 'Metadata Providers',
  plex: 'Plex',
  network: 'Network',
  about: 'About',
}

/** One labeled setting: a bold label (with an optional badge), the control, and an optional
 * muted helper line underneath -- the issue's own suggestion, used for every field on this page
 * instead of repeating the markup. */
function SettingRow({ label, badge, help, children }: { label: string; badge?: string; help?: string; children: ReactNode }) {
  return (
    <div className="setting-row">
      <div className="setting-row-label">
        <span>{label}</span>
        {badge && <span className="genre-chip">{badge}</span>}
      </div>
      <div className="setting-row-control">{children}</div>
      {help && <p className="meta-text">{help}</p>}
    </div>
  )
}

/** General settings (#95): only the fields internal/db.GeneralSettings actually persists.
 * Seerr's own real General tab has many more (API key reveal/regenerate, discover/streaming
 * region+language chips, blocklist tag rules, "Enable Image Caching", YouTube URL, ...) with no
 * backing column in this backend yet -- a real, disclosed gap, not a missing field on this form's
 * part. */
function GeneralSettingsTab() {
  const { loading, error, data } = useApiGet<GeneralSettings>('/settings/general')
  const [form, setForm] = useState<GeneralSettings | null>(null)
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    setForm(data)
  }, [data])

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !form) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    if (!form) {
      return
    }
    setSaving(true)
    setSaveError(null)
    setSaved(false)
    try {
      const updated = await apiPut<GeneralSettings>('/settings/general', form)
      setForm(updated)
      setSaved(true)
    } catch (err) {
      setSaveError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={save}>
      <SettingRow label="Application Title">
        <input
          className="text-input"
          value={form.applicationTitle}
          onChange={(e) => setForm({ ...form, applicationTitle: e.target.value })}
        />
      </SettingRow>
      <SettingRow label="Discover Region" help="ISO 3166-1 region code, e.g. US, GB.">
        <input className="text-input" value={form.discoverRegion} onChange={(e) => setForm({ ...form, discoverRegion: e.target.value })} />
      </SettingRow>
      <SettingRow label="Original Language" help="ISO 639-1 language code, e.g. en.">
        <input
          className="text-input"
          value={form.originalLanguage}
          onChange={(e) => setForm({ ...form, originalLanguage: e.target.value })}
        />
      </SettingRow>
      <SettingRow label="Locale">
        <input className="text-input" value={form.locale} onChange={(e) => setForm({ ...form, locale: e.target.value })} />
      </SettingRow>
      <SettingRow label="Hide Available Media" help="Don't show already-available titles in discover/search results.">
        <input type="checkbox" checked={form.hideAvailable} onChange={(e) => setForm({ ...form, hideAvailable: e.target.checked })} />
      </SettingRow>
      <SettingRow label="Hide Requested Media" help="Don't show already-requested titles in discover/search results.">
        <input type="checkbox" checked={form.hideRequested} onChange={(e) => setForm({ ...form, hideRequested: e.target.checked })} />
      </SettingRow>
      <SettingRow
        label="Allow Special Episodes Requests"
        help="Include season 0 (specials) when a user requests every season of a show."
      >
        <input
          type="checkbox"
          checked={form.enableSpecialEpisodes}
          onChange={(e) => setForm({ ...form, enableSpecialEpisodes: e.target.checked })}
        />
      </SettingRow>
      {saveError && <p className="error-text">{saveError}</p>}
      {saved && <p className="meta-text">Saved.</p>}
      <button className="btn btn-primary" type="submit" disabled={saving}>
        {saving ? 'Saving…' : 'Save Changes'}
      </button>
    </form>
  )
}

// A representative subset of request-related permission bits for a brand-new account's default
// -- not the admin-capability set UsersPage's own ADMIN_PERMISSION_TOGGLES offers (defaulting
// every new signup to Admin/Manage Users/etc. would be a real foot-gun, not a convenience).
const DEFAULT_PERMISSION_TOGGLES: { bit: number; label: string }[] = [
  { bit: PermissionRequest, label: 'Request' },
  { bit: PermissionRequestMovie, label: 'Request Movies' },
  { bit: PermissionRequestTV, label: 'Request TV Series' },
  { bit: PermissionCreateIssues, label: 'Create Issues' },
  { bit: PermissionViewIssues, label: 'View Issues' },
]

/** Users (#125): the one field this backend actually persists for "what a new account can do
 * out of the box" -- GeneralSettings.defaultPermissions (migration 0010), applied by
 * auth.Service.CreateUser/ImportFromPlex/ImportFromJellyfin. A different settings-page tab from
 * General, but the same backing row/endpoint -- GeneralSettingsTab's own full-object fetch-then-
 * PUT already round-trips this field untouched when saving from that tab instead, so no explicit
 * coordination between the two tabs is needed. */
function UsersSettingsTab() {
  const { loading, error, data } = useApiGet<GeneralSettings>('/settings/general')
  const [form, setForm] = useState<GeneralSettings | null>(null)
  const [saving, setSaving] = useState(false)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    setForm(data)
  }, [data])

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !form) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  function toggle(bit: number) {
    setForm((f) => (f ? { ...f, defaultPermissions: f.defaultPermissions & bit ? f.defaultPermissions & ~bit : f.defaultPermissions | bit } : f))
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    if (!form) {
      return
    }
    setSaving(true)
    setSaveError(null)
    setSaved(false)
    try {
      const updated = await apiPut<GeneralSettings>('/settings/general', form)
      setForm(updated)
      setSaved(true)
    } catch (err) {
      setSaveError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <form onSubmit={save}>
      <SettingRow label="Default Permissions" help="Applied to new accounts an admin creates or imports (local, Plex, Jellyfin) -- not accounts that sign themselves up via SSO, which have their own separate default.">
        <div className="permission-toggles">
          {DEFAULT_PERMISSION_TOGGLES.map((p) => (
            <label key={p.bit} className="permission-toggle">
              <input type="checkbox" checked={(form.defaultPermissions & p.bit) !== 0} onChange={() => toggle(p.bit)} />
              {p.label}
            </label>
          ))}
        </div>
      </SettingRow>
      {saveError && <p className="error-text">{saveError}</p>}
      {saved && <p className="meta-text">Saved.</p>}
      <button className="btn btn-primary" type="submit" disabled={saving}>
        {saving ? 'Saving…' : 'Save Changes'}
      </button>
    </form>
  )
}

type ServerKind = 'radarr' | 'sonarr'
type Server = RadarrServer | SonarrServer

function ServerList({ kind, servers, onDeleted }: { kind: ServerKind; servers: Server[]; onDeleted: (id: number) => void }) {
  async function remove(id: number) {
    await apiDelete(`/settings/${kind}/${id}`)
    onDeleted(id)
  }

  if (servers.length === 0) {
    return <p className="empty-state">No {kind === 'radarr' ? 'Radarr' : 'Sonarr'} servers configured.</p>
  }

  return (
    <div className="request-list">
      {servers.map((s) => (
        <div className="request-row" key={s.id}>
          <div className="request-info">
            <p className="request-title">
              {s.name}
              {s.isDefault ? ' · Default' : ''}
              {s.is4k ? ' · 4K' : ''}
            </p>
            <p className="meta-text">
              {s.hostname}:{s.port}
            </p>
          </div>
          <button className="btn btn-danger" onClick={() => remove(s.id)}>
            Delete
          </button>
        </div>
      ))}
    </div>
  )
}

/** Add a Radarr or Sonarr server (#95), with a test-before-save connection check -- the same
 * posture the backend's own POST /settings/{radarr,sonarr}/test endpoints are built for. */
function ServerForm({ kind, onCreated }: { kind: ServerKind; onCreated: (s: Server) => void }) {
  const [name, setName] = useState('')
  const [hostname, setHostname] = useState('')
  const [port, setPort] = useState(kind === 'radarr' ? '7878' : '8989')
  const [useSsl, setUseSsl] = useState(false)
  const [urlBase, setUrlBase] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [qualityProfileId, setQualityProfileId] = useState('1')
  const [rootFolder, setRootFolder] = useState('')
  const [is4k, setIs4k] = useState(false)
  const [isDefault, setIsDefault] = useState(false)
  const [minimumAvailability, setMinimumAvailability] = useState('released')
  const [seriesType, setSeriesType] = useState('standard')
  const [seasonFolder, setSeasonFolder] = useState(true)
  const [testResult, setTestResult] = useState<TestResult | null>(null)
  const [testing, setTesting] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  function connectionFields() {
    return { hostname, port: Number(port), useSsl, urlBase: urlBase || undefined, apiKey }
  }

  async function testConnection() {
    setTesting(true)
    setTestResult(null)
    try {
      setTestResult(await apiPost<TestResult>(`/settings/${kind}/test`, connectionFields()))
    } catch (err) {
      setTestResult({ ok: false, error: err instanceof ApiError ? err.message : 'something went wrong' })
    } finally {
      setTesting(false)
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    setSaving(true)
    setError(null)
    try {
      const body =
        kind === 'radarr'
          ? {
              name, ...connectionFields(), is4k, isDefault,
              qualityProfileId: Number(qualityProfileId), rootFolder, minimumAvailability,
            }
          : {
              name, ...connectionFields(), is4k, isDefault,
              qualityProfileId: Number(qualityProfileId), rootFolder, seriesType, seasonFolder,
            }
      const created = await apiPost<Server>(`/settings/${kind}`, body)
      onCreated(created)
      setName('')
      setHostname('')
      setApiKey('')
      setRootFolder('')
      setTestResult(null)
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  return (
    <form className="server-form" onSubmit={submit}>
      <div className="server-form-grid">
        <input className="text-input" placeholder="Name" value={name} onChange={(e) => setName(e.target.value)} required />
        <input className="text-input" placeholder="Hostname" value={hostname} onChange={(e) => setHostname(e.target.value)} required />
        <input className="text-input" type="number" placeholder="Port" value={port} onChange={(e) => setPort(e.target.value)} required />
        <input className="text-input" placeholder="URL Base (optional)" value={urlBase} onChange={(e) => setUrlBase(e.target.value)} />
        <input className="text-input" placeholder="API Key" value={apiKey} onChange={(e) => setApiKey(e.target.value)} required />
        <input
          className="text-input"
          type="number"
          placeholder="Quality Profile ID"
          value={qualityProfileId}
          onChange={(e) => setQualityProfileId(e.target.value)}
          required
        />
        <input className="text-input" placeholder="Root Folder" value={rootFolder} onChange={(e) => setRootFolder(e.target.value)} required />
        {kind === 'radarr' ? (
          <input
            className="text-input"
            placeholder="Minimum Availability"
            value={minimumAvailability}
            onChange={(e) => setMinimumAvailability(e.target.value)}
          />
        ) : (
          <input className="text-input" placeholder="Series Type" value={seriesType} onChange={(e) => setSeriesType(e.target.value)} />
        )}
      </div>
      <div className="permission-toggles">
        <label className="permission-toggle">
          <input type="checkbox" checked={useSsl} onChange={(e) => setUseSsl(e.target.checked)} />
          Use SSL
        </label>
        <label className="permission-toggle">
          <input type="checkbox" checked={is4k} onChange={(e) => setIs4k(e.target.checked)} />
          4K Server
        </label>
        <label className="permission-toggle">
          <input type="checkbox" checked={isDefault} onChange={(e) => setIsDefault(e.target.checked)} />
          Default Server
        </label>
        {kind === 'sonarr' && (
          <label className="permission-toggle">
            <input type="checkbox" checked={seasonFolder} onChange={(e) => setSeasonFolder(e.target.checked)} />
            Season Folders
          </label>
        )}
      </div>
      <div className="issue-report-form-actions">
        <button className="btn" type="button" onClick={testConnection} disabled={testing}>
          {testing ? 'Testing…' : 'Test Connection'}
        </button>
        <button className="btn btn-primary" type="submit" disabled={saving}>
          {saving ? 'Adding…' : `Add ${kind === 'radarr' ? 'Radarr' : 'Sonarr'} Server`}
        </button>
      </div>
      {testResult && (
        <p className={testResult.ok ? 'meta-text' : 'error-text'}>
          {testResult.ok ? 'Connection OK.' : `Connection failed: ${testResult.error}`}
        </p>
      )}
      {error && <p className="error-text">{error}</p>}
    </form>
  )
}

function ServicesSettingsTab() {
  const radarr = useApiGet<RadarrServer[]>('/settings/radarr')
  const sonarr = useApiGet<SonarrServer[]>('/settings/sonarr')
  const [radarrServers, setRadarrServers] = useState<RadarrServer[]>([])
  const [sonarrServers, setSonarrServers] = useState<SonarrServer[]>([])

  useEffect(() => {
    setRadarrServers(radarr.data ?? [])
  }, [radarr.data])
  useEffect(() => {
    setSonarrServers(sonarr.data ?? [])
  }, [sonarr.data])

  return (
    <div>
      <h2>Radarr</h2>
      {radarr.loading && <p className="empty-state">Loading…</p>}
      {radarr.error && <p className="error-text">{radarr.error}</p>}
      {!radarr.loading && !radarr.error && (
        <ServerList kind="radarr" servers={radarrServers} onDeleted={(id) => setRadarrServers((prev) => prev.filter((s) => s.id !== id))} />
      )}
      <ServerForm kind="radarr" onCreated={(s) => setRadarrServers((prev) => [...prev, s as RadarrServer])} />

      <h2>Sonarr</h2>
      {sonarr.loading && <p className="empty-state">Loading…</p>}
      {sonarr.error && <p className="error-text">{sonarr.error}</p>}
      {!sonarr.loading && !sonarr.error && (
        <ServerList kind="sonarr" servers={sonarrServers} onDeleted={(id) => setSonarrServers((prev) => prev.filter((s) => s.id !== id))} />
      )}
      <ServerForm kind="sonarr" onCreated={(s) => setSonarrServers((prev) => [...prev, s as SonarrServer])} />
    </div>
  )
}

// Matches #50's actually-built agents (internal/notifications), not Seerr's own larger provider
// list. Keys mirror internal/notifications/manager.go's buildAgent -- the only ones each type's
// Send actually reads.
const AGENT_FIELDS: Record<NotificationAgentType, { key: string; label: string }[]> = {
  discord: [
    { key: 'webhookUrl', label: 'Webhook URL' },
    { key: 'username', label: 'Bot Username (optional)' },
  ],
  slack: [{ key: 'webhookUrl', label: 'Webhook URL' }],
  telegram: [
    { key: 'botToken', label: 'Bot Token' },
    { key: 'chatId', label: 'Chat ID' },
  ],
  webhook: [
    { key: 'url', label: 'Webhook URL' },
    { key: 'authHeader', label: 'Authorization Header (optional)' },
  ],
}

function AgentSettings({ type, label }: { type: NotificationAgentType; label: string }) {
  const { loading, error, data } = useApiGet<NotificationAgentConfig>(`/settings/notifications/${type}`)
  const [form, setForm] = useState<NotificationAgentConfig | null>(null)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<TestResult | null>(null)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  useEffect(() => {
    setForm(data)
  }, [data])

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !form) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  function setOption(key: string, value: string) {
    setForm((prev) => prev && { ...prev, options: { ...prev.options, [key]: value } })
  }

  async function save(e: FormEvent) {
    e.preventDefault()
    if (!form) {
      return
    }
    setSaving(true)
    setSaveError(null)
    setSaved(false)
    try {
      setForm(await apiPut<NotificationAgentConfig>(`/settings/notifications/${type}`, { enabled: form.enabled, options: form.options }))
      setSaved(true)
    } catch (err) {
      setSaveError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  async function sendTest() {
    if (!form) {
      return
    }
    setTesting(true)
    setTestResult(null)
    try {
      setTestResult(
        await apiPost<TestResult>(`/settings/notifications/${type}/test`, { enabled: form.enabled, options: form.options }),
      )
    } catch (err) {
      setTestResult({ ok: false, error: err instanceof ApiError ? err.message : 'something went wrong' })
    } finally {
      setTesting(false)
    }
  }

  return (
    <form className="agent-settings" onSubmit={save}>
      <h2>{label}</h2>
      <SettingRow label="Enabled">
        <input type="checkbox" checked={form.enabled} onChange={(e) => setForm({ ...form, enabled: e.target.checked })} />
      </SettingRow>
      {AGENT_FIELDS[type].map((f) => (
        <SettingRow key={f.key} label={f.label}>
          <input className="text-input" value={form.options[f.key] ?? ''} onChange={(e) => setOption(f.key, e.target.value)} />
        </SettingRow>
      ))}
      <div className="issue-report-form-actions">
        <button className="btn" type="button" onClick={sendTest} disabled={testing}>
          {testing ? 'Sending…' : 'Send Test Notification'}
        </button>
        <button className="btn btn-primary" type="submit" disabled={saving}>
          {saving ? 'Saving…' : 'Save Changes'}
        </button>
      </div>
      {testResult && (
        <p className={testResult.ok ? 'meta-text' : 'error-text'}>
          {testResult.ok ? 'Test notification sent.' : `Failed: ${testResult.error}`}
        </p>
      )}
      {saveError && <p className="error-text">{saveError}</p>}
      {saved && <p className="meta-text">Saved.</p>}
    </form>
  )
}

function NotificationsSettingsTab() {
  return (
    <div>
      <AgentSettings type="discord" label="Discord" />
      <AgentSettings type="slack" label="Slack" />
      <AgentSettings type="telegram" label="Telegram" />
      <AgentSettings type="webhook" label="Webhook" />
    </div>
  )
}

/** Metadata Providers (#125): today this is just a TMDB configured-or-not status -- TMDB
 * (internal/metadata) is the only metadata provider this app has at all. The key itself stays
 * env-var-only (CASTRARIUM_TMDB_API_KEY) and is never shown here, even masked -- this tab is
 * where a second provider's own config would show up later, not a placeholder for one that
 * doesn't exist yet. */
function MetadataProvidersSettingsTab() {
  const { loading, error, data } = useApiGet<MetadataProvidersInfo>('/settings/metadata-providers')

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !data) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  return (
    <div>
      <SettingRow label="TMDB" help="Set via CASTRARIUM_TMDB_API_KEY -- never editable here, that value is a secret.">
        {data.tmdbConfigured ? (
          <span className="genre-chip">Configured</span>
        ) : (
          <span className="error-text">Not configured -- search (#19) and every discover row will fail.</span>
        )}
      </SettingRow>
    </div>
  )
}

/** Plex (#125): read-only status of the *server* connection used for Discover's Recently Added
 * row (#123, internal/auth.PlexServerClient) -- not the per-user plex.tv account linking on
 * ProfilePage. Connection settings (host/port/token) stay env-var-only, same secrets posture as
 * the Metadata Providers tab, so this is status-only, no form. */
function PlexSettingsTab() {
  const { loading, error, data } = useApiGet<PlexSettingsInfo>('/settings/plex')

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !data) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  if (!data.configured) {
    return (
      <SettingRow label="Server" help="Set via CASTRARIUM_PLEX_SERVER_HOSTNAME/PORT/TOKEN -- not configured, so Discover's Recently Added row is empty.">
        <span className="meta-text">Not configured</span>
      </SettingRow>
    )
  }

  return (
    <div>
      <SettingRow label="Server" help="Set via CASTRARIUM_PLEX_SERVER_HOSTNAME/PORT/TOKEN -- never editable here, that token is a secret.">
        {data.reachable ? <span className="genre-chip">Reachable</span> : <span className="error-text">Unreachable{data.error ? `: ${data.error}` : ''}</span>}
      </SettingRow>
      {data.reachable && (
        <SettingRow label="Libraries">
          {data.libraries && data.libraries.length > 0 ? (
            <ul>
              {data.libraries.map((lib) => (
                <li key={lib.title}>
                  {lib.title} <span className="meta-text">({lib.type})</span>
                </li>
              ))}
            </ul>
          ) : (
            <span className="meta-text">None found</span>
          )}
        </SettingRow>
      )}
    </div>
  )
}

/** Network (#125): deliberately read-only, unlike real Seerr's own editable Network tab -- see
 * internal/api/network_settings.go's doc comment for why (no live-reload path for the HTTP
 * listener, nothing here a save button could actually apply). */
function NetworkSettingsTab() {
  const { loading, error, data } = useApiGet<NetworkSettingsInfo>('/settings/network')

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !data) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  return (
    <div>
      <SettingRow label="Listen Address" help="Set via CASTRARIUM_HTTP_ADDR at startup -- changing it requires a restart, so it isn't editable here.">
        <span className="meta-text">{data.httpAddr}</span>
      </SettingRow>
      <SettingRow label="Application URL" help="Set via CASTRARIUM_APP_URL -- used to build clickable links in emails (e.g. password reset).">
        <span className="meta-text">{data.appUrl || 'not set'}</span>
      </SettingRow>
    </div>
  )
}

/** About (#125): version/build info and project links -- the one settings tab with no real
 * upstream Seerr equivalent worth adapting (its own About tab also covers update-check state and
 * other fields Castrarium doesn't have); just enough for an admin to see what's actually running. */
function AboutSettingsTab() {
  const { loading, error, data } = useApiGet<AboutInfo>('/settings/about')

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !data) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  return (
    <div>
      <SettingRow label="Version">
        <span>{data.version}</span>
      </SettingRow>
      <SettingRow label="Go Version">
        <span>{data.goVersion}</span>
      </SettingRow>
      <SettingRow label="Source & License">
        <p>
          <a href={data.repoUrl} target="_blank" rel="noreferrer">
            {data.repoUrl}
          </a>
        </p>
        <p>
          <a href={data.licenseUrl} target="_blank" rel="noreferrer">
            GNU General Public License v3.0
          </a>
        </p>
      </SettingRow>
    </div>
  )
}

/** Admin settings (#95, #125): General | Services (Radarr/Sonarr) | Notifications | About --
 * Castrarium's own equivalent only needs the tabs its own backend actually supports (the issue's
 * own scoping note), not a dead tab for every one of Seerr's own real integrations it doesn't
 * have (Plex, Network, Metadata Providers, Logs, Jobs & Cache -- each its own tracked follow-up). */
export function SettingsPage() {
  const [tab, setTab] = useState<Tab>('general')

  return (
    <div>
      <h1>Settings</h1>
      <div className="settings-tabs">
        {(['general', 'users', 'services', 'notifications', 'metadataProviders', 'plex', 'network', 'about'] as Tab[]).map((t) => (
          <button
            key={t}
            className={`settings-tab${tab === t ? ' settings-tab-active' : ''}`}
            onClick={() => setTab(t)}
            type="button"
          >
            {TAB_LABELS[t]}
          </button>
        ))}
      </div>
      {tab === 'general' && <GeneralSettingsTab />}
      {tab === 'users' && <UsersSettingsTab />}
      {tab === 'services' && <ServicesSettingsTab />}
      {tab === 'notifications' && <NotificationsSettingsTab />}
      {tab === 'metadataProviders' && <MetadataProvidersSettingsTab />}
      {tab === 'plex' && <PlexSettingsTab />}
      {tab === 'network' && <NetworkSettingsTab />}
      {tab === 'about' && <AboutSettingsTab />}
    </div>
  )
}
