import { useEffect, useLayoutEffect, useRef } from 'react'
import { Window } from '@wailsio/runtime'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { shortcutKey } from './platform'
import { SettingsView } from './SettingsView'
import { SheetView } from './Sheet'
import { useKlauds } from './useKlauds'

/** The main window: a sidebar and the view it selects. */
export function MainApp() {
  const { snapshot, refresh, actions, sheet, closeSheet, selfUpdates, installCLI } = useKlauds()
  const page = useRef<HTMLDivElement>(null)
  const covered = sheet !== null

  // Before the sheet gives the focus back, which an inert page would refuse.
  useLayoutEffect(() => {
    if (page.current) page.current.inert = covered
  }, [covered])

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
          <button aria-current="page">Settings</button>
        </nav>
        <main className="view">
          <SettingsView snapshot={snapshot} actions={actions} selfUpdates={selfUpdates} installCLI={installCLI} />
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
