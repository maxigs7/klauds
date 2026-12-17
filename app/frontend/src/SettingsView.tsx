import { useEffect, useState } from 'react'
import type { Settings, Snapshot, TerminalOption } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { INSTALL_CLI, UPDATE, type Actions } from './actions'
import { errorText } from './format'
import { isMac } from './platform'

const REFRESH_CHOICES = [
  { seconds: 30, label: '30 seconds' },
  { seconds: 60, label: '1 minute' },
  { seconds: 120, label: '2 minutes' },
  { seconds: 300, label: '5 minutes' },
  { seconds: 900, label: '15 minutes' },
]

const USAGE_LIMITS = [
  { id: 'fiveHour', label: 'Session (5h)' },
  { id: 'sevenDay', label: 'Week' },
  { id: 'highest', label: 'Highest of both' },
]

type SettingsProps = {
  snapshot: Snapshot | null
  actions: Actions
  /** Whether the update also installs this app. */
  selfUpdates: boolean
  installCLI: () => void
}

/** The app's preferences; every change is saved at once. */
export function SettingsView({ snapshot, actions, selfUpdates, installCLI }: SettingsProps) {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [terminals, setTerminals] = useState<TerminalOption[]>([])
  const [atLogin, setAtLogin] = useState<boolean | null>(null)
  const [version, setVersion] = useState('')
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState('')
  const [asking, setAsking] = useState(false)
  const [muted, setMuted] = useState('')

  const update = snapshot?.update ?? null
  const cli = snapshot?.cli
  const updating = actions.busy(UPDATE)
  const installing = actions.busy(INSTALL_CLI)

  useEffect(() => {
    void Panel.Settings().then((s) => {
      setSettings(s)
      // The permission can be taken back in the system's settings.
      if (s.alertLimits) Panel.AllowNotifications().catch((e: unknown) => setMuted(errorText(e)))
    })
    void Panel.Terminals().then((t) => setTerminals(t ?? []))
    void Panel.Version().then(setVersion)
    Panel.LaunchAtLogin()
      .then(setAtLogin)
      .catch(() => setAtLogin(null))
  }, [])

  const save = (change: Partial<Settings>) => {
    if (!settings) return
    setError('')
    Panel.SetSettings({ ...settings, ...change })
      .then(setSettings)
      .catch((e: unknown) => setError(errorText(e)))
  }

  const toggleAlerts = async (on: boolean) => {
    setMuted('')
    if (on) {
      setAsking(true)
      try {
        await Panel.AllowNotifications()
      } catch (e: unknown) {
        setMuted(errorText(e))
        return
      } finally {
        setAsking(false)
      }
    }
    // Read again: another setting can change while macOS asks.
    setError('')
    Panel.Settings()
      .then((current) => Panel.SetSettings({ ...current, alertLimits: on }))
      .then(setSettings)
      .catch((e: unknown) => setError(errorText(e)))
  }

  const toggleLogin = (on: boolean) => {
    setError('')
    Panel.SetLaunchAtLogin(on)
      .then(() => setAtLogin(on))
      .catch((e: unknown) => setError(errorText(e)))
  }

  const checkNow = () => {
    setChecking(true)
    void Panel.CheckForUpdate().finally(() => setChecking(false))
  }

  if (!settings) return <p className="muted">Loading…</p>

  const refreshChoices = REFRESH_CHOICES.some((c) => c.seconds === settings.refreshSeconds)
    ? REFRESH_CHOICES
    : [...REFRESH_CHOICES, { seconds: settings.refreshSeconds, label: `${settings.refreshSeconds} seconds` }]

  return (
    <div className="settings">
      <h1>Settings</h1>

      {error && (
        <div className="notice error" role="alert">
          <strong>Could not save the change.</strong> {error}
        </div>
      )}

      <section className="group" aria-labelledby="settings-general">
        <h2 id="settings-general">General</h2>

        <label className="check">
          <input
            type="checkbox"
            checked={atLogin ?? false}
            disabled={atLogin === null}
            onChange={(e) => toggleLogin(e.target.checked)}
          />
          <span>Open Klauds at login</span>
        </label>

        {isMac && (
          <label className="check">
            <input
              type="checkbox"
              checked={settings.showPercentage}
              onChange={(e) => save({ showPercentage: e.target.checked })}
            />
            <span>Show the usage percentage in the menu bar</span>
          </label>
        )}

        <label className="field">
          <span>Tray icon shows</span>
          <select value={settings.usageLimit} onChange={(e) => save({ usageLimit: e.target.value })}>
            {USAGE_LIMITS.map((l) => (
              <option key={l.id} value={l.id}>
                {l.label}
              </option>
            ))}
          </select>
        </label>
        <p className="muted">Usage of the account that has used the most.</p>

        <label className="check">
          <input
            type="checkbox"
            checked={settings.alertLimits}
            disabled={asking}
            onChange={(e) => void toggleAlerts(e.target.checked)}
          />
          <span>Notify when an account reaches 80% of a limit</span>
        </label>
        <p className={muted ? 'unknown' : 'muted'} role="status">
          {muted || (asking ? 'Waiting for your permission…' : 'Once per session (5h) and per week, for each account.')}
        </p>

        <label className="field">
          <span>Refresh every</span>
          <select value={settings.refreshSeconds} onChange={(e) => save({ refreshSeconds: Number(e.target.value) })}>
            {refreshChoices.map((c) => (
              <option key={c.seconds} value={c.seconds}>
                {c.label}
              </option>
            ))}
          </select>
        </label>
      </section>

      <section className="group" aria-labelledby="settings-sessions">
        <h2 id="settings-sessions">Sessions</h2>

        <label className="field">
          <span>Terminal</span>
          <select value={settings.terminal} onChange={(e) => save({ terminal: e.target.value })}>
            {terminals.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
            {!terminals.some((t) => t.id === settings.terminal) && (
              <option value={settings.terminal}>{settings.terminal} (not found)</option>
            )}
          </select>
        </label>
        <p className="muted">Sessions, sign in and setup open there.</p>
      </section>

      <section className="group" aria-labelledby="settings-updates">
        <h2 id="settings-updates">Updates</h2>

        <label className="check">
          <input type="checkbox" checked={settings.checkUpdates} onChange={(e) => save({ checkUpdates: e.target.checked })} />
          <span>Check for new releases</span>
        </label>

        <div className="setting-line">
          <div className="setting-text">
            <span>Klauds {version}</span>
            <span className="muted" role="status">
              {checking ? 'Checking…' : releaseText(update)}
            </span>
          </div>
          {update?.newer && (
            <button className="primary" onClick={() => actions.report(UPDATE, () => Panel.Update())} disabled={updating}>
              {updating ? 'Updating…' : selfUpdates ? 'Update and Restart' : 'Update CLI'}
            </button>
          )}
          <button className="secondary" onClick={checkNow} disabled={checking || updating}>
            Check Now
          </button>
        </div>

        <div className="setting-line">
          <div className="setting-text">
            <span>klauds command</span>
            <span className="muted">{cliText(cli)}</span>
          </div>
          {(cli === 'missing' || cli === 'outdated') && (
            <button className="primary" onClick={installCLI} disabled={installing}>
              {installing ? 'Installing…' : cli === 'missing' ? 'Install' : 'Update'}
            </button>
          )}
        </div>
      </section>
    </div>
  )
}

function releaseText(update: Snapshot['update']) {
  if (!update) return 'Not checked yet'
  if (update.error) return `Last check failed: ${update.error}`
  return update.newer ? `${update.latest} is available` : `Latest release: ${update.latest}`
}

function cliText(cli: string | undefined) {
  switch (cli) {
    case undefined:
      return 'Loading…'
    case 'missing':
      return 'Not installed. Klauds carries it and can install it for your account.'
    case 'outdated':
      return 'Older than the one this app carries'
    default:
      return 'Installed'
  }
}
