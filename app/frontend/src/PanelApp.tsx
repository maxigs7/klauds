import { useEffect, useRef, useState } from 'react'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { AccountCard } from './AccountCard'
import { ALL, INSTALL_CLI, UPDATE } from './actions'
import { ago } from './format'
import { shortcut, shortcutKey } from './platform'
import { SheetView } from './Sheet'
import { useKlauds } from './useKlauds'

/** The tray panel: one card per account. */
export function PanelApp() {
  const { snapshot, refresh, refreshing, actions, sheet, closeSheet, selfUpdates, runSetup, installCLI } = useKlauds()
  const root = useRef<HTMLDivElement>(null)
  const [maxHeight, setMaxHeight] = useState(0)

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

  const overview = snapshot?.overview ?? null
  const accounts = overview?.accounts ?? []
  const home = overview?.home ?? ''
  const update = snapshot?.update ?? null

  // Escape closes one layer at a time (an open menu handles its own), then the panel.
  const onEscape = () => {
    if (sheet) closeSheet()
    else void Panel.Hide()
  }

  // Shortcuts: 1-9 open a session, R refreshes, comma opens the settings window, Q quits.
  const onShortcut = (event: KeyboardEvent) => {
    if (event.key === 'Escape') {
      if (!event.repeat) onEscape()
      event.preventDefault()
      return
    }
    const key = shortcutKey(event)
    if (key === null) return

    const account = /^[1-9]$/.test(key) ? accounts[Number(key) - 1] : undefined
    if (account?.email != null) {
      actions.terminal(`New session as ${account.name}`, () => Panel.OpenSession(account.name, ''))
    } else if (key === 'r') {
      refresh()
    } else if (key === ',') {
      void Panel.OpenWindow()
    } else if (key === 'q') {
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
          onClick={() => void Panel.OpenWindow()}
          title={`Settings (${shortcut(',')})`}
          aria-label="Settings"
        >
          ⚙
        </button>
      </header>

      <div className="panel-body">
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

      {sheet && <SheetView sheet={sheet} onClose={closeSheet} />}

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
