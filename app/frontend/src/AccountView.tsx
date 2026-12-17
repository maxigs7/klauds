import { useState, type ReactNode } from 'react'
import type { Account, OpenSession, RecentSession, Totals, Window } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import type { Actions } from './actions'
import { DefaultBadge, identityOf, menuItems, NewSession } from './AccountActions'
import { ago, plural, stale, tilde, tokens } from './format'
import { UsageBar, usageOf } from './Limits'
import { Menu } from './Menu'
import { Notices } from './Notices'
import type { Klauds } from './useKlauds'
import { useLoaded } from './useLoaded'

/** Recent sessions shown before asking for all of them. */
const FIRST = 10

const STATUS: Readonly<Record<string, string>> = { busy: 'Working', waiting: 'Waiting for you', idle: 'Idle' }

type AccountViewProps = {
  account: Account
  klauds: Klauds
  onFolders: () => void
  onRemove: () => void
}

/** One account: its login, limits, activity and sessions, with every action on it. */
export function AccountView({ account, klauds, onFolders, onRemove }: AccountViewProps) {
  const { snapshot, actions } = klauds
  const { name, limits, activity } = account
  const routes = account.routes ?? []
  const home = snapshot?.overview?.home ?? ''
  const generatedAt = snapshot?.overview?.generatedAt
  const { data: detail, error, retry } = useLoaded(() => Panel.AccountDetail(name), [name, generatedAt])
  const folders = useLoaded(() => Panel.Folders(), [generatedAt])
  const pins = (folders.data?.pins ?? []).filter((pin) => pin.account === name)
  const open = detail?.open ?? []
  const identity = identityOf(account)
  const notice = actions.notice(name)
  const onlyAccount = snapshot?.overview?.accounts?.length === 1

  return (
    <div className="account">
      <header>
        <div className="view-header">
          <h1 title={name}>{name}</h1>
          {account.isDefault && <DefaultBadge />}
          {open.length > 0 && <span className="sessions">● {open.length} open</span>}
          {actions.busy(name) && <span className="spin small" aria-label="Working">↻</span>}
          <span className="spacer" />
          <span className="notice-inline" role="status">
            {notice && `✓ ${notice}`}
          </span>
          {account.email == null && (
            <button className="primary" onClick={() => actions.terminal(`Sign in ${name}`, () => Panel.SignIn(name))}>
              Sign In…
            </button>
          )}
          <NewSession account={account} home={home} actions={actions} shortcut={null} />
          <Menu
            label="⋯"
            title={`${name} actions`}
            items={[
              ...menuItems(account, actions),
              'separator',
              {
                label: onlyAccount ? 'Remove Account… (it is the only one)' : 'Remove Account…',
                disabled: onlyAccount || actions.busy(name),
                onSelect: onRemove,
              },
            ]}
          />
        </div>
        <p className="identity" title={identity}>
          {identity}
        </p>
      </header>
      <Notices {...klauds} />

      <div className="tiles">
        <LimitTile title="Session (5h)" window={limits?.fiveHour ?? null} />
        <LimitTile title="Week" window={limits?.sevenDay ?? null} />
        <TotalsTile title="Today" totals={activity.today} />
        <TotalsTile title="7 days" totals={activity.week} />
      </div>
      {!limits && account.email != null && (
        <p className="faint">Plan limits show up once a session of this account draws its status line.</p>
      )}
      {limits && stale(limits.updatedAt) && <p className="faint">Limits seen {ago(limits.updatedAt)}</p>}

      {error && (
        <div className="notice setup error" role="alert">
          <div className="notice-text">
            <strong>Could not read the sessions.</strong>
            <span className="muted">{error}</span>
          </div>
          <button onClick={retry}>Retry</button>
        </div>
      )}
      {!detail && !error && <p className="muted">Loading sessions…</p>}
      {detail && (
        <>
          <OpenSessions sessions={open} home={home} />
          <RecentSessions account={account} sessions={detail.recent ?? []} home={home} actions={actions} />
        </>
      )}

      <Section title="Folders">
        {routes.length + pins.length === 0 ? (
          <p className="muted">No routes or pins lead to this account.</p>
        ) : (
          <ul className="routes">
            {routes.map((route) => (
              <li key={route} title={route}>
                {route === '*' ? 'Everywhere no other route matches' : tilde(route, home)}
              </li>
            ))}
            {pins.map(({ dir }) => (
              <li key={`pin ${dir}`} title={dir}>
                {tilde(dir, home)} <span className="faint">pinned</span>
              </li>
            ))}
          </ul>
        )}
        {folders.error && <p className="faint">Could not read the pins: {folders.error}</p>}
        <button className="secondary" onClick={onFolders}>
          Manage Folders
        </button>
      </Section>
    </div>
  )
}

