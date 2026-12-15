import type { Report } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'

export type Confirm = { title: string; text: string; button: string; onConfirm: () => void }

/** What a card can do through the panel: one action per key (an account name) at a time. */
export type Actions = {
  busy: (key: string) => boolean
  notice: (key: string) => string | undefined
  /** Runs an action that returns a report: `done` flashes in the card when it worked, otherwise the report shows. */
  report: (key: string, call: () => Promise<Report>, done?: string) => void
  /** Opens a terminal (session, sign in, setup); only a failure shows. */
  terminal: (title: string, call: () => Promise<void>) => void
  confirm: (c: Confirm) => void
}
