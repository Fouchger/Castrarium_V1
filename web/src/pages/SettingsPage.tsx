import { useEffect, useState, type FormEvent, type ReactNode } from 'react'
import { apiDelete, apiGet, apiPost, apiPut, ApiError } from '../api/client'
import type {
  AboutInfo,
  BackupInfo,
  CacheSettingsInfo,
  GeneralSettings,
  GitHubRelease,
  JobStatus,
  LogEntry,
  LogsResult,
  MetadataProvidersInfo,
  NetworkSettingsInfo,
  NotificationAgentConfig,
  NotificationAgentType,
  PlexSettingsInfo,
  RadarrServer,
  RadarrTestResult,
  SonarrServer,
  SonarrTestResult,
  StatusInfo,
  TautulliSettingsInfo,
  TestResult,
} from '../api/types'
import { Modal } from '../components/Modal'
import { PermissionToggles } from '../components/PermissionToggles'
import { useApiGet } from '../hooks/useApiGet'

type Tab = 'general' | 'users' | 'services' | 'notifications' | 'metadataProviders' | 'plex' | 'network' | 'logs' | 'jobsCache' | 'backup' | 'about'

const TAB_LABELS: Record<Tab, string> = {
  general: 'General',
  users: 'Users',
  services: 'Services',
  notifications: 'Notifications',
  metadataProviders: 'Metadata Providers',
  plex: 'Plex',
  network: 'Network',
  logs: 'Logs',
  jobsCache: 'Jobs & Cache',
  backup: 'Backup',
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

  // form starts as a copy of the fetched data, then gets edited locally -- re-synced from
  // render, not an effect, whenever the fetch actually produces a new value.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setForm(data)
  }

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
      <SettingRow
        label="Application URL"
        help="Used to build clickable links in emails (e.g. password reset). Leave blank to use the CASTRARIUM_APP_URL environment variable instead."
      >
        <input
          className="text-input"
          placeholder="https://castrarium.example.com"
          value={form.applicationUrl}
          onChange={(e) => setForm({ ...form, applicationUrl: e.target.value })}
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
      <SettingRow label="Hide Blocklisted Items" help="Hide blocklisted titles from discover and search results.">
        <input type="checkbox" checked={form.hideBlocklisted} onChange={(e) => setForm({ ...form, hideBlocklisted: e.target.checked })} />
      </SettingRow>
      <SettingRow
        label="Allow Partial Series Requests"
        help="Let a user request specific seasons of a show instead of only every season at once."
      >
        <input
          type="checkbox"
          checked={form.partialRequestsEnabled}
          onChange={(e) => setForm({ ...form, partialRequestsEnabled: e.target.checked })}
        />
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
      <SettingRow
        label="Version Check"
        help="Check GitHub for a newer release and show it on the About tab. Disabling this never contacts GitHub."
      >
        <input type="checkbox" checked={form.versionCheck} onChange={(e) => setForm({ ...form, versionCheck: e.target.checked })} />
      </SettingRow>
      <SettingRow
        label="Backup Retention (days)"
        help="How long scheduled backups are kept before the backup job's cleanup step deletes them. The backup schedule itself is set on the Jobs & Cache tab."
      >
        <input
          className="text-input"
          type="number"
          min={1}
          value={form.backupRetentionDays}
          onChange={(e) => setForm({ ...form, backupRetentionDays: Number(e.target.value) })}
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

  // form starts as a copy of the fetched data, then gets edited locally -- re-synced from
  // render, not an effect, whenever the fetch actually produces a new value.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setForm(data)
  }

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

  // #152: mirrors the server-side guard in internal/api/settings.go -- shown so the admin sees
  // why Save would fail before submitting, not just after a 400 comes back.
  const bothLoginMethodsOff = !form.localLogin && !form.plexLogin

  return (
    <form onSubmit={save}>
      <h2>Login Methods</h2>
      <p className="meta-text">Configure login methods for users.</p>
      <SettingRow label="Enable Local Sign-In" help="Allow users to sign in with their email address and password. At least one of Local or Plex sign-in must stay enabled.">
        <input type="checkbox" checked={form.localLogin} onChange={(e) => setForm({ ...form, localLogin: e.target.checked })} />
      </SettingRow>
      <SettingRow label="Enable Plex Sign-In" help="Allow users to sign in with their Plex account. At least one of Local or Plex sign-in must stay enabled.">
        <input type="checkbox" checked={form.plexLogin} onChange={(e) => setForm({ ...form, plexLogin: e.target.checked })} />
      </SettingRow>
      {bothLoginMethodsOff && <p className="error-text">At least one of Local or Plex sign-in must stay enabled.</p>}
      <SettingRow label="Enable New Plex/Jellyfin Sign-In" help="Allow Plex or Jellyfin users with access to this server to sign in without first being imported.">
        <input type="checkbox" checked={form.newSSOLogin} onChange={(e) => setForm({ ...form, newSSOLogin: e.target.checked })} />
      </SettingRow>
      <SettingRow label="Global Movie Request Limit" help="How many movies a user without Manage Requests can request in the given window. 0 means unlimited.">
        <input
          className="text-input"
          type="number"
          min={0}
          value={form.movieQuotaLimit}
          onChange={(e) => setForm({ ...form, movieQuotaLimit: Number(e.target.value) })}
        />
        <span className="meta-text">per</span>
        <input
          className="text-input"
          type="number"
          min={1}
          value={form.movieQuotaDays}
          onChange={(e) => setForm({ ...form, movieQuotaDays: Number(e.target.value) })}
        />
        <span className="meta-text">days</span>
      </SettingRow>
      <SettingRow label="Global Series Request Limit" help="How many series a user without Manage Requests can request in the given window. 0 means unlimited.">
        <input
          className="text-input"
          type="number"
          min={0}
          value={form.tvQuotaLimit}
          onChange={(e) => setForm({ ...form, tvQuotaLimit: Number(e.target.value) })}
        />
        <span className="meta-text">per</span>
        <input
          className="text-input"
          type="number"
          min={1}
          value={form.tvQuotaDays}
          onChange={(e) => setForm({ ...form, tvQuotaDays: Number(e.target.value) })}
        />
        <span className="meta-text">days</span>
      </SettingRow>
      <SettingRow label="Default Permissions" help="Applied to new accounts an admin creates or imports (local, Plex, Jellyfin) -- not accounts that sign themselves up via SSO, which have their own separate default.">
        <PermissionToggles value={form.defaultPermissions} onChange={toggle} />
      </SettingRow>
      {saveError && <p className="error-text">{saveError}</p>}
      {saved && <p className="meta-text">Saved.</p>}
      <button className="btn btn-primary" type="submit" disabled={saving || bothLoginMethodsOff}>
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

const RADARR_MINIMUM_AVAILABILITY = [
  { value: 'announced', label: 'Announced' },
  { value: 'inCinemas', label: 'In Cinemas' },
  { value: 'released', label: 'Released' },
]
const SONARR_SERIES_TYPE = [
  { value: 'standard', label: 'Standard' },
  { value: 'daily', label: 'Daily' },
]

/** Add a Radarr or Sonarr server (#95, #266), as a modal matching Seerr's real RadarrModal/
 * SonarrModal: Quality Profile/Root Folder/Tags are real dropdowns, disabled until Test
 * Connection succeeds and populates them from the live server -- an admin never has to already
 * know Radarr/Sonarr's internal numeric IDs or exact path strings. */
function ServerModal({ kind, onCreated, onClose }: { kind: ServerKind; onCreated: (s: Server) => void; onClose: () => void }) {
  const [name, setName] = useState('')
  const [hostname, setHostname] = useState('')
  const [port, setPort] = useState(kind === 'radarr' ? '7878' : '8989')
  const [useSsl, setUseSsl] = useState(false)
  const [urlBase, setUrlBase] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [qualityProfileId, setQualityProfileId] = useState('')
  const [rootFolder, setRootFolder] = useState('')
  const [is4k, setIs4k] = useState(false)
  const [isDefault, setIsDefault] = useState(false)
  const [minimumAvailability, setMinimumAvailability] = useState('released')
  const [seriesType, setSeriesType] = useState('standard')
  const [seasonFolder, setSeasonFolder] = useState(true)
  const [selectedTags, setSelectedTags] = useState<number[]>([])
  // #267: "Enable Automatic Search" is Seerr's own label and default (checked) -- stored
  // inverted as preventSearch, same double-negative the backend/Radarr/Sonarr APIs use.
  const [enableSearch, setEnableSearch] = useState(true)
  const [externalUrl, setExternalUrl] = useState('')
  // #297: "Automatically add an additional tag with the requester's user ID & display name."
  const [tagRequests, setTagRequests] = useState(false)
  // #299: "Scan Radarr/Sonarr for existing media and request status so users cannot request
  // content already available." Off by default, matching Seerr's own default.
  const [syncEnabled, setSyncEnabled] = useState(false)
  // #298: Sonarr-only anime-specific overrides -- each falls back to the field above when unset.
  const [animeSeriesType, setAnimeSeriesType] = useState('anime')
  const [animeProfileId, setAnimeProfileId] = useState('')
  const [animeRootFolder, setAnimeRootFolder] = useState('')
  const [animeLanguageProfileId, setAnimeLanguageProfileId] = useState('')
  const [selectedAnimeTags, setSelectedAnimeTags] = useState<number[]>([])
  const [testResult, setTestResult] = useState<RadarrTestResult | SonarrTestResult | null>(null)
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
      const result = await apiPost<RadarrTestResult | SonarrTestResult>(`/settings/${kind}/test`, connectionFields())
      setTestResult(result)
      if (result.ok && result.rootFolders && result.rootFolders.length > 0 && !rootFolder) {
        setRootFolder(result.rootFolders[0].path)
      }
      if (result.ok && result.profiles && result.profiles.length > 0 && !qualityProfileId) {
        setQualityProfileId(String(result.profiles[0].id))
      }
    } catch (err) {
      setTestResult({ ok: false, error: err instanceof ApiError ? err.message : 'something went wrong' })
    } finally {
      setTesting(false)
    }
  }

  function toggleTag(id: number) {
    setSelectedTags((prev) => (prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id]))
  }

  function toggleAnimeTag(id: number) {
    setSelectedAnimeTags((prev) => (prev.includes(id) ? prev.filter((t) => t !== id) : [...prev, id]))
  }

  async function submit() {
    setSaving(true)
    setError(null)
    try {
      const body =
        kind === 'radarr'
          ? {
              name, ...connectionFields(), is4k, isDefault,
              qualityProfileId: Number(qualityProfileId), rootFolder, minimumAvailability, tags: selectedTags,
              preventSearch: !enableSearch, externalUrl: externalUrl || undefined, tagRequests, syncEnabled,
            }
          : {
              name, ...connectionFields(), is4k, isDefault,
              qualityProfileId: Number(qualityProfileId), rootFolder, seriesType, seasonFolder, tags: selectedTags,
              preventSearch: !enableSearch, externalUrl: externalUrl || undefined, tagRequests, syncEnabled,
              animeSeriesType,
              activeAnimeProfileId: animeProfileId ? Number(animeProfileId) : undefined,
              activeAnimeDirectory: animeRootFolder || undefined,
              activeAnimeLanguageProfileId: animeLanguageProfileId ? Number(animeLanguageProfileId) : undefined,
              animeTags: selectedAnimeTags,
            }
      const created = await apiPost<Server>(`/settings/${kind}`, body)
      onCreated(created)
      onClose()
    } catch (err) {
      setError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  const validated = testResult?.ok === true
  const okDisabled = saving || testing || !validated || !qualityProfileId || !rootFolder || !name || !hostname

  return (
    <Modal
      title={`Add ${kind === 'radarr' ? 'Radarr' : 'Sonarr'} Server`}
      onCancel={onClose}
      onOk={submit}
      okText={saving ? 'Adding…' : 'Add Server'}
      okDisabled={okDisabled}
    >
      <div className="server-form-grid">
        <input className="text-input" placeholder="Name" value={name} onChange={(e) => setName(e.target.value)} required />
        <input className="text-input" placeholder="Hostname" value={hostname} onChange={(e) => setHostname(e.target.value)} required />
        <input className="text-input" type="number" placeholder="Port" value={port} onChange={(e) => setPort(e.target.value)} required />
        <input className="text-input" placeholder="URL Base (optional)" value={urlBase} onChange={(e) => setUrlBase(e.target.value)} />
        <input className="text-input" placeholder="API Key" value={apiKey} onChange={(e) => setApiKey(e.target.value)} required />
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
        <button className="btn" type="button" onClick={testConnection} disabled={testing || !hostname || !port || !apiKey}>
          {testing ? 'Testing…' : 'Test Connection'}
        </button>
        {testResult && (
          <p className={testResult.ok ? 'meta-text' : 'error-text'}>
            {testResult.ok ? 'Connection OK.' : `Connection failed: ${testResult.error}`}
          </p>
        )}
      </div>
      <SettingRow label="Quality Profile">
        <select
          className="text-input"
          value={qualityProfileId}
          onChange={(e) => setQualityProfileId(e.target.value)}
          disabled={!validated}
        >
          <option value="">{!validated ? 'Test connection to load quality profiles' : 'Select quality profile'}</option>
          {testResult?.profiles?.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>
      </SettingRow>
      <SettingRow label="Root Folder">
        <select className="text-input" value={rootFolder} onChange={(e) => setRootFolder(e.target.value)} disabled={!validated}>
          <option value="">{!validated ? 'Test connection to load root folders' : 'Select root folder'}</option>
          {testResult?.rootFolders?.map((f) => (
            <option key={f.id} value={f.path}>
              {f.path}
            </option>
          ))}
        </select>
      </SettingRow>
      {kind === 'radarr' ? (
        <SettingRow label="Minimum Availability">
          <select className="text-input" value={minimumAvailability} onChange={(e) => setMinimumAvailability(e.target.value)}>
            {RADARR_MINIMUM_AVAILABILITY.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </SettingRow>
      ) : (
        <SettingRow label="Series Type">
          <select className="text-input" value={seriesType} onChange={(e) => setSeriesType(e.target.value)}>
            {SONARR_SERIES_TYPE.map((o) => (
              <option key={o.value} value={o.value}>
                {o.label}
              </option>
            ))}
          </select>
        </SettingRow>
      )}
      <SettingRow label="Tags" help={!validated ? 'Test connection to load tags.' : undefined}>
        {validated && testResult?.tags && testResult.tags.length > 0 ? (
          <div className="permission-toggles">
            {testResult.tags.map((tag) => (
              <label className="permission-toggle" key={tag.id}>
                <input type="checkbox" checked={selectedTags.includes(tag.id)} onChange={() => toggleTag(tag.id)} />
                {tag.label}
              </label>
            ))}
          </div>
        ) : (
          <span className="meta-text">{validated ? 'No tags.' : ''}</span>
        )}
      </SettingRow>
      {kind === 'sonarr' && (
        <>
          <SettingRow label="Anime Series Type">
            <select className="text-input" value={animeSeriesType} onChange={(e) => setAnimeSeriesType(e.target.value)}>
              <option value="anime">Anime</option>
              <option value="standard">Standard</option>
            </select>
          </SettingRow>
          <SettingRow label="Anime Quality Profile">
            <select
              className="text-input"
              value={animeProfileId}
              onChange={(e) => setAnimeProfileId(e.target.value)}
              disabled={!validated}
            >
              <option value="">{!validated ? 'Test connection to load quality profiles' : 'Select quality profile'}</option>
              {testResult?.profiles?.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name}
                </option>
              ))}
            </select>
          </SettingRow>
          <SettingRow label="Anime Root Folder">
            <select className="text-input" value={animeRootFolder} onChange={(e) => setAnimeRootFolder(e.target.value)} disabled={!validated}>
              <option value="">{!validated ? 'Test connection to load root folders' : 'Select root folder'}</option>
              {testResult?.rootFolders?.map((f) => (
                <option key={f.id} value={f.path}>
                  {f.path}
                </option>
              ))}
            </select>
          </SettingRow>
          {(testResult as SonarrTestResult | null)?.languageProfiles && (
            <SettingRow label="Anime Language Profile">
              <select
                className="text-input"
                value={animeLanguageProfileId}
                onChange={(e) => setAnimeLanguageProfileId(e.target.value)}
                disabled={!validated}
              >
                <option value="">{!validated ? 'Test connection to load language profiles' : 'Select language profile'}</option>
                {(testResult as SonarrTestResult | null)?.languageProfiles?.map((p) => (
                  <option key={p.id} value={p.id}>
                    {p.name}
                  </option>
                ))}
              </select>
            </SettingRow>
          )}
          <SettingRow label="Anime Tags" help={!validated ? 'Test connection to load tags.' : undefined}>
            {validated && testResult?.tags && testResult.tags.length > 0 ? (
              <div className="permission-toggles">
                {testResult.tags.map((tag) => (
                  <label className="permission-toggle" key={tag.id}>
                    <input type="checkbox" checked={selectedAnimeTags.includes(tag.id)} onChange={() => toggleAnimeTag(tag.id)} />
                    {tag.label}
                  </label>
                ))}
              </div>
            ) : (
              <span className="meta-text">{validated ? 'No tags.' : ''}</span>
            )}
          </SettingRow>
        </>
      )}
      <SettingRow
        label="External URL"
        help="For clickable links on media pages when the hostname is not reachable from outside your network."
      >
        <input
          className="text-input"
          type="url"
          placeholder={`https://${kind}.example.com`}
          value={externalUrl}
          onChange={(e) => setExternalUrl(e.target.value)}
        />
      </SettingRow>
      <div>
        <label className="permission-toggle">
          <input type="checkbox" checked={enableSearch} onChange={(e) => setEnableSearch(e.target.checked)} />
          Enable Automatic Search
        </label>
        <p className="meta-text permission-toggle-description">
          Automatically trigger a search in {kind === 'radarr' ? 'Radarr' : 'Sonarr'} when a request is approved.
        </p>
      </div>
      <div>
        <label className="permission-toggle">
          <input type="checkbox" checked={tagRequests} onChange={(e) => setTagRequests(e.target.checked)} />
          Tag Requests
        </label>
        <p className="meta-text permission-toggle-description">
          Automatically add an additional tag with the requester's user ID &amp; display name.
        </p>
      </div>
      <div>
        <label className="permission-toggle">
          <input type="checkbox" checked={syncEnabled} onChange={(e) => setSyncEnabled(e.target.checked)} />
          Enable Scan
        </label>
        <p className="meta-text permission-toggle-description">
          Scan {kind === 'radarr' ? 'Radarr' : 'Sonarr'} for existing media and request status so users cannot request content already available.
        </p>
      </div>
      {error && <p className="error-text">{error}</p>}
    </Modal>
  )
}

