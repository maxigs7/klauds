import type { Account, Totals, Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { ago, cost, level, organizationLabel, plural, tokens, until } from './format'

export function AccountCard({ account }: { account: Account }) {
  const identity = account.email
    ? `${account.email} · ${organizationLabel(account.organization, account.email)}`
    : 'Not signed in'

  return (
    <section className="card" aria-label={account.name}>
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
        <span className="spacer" />
        <button
          className="icon-button"
          title="Open the account's config folder"
          aria-label={`Open ${account.name} config folder`}
          onClick={() => void Panel.OpenPath(account.configDir)}
        >
          ⧉
        </button>
      </header>
      <p className="identity" title={identity}>
        {identity}
      </p>
      <Limits account={account} />
      <Activity account={account} />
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
