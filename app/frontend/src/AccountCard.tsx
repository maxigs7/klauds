import type { Account, Totals, Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import type { Actions } from './actions'
import { ago, cost, level, organizationLabel, plural, tilde, tokens, until } from './format'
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
        <h2>{account.name}</h2>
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
        <Menu label="⋯" title={`${account.name} actions`} items={menuItems(account, identity, actions)} />
      </header>
      <p className="identity" title={identity}>
        {identity}
      </p>
      <Limits account={account} />
      <Activity account={account} />
      <NewSession account={account} home={home} actions={actions} shortcut={shortcut} disabled={!signedIn} />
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
    <div className="new-session">
      <div className="split-button">
        <button
          disabled={disabled}
          onClick={() => open('')}
          title={`Open claude as ${name} in ${tilde(first, home)}; the arrow lists other folders`}
        >
          ＋ New Session
        </button>
        {!disabled && <Menu label={<Chevron />} title={`Other folders for ${name}`} items={items} className="chevron" />}
      </div>
      {!disabled && shortcut && <span className="faint">{shortcut}</span>}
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
      <p className="faint">Limits seen {ago(limits.updatedAt)}</p>
    </>
  )
}

function UsageRow({ title, window }: { title: string; window: Window }) {
  const used = window.resetPassed ? 0 : Math.min(100, Math.max(0, window.used))
  const tone = window.resetPassed ? null : level(window.used)
  const reset = window.resetPassed
    ? 'Reset · waiting for data'
    : window.resetsAt
      ? `resets in ${until(window.resetsAt)}`
      : ''
  const help = window.resetPassed
    ? 'This limit reset since a session last reported it.'
    : window.resetsAt
      ? `Resets ${new Date(window.resetsAt).toLocaleString(undefined, { weekday: 'long', day: 'numeric', month: 'long', hour: 'numeric', minute: '2-digit' })}`
      : undefined

  return (
    <div className="usage">
      <div className="usage-line">
        <span>{title}</span>
        <span className="spacer" />
        <span className={window.resetPassed ? 'faint' : 'muted'} title={help}>
          {reset}
        </span>
        <span className={`percent ${tone ?? ''}`}>{window.resetPassed ? '—' : `${Math.round(window.used)}%`}</span>
      </div>
      <div
        className={`bar ${tone ?? ''}`}
        role="progressbar"
        aria-label={title}
        aria-valuemin={0}
        aria-valuemax={100}
        aria-valuenow={Math.round(used)}
      >
        <div style={{ width: `${used}%` }} />
      </div>
    </div>
  )
}

function Activity({ account }: { account: Account }) {
  const { today, week, lastActive } = account.activity
  if (week.sessions > 0) {
    return (
      <div className="activity" title="Cost is the API-equivalent estimate Claude Code reports, not a charge on a subscription plan.">
        {today.sessions > 0 && <TotalsLine title="Today" totals={today} />}
        {week.sessions > today.sessions && <TotalsLine title="7 days" totals={week} />}
      </div>
    )
  }
  return lastActive ? <p className="muted">Last active {ago(lastActive)}</p> : null
}

function TotalsLine({ title, totals }: { title: string; totals: Totals }) {
  const parts = [
    plural(totals.sessions, 'session'),
    `${tokens(totals.inputTokens + totals.outputTokens)} tokens`,
    `≈${cost(totals.costUsd)}`,
  ]
  if (totals.linesAdded > 0 || totals.linesRemoved > 0) {
    parts.push(`+${totals.linesAdded}/−${totals.linesRemoved}`)
  }
  return (
    <div className="totals">
      <span className="muted totals-title">{title}</span>
      <span>{parts.join(' · ')}</span>
    </div>
  )
}