function ServicesSettingsTab() {
  const radarr = useApiGet<RadarrServer[]>('/settings/radarr')
  const sonarr = useApiGet<SonarrServer[]>('/settings/sonarr')
  const [radarrServers, setRadarrServers] = useState<RadarrServer[]>([])
  const [sonarrServers, setSonarrServers] = useState<SonarrServer[]>([])
  const [showRadarrModal, setShowRadarrModal] = useState(false)
  const [showSonarrModal, setShowSonarrModal] = useState(false)

  // radarrServers/sonarrServers start as a copy of the fetched data, then get mutated locally
  // (add/delete above) -- re-synced from render, not an effect, whenever a fetch actually
  // produces a new value.
  const [trackedRadarr, setTrackedRadarr] = useState(radarr.data)
  if (radarr.data !== trackedRadarr) {
    setTrackedRadarr(radarr.data)
    setRadarrServers(radarr.data ?? [])
  }
  const [trackedSonarr, setTrackedSonarr] = useState(sonarr.data)
  if (sonarr.data !== trackedSonarr) {
    setTrackedSonarr(sonarr.data)
    setSonarrServers(sonarr.data ?? [])
  }

  return (
    <div>
      <h2>Radarr</h2>
      {radarr.loading && <p className="empty-state">Loading…</p>}
      {radarr.error && <p className="error-text">{radarr.error}</p>}
      {!radarr.loading && !radarr.error && (
        <ServerList kind="radarr" servers={radarrServers} onDeleted={(id) => setRadarrServers((prev) => prev.filter((s) => s.id !== id))} />
      )}
      <button className="btn btn-primary" type="button" onClick={() => setShowRadarrModal(true)}>
        Add Radarr Server
      </button>
      {showRadarrModal && (
        <ServerModal
          kind="radarr"
          onClose={() => setShowRadarrModal(false)}
          onCreated={(s) => setRadarrServers((prev) => [...prev, s as RadarrServer])}
        />
      )}

      <h2>Sonarr</h2>
      {sonarr.loading && <p className="empty-state">Loading…</p>}
      {sonarr.error && <p className="error-text">{sonarr.error}</p>}
      {!sonarr.loading && !sonarr.error && (
        <ServerList kind="sonarr" servers={sonarrServers} onDeleted={(id) => setSonarrServers((prev) => prev.filter((s) => s.id !== id))} />
      )}
      <button className="btn btn-primary" type="button" onClick={() => setShowSonarrModal(true)}>
        Add Sonarr Server
      </button>
      {showSonarrModal && (
        <ServerModal
          kind="sonarr"
          onClose={() => setShowSonarrModal(false)}
          onCreated={(s) => setSonarrServers((prev) => [...prev, s as SonarrServer])}
        />
      )}
    </div>
  )
}

