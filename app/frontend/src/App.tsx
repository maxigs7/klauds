import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Events } from '@wailsio/runtime'
import type { Report, Snapshot } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { AccountCard } from './AccountCard'
import { SettingsView } from './SettingsView'
import type { Actions, Confirm } from './actions'
import { ago, errorText } from './format'

/** The key of actions on every account (Sync All). */
const ALL = ''
/** The key of the CLI update. */
const UPDATE = 'update'
/** The key of the bundled CLI install. */
const INSTALL_CLI = 'install-cli'
const NOTICE_MS = 3_000

const isMac = navigator.userAgent.includes('Mac')
/** A shortcut as this OS writes it. */
const shortcut = (key: string) => (isMac ? `⌘${key}` : `Ctrl+${key}`)

type Sheet = { kind: 'report'; report: Report } | { kind: 'confirm'; confirm: Confirm }

function App() {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [busy, setBusy] = useState<ReadonlySet<string>>(new Set())
  const [notices, setNotices] = useState<Readonly<Record<string, string>>>({})
  const [sheet, setSheet] = useState<Sheet | null>(null)
  const [showSettings, setShowSettings] = useState(false)
  const [selfUpdates, setSelfUpdates] = useState(false)
  const [, setTick] = useState(0)
  const root = useRef<HTMLDivElement>(null)
  const body = useRef<HTMLDivElement>(null)
  const [maxHeight, setMaxHeight] = useState(0)

  useEffect(() => {
    void Panel.Snapshot().then((s) => setSnapshot((current) => current ?? s))
    void Panel.SelfUpdates().then(setSelfUpdates)
    const off = Events.On('snapshot', (event) => setSnapshot(event.data))
    // "updated … ago" and "resets in …" move with the clock between refreshes.
    const id = setInterval(() => setTick((n) => n + 1), 15_000)
    return () => {
      off()
      clearInterval(id)
    }
  }, [])

  // The window follows the panel's height, growing and shrinking, up to what its screen allows: then the cards scroll.
  // The panel can open on another screen, so it is measured again when it gets the focus.
  useEffect(() => {
    const el = root.current
    if (!el) return
    const fit = () => void Panel.FitHeight(Math.ceil(el.getBoundingClientRect().height)).then(setMaxHeight)
    const observer = new ResizeObserver(fit)
    observer.observe(el)
    window.addEventListener('focus', fit)
    fit()
    return () => {
      observer.disconnect()
      window.removeEventListener('focus', fit)
    }
  }, [])

  // The settings open above the cards, which can be scrolled.
  useEffect(() => {
    if (showSettings) body.current?.scrollTo(0, 0)
  }, [showSettings])

  const refresh = () => {
    setRefreshing(true)
    void Panel.Refresh()
      .then(setSnapshot)
      .finally(() => setRefreshing(false))
  }

  const flash = useCallback((key: string, text: string) => {
    setNotices((n) => ({ ...n, [key]: text }))
    setTimeout(
      () =>
        setNotices((n) => {
          const { [key]: _, ...rest } = n
          return rest
        }),
      NOTICE_MS,
    )
  }, [])

  const actions = useMemo<Actions>(
    () => ({
      busy: (key) => busy.has(key),
      notice: (key) => notices[key],
      report: (key, call, done) => {
        if (busy.has(key)) return
        setBusy((b) => new Set(b).add(key))
        call()
          .then((report) => {
            if (report.ok && done) flash(key, done)
            else if (report.text) setSheet({ kind: 'report', report })
          })
          .catch((error: unknown) => setSheet({ kind: 'report', report: { title: 'Failed', ok: false, text: errorText(error) } }))
          .finally(() =>
            setBusy((b) => {
              const next = new Set(b)
              next.delete(key)
              return next
            }),
          )
      },
      terminal: (title, call) => {
        call().catch((error: unknown) =>
          setSheet({ kind: 'report', report: { title: `${title} failed`, ok: false, text: errorText(error) } }),
        )
      },
      confirm: (confirm) => setSheet({ kind: 'confirm', confirm }),
    }),
    [busy, notices, flash],
  )

  const overview = snapshot?.overview ?? null
  const accounts = overview?.accounts ?? []
  const home = overview?.home ?? ''
  const update = snapshot?.update ?? null

  const runSetup = () => actions.terminal('Setup', () => Panel.RunSetup())

  // First install: setup follows, to add the accounts.
  const installCLI = () =>
    actions.report(INSTALL_CLI, async () => {
      const report = await Panel.InstallCLI()
      if (report.ok && snapshot?.needsSetup) await Panel.RunSetup()
      return report
    })

  // Escape closes one layer at a time (an open menu handles its own), then the panel.
  const onEscape = () => {
    if (sheet) setSheet(null)
    else if (showSettings) setShowSettings(false)
    else void Panel.Hide()
  }

  // Shortcuts: 1-9 open a session, R refreshes, comma opens the settings, Q quits.
  const onShortcut = (event: KeyboardEvent) => {
    if (event.key === 'Escape') {
      if (!event.repeat) onEscape()
      event.preventDefault()
      return
    }
    if (!(isMac ? event.metaKey : event.ctrlKey) || event.altKey || event.shiftKey || event.repeat) return

    const account = /^[1-9]$/.test(event.key) ? accounts[Number(event.key) - 1] : undefined
    if (account?.email != null) {
      actions.terminal(`New session as ${account.name}`, () => Panel.OpenSession(account.name, ''))
    } else if (event.key === 'r') {
      if (!refreshing) refresh()
    } else if (event.key === ',') {
      setShowSettings((s) => !s)
    } else if (event.key === 'q') {
      void Panel.Quit()
    } else {
      return
    }
    event.preventDefault()
  }

  useEffect(() => {
    document.addEventListener('keydown', onShortcut)
    return () => document.removeEventListener('keydown', onShortcut)
  })

  return (
    <div className="panel" ref={root} style={maxHeight > 0 ? { maxHeight } : undefined}>
      <header className="panel-header">
        <h1>Claude accounts</h1>
        <span className="spacer" />
        {overview && <span className="faint">updated {ago(overview.generatedAt)}</span>}
        <button className="icon-button" onClick={refresh} disabled={refreshing} title={`Refresh (${shortcut('R')})`} aria-label="Refresh">
          <span className={refreshing ? 'spin' : undefined}>↻</span>
        </button>
        <button
          className="icon-button"
          onClick={() => setShowSettings((s) => !s)}
          title={`Settings (${shortcut(',')})`}
          aria-label="Settings"
          aria-pressed={showSettings}
        >
          ⚙
        </button>
      </header>

      <div className="panel-body" ref={body}>
        {update?.newer && (
          <div className="notice setup">
            <span>
              klauds {update.latest} is available (this is {update.current}).
              {selfUpdates && ' Klauds restarts when it is installed.'}
            </span>
            <button
              onClick={() => actions.report(UPDATE, () => Panel.Update())}
              disabled={actions.busy(UPDATE)}
              title={
                selfUpdates
                  ? 'Runs klauds update: installs the latest CLI and this app'
                  : 'Runs klauds update: installs the latest CLI (update this app with your package manager)'
              }
            >
              {actions.busy(UPDATE) ? 'Updating…' : selfUpdates ? 'Update' : 'Update CLI'}
            </button>
          </div>
        )}

        {(snapshot?.cli === 'missing' || snapshot?.cli === 'outdated') && (
          <div className="notice setup">
            <span>
              {snapshot.cli === 'missing'
                ? 'The klauds command is not installed. Klauds carries it and can install it for your account.'
                : 'This app carries a newer klauds than the one installed.'}
            </span>
            <button
              onClick={installCLI}
              disabled={actions.busy(INSTALL_CLI)}
            >
              {actions.busy(INSTALL_CLI) ? 'Installing…' : snapshot.cli === 'missing' ? 'Install' : 'Update'}
            </button>
          </div>
        )}

        {showSettings && <SettingsView update={update} onDone={() => setShowSettings(false)} />}

        {snapshot?.needsSetup && (
          <div className="notice setup">
            <span>
              No accounts yet. <code>klauds setup</code> adds them; it asks before each change.
            </span>
            <button onClick={runSetup}>Run Setup…</button>
          </div>
        )}
        {snapshot && !snapshot.needsSetup && snapshot.error && (
          <div className="notice setup error" role="alert">
            <div className="notice-text">
              <strong>
                {overview ? `Could not refresh. This is from ${ago(overview.generatedAt)}.` : 'Could not read the accounts.'}
              </strong>
              <span className="muted">{snapshot.error}</span>
            </div>
            <button onClick={refresh} disabled={refreshing}>
              {refreshing ? 'Retrying…' : 'Retry'}
            </button>
          </div>
        )}
        {!snapshot && <p className="muted">Loading…</p>}
        {overview && accounts.length === 0 && <p className="muted">No accounts yet.</p>}

        {accounts.map((account, i) => (
          <AccountCard
            key={account.name}
            account={account}
            home={home}
            actions={actions}
            shortcut={i < 9 ? shortcut(String(i + 1)) : null}
          />
        ))}
      </div>

      {sheet && <SheetView sheet={sheet} onClose={() => setSheet(null)} />}

      <footer className="panel-footer">
        <button
          onClick={() => actions.report(ALL, () => Panel.Sync(ALL), 'Synced')}
          disabled={accounts.length === 0 || actions.busy(ALL)}
          title="Copy the shared config into every account"
        >
          <span className={actions.busy(ALL) ? 'spin' : undefined}>⇄</span> Sync All
        </button>
        <span className="notice-inline" role="status">
          {actions.notice(ALL) && `✓ ${actions.notice(ALL)}`}
        </span>
        <span className="spacer" />
        <button onClick={runSetup} title="Run klauds setup in a terminal: add accounts; it asks before each change">
          Setup…
        </button>
        <button onClick={() => void Panel.OpenConfigFolder()}>Open Config Folder</button>
        <button onClick={() => void Panel.Quit()} title={`Quit Klauds (${shortcut('Q')})`}>
          Quit
        </button>
      </footer>
    </div>
  )
}

