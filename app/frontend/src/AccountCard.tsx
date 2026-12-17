import type { Account, Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import type { Actions } from './actions'
import { ago, organizationLabel, plural, stale, tilde } from './format'
import { UsageBar, usageOf } from './Limits'
import { Menu, type MenuItem } from './Menu'

type CardProps = {
  account: Account
  home: string
  actions: Actions
  /** The key shortcut that opens a session as this account ("⌘1"), if it has one. */
  shortcut: string | null
}

export function AccountCard({ account, home, actions, shortcut }: CardProps) {
  const signedIn = account.email != null
  const identity = signedIn ? `${account.email} · ${organizationLabel(account.organization, account.email)}` : 'Not signed in'
  const busy = actions.busy(account.name)
  const notice = actions.notice(account.name)

  return (
    <section className="card" aria-label={account.name} aria-busy={busy}>
      <header className="card-header">
        <h2 title={account.name}>{account.name}</h2>
        {account.isDefault && (
          <span className="badge" title="claude uses this account where no route matches">
            default
          </span>
        )}
        {account.sessions != null && account.sessions > 0 && (
          <span className="sessions" title={`${plural(account.sessions, 'Claude session')} open`}>
            ● {account.sessions}
          </span>
        )}
        {busy && <span className="spin small" aria-label="Working">↻</span>}
        <span className="spacer" />
        <span className="notice-inline" role="status">
          {notice && `✓ ${notice}`}
        </span>
        <NewSession account={account} home={home} actions={actions} shortcut={shortcut} disabled={!signedIn} />
        <Menu label="⋯" title={`${account.name} actions`} items={menuItems(account, identity, actions)} />
      </header>
      <p className="identity" title={identity}>
        {identity}
      </p>
      <Limits account={account} />
    </section>
  )
}

function menuItems(account: Account, identity: string, actions: Actions): MenuItem[] {
  const name = account.name
  const items: MenuItem[] = []

  if (account.email != null) {
    items.push({
      label: 'Sign Out…',
      onSelect: () =>
        actions.confirm({
          title: `Sign out ${name}?`,
          text: identity,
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
    'separator',
  )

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

function NewSession({ account, home, actions, shortcut, disabled }: CardProps & { disabled: boolean }) {
  const name = account.name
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

function Limits({ account }: { account: Account }) {
  const limits = account.limits
  if (!limits) {
    return account.email ? (
      <p className="muted" title="Plan limits show up once a session of this account draws its status line.">
        No limits yet
      </p>
    ) : null
  }

  return (
    <>
      {limits.fiveHour && <UsageRow title="Session (5h)" window={limits.fiveHour} />}
      {limits.sevenDay && <UsageRow title="Week" window={limits.sevenDay} />}
      {stale(limits.updatedAt) && <p className="faint">Limits seen {ago(limits.updatedAt)}</p>}
    </>
  )
}

function UsageRow({ title, window }: { title: string; window: Window }) {
  const { used, percent, tone, help, left } = usageOf(window)

  return (
    <div className="usage">
      <div className="usage-line">
        <span>{title}</span>
        <span className="spacer" />
        <span className={window.resetPassed ? 'faint' : 'muted'} title={help}>
          {window.resetPassed ? 'Reset · waiting for data' : left && `resets in ${left}`}
        </span>
        <span className={`percent ${tone}`}>{percent}</span>
      </div>
      <UsageBar title={title} used={used} tone={tone} />
    </div>
  )
}