// Matches #50/#231's actually-built agents (internal/notifications), not Seerr's or Prowlarr's
// own larger provider lists. Keys mirror internal/notifications/manager.go's buildAgent -- the
// only ones each type's Send actually reads.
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
  gotify: [
    { key: 'serverUrl', label: 'Server URL' },
    { key: 'appToken', label: 'Application Token' },
    { key: 'priority', label: 'Priority (0-10, optional)' },
  ],
  ntfy: [
    { key: 'serverUrl', label: 'Server URL (e.g. https://ntfy.sh)' },
    { key: 'topic', label: 'Topic' },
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

  // form starts as a copy of the fetched data, then gets edited locally -- re-synced from
  // render, not an effect, whenever the fetch actually produces a new value.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setForm(data)
  }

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
      <AgentSettings type="gotify" label="Gotify" />
      <AgentSettings type="ntfy" label="ntfy" />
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
/** Tautulli (#170): a separately-run app that monitors a Plex Media Server and records watch
 * history -- Castrarium talks to its REST API as a client (the same posture as Radarr/Sonarr),
 * backing the profile page's "Recently Watched" row. Placed in this same Plex tab, matching
 * seerr-team/seerr's own placement (its SettingsPlex.tsx), not a separate tab. */
function TautulliSettingsSection() {
  const { loading, error, data } = useApiGet<TautulliSettingsInfo>('/settings/tautulli')
  const [form, setForm] = useState<TautulliSettingsInfo | null>(null)
  const [saving, setSaving] = useState(false)
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState<TestResult | null>(null)
  const [saveError, setSaveError] = useState<string | null>(null)
  const [saved, setSaved] = useState(false)

  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setForm(data)
  }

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
      setForm(await apiPut<TautulliSettingsInfo>('/settings/tautulli', form))
      setSaved(true)
    } catch (err) {
      setSaveError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setSaving(false)
    }
  }

  async function testConnection() {
    if (!form) {
      return
    }
    setTesting(true)
    setTestResult(null)
    try {
      setTestResult(await apiPost<TestResult>('/settings/tautulli/test', form))
    } catch (err) {
      setTestResult({ ok: false, error: err instanceof ApiError ? err.message : 'something went wrong' })
    } finally {
      setTesting(false)
    }
  }

  return (
    <form className="agent-settings" onSubmit={save}>
      <h2>Tautulli</h2>
      <SettingRow label="Hostname">
        <input className="text-input" value={form.hostname} onChange={(e) => setForm({ ...form, hostname: e.target.value })} />
      </SettingRow>
      <SettingRow label="Port">
        <input className="text-input" type="number" value={form.port} onChange={(e) => setForm({ ...form, port: Number(e.target.value) })} />
      </SettingRow>
      <SettingRow label="Use SSL">
        <input type="checkbox" checked={form.useSsl} onChange={(e) => setForm({ ...form, useSsl: e.target.checked })} />
      </SettingRow>
      <SettingRow label="URL Base (optional)">
        <input className="text-input" value={form.urlBase} onChange={(e) => setForm({ ...form, urlBase: e.target.value })} />
      </SettingRow>
      <SettingRow label="API Key">
        <input className="text-input" value={form.apiKey} onChange={(e) => setForm({ ...form, apiKey: e.target.value })} />
      </SettingRow>
      <SettingRow label="External URL" help="The public-facing address for your Tautulli server, used for an 'Open in Tautulli' link on Recently Watched -- separate from the hostname above, which is used to actually reach it.">
        <input className="text-input" value={form.externalUrl} onChange={(e) => setForm({ ...form, externalUrl: e.target.value })} />
      </SettingRow>
      <div className="issue-report-form-actions">
        <button className="btn" type="button" onClick={testConnection} disabled={testing}>
          {testing ? 'Testing…' : 'Test Connection'}
        </button>
        <button className="btn btn-primary" type="submit" disabled={saving}>
          {saving ? 'Saving…' : 'Save Changes'}
        </button>
      </div>
      {testResult && (
        <p className={testResult.ok ? 'meta-text' : 'error-text'}>
          {testResult.ok ? 'Connection OK.' : `Connection failed: ${testResult.error}`}
        </p>
      )}
      {saveError && <p className="error-text">{saveError}</p>}
      {saved && <p className="meta-text">Saved.</p>}
    </form>
  )
}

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
      <div>
        <SettingRow label="Server" help="Set via CASTRARIUM_PLEX_SERVER_HOSTNAME/PORT/TOKEN -- not configured, so Discover's Recently Added row is empty.">
          <span className="meta-text">Not configured</span>
        </SettingRow>
        <TautulliSettingsSection />
      </div>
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
      <TautulliSettingsSection />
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

