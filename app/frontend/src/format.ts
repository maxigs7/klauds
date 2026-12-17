// Formatting shared by the panel.

export type Level = 'warn' | 'high' | null

/** A warning level from 60% up; below that usage gets no color of its own. */
export function level(used: number): Level {
  return used >= 80 ? 'high' : used >= 60 ? 'warn' : null
}

/** Time left until `iso`: "2d 3h", "4h 05m", "12m" or "now". */
export function until(iso: string, now: Date = new Date()): string {
  const left = Math.floor((Date.parse(iso) - now.getTime()) / 1000)
  if (!(left > 0)) return 'now'
  const days = Math.floor(left / 86_400)
  const hours = Math.floor((left % 86_400) / 3_600)
  const minutes = Math.floor((left % 3_600) / 60)
  if (days > 0) return `${days}d ${hours}h`
  if (hours > 0) return `${hours}h ${String(minutes).padStart(2, '0')}m`
  return `${minutes}m`
}

const relative = new Intl.RelativeTimeFormat(undefined, { numeric: 'auto' })

/** "just now", "5 minutes ago", "yesterday"… */
export function ago(iso: string, now: Date = new Date()): string {
  const seconds = Math.round((Date.parse(iso) - now.getTime()) / 1000)
  if (Number.isNaN(seconds)) return ''
  const abs = Math.abs(seconds)
  if (abs < 45) return 'just now'
  if (abs < 3_600) return relative.format(Math.round(seconds / 60), 'minute')
  if (abs < 86_400) return relative.format(Math.round(seconds / 3_600), 'hour')
  return relative.format(Math.round(seconds / 86_400), 'day')
}

const STALE_MS = 3_600_000

/** Whether plan limits seen at `iso` are old enough to say so. */
export function stale(iso: string, now: Date = new Date()): boolean {
  return now.getTime() - Date.parse(iso) >= STALE_MS
}

export function tokens(count: number): string {
  if (count >= 1_000_000) return `${(count / 1_000_000).toFixed(1)}M`
  if (count >= 1_000) return `${Math.floor(count / 1_000)}k`
  return String(count)
}

export function cost(usd: number): string {
  return `$${usd.toFixed(2)}`
}

export function plural(n: number, word: string): string {
  return `${n} ${word}${n === 1 ? '' : 's'}`
}

/** Claude names a personal account's organization "<email>'s Organization". */
export function organizationLabel(organization: string | null, email: string | null): string {
  if (!organization || organization.endsWith("'s Organization") || (email && organization.includes(email))) {
    return 'Personal'
  }
  return organization
}

/** A path with the home folder shown as ~. */
export function tilde(path: string, home: string): string {
  if (!home) return path
  if (path === home) return '~'
  for (const sep of ['/', '\\']) {
    if (path.startsWith(home + sep)) return '~' + path.slice(home.length)
  }
  return path
}

/** The message of a rejected binding call. */
export function errorText(error: unknown): string {
  if (error instanceof Error) return error.message
  if (typeof error === 'object' && error !== null && 'message' in error) return String(error.message)
  return String(error)
}
