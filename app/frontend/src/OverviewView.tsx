import type { Account, Activity, Limits, Overview, Totals, Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { DefaultBadge } from './AccountActions'
import { ago, organizationLabel, stale, tokens, plural } from './format'
import { UsageBar, usageOf } from './Limits'
import { Notices } from './Notices'
import { shortcut } from './platform'
import type { Klauds } from './useKlauds'

/** Every account side by side: limits, open sessions and activity. */
export function OverviewView({ klauds, onAccount }: { klauds: Klauds; onAccount: (name: string) => void }) {
  const { snapshot, refresh, refreshing } = klauds
  const overview = snapshot?.overview ?? null

  return (
    <div className="overview">
      <header className="view-header">
        <h1>Overview</h1>
        <span className="spacer" />
        {overview && <span className="faint">updated {ago(overview.generatedAt)}</span>}
        <button className="icon-button" onClick={refresh} disabled={refreshing} title={`Refresh (${shortcut('R')})`} aria-label="Refresh">
          <span className={refreshing ? 'spin' : undefined}>↻</span>
        </button>
      </header>
      <Notices {...klauds} />
      {overview && (overview.accounts ?? []).length > 0 && <AccountsTable overview={overview} onAccount={onAccount} />}
    </div>
  )
}

function AccountsTable({ overview, onAccount }: { overview: Overview; onAccount: (name: string) => void }) {
  const accounts = overview.accounts ?? []
  const retired = overview.retired ?? []
  const { total } = overview

  return (
    <>
      <table className="accounts">
        <thead>
          <tr>
            <th scope="col">Account</th>
            <th scope="col" className="col-open">
              Open
            </th>
            <th scope="col" className="col-limit">
              5h
            </th>
            <th scope="col" className="col-limit">
              Week
            </th>
            <th scope="col" className="col-activity">
              Today
            </th>
            <th scope="col" className="col-activity">
              7 days
            </th>
          </tr>
        </thead>
        <tbody>
          {accounts.map((account) => (
            <AccountRow key={account.name} account={account} onOpen={() => onAccount(account.name)} />
          ))}
          {retired.map(({ name, activity }) => (
            <tr key={`retired-${name}`}>
              <th scope="row">
                <div className="account-name">
                  <span title={name}>{name}</span>
                </div>
                <div className="muted">No longer an account</div>
              </th>
              <td>—</td>
              <td>—</td>
              <td>—</td>
              <ActivityCells activity={activity} />
            </tr>
          ))}
        </tbody>
        {accounts.length + retired.length > 1 && (
          <tfoot>
            <tr>
              <th scope="row">Total</th>
              <td>{total.sessions ?? '—'}</td>
              <td />
              <td />
              <TotalsCell totals={total.today} />
              <TotalsCell totals={total.week} />
            </tr>
          </tfoot>
        )}
      </table>
    </>
  )
}

function AccountRow({ account, onOpen }: { account: Account; onOpen: () => void }) {
  const { email, organization, limits } = account
  const label = organizationLabel(organization, email)

  return (
    <tr>
      <th scope="row">
        <div className="account-name">
          <button className="link" title={`Show ${account.name}`} onClick={onOpen}>
            {account.name}
          </button>
          {account.isDefault && <DefaultBadge />}
        </div>
        {email == null ? (
          <div className="muted">Not signed in</div>
        ) : (
          <>
            <div className="muted" title={email}>
              {email}
            </div>
            <div className="muted" title={label}>
              {label}
            </div>
          </>
        )}
        {limits && stale(limits.updatedAt) && <div className="faint">Limits seen {ago(limits.updatedAt)}</div>}
      </th>
      <td>
        {account.sessions == null ? (
          <span title="Not counted for the account in ~/.claude">—</span>
        ) : account.sessions > 0 ? (
          <span className="sessions">● {account.sessions}</span>
        ) : (
          0
        )}
      </td>
      <LimitCell title={`${account.name}, session (5h)`} limits={limits} window={limits?.fiveHour ?? null} />
      <LimitCell title={`${account.name}, week`} limits={limits} window={limits?.sevenDay ?? null} />
      <ActivityCells activity={account.activity} />
    </tr>
  )
}

function LimitCell({ title, limits, window }: { title: string; limits: Limits | null; window: Window | null }) {
  if (!window) {
    return (
      <td title={limits ? undefined : 'Plan limits show up once a session of this account draws its status line.'}>—</td>
    )
  }
  const { used, percent, tone, help, left } = usageOf(window)

  return (
    <td title={help}>
      <div className={`percent ${tone}`}>{percent}</div>
      <UsageBar title={title} used={used} tone={tone} />
      <div className="faint">{window.resetPassed ? 'was reset' : left && (left === 'now' ? 'resets now' : `${left} left`)}</div>
    </td>
  )
}

function ActivityCells({ activity }: { activity: Activity }) {
  const { today, week, lastActive } = activity
  return (
    <>
      <TotalsCell totals={today} />
      {week.sessions === 0 && lastActive ? (
        <td>
          —<div className="faint">last active {ago(lastActive)}</div>
        </td>
      ) : (
        <TotalsCell totals={week} />
      )}
    </>
  )
}

function TotalsCell({ totals }: { totals: Totals }) {
  if (totals.sessions === 0) return <td>—</td>
  const { linesAdded, linesRemoved } = totals

  return (
    <td title={linesAdded > 0 || linesRemoved > 0 ? `Lines: +${linesAdded} / −${linesRemoved}` : undefined}>
      <div>{tokens(totals.inputTokens + totals.outputTokens)} tokens</div>
      <div className="muted">{plural(totals.sessions, 'session')}</div>
    </td>
  )
}
