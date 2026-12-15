import { useEffect, useRef, useState } from 'react'
import { Events } from '@wailsio/runtime'
import type { Snapshot } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { AccountCard } from './AccountCard'
import { ago } from './format'

function App() {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [, setTick] = useState(0)
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    void Panel.Snapshot().then((s) => setSnapshot((current) => current ?? s))
    const off = Events.On('snapshot', (event) => setSnapshot(event.data))
    // "updated … ago" and "resets in …" move with the clock between refreshes.
    const id = setInterval(() => setTick((n) => n + 1), 15_000)
    return () => {
      off()
      clearInterval(id)
    }
  }, [])

  // The window follows the panel's height, growing and shrinking (KlaudsBar's WindowFitter case).
  useEffect(() => {
    const el = root.current
    if (!el) return
    const fit = () => void Panel.FitHeight(Math.ceil(el.getBoundingClientRect().height))
    const observer = new ResizeObserver(fit)
    observer.observe(el)
    fit()
    return () => observer.disconnect()
  }, [])

  const refresh = () => {
    setRefreshing(true)
    void Panel.Refresh()
      .then(setSnapshot)
      .finally(() => setRefreshing(false))
  }

  const overview = snapshot?.overview ?? null
  const accounts = overview?.accounts ?? []

  return (
    <div className="panel" ref={root}>
      <header className="panel-header">
        <h1>Claude accounts</h1>
        <span className="spacer" />
        {overview && <span className="faint">updated {ago(overview.generatedAt)}</span>}
        <button className="icon-button" onClick={refresh} disabled={refreshing} title="Refresh" aria-label="Refresh">
          <span className={refreshing ? 'spin' : undefined}>↻</span>
        </button>
      </header>

      {snapshot?.needsSetup && (
        <div className="notice">
          No accounts yet. Run <code>klauds setup</code> in a terminal to add them.
        </div>
      )}
      {snapshot && !snapshot.needsSetup && snapshot.error && <div className="notice error">{snapshot.error}</div>}
      {!snapshot && <p className="muted">Loading…</p>}
      {overview && accounts.length === 0 && <p className="muted">No accounts yet.</p>}

      {accounts.map((account) => (
        <AccountCard key={account.name} account={account} />
      ))}

      <footer className="panel-footer">
        <button onClick={() => void Panel.OpenConfigFolder()}>Open Config Folder</button>
        <span className="spacer" />
        <button onClick={() => void Panel.Quit()}>Quit</button>
      </footer>
    </div>
  )
}

export default App
