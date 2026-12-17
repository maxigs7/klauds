import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Events, Window } from '@wailsio/runtime'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { AccountView } from './AccountView'
import { plural } from './format'
import { FoldersView } from './FoldersView'
import { OverviewView } from './OverviewView'
import { shortcutKey } from './platform'
import { SettingsView } from './SettingsView'
import { SheetView } from './Sheet'
import { useKlauds } from './useKlauds'
import { accountOf, accountView, viewOf, type View } from './views'

/** The main window: a sidebar and the view it selects. */
export function MainApp({ initial }: { initial: View }) {
  const klauds = useKlauds()
  const { snapshot, refresh, actions, sheet, closeSheet, selfUpdates, installCLI } = klauds
  const [selected, setView] = useState(initial)
  const page = useRef<HTMLDivElement>(null)
  const covered = sheet !== null

  const accounts = snapshot?.overview?.accounts ?? []
  const name = accountOf(selected)
  const account = accounts.find((a) => a.name === name)
  // An account that was removed has no view; before the first snapshot it is not known yet.
  const view: View = name !== null && !account && snapshot?.overview ? 'overview' : selected

  // Before the sheet gives the focus back, which an inert page would refuse.
  useLayoutEffect(() => {
    if (page.current) page.current.inert = covered
  }, [covered])

  // The panel and the menus open the window on a given view.
  useEffect(() => Events.On('view', (event) => setView(viewOf(event.data))), [])

  // Escape only closes a sheet; W closes the window, which keeps its state.
  const onKeyDown = (event: KeyboardEvent) => {
    const key = shortcutKey(event)
    if (event.key === 'Escape' && sheet) closeSheet()
    else if (key === 'w') void Window.Close()
    else if (key === 'r') refresh()
    else if (key === 'q') void Panel.Quit()
    else return
    event.preventDefault()
  }

  // Back from a terminal, what it opened or signed in shows at once.
  useEffect(() => {
    window.addEventListener('focus', refresh)
    return () => window.removeEventListener('focus', refresh)
  })

  useEffect(() => {
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  })

  const link = (id: View, label: ReactNode) => (
    <button key={id} aria-current={view === id ? 'page' : undefined} onClick={() => setView(id)}>
      {label}
    </button>
  )

  return (
    <div className="window">
      <div className="window-page" ref={page}>
        <nav className="sidebar" aria-label="Klauds">
          {link('overview', 'Overview')}
          {accounts.length > 0 && <h2>Accounts</h2>}
          {accounts.map(({ name, sessions }) =>
            link(
              accountView(name),
              <>
                <span className="sidebar-name" title={name}>
                  {name}
                </span>
                {sessions != null && sessions > 0 && (
                  <span className="sessions" title={`${plural(sessions, 'Claude session')} open`}>
                    ● {sessions}
                  </span>
                )}
              </>,
            ),
          )}
          <span className="spacer" />
          {link('folders', 'Folders')}
          {link('settings', 'Settings')}
        </nav>
        <main className="view" key={view}>
          {view === 'settings' ? (
            <SettingsView snapshot={snapshot} actions={actions} selfUpdates={selfUpdates} installCLI={installCLI} />
          ) : view === 'folders' ? (
            <FoldersView klauds={klauds} />
          ) : account ? (
            <AccountView account={account} klauds={klauds} onFolders={() => setView('folders')} />
          ) : (
            <OverviewView klauds={klauds} onAccount={(name) => setView(accountView(name))} />
          )}
        </main>
      </div>
      {sheet && (
        <div className="overlay">
          <SheetView sheet={sheet} onClose={closeSheet} />
        </div>
      )}
    </div>
  )
}
