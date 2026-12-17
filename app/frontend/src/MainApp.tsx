import { useEffect, useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { Events, Window } from '@wailsio/runtime'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { AddAccount, RemoveAccount } from './AccountForms'
import { AccountView } from './AccountView'
import { plural } from './format'
import { FoldersView } from './FoldersView'
import { OverviewView } from './OverviewView'
import { shortcutKey } from './platform'
import { SettingsView } from './SettingsView'
import { SheetView } from './Sheet'
import { useKlauds } from './useKlauds'
import { accountOf, accountView, viewOf, type View } from './views'

type Form = { kind: 'add' } | { kind: 'remove'; account: string }

/** The main window: a sidebar and the view it selects. */
export function MainApp({ initial }: { initial: View }) {
  const klauds = useKlauds()
  const { snapshot, refresh, actions, sheet, closeSheet, selfUpdates, installCLI } = klauds
  const [selected, setView] = useState(initial)
  const page = useRef<HTMLDivElement>(null)
  const [form, setForm] = useState<Form | null>(null)

  const accounts = snapshot?.overview?.accounts ?? []
  const name = accountOf(selected)
  const account = accounts.find((a) => a.name === name)
  // An account that was removed has no view; before the first snapshot it is not known yet.
  const view: View = name !== null && !account && snapshot?.overview ? 'overview' : selected

  // The account of the form can go while it is open.
  const removing = form?.kind === 'remove' ? accounts.find((a) => a.name === form.account) : undefined
  const covered = sheet !== null || form?.kind === 'add' || removing !== undefined
  const closeForm = () => setForm(null)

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
    else if (event.key === 'Escape' && form) closeForm()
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
          {accounts.length > 0 && <button onClick={() => setForm({ kind: 'add' })}>＋ Add…</button>}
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
            <AccountView
              account={account}
              klauds={klauds}
              onFolders={() => setView('folders')}
              onRemove={() => setForm({ kind: 'remove', account: account.name })}
            />
          ) : (
            <OverviewView klauds={klauds} onAccount={(name) => setView(accountView(name))} />
          )}
        </main>
      </div>
      {covered && (
        <div className="overlay">
          {sheet ? (
            <SheetView sheet={sheet} onClose={closeSheet} />
          ) : removing ? (
            <RemoveAccount account={removing} klauds={klauds} onClose={closeForm} />
          ) : (
            <AddAccount actions={actions} onClose={closeForm} onAdded={(name) => setView(accountView(name))} />
          )}
        </div>
      )}
    </div>
  )
}