/** A report or a confirmation, in the panel: a native dialog would take the focus and hide it. */
function SheetView({ sheet, onClose }: { sheet: Sheet; onClose: () => void }) {
  // The safe button takes the focus, which goes back to where it was when the sheet closes.
  const [opener] = useState(() => document.activeElement)
  const safe = useRef<HTMLButtonElement>(null)
  useEffect(() => {
    safe.current?.focus()
    return () => {
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
    }
  }, [opener])

  if (sheet.kind === 'report') {
    const { report } = sheet
    return (
      <div className={`sheet ${report.ok ? '' : 'error'}`} role="dialog" aria-label={report.title}>
        <h2>{report.title}</h2>
        <pre>{report.text}</pre>
        <div className="sheet-buttons">
          <button className="primary" onClick={onClose} ref={safe}>
            OK
          </button>
        </div>
      </div>
    )
  }

  const { confirm } = sheet
  return (
    <div className="sheet" role="alertdialog" aria-label={confirm.title}>
      <h2>{confirm.title}</h2>
      <p className="muted">{confirm.text}</p>
      <div className="sheet-buttons">
        <button onClick={onClose} ref={safe}>
          Cancel
        </button>
        <button
          className="primary danger"
          onClick={() => {
            onClose()
            confirm.onConfirm()
          }}
        >
          {confirm.button}
        </button>
      </div>
    </div>
  )
}

export default App