export function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="section" aria-label={title}>
      <h2>{title}</h2>
      {children}
    </section>
  )
}

function LimitTile({ title, window }: { title: string; window: Window | null }) {
  if (!window) return <Tile title={title} value="—" />
  const { used, percent, tone, help, left } = usageOf(window)

  return (
    <div className="tile" title={help}>
      <span className="muted">{title}</span>
      <strong className={`percent ${tone}`}>{percent}</strong>
      <UsageBar title={title} used={used} tone={tone} />
      <span className="faint">
        {window.resetPassed ? 'Reset · waiting for data' : left && (left === 'now' ? 'resets now' : `resets in ${left}`)}
      </span>
    </div>
  )
}

function TotalsTile({ title, totals }: { title: string; totals: Totals }) {
  if (totals.sessions === 0) return <Tile title={title} value="—" />

  return (
    <Tile title={title} value={tokens(totals.inputTokens + totals.outputTokens)}>
      <span className="faint">tokens</span>
      <span className="faint">{plural(totals.sessions, 'session')}</span>
    </Tile>
  )
}

function Tile({ title, value, children }: { title: string; value: string; children?: ReactNode }) {
  return (
    <div className="tile">
      <span className="muted">{title}</span>
      <strong>{value}</strong>
      {children}
    </div>
  )
}

function OpenSessions({ sessions, home }: { sessions: OpenSession[]; home: string }) {
  return (
    <Section title="Open now">
      {sessions.length === 0 ? (
        <p className="muted">No open sessions.</p>
      ) : (
        <table className="sessions-table">
          <thead>
            <tr>
              <th scope="col">Folder</th>
              <th scope="col" className="col-status">
                Status
              </th>
              <th scope="col" className="col-when">
                Started
              </th>
            </tr>
          </thead>
          <tbody>
            {sessions.map(({ pid, dir, status, app, startedAt }) => (
              <tr key={pid}>
                <FolderCell dir={dir} home={home} note={app} />
                <td>{STATUS[status] ?? (status || '—')}</td>
                <td>{startedAt ? ago(startedAt) : '—'}</td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </Section>
  )
}

type RecentSessionsProps = {
  account: Account
  sessions: RecentSession[]
  home: string
  actions: Actions
}

function RecentSessions({ account, sessions, home, actions }: RecentSessionsProps) {
  const { name } = account
  const signedOut = account.email == null
  const [all, setAll] = useState(false)
  const shown = all ? sessions : sessions.slice(0, FIRST)

  return (
    <Section title="Last 30 days">
      {sessions.length === 0 ? (
        <p className="muted">No other sessions in the last 30 days.</p>
      ) : (
        <>
          <table className="sessions-table">
            <thead>
              <tr>
                <th scope="col">Folder</th>
                <th scope="col" className="col-model">
                  Model
                </th>
                <th scope="col" className="col-number">
                  Tokens
                </th>
                <th scope="col" className="col-when">
                  Last active
                </th>
                <th scope="col" className="col-action" aria-label="Action" />
              </tr>
            </thead>
            <tbody>
              {shown.map(({ id, dir, model, tokens: count, at, noResume }) => (
                <tr key={id}>
                  <FolderCell dir={dir} home={home} note={noResume} />
                  <td title={model}>{model || '—'}</td>
                  <td>{count > 0 ? tokens(count) : '—'}</td>
                  <td title={new Date(at).toLocaleString()}>{ago(at)}</td>
                  <td>
                    <button
                      disabled={signedOut || noResume !== ''}
                      onClick={() =>
                        actions.terminal(`Resume session as ${name}`, () => Panel.ResumeSession(name, id, dir))
                      }
                      aria-label={`Resume the session in ${tilde(dir, home)}, ${ago(at)}`}
                      title={noResume || (signedOut ? 'Sign in first' : `Open this session again as ${name}`)}
                    >
                      Resume
                    </button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {sessions.length > FIRST && (
            <button className="secondary show-all" onClick={() => setAll((a) => !a)} aria-expanded={all}>
              {all ? 'Show Fewer' : `Show All ${sessions.length}`}
            </button>
          )}
        </>
      )}
    </Section>
  )
}

/** A folder, cut at its start when it is long: the end tells folders apart. */
export function FolderCell({ dir, home, note }: { dir: string; home: string; note?: string }) {
  return (
    <th scope="row" title={dir}>
      <div className="folder">
        <bdi>{dir ? tilde(dir, home) : '—'}</bdi>
      </div>
      {note && <div className="faint">{note}</div>}
    </th>
  )
}
