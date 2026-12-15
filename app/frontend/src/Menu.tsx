import { useEffect, useRef, useState, type ReactNode } from 'react'

export type MenuItem = { label: string; onSelect: () => void; disabled?: boolean } | 'separator'

/** A button that opens a list of actions below it; a click outside or Escape closes it. */
export function Menu({ label, title, items, className }: { label: ReactNode; title: string; items: MenuItem[]; className?: string }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (!open) return
    const close = (event: MouseEvent) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    const escape = (event: KeyboardEvent) => {
      if (event.key === 'Escape') {
        event.stopPropagation()
        setOpen(false)
      }
    }
    document.addEventListener('mousedown', close)
    document.addEventListener('keydown', escape, true)
    return () => {
      document.removeEventListener('mousedown', close)
      document.removeEventListener('keydown', escape, true)
    }
  }, [open])

  return (
    <div className="menu" ref={root}>
      <button
        className={className ?? 'icon-button'}
        title={title}
        aria-label={title}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={() => setOpen((o) => !o)}
      >
        {label}
      </button>
      {open && (
        <div className="menu-list" role="menu">
          {items.map((item, i) =>
            item === 'separator' ? (
              <hr key={`sep-${i}`} />
            ) : (
              <button
                key={item.label}
                role="menuitem"
                disabled={item.disabled}
                onClick={() => {
                  setOpen(false)
                  item.onSelect()
                }}
              >
                {item.label}
              </button>
            ),
          )}
        </div>
      )}
    </div>
  )
}
