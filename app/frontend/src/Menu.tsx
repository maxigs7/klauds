import { useEffect, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react'

export type MenuItem = { label: string; onSelect: () => void; disabled?: boolean } | 'separator'

/** Space kept between an open list and the window's edges. */
const EDGE = 8

/** A button that opens a list of actions next to it; a click outside, Tab or Escape closes it. */
export function Menu({ label, title, items, className }: { label: ReactNode; title: string; items: MenuItem[]; className?: string }) {
  const [open, setOpen] = useState(false)
  const root = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const list = useRef<HTMLDivElement>(null)

  const close = () => {
    setOpen(false)
    trigger.current?.focus()
  }

  useEffect(() => {
    if (!open) return
    const dismiss = (event: Event) => {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', dismiss)
    // The list does not move with the cards.
    document.addEventListener('scroll', dismiss, true)
    return () => {
      document.removeEventListener('mousedown', dismiss)
      document.removeEventListener('scroll', dismiss, true)
    }
  }, [open])

  // Fixed, so the scrolling cards do not clip it: below the button, above it when there is no
  // room, or as high as needed to fit the window.
  useLayoutEffect(() => {
    const el = list.current
    const button = trigger.current
    if (!open || !el || !button) return
    const anchor = (button.closest('.split-button') ?? button).getBoundingClientRect()
    const { width, height } = el.getBoundingClientRect()
    const left = className === 'chevron' ? anchor.left : anchor.right - width
    el.style.left = `${Math.max(EDGE, Math.min(left, window.innerWidth - width - EDGE))}px`
    const lowest = window.innerHeight - height - EDGE
    const above = anchor.top - height - 2
    const top = anchor.bottom + 2 > lowest && above >= EDGE ? above : Math.min(anchor.bottom + 2, lowest)
    el.style.top = `${Math.max(EDGE, top)}px`
    el.querySelector<HTMLElement>('button:not(:disabled)')?.focus({ preventScroll: true })
  }, [open, className])

  const onKeyDown = (event: KeyboardEvent) => {
    if (!open) return
    const buttons = [...(list.current?.querySelectorAll<HTMLElement>('button:not(:disabled)') ?? [])]
    const current = buttons.findIndex((b) => b === document.activeElement)
    let next: number
    switch (event.key) {
      case 'Escape':
        close()
        event.preventDefault()
        event.stopPropagation()
        return
      case 'Tab':
        close()
        return
      case 'ArrowDown':
        next = (current + 1) % buttons.length
        break
      case 'ArrowUp':
        next = current <= 0 ? buttons.length - 1 : current - 1
        break
      case 'Home':
        next = 0
        break
      case 'End':
        next = buttons.length - 1
        break
      default:
        return
    }
    event.preventDefault()
    buttons[next]?.focus()
  }

  return (
    <div className="menu" ref={root} onKeyDown={onKeyDown}>
      <button
        ref={trigger}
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
        <div className="menu-list" role="menu" aria-label={title} ref={list}>
          {items.map((item, i) =>
            item === 'separator' ? (
              <hr key={`sep-${i}`} />
            ) : (
              <button
                key={item.label}
                role="menuitem"
                tabIndex={-1}
                disabled={item.disabled}
                onClick={() => {
                  close()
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
