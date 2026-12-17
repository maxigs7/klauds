import type { Account, Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { DefaultBadge, identityOf, menuItems, NewSession } from './AccountActions'
import type { Actions } from './actions'
import { ago, plural, stale } from './format'
import { UsageBar, usageOf } from './Limits'
import { Menu } from './Menu'
import { accountView } from './views'

type CardProps = {
  account: Account
  home: string
  actions: Actions
  /** The key shortcut that opens a session as this account ("⌘1"), if it has one. */
  shortcut: string | null
}

export function AccountCard({ account, home, actions, shortcut }: CardProps) {
  const identity = identityOf(account)
  const busy = actions.busy(account.name)
  const notice = actions.notice(account.name)

  return (
    <section className="card" aria-label={account.name} aria-busy={busy}>
      <header className="card-header">
        <h2 title={account.name}>{account.name}</h2>
        {account.isDefault && <DefaultBadge />}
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
        <NewSession account={account} home={home} actions={actions} shortcut={shortcut} />
        <Menu
          label="⋯"
          title={`${account.name} actions`}
          items={[
            { label: 'Show Details', onSelect: () => void Panel.OpenWindow(accountView(account.name)) },
            'separator',
            ...menuItems(account, actions),
          ]}
        />
      </header>
      <p className="identity" title={identity}>
        {identity}
      </p>
      <Limits account={account} />
    </section>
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
