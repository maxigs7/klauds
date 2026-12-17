import type { Report } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'

// Keys of the actions that are not on one account, as in internal/tray/running.go.
export const ALL = ''
export const UPDATE = ':update'
export const INSTALL_CLI = ':install-cli'
export const FOLDERS = ':folders'

export type Confirm = { title: string; text: string; button: string; onConfirm: () => void }

/** What the views can do: one action per key (an account name, or one above) at a time, across the windows. */
export type Actions = {
  busy: (key: string) => boolean
  notice: (key: string) => string | undefined
  /** Runs an action that returns a report: `done` (true for the report's text) flashes when it worked, otherwise the report shows. */
  report: (key: string, call: () => Promise<Report>, done?: string | true) => void
  /** Opens a terminal (session, sign in, setup); only a failure shows. */
  terminal: (title: string, call: () => Promise<void>) => void
  confirm: (c: Confirm) => void
}