const LOG_LEVEL_FILTERS = ['debug', 'info', 'warn', 'error'] as const

const LOGS_PAGE_SIZES = [10, 25, 50, 100]

// Builds the same single-line log string Seerr's own copyLogString does (timestamp [level]
// [label]: message {data}) -- #274. Castrarium's LogEntry has no label field (see #274's own
// scope note on why that's deferred), so that bracketed segment never appears here.
function logEntryToClipboardString(entry: LogEntry): string {
  const attrs = entry.attrs && Object.keys(entry.attrs).length > 0 ? JSON.stringify(entry.attrs) : ''
  return `${entry.timestamp} [${entry.level}]: ${entry.message}${attrs}`
}

/** Log details (#274): Time/Level/Message/Additional Data, plus a Copy to Clipboard action --
 * matching Seerr's own SettingsLogs details modal, minus the Label row (no equivalent field,
 * see #274). */
function LogDetailsModal({ entry, onClose }: { entry: LogEntry; onClose: () => void }) {
  const [copied, setCopied] = useState(false)

  // navigator.clipboard is undefined outside a secure context (HTTPS or localhost) -- a plain
  // HTTP LAN deployment, which self-hosted Castrarium instances commonly are, is exactly that.
  // Fall back to the older execCommand('copy') path via a hidden, selected textarea, same
  // technique the `copy-to-clipboard` package upstream Seerr itself depends on uses internally.
  async function copyToClipboard() {
    const text = logEntryToClipboardString(entry)
    if (navigator.clipboard) {
      await navigator.clipboard.writeText(text)
      setCopied(true)
      return
    }
    const textarea = document.createElement('textarea')
    textarea.value = text
    textarea.style.position = 'fixed'
    textarea.style.opacity = '0'
    document.body.appendChild(textarea)
    textarea.select()
    document.execCommand('copy')
    document.body.removeChild(textarea)
    setCopied(true)
  }

  return (
    <Modal title="Log Details" onCancel={onClose} onOk={copyToClipboard} okText={copied ? 'Copied!' : 'Copy to Clipboard'}>
      <SettingRow label="Time">
        <span>{new Date(entry.timestamp).toLocaleString()}</span>
      </SettingRow>
      <SettingRow label="Level">
        <span className={`log-level log-level-${entry.level}`}>{entry.level}</span>
      </SettingRow>
      <SettingRow label="Message">
        <span>{entry.message}</span>
      </SettingRow>
      {entry.attrs && Object.keys(entry.attrs).length > 0 && (
        <SettingRow label="Additional Data">
          <pre className="log-details-data">{JSON.stringify(entry.attrs, null, 2)}</pre>
        </SettingRow>
      )}
    </Modal>
  )
}

