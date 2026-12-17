import { useEffect, useLayoutEffect, useRef, useState } from 'react'
import { Events, Window } from '@wailsio/runtime'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { OverviewView } from './OverviewView'
import { shortcutKey } from './platform'
import { SettingsView } from './SettingsView'
import { SheetView } from './Sheet'
import { useKlauds } from './useKlauds'

// As in app/window.go.
const VIEWS = [
  { id: 'overview', label: 'Overview' },
  { id: 'settings', label: 'Settings' },
] as const

type View = (typeof VIEWS)[number]['id']

export const viewOf = (name: string): View => VIEWS.find((v) => v.id === name)?.id ?? 'overview'

/** The main window: a sidebar and the view it selects. */
export function MainApp({ initial }: { initial: View }) {
  const klauds = useKlauds()
  const { snapshot, refresh, actions, sheet, closeSheet, selfUpdates, installCLI } = klauds
  const [view, setView] = useState(initial)
  const page = useRef<HTMLDivElement>(null)
  const covered = sheet !== null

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

  useEffect(() => {
    document.addEventListener('keydown', onKeyDown)
    return () => document.removeEventListener('keydown', onKeyDown)
  })

  return (
    <div className="window">
      <div className="window-page" ref={page}>
        <nav className="sidebar" aria-label="Klauds">
          {VIEWS.map(({ id, label }) => (
            <button key={id} aria-current={view === id ? 'page' : undefined} onClick={() => setView(id)}>
              {label}
            </button>
          ))}
        </nav>
        <main className="view" key={view}>
          {view === 'overview' ? (
            <OverviewView {...klauds} />
          ) : (
            <SettingsView snapshot={snapshot} actions={actions} selfUpdates={selfUpdates} installCLI={installCLI} />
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
