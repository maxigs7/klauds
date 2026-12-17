// The main window's views, as app/window.go names them; an account's is "account:<name>".

export type View = 'overview' | 'folders' | 'settings' | `account:${string}`

const ACCOUNT = 'account:'

export const accountView = (name: string): View => `${ACCOUNT}${name}`

/** The account a view shows, null for the other views. */
export const accountOf = (view: View): string | null => (view.startsWith(ACCOUNT) ? view.slice(ACCOUNT.length) : null)

export const viewOf = (name: string): View =>
  name === 'settings' || name === 'folders' ? name : name.startsWith(ACCOUNT) ? accountView(name.slice(ACCOUNT.length)) : 'overview'
