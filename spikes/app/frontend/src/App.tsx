import { useEffect, useRef, useState } from 'react'
import { SpikeService } from '../bindings/github.com/maxigs7/klauds/spikes/app'

type Info = Awaited<ReturnType<typeof SpikeService.Info>>
type Autostart = Awaited<ReturnType<typeof SpikeService.Autostart>>

function App() {
  const [info, setInfo] = useState<Info | null>(null)
  const [rows, setRows] = useState(3)
  const [autostart, setAutostart] = useState<Autostart | null>(null)
  const [error, setError] = useState<string>('')
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    const load = () => SpikeService.Info().then(setInfo).catch((e: unknown) => setError(String(e)))
    load()
    const id = setInterval(load, 1000)
    SpikeService.Autostart().then(setAutostart).catch((e: unknown) => setError(String(e)))
    return () => clearInterval(id)
  }, [])

  // The panel follows its content, growing and shrinking (the KlaudsBar WindowFitter case). It measures #root,
  // the element that carries the padding, not the content inside it.
  useEffect(() => {
    const el = root.current?.parentElement
    if (!el) return
    const fit = () => void SpikeService.FitHeight(Math.ceil(el.getBoundingClientRect().height))
    const observer = new ResizeObserver(fit)
    observer.observe(el)
    fit()
    return () => observer.disconnect()
  }, [])

  const toggleAutostart = () => {
    SpikeService.SetAutostart(!autostart?.Enabled)
      .then(setAutostart)
      .catch((e: unknown) => setError(String(e)))
  }

  return (
    <div ref={root}>
      <h1>Klauds spike</h1>
      <dl>
        <dt>OS</dt>
        <dd>{info ? `${info.os}/${info.arch}` : '…'}</dd>
        <dt>Go</dt>
        <dd>{info?.goVersion ?? '…'}</dd>
        <dt>Icon usage</dt>
        <dd>{info ? `${Math.round(info.usage * 100)}%` : '…'}</dd>
        <dt>Autostart</dt>
        <dd>
          {autostart ? (autostart.Enabled ? `on (${autostart.Strategy || 'default'})` : 'off') : '…'}
          {autostart?.Path ? ` ${autostart.Path}` : ''}
        </dd>
      </dl>
      {Array.from({ length: rows }, (_, i) => (
        <div className="row" key={i}>
          Account card {i + 1}
        </div>
      ))}
      <div className="actions">
        <button onClick={() => setRows((n) => n + 1)}>Add card</button>
        <button onClick={() => setRows((n) => Math.max(0, n - 1))}>Remove card</button>
        <button onClick={toggleAutostart}>{autostart?.Enabled ? 'Disable' : 'Enable'} launch at login</button>
        <button onClick={() => void SpikeService.Quit()}>Quit</button>
      </div>
      {error && <p role="alert">{error}</p>}
    </div>
  )
}

export default App
