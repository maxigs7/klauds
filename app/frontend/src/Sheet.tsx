import { useEffect, useRef, useState } from 'react'
import type { Report } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import type { Confirm } from './actions'

export type Sheet = { kind: 'report'; report: Report } | { kind: 'confirm'; confirm: Confirm }

/** Focuses the element it is given (the safe choice) when a sheet opens, and what had the focus when it closes. */
export function useSheetFocus<T extends HTMLElement>() {
  const [opener] = useState(() => document.activeElement)
  const first = useRef<T>(null)
  useEffect(() => {
    first.current?.focus()
    return () => {
      if (opener instanceof HTMLElement && opener.isConnected) opener.focus()
    }
  }, [opener])
  return first
}

/** A report or a confirmation, in the page: a native dialog would take the focus and hide the panel. */
export function SheetView({ sheet, onClose }: { sheet: Sheet; onClose: () => void }) {
  const safe = useSheetFocus<HTMLButtonElement>()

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
