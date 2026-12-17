import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Events } from '@wailsio/runtime'
import type { Snapshot } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { INSTALL_CLI, type Actions } from './actions'
import { errorText } from './format'
import type { Sheet } from './Sheet'

const NOTICE_MS = 3_000

export type Klauds = ReturnType<typeof useKlauds>

/** What both windows share: the last snapshot, kept up to date, and the actions on it. */
export function useKlauds() {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null)
  const [refreshing, setRefreshing] = useState(false)
  const [notices, setNotices] = useState<Readonly<Record<string, string>>>({})
  const [sheet, setSheet] = useState<Sheet | null>(null)
  const [selfUpdates, setSelfUpdates] = useState(false)
  const [, setTick] = useState(0)
  // Started here and not finished: stops a second click before the snapshot says the action is busy.
  const started = useRef(new Set<string>())

  useEffect(() => {
    const off = Events.On('snapshot', (event) => setSnapshot(event.data))
    void Panel.Snapshot().then((s) => setSnapshot((current) => current ?? s))
    void Panel.SelfUpdates().then(setSelfUpdates)
    // "updated … ago" and "resets in …" move with the clock between refreshes.
    const id = setInterval(() => setTick((n) => n + 1), 15_000)
    return () => {
      off()
      clearInterval(id)
    }
  }, [])

  // The result comes as the snapshot event.
  const refresh = () => {
    if (refreshing) return
    setRefreshing(true)
    void Panel.Refresh().finally(() => setRefreshing(false))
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

  const busy = snapshot?.busy

  const actions = useMemo<Actions>(
    () => ({
      busy: (key) => busy?.includes(key) ?? false,
      notice: (key) => notices[key],
      report: (key, call, done) => {
        if (started.current.has(key)) return
        started.current.add(key)
        call()
          .then((report) => {
            if (report.ok && done) flash(key, done === true ? report.text : done)
            else if (report.text) setSheet({ kind: 'report', report })
          })
          .catch((error: unknown) => setSheet({ kind: 'report', report: { title: 'Failed', ok: false, text: errorText(error) } }))
          .finally(() => started.current.delete(key))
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

  const runSetup = () => actions.terminal('Setup', () => Panel.RunSetup())

  // First install: setup follows, to add the accounts.
  const installCLI = () =>
    actions.report(INSTALL_CLI, async () => {
      const report = await Panel.InstallCLI()
      if (report.ok && snapshot?.needsSetup) await Panel.RunSetup()
      return report
    })

  return { snapshot, refresh, refreshing, actions, sheet, closeSheet: () => setSheet(null), selfUpdates, runSetup, installCLI }
}