/** Logs (#133, #274): the last ~1000 structured log lines, backed by a Redis capped list
 * (internal/cache.LogStore) -- see that file's own doc comment for why not a JSON log file like
 * real Seerr's own Logs tab. filter/search/pagination query params mirror Seerr's own endpoint
 * shape (take/skip/search/filter), including the cascading filter semantics ("warn" also shows
 * error). Page-size selector, Pause/Resume auto-refresh, and a View Details modal match Seerr's
 * real SettingsLogs component (read in full this session); its Label column is deferred -- see
 * #274's own scope note (no logger call site anywhere sets one yet, so the column would always
 * be empty). */
function LogsSettingsTab() {
  const [filter, setFilter] = useState<string>('')
  const [search, setSearch] = useState('')
  const [page, setPage] = useState(0)
  const [pageSize, setPageSize] = useState(25)
  // 0 means paused. A dedicated fetch effect (not useApiGet) keeps the previous page's rows on
  // screen across a refresh tick instead of flashing back to "Loading…" every interval -- only
  // an actual filter/search/page/pageSize change should do that.
  const [refreshInterval, setRefreshInterval] = useState(5000)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [data, setData] = useState<LogsResult | null>(null)
  const [activeLog, setActiveLog] = useState<LogEntry | null>(null)

  const params = new URLSearchParams({ take: String(pageSize), skip: String(page * pageSize) })
  if (filter) params.set('filter', filter)
  if (search) params.set('search', search)
  const path = `/settings/logs?${params.toString()}`

  // Resetting loading/error when path changes happens during render (same pattern useApiGet.ts
  // itself documents) -- the effect below is left to do only the actual fetch.
  const [trackedPath, setTrackedPath] = useState(path)
  if (path !== trackedPath) {
    setTrackedPath(path)
    setLoading(true)
    setError(null)
  }

  useEffect(() => {
    let cancelled = false
    function load() {
      apiGet<LogsResult>(path)
        .then((result) => {
          if (!cancelled) {
            setData(result)
            setLoading(false)
          }
        })
        .catch((err) => {
          if (!cancelled) {
            setError(err instanceof ApiError ? err.message : 'something went wrong loading logs')
            setLoading(false)
          }
        })
    }
    load()
    if (refreshInterval <= 0) {
      return () => {
        cancelled = true
      }
    }
    const id = setInterval(load, refreshInterval)
    return () => {
      cancelled = true
      clearInterval(id)
    }
  }, [path, refreshInterval])

  function submitSearch(e: FormEvent) {
    e.preventDefault()
    setPage(0)
  }

  return (
    <div>
      {activeLog && <LogDetailsModal entry={activeLog} onClose={() => setActiveLog(null)} />}
      <form className="logs-toolbar" onSubmit={submitSearch}>
        <div className="logs-filters">
          <button type="button" className={`settings-tab${filter === '' ? ' settings-tab-active' : ''}`} onClick={() => { setFilter(''); setPage(0) }}>
            All
          </button>
          {LOG_LEVEL_FILTERS.map((lvl) => (
            <button
              key={lvl}
              type="button"
              className={`settings-tab${filter === lvl ? ' settings-tab-active' : ''}`}
              onClick={() => { setFilter(lvl); setPage(0) }}
            >
              {lvl}
            </button>
          ))}
        </div>
        <input
          type="search"
          placeholder="Search message text"
          value={search}
          onChange={(e) => setSearch(e.target.value)}
        />
        <button className="btn btn-primary" type="submit">Search</button>
        <button
          className="btn"
          type="button"
          onClick={() => setRefreshInterval((r) => (r > 0 ? 0 : 5000))}
        >
          {refreshInterval > 0 ? 'Pause' : 'Resume'}
        </button>
      </form>

      {loading && <p className="empty-state">Loading…</p>}
      {error && <p className="error-text">{error}</p>}
      {data && (
        <>
          <table className="logs-table">
            <thead>
              <tr>
                <th>Time</th>
                <th>Level</th>
                <th>Message</th>
                <th />
              </tr>
            </thead>
            <tbody>
              {data.results.map((entry, i) => (
                <tr key={i} className={`log-row log-row-${entry.level}`}>
                  <td className="meta-text">{new Date(entry.timestamp).toLocaleString()}</td>
                  <td>
                    <span className={`log-level log-level-${entry.level}`}>{entry.level}</span>
                  </td>
                  <td>{entry.message}</td>
                  <td>
                    {entry.attrs && Object.keys(entry.attrs).length > 0 && (
                      <button className="btn" type="button" onClick={() => setActiveLog(entry)}>
                        View Details
                      </button>
                    )}
                  </td>
                </tr>
              ))}
              {data.results.length === 0 && (
                <tr>
                  <td colSpan={4} className="empty-state">No log lines match.</td>
                </tr>
              )}
            </tbody>
          </table>
          <div className="logs-pagination">
            <button className="btn" type="button" disabled={page === 0} onClick={() => setPage((p) => p - 1)}>
              Previous
            </button>
            <span className="meta-text">
              Page {data.pageInfo.page} of {Math.max(data.pageInfo.pages, 1)} ({data.pageInfo.results} total)
            </span>
            <button className="btn" type="button" disabled={page + 1 >= data.pageInfo.pages} onClick={() => setPage((p) => p + 1)}>
              Next
            </button>
            <label className="logs-page-size">
              Per page
              <select value={pageSize} onChange={(e) => { setPageSize(Number(e.target.value)); setPage(0) }}>
                {LOGS_PAGE_SIZES.map((size) => (
                  <option key={size} value={size}>{size}</option>
                ))}
              </select>
            </label>
          </div>
        </>
      )}
    </div>
  )
}

