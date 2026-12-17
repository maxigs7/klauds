import type { Account } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { FOLDERS, type Actions } from './actions'
import { organizationLabel, tilde } from './format'
import { Menu, type MenuItem } from './Menu'

/** Who is signed in: "email · organization". */
export function identityOf({ email, organization }: Account): string {
  return email == null ? 'Not signed in' : `${email} · ${organizationLabel(organization, email)}`
}

export function DefaultBadge() {
  return (
    <span className="badge" title="claude uses this account where no route matches">
      default
    </span>
  )
}

/** The `⋯` menu of an account. */
export function menuItems(account: Account, actions: Actions): MenuItem[] {
  const name = account.name
  const items: MenuItem[] = []

  if (account.email != null) {
    items.push({
      label: 'Sign Out…',
      onSelect: () =>
        actions.confirm({
          title: `Sign out ${name}?`,
          text: identityOf(account),
          button: 'Sign Out',
          onConfirm: () => actions.report(name, () => Panel.SignOut(name), 'Signed out'),
        }),
    })
  } else {
    items.push({ label: 'Sign In…', onSelect: () => actions.terminal(`Sign in ${name}`, () => Panel.SignIn(name)) })
  }

  items.push(
    { label: 'Login Status', onSelect: () => actions.report(name, () => Panel.LoginStatus(name)) },
    { label: 'Sync Shared Config', onSelect: () => actions.report(name, () => Panel.Sync(name), 'Synced') },
    { label: 'Pin a Folder…', onSelect: () => actions.report(name, () => Panel.PinFolder(name)) },
  )
  if (!account.isDefault) {
    items.push({
      label: 'Make Default',
      disabled: actions.busy(FOLDERS),
      onSelect: () => actions.report(name, () => Panel.MakeDefault(name), 'Now the default'),
    })
  }
  items.push('separator')

  const email = account.email
  if (email != null) {
    items.push({ label: 'Copy Email', onSelect: () => void Panel.CopyText(email) })
  }
  items.push({ label: 'Open Config Folder', onSelect: () => void Panel.OpenPath(account.configDir) })

  const override = account.settingsOverride
  if (override != null) {
    items.push({ label: `Edit settings.${name}.json`, onSelect: () => void Panel.OpenFile(override) })
  }

  return items
}

type NewSessionProps = {
  account: Account
  home: string
  actions: Actions
  /** The key shortcut that does the same ("⌘1"), if there is one. */
  shortcut: string | null
}

/** Opens a session as the account, in its last folder or another one. */
export function NewSession({ account, home, actions, shortcut }: NewSessionProps) {
  const name = account.name
  const disabled = account.email == null
  const folders = account.sessionFolders ?? []
  const open = (dir: string) => actions.terminal(`New session as ${name}`, () => Panel.OpenSession(name, dir))
  const first = folders[0] ?? home

  const items: MenuItem[] = folders.map((dir) => ({ label: tilde(dir, home), onSelect: () => open(dir) }))
  if (folders.length > 0) items.push('separator')
  items.push(
    { label: 'Home', onSelect: () => open(home) },
    {
      label: 'Choose Folder…',
      onSelect: () => actions.terminal(`New session as ${name}`, () => Panel.OpenSessionInFolder(name)),
    },
  )

  return (
    <div className="split-button">
      <button
        disabled={disabled}
        onClick={() => open('')}
        aria-label={`New session as ${name}`}
        title={
          disabled
            ? 'Sign in first'
            : `Open claude as ${name} in ${tilde(first, home)}${shortcut ? ` (${shortcut})` : ''}; the arrow lists other folders`
        }
      >
        ＋ New
      </button>
      {!disabled && <Menu label={<Chevron />} title={`Other folders for ${name}`} items={items} className="chevron" />}
    </div>
  )
}

function Chevron() {
  return (
    <svg width="10" height="6" viewBox="0 0 10 6" fill="none" stroke="currentColor" strokeWidth="1.6" aria-hidden="true">
      <path d="M1 1l4 4 4-4" strokeLinecap="round" strokeLinejoin="round" />
    </svg>
  )
}
