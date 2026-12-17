import type { Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { level, until } from './format'

/** How a plan limit reads: its bar, percentage, warning level and reset. */
export function usageOf(window: Window) {
  if (window.resetPassed) {
    return { used: 0, percent: '—', tone: '', help: 'This limit reset since a session last reported it.', left: null }
  }
  return {
    used: Math.min(100, Math.max(0, window.used)),
    percent: `${Math.round(window.used)}%`,
    tone: level(window.used) ?? '',
    help: window.resetsAt
      ? `Resets ${new Date(window.resetsAt).toLocaleString(undefined, { weekday: 'long', day: 'numeric', month: 'long', hour: 'numeric', minute: '2-digit' })}`
      : undefined,
    left: window.resetsAt ? until(window.resetsAt) : null,
  }
}

export function UsageBar({ title, used, tone }: { title: string; used: number; tone: string }) {
  return (
    <div
      className={`bar ${tone}`}
      role="progressbar"
      aria-label={title}
      aria-valuemin={0}
      aria-valuemax={100}
      aria-valuenow={Math.round(used)}
    >
      <div style={{ width: `${used}%` }} />
    </div>
  )
}
