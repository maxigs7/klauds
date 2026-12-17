import { useEffect, useState } from 'react'
import type { Settings, TerminalOption, UpdateInfo } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { errorText } from './format'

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

const isMac = navigator.userAgent.includes('Mac')

/** The app's preferences, inside the panel; every change is saved at once. */
export function SettingsView({ update, onDone }: { update: UpdateInfo | null; onDone: () => void }) {
  const [settings, setSettings] = useState<Settings | null>(null)
  const [terminals, setTerminals] = useState<TerminalOption[]>([])
  const [atLogin, setAtLogin] = useState<boolean | null>(null)
  const [version, setVersion] = useState('')
  const [checking, setChecking] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    void Panel.Settings().then(setSettings)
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
    <section className="settings" aria-label="Settings">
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
          checked={atLogin ?? false}
          disabled={atLogin === null}
          onChange={(e) => toggleLogin(e.target.checked)}
        />
        <span>Open Klauds at login</span>
      </label>

      <label className="check">
        <input type="checkbox" checked={settings.checkUpdates} onChange={(e) => save({ checkUpdates: e.target.checked })} />
        <span>Check for new releases</span>
      </label>

      <div className="version-line">
        <span className="muted">
          Klauds {version}
          {update && !update.error && update.latest && ` · latest release ${update.latest}`}
          {update?.error && ` · ${update.error}`}
        </span>
        <span className="spacer" />
        <button onClick={checkNow} disabled={checking}>
          {checking ? 'Checking…' : 'Check Now'}
        </button>
      </div>

      {error && <div className="notice error">{error}</div>}

      <div className="sheet-buttons">
        <button className="primary" onClick={onDone}>
          Done
        </button>
      </div>
    </section>
  )
}