/** Jobs & Cache (#133): internal/jobs.Scheduler's own state (list/run-now/cancel/reschedule) plus
 * real Redis key-count stats -- see internal/api/jobs_settings.go and cache_settings.go's own
 * doc comments for the scope departures from real Seerr's own tab (no image/DNS cache, since
 * Castrarium has neither). */
function JobsCacheSettingsTab() {
  const [jobs, setJobs] = useState<JobStatus[] | null>(null)
  const [jobsError, setJobsError] = useState<string | null>(null)
  const [cache, setCache] = useState<CacheSettingsInfo | null>(null)
  const [cacheError, setCacheError] = useState<string | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [scheduleDrafts, setScheduleDrafts] = useState<Record<string, string>>({})

  async function loadJobs() {
    try {
      setJobs(await apiGet<JobStatus[]>('/settings/jobs'))
    } catch (err) {
      setJobsError(err instanceof ApiError ? err.message : 'something went wrong loading jobs')
    }
  }

  async function loadCache() {
    try {
      setCache(await apiGet<CacheSettingsInfo>('/settings/cache'))
    } catch (err) {
      setCacheError(err instanceof ApiError ? err.message : 'something went wrong loading cache stats')
    }
  }

  // Small, deliberate duplicates of loadJobs/loadCache above rather than calling them from here
  // -- both are also called again after an action (runNow/cancel/reschedule below), and inlining
  // the mount-time fetch keeps its actual async work directly inside the effect.
  useEffect(() => {
    let cancelled = false
    apiGet<JobStatus[]>('/settings/jobs')
      .then((j) => {
        if (!cancelled) setJobs(j)
      })
      .catch((err) => {
        if (!cancelled) setJobsError(err instanceof ApiError ? err.message : 'something went wrong loading jobs')
      })
    return () => {
      cancelled = true
    }
  }, [])
  useEffect(() => {
    let cancelled = false
    apiGet<CacheSettingsInfo>('/settings/cache')
      .then((c) => {
        if (!cancelled) setCache(c)
      })
      .catch((err) => {
        if (!cancelled) setCacheError(err instanceof ApiError ? err.message : 'something went wrong loading cache stats')
      })
    return () => {
      cancelled = true
    }
  }, [])

  async function runNow(id: string) {
    setActionError(null)
    try {
      await apiPost(`/settings/jobs/${id}/run`)
      await loadJobs()
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong running this job')
    }
  }

  async function cancel(id: string) {
    setActionError(null)
    try {
      await apiPost(`/settings/jobs/${id}/cancel`)
      await loadJobs()
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong cancelling this job')
    }
  }

  async function reschedule(id: string) {
    const schedule = scheduleDrafts[id]
    if (!schedule) return
    setActionError(null)
    try {
      await apiPost(`/settings/jobs/${id}/schedule`, { schedule })
      await loadJobs()
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'invalid cron schedule')
    }
  }

  async function flush(id: string) {
    setActionError(null)
    try {
      await apiPost(`/settings/cache/${id}/flush`)
      await loadCache()
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong flushing this cache')
    }
  }

  return (
    <div>
      <h2>Jobs</h2>
      {jobsError && <p className="error-text">{jobsError}</p>}
      {!jobs && !jobsError && <p className="empty-state">Loading…</p>}
      {jobs && jobs.length === 0 && (
        <p className="meta-text">Castrarium has no scheduled background jobs yet -- a feature that needs periodic scheduling will register one here.</p>
      )}
      {jobs && jobs.length > 0 && (
        <table className="logs-table">
          <thead>
            <tr>
              <th>Name</th>
              <th>Schedule</th>
              <th>Next Run</th>
              <th>Last Run</th>
              <th>Status</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            {jobs.map((job) => (
              <tr key={job.id}>
                <td>{job.name}</td>
                <td>
                  <input
                    className="job-schedule-input"
                    value={scheduleDrafts[job.id] ?? job.cronSchedule}
                    onChange={(e) => setScheduleDrafts((prev) => ({ ...prev, [job.id]: e.target.value }))}
                  />
                  <button className="btn" type="button" onClick={() => reschedule(job.id)}>Save</button>
                </td>
                <td className="meta-text">{job.nextRunAt ? new Date(job.nextRunAt).toLocaleString() : '—'}</td>
                <td className="meta-text">
                  {job.lastRunAt ? new Date(job.lastRunAt).toLocaleString() : 'never'}
                  {job.lastRunError && <span className="error-text"> ({job.lastRunError})</span>}
                </td>
                <td>{job.running ? <span className="genre-chip">Running</span> : <span className="meta-text">Idle</span>}</td>
                <td>
                  <button className="btn btn-primary" type="button" onClick={() => runNow(job.id)} disabled={job.running}>
                    Run Now
                  </button>
                  {job.cancellable && (
                    <button className="btn" type="button" onClick={() => cancel(job.id)} disabled={!job.running}>
                      Cancel
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      <h2>Cache</h2>
      {cacheError && <p className="error-text">{cacheError}</p>}
      {!cache && !cacheError && <p className="empty-state">Loading…</p>}
      {cache && !cache.reachable && <p className="error-text">Redis is not reachable.</p>}
      {cache && cache.reachable && (
        <table className="logs-table">
          <thead>
            <tr>
              <th>Category</th>
              <th>Keys</th>
              <th>Actions</th>
            </tr>
          </thead>
          <tbody>
            {cache.categories.map((c) => (
              <tr key={c.id}>
                <td>{c.name}</td>
                <td className="meta-text">{c.keyCount}</td>
                <td>
                  {c.flushable ? (
                    <button className="btn" type="button" onClick={() => flush(c.id)}>Flush</button>
                  ) : (
                    <span className="meta-text">not flushable here</span>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {actionError && <p className="error-text">{actionError}</p>}
    </div>
  )
}

/** #199: Settings -> Backup -- full PostgreSQL dump/restore, not a config-only export. UX
 * loosely modeled on the Servarr-family Backup page (Prowlarr's live instance) for layout parity
 * only; the mechanism underneath (pg_dump/pg_restore against Castrarium's own Postgres, not a
 * SQLite file) is original Castrarium work -- see #199's own issue for the full reasoning,
 * including why restoring requires a restart (pg_restore --clean swaps every table out from
 * under the app's live connection pool) where every upstream app's own reason (a locked SQLite
 * file) doesn't even apply here. */
function BackupSettingsTab() {
  const { loading, error, data } = useApiGet<BackupInfo[]>('/settings/backup')
  const [backups, setBackups] = useState<BackupInfo[] | null>(null)
  const [actionError, setActionError] = useState<string | null>(null)
  const [restoreResult, setRestoreResult] = useState<string | null>(null)
  const [busy, setBusy] = useState(false)
  const [confirmRestore, setConfirmRestore] = useState<string | null>(null)

  // backups starts as a copy of the fetched data, then gets mutated locally (create/delete
  // below) -- re-synced from render, not an effect, whenever the fetch actually produces a new
  // value.
  const [trackedData, setTrackedData] = useState(data)
  if (data !== trackedData) {
    setTrackedData(data)
    setBackups(data)
  }

  async function refresh() {
    try {
      const fresh = await apiGet<BackupInfo[]>('/settings/backup')
      setBackups(fresh)
    } catch {
      // leave the existing list showing rather than blanking it on a transient refresh failure
    }
  }

  async function backupNow() {
    setBusy(true)
    setActionError(null)
    try {
      await apiPost<BackupInfo>('/settings/backup')
      await refresh()
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
    }
  }

  async function deleteBackup(filename: string) {
    setBusy(true)
    setActionError(null)
    try {
      await apiDelete(`/settings/backup/${encodeURIComponent(filename)}`)
      await refresh()
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
    }
  }

  // Bazarr's own restore-confirmation wording (confirmed this session), reused as-is.
  async function restoreBackup(filename: string) {
    setBusy(true)
    setActionError(null)
    setRestoreResult(null)
    try {
      const result = await apiPost<{ ok: boolean; restartRequired: boolean; message: string }>(
        `/settings/backup/${encodeURIComponent(filename)}/restore`,
      )
      setRestoreResult(result.message)
    } catch (err) {
      setActionError(err instanceof ApiError ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
      setConfirmRestore(null)
    }
  }

  async function uploadAndRestore(file: File) {
    setBusy(true)
    setActionError(null)
    setRestoreResult(null)
    try {
      const form = new FormData()
      form.append('file', file)
      const res = await fetch('/settings/backup/upload', { method: 'POST', body: form, credentials: 'include' })
      const body = await res.json()
      if (!res.ok) {
        throw new Error(body?.error || 'restore failed')
      }
      setRestoreResult(body.message)
      await refresh()
    } catch (err) {
      setActionError(err instanceof Error ? err.message : 'something went wrong')
    } finally {
      setBusy(false)
    }
  }

  if (loading) {
    return <p className="empty-state">Loading…</p>
  }
  if (error || !backups) {
    return <p className="error-text">{error || 'not found'}</p>
  }

  return (
    <div>
      <div className="logs-toolbar">
        <button className="btn btn-primary" type="button" onClick={backupNow} disabled={busy}>
          Backup Now
        </button>
        <label className="btn" style={{ cursor: 'pointer' }}>
          Restore from File…
          <input
            type="file"
            accept=".dump"
            style={{ display: 'none' }}
            onChange={(e) => {
              const file = e.target.files?.[0]
              if (file) void uploadAndRestore(file)
              e.target.value = ''
            }}
          />
        </label>
      </div>
      {actionError && <p className="error-text">{actionError}</p>}
      {restoreResult && <p className="meta-text">{restoreResult}</p>}

      {backups.length === 0 ? (
        <p className="empty-state">No backups yet.</p>
      ) : (
        <table className="data-table">
          <thead>
            <tr>
              <th>Name</th>
              <th>Size</th>
              <th>Time</th>
              <th />
            </tr>
          </thead>
          <tbody>
            {backups.map((b) => (
              <tr key={b.filename}>
                <td>{b.filename}</td>
                <td>{(b.sizeBytes / 1024).toFixed(1)} KB</td>
                <td>{new Date(b.createdAt).toLocaleString()}</td>
                <td>
                  <a className="btn" href={`/settings/backup/${encodeURIComponent(b.filename)}/download`}>
                    Download
                  </a>{' '}
                  <button className="btn" type="button" onClick={() => setConfirmRestore(b.filename)} disabled={busy}>
                    Restore
                  </button>{' '}
                  <button className="btn btn-danger" type="button" onClick={() => deleteBackup(b.filename)} disabled={busy}>
                    Delete
                  </button>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}

      {confirmRestore && (
        <div className="setting-row">
          <p>Are you sure you want to restore the backup ({confirmRestore})?</p>
          <p className="meta-text">Castrarium must be restarted immediately after this completes.</p>
          <button className="btn btn-danger" type="button" onClick={() => restoreBackup(confirmRestore)} disabled={busy}>
            Yes, restore and require a restart
          </button>{' '}
          <button className="btn" type="button" onClick={() => setConfirmRestore(null)} disabled={busy}>
            Cancel
          </button>
        </div>
      )}
    </div>
  )
}

const CASTRARIUM_RELEASES_API = 'https://api.github.com/repos/Fouchger/Castrarium/releases?per_page=10'

/** #200: one GitHub release as the About tab's Releases list renders it -- modeled on
 * seerr-team/seerr's `src/components/Settings/SettingsAbout/Releases/index.tsx` (read in full
 * this session, commit 62f45d2b1fd4b697697d2b0af81c4d9f548fad6d): relative-ish date, Latest/
 * Current badges, an expandable changelog. Simplified from upstream: a native <details> instead
 * of a modal (this app has no modal component yet), the release body shown as plain preformatted
 * text instead of rendered markdown (this app has no markdown-rendering dependency, and GitHub
 * release bodies are short enough to read as plain text) -- a disclosed simplification, not a
 * silent one. */
function ReleaseCard({ release, isLatest, currentVersion }: { release: GitHubRelease; isLatest: boolean; currentVersion: string }) {
  const isCurrent = release.tag_name.replace(/^v/, '') === currentVersion
  return (
    <details className="release-card">
      <summary className="release-summary">
        <span className="release-date">{new Date(release.created_at).toLocaleDateString()}</span>
        <span className="release-name">{release.name || release.tag_name}</span>
        {isLatest && <span className="status-pill status-pill-available">Latest</span>}
        {isCurrent && <span className="status-pill status-pill-requested">Current</span>}
        <a className="btn btn-primary release-github-link" href={release.html_url} target="_blank" rel="noreferrer" onClick={(e) => e.stopPropagation()}>
          View on GitHub
        </a>
      </summary>
      <pre className="release-body">{release.body || 'No changelog text for this release.'}</pre>
    </details>
  )
}

/** #200: GitHub Releases, fetched directly from GitHub's own public API from the browser --
 * matching seerr-team/seerr's own Releases component, which does the same rather than proxying
 * through its backend. Plain fetch (not apiGet from ../api/client), since that wrapper always
 * sends credentials: 'include', which GitHub's API neither needs nor (combined with its
 * wildcard CORS header) permits. */
function ReleasesList({ currentVersion }: { currentVersion: string }) {
  const [releases, setReleases] = useState<GitHubRelease[] | null>(null)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    let cancelled = false
    fetch(CASTRARIUM_RELEASES_API)
      .then((res) => {
        if (!res.ok) {
          throw new Error(`GitHub returned ${res.status}`)
        }
        return res.json() as Promise<GitHubRelease[]>
      })
      .then((data) => {
        if (!cancelled) setReleases(data.filter((r) => !r.draft))
      })
      .catch(() => {
        if (!cancelled) setError('Release data is currently unavailable.')
      })
    return () => {
      cancelled = true
    }
  }, [])

  if (error) {
    return <p className="meta-text">{error}</p>
  }
  if (!releases) {
    return <p className="empty-state">Loading…</p>
  }
  if (releases.length === 0) {
    // A real, observed state (not hypothetical): this repo has version tags but, at time of
    // writing, no actual GitHub Release objects published for them -- a tag alone doesn't show
    // up here, only a real Release does. Worth fixing at the release-process level (see this
    // issue's own PR description), not something this component can paper over.
    return <p className="empty-state">No GitHub releases published yet.</p>
  }

  return (
    <div className="release-list">
      {releases.map((release, i) => (
        <ReleaseCard key={release.id} release={release} isLatest={i === 0} currentVersion={currentVersion} />
      ))}
    </div>
  )
}

/** About (#125, extended by #200): version/build info, project links, and an update-available
 * check + release changelog -- modeled on seerr-team/seerr's own `SettingsAbout` component
 * (read in full this session, commit 62f45d2b1fd4b697697d2b0af81c4d9f548fad6d) for the badge/
 * Releases behavior specifically; #200's own issue has the full citation and the deliberate
 * difference from the Servarr family's (Radarr/Sonarr/Lidarr/Prowlarr) self-updater pages, which
 * this does not implement -- Castrarium ships as a single Docker image with no in-place update
 * path, this is read-only. */
function AboutSettingsTab() {
  const { loading, error, data } = useApiGet<AboutInfo>('/settings/about')
  const { data: status } = useApiGet<StatusInfo>('/settings/status')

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
        {status && (
          <a
            className={!status.checkEnabled ? 'genre-chip' : `status-pill ${status.updateAvailable ? 'status-pill-partial' : 'status-pill-available'}`}
            href={status.releaseUrl || 'https://github.com/Fouchger/Castrarium/releases'}
            target="_blank"
            rel="noreferrer"
          >
            {!status.checkEnabled ? 'Version Check Disabled' : status.updateAvailable ? `Out of Date (${status.latestVersion} available)` : 'Up to Date'}
          </a>
        )}
      </SettingRow>
      <SettingRow label="Go Version">
        <span>{data.goVersion}</span>
      </SettingRow>
      <SettingRow label="Total Media">
        <span>{data.totalMediaItems}</span>
      </SettingRow>
      <SettingRow label="Total Requests">
        <span>{data.totalRequests}</span>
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
      <h3 className="heading">Getting Support</h3>
      <SettingRow label="Documentation">
        <a href="https://github.com/Fouchger/Castrarium/wiki" target="_blank" rel="noreferrer">
          https://github.com/Fouchger/Castrarium/wiki
        </a>
      </SettingRow>
      <SettingRow label="GitHub Issues">
        <a href="https://github.com/Fouchger/Castrarium/issues" target="_blank" rel="noreferrer">
          https://github.com/Fouchger/Castrarium/issues
        </a>
      </SettingRow>
      <h3 className="heading">Releases</h3>
      <ReleasesList currentVersion={data.version} />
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
        {(['general', 'users', 'services', 'notifications', 'metadataProviders', 'plex', 'network', 'logs', 'jobsCache', 'backup', 'about'] as Tab[]).map((t) => (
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
      {tab === 'logs' && <LogsSettingsTab />}
      {tab === 'jobsCache' && <JobsCacheSettingsTab />}
      {tab === 'backup' && <BackupSettingsTab />}
      {tab === 'about' && <AboutSettingsTab />}
    </div>
  )
}
