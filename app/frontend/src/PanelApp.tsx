import { useEffect, useRef, useState } from 'react'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { AccountCard } from './AccountCard'
import { ALL } from './actions'
import { ago } from './format'
import { Menu, type MenuItem } from './Menu'
import { Notices } from './Notices'
import { shortcut, shortcutKey } from './platform'
import { SheetView } from './Sheet'
import { useKlauds } from './useKlauds'

/** The tray panel: one card per account. */
export function PanelApp() {
  const klauds = useKlauds()
  const { snapshot, refresh, refreshing, actions, sheet, closeSheet, runSetup } = klauds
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

  const more: MenuItem[] = [
    { label: 'Run Setup…', onSelect: runSetup },
    { label: 'Open Config Folder', onSelect: () => void Panel.OpenConfigFolder() },
    'separator',
    { label: `Quit Klauds (${shortcut('Q')})`, onSelect: () => void Panel.Quit() },
  ]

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
      void Panel.OpenWindow('settings')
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
          onClick={() => void Panel.OpenWindow('settings')}
          title={`Settings (${shortcut(',')})`}
          aria-label="Settings"
        >
          ⚙
        </button>
      </header>

      <div className="panel-body">
        <Notices {...klauds} />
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
        <button onClick={() => void Panel.OpenWindow('overview')} title="Usage of every account, and the settings">
          Open Klauds
        </button>
        <Menu label="⋯" title="More actions" items={more} />
      </footer>
    </div>
  )
}
