import { useEffect, useState } from 'react'
import type { Folder, FolderAccount, Report } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { FolderCell, Section } from './AccountView'
import { FOLDERS } from './actions'
import { errorText, tilde } from './format'
import { Menu, type MenuItem } from './Menu'
import { Notices } from './Notices'
import type { Klauds } from './useKlauds'
import { useLoaded } from './useLoaded'

/** Every route and pin with its account, and which account runs in a folder. */
export function FoldersView({ klauds }: { klauds: Klauds }) {
  const { snapshot, actions } = klauds
  const home = snapshot?.overview?.home ?? ''
  const accounts = snapshot?.overview?.accounts ?? []
  const busy = actions.busy(FOLDERS)
  // Each snapshot: one comes when an action ends and after each refresh.
  const { data: folders, error, retry } = useLoaded(() => Panel.Folders(), [snapshot])
  const pins = folders?.pins ?? []
  const everywhere = folders?.default

  const pick = (call: (account: string) => Promise<Report>, key: (account: string) => string) =>
    accounts.map(({ name }) => ({
      label: `${name}…`,
      disabled: actions.busy(key(name)),
      onSelect: () => actions.report(key(name), () => call(name)),
    }))

  return (
    <div className="account">
      <header>
        <div className="view-header">
          <h1>Folders</h1>
          {busy && <span className="spin small" aria-label="Working">↻</span>}
          <span className="spacer" />
          {accounts.length > 0 && (
            <>
              <Menu
                label="Pin a Folder…"
                title="Pin a Folder: a file in it names its account"
                className="secondary"
                items={pick(Panel.PinFolder, (name) => name)}
              />
              <Menu
                label="Add Route…"
                title="Add Route: send a folder and everything below it to an account"
                className="secondary"
                items={pick(Panel.AddRoute, () => FOLDERS)}
              />
            </>
          )}
        </div>
        <p className="muted">The nearest pin decides the account, then the longest route, then the default account.</p>
        <p className="notice-inline folders-notice" role="status">
          {actions.notice(FOLDERS) && `✓ ${actions.notice(FOLDERS)}`}
        </p>
      </header>
      <Notices {...klauds} />

      <WhichAccount klauds={klauds} home={home} />

      {error && (
        <div className="notice setup error" role="alert">
          <div className="notice-text">
            <strong>Could not read the folders.</strong>
            <span className="muted">{error}</span>
          </div>
          <button onClick={retry}>Retry</button>
        </div>
      )}
      {!folders && !error && <p className="muted">Loading folders…</p>}
      {folders && (
        <>
          <Section title="Pins">
            {pins.length === 0 ? (
              <p className="muted">No pinned folders.</p>
            ) : (
              <FolderTable
                folders={pins}
                home={home}
                button="Unpin"
                disabled={busy}
                onFree={(dir) => actions.report(FOLDERS, () => Panel.Unpin(dir), true)}
              />
            )}
            <p className="faint">
              Pins made by hand, or before Klauds kept a record of them, show up only if a session ran there in the last 30 days.
            </p>
          </Section>
          <Section title="Routes">
            <FolderTable
              folders={folders.routes ?? []}
              home={home}
              button="Remove"
              disabled={busy}
              onFree={(dir) => actions.report(FOLDERS, () => Panel.RemoveRoute(dir), true)}
              everywhere={everywhere}
              defaults={accounts
                .filter(({ name }) => name !== everywhere?.account)
                .map(({ name }) => ({
                  label: name,
                  onSelect: () => actions.report(FOLDERS, () => Panel.MakeDefault(name), true),
                }))}
            />
          </Section>
        </>
      )}
    </div>
  )
}

/** The answer stays, and is asked again when the pins or routes may have changed. */
function WhichAccount({ klauds, home }: { klauds: Klauds; home: string }) {
  const [answer, setAnswer] = useState<FolderAccount | null>(null)
  const [error, setError] = useState('')
  const [asking, setAsking] = useState(false)
  const dir = answer?.dir

  const ask = () => {
    setAsking(true)
    Panel.WhichAccount('')
      .then((a) => {
        // A cancelled picker keeps the last answer.
        if (!a.dir) return
        setAnswer(a)
        setError('')
      })
      .catch((e: unknown) => setError(errorText(e)))
      .finally(() => setAsking(false))
  }

  useEffect(() => {
    if (!dir) return
    let current = true
    Panel.WhichAccount(dir)
      .then((a) => {
        if (current) setAnswer(a)
      })
      .catch((e: unknown) => {
        if (current) setError(errorText(e))
      })
    return () => {
      current = false
    }
  }, [dir, klauds.snapshot])

  return (
    <section className="group which" aria-label="Which account runs here?">
      <div className="setting-line">
        <div className="setting-text">
          <h2>Which account runs here?</h2>
          <div role="status">
            {error ? (
              <p className="unknown">{error}</p>
            ) : answer ? (
              <>
                <div className="folder muted" title={answer.dir}>
                  <bdi>{tilde(answer.dir, home)}</bdi>
                </div>
                <p className={answer.known ? undefined : 'unknown'}>{answer.text}</p>
              </>
            ) : (
              <p className="muted">Choose a folder to see the account claude uses in it, and why.</p>
            )}
          </div>
        </div>
        <button className="secondary" disabled={asking} onClick={ask}>
          Choose Folder…
        </button>
      </div>
    </section>
  )
}

type FolderTableProps = {
  folders: Folder[]
  home: string
  button: string
  disabled: boolean
  onFree: (dir: string) => void
  /** The default account's row, in the routes; null when there is none. */
  everywhere?: Folder | null
  /** The accounts that can be the default instead. */
  defaults?: MenuItem[]
}

function FolderTable({ folders, home, button, disabled, onFree, everywhere, defaults = [] }: FolderTableProps) {
  return (
    <table className="sessions-table">
      <thead>
        <tr>
          <th scope="col">Folder</th>
          <th scope="col" className="col-account">
            Account
          </th>
          <th scope="col" className="col-action" aria-label="Action" />
        </tr>
      </thead>
      <tbody>
        {folders.map((folder, i) => (
          <tr key={`${i} ${folder.dir}`}>
            <FolderCell
              dir={folder.dir}
              home={home}
              note={folder.pinnedIn && `Not used: pinned in ${tilde(folder.pinnedIn, home)}`}
            />
            <AccountCell folder={folder} />
            <td>
              <button
                className="secondary"
                disabled={disabled}
                aria-label={`${button} ${tilde(folder.dir, home)}`}
                onClick={() => onFree(folder.dir)}
              >
                {button}
              </button>
            </td>
          </tr>
        ))}
        {everywhere !== undefined && (
          <tr>
            <th scope="row">
              Everywhere else
              <div className="faint">The default account</div>
            </th>
            {everywhere ? <AccountCell folder={everywhere} /> : <td className="muted">None</td>}
            <td>
              {defaults.length > 0 && !disabled && (
                <Menu label={everywhere ? 'Change' : 'Set'} title="Default account" className="secondary" items={defaults} />
              )}
            </td>
          </tr>
        )}
      </tbody>
    </table>
  )
}

function AccountCell({ folder: { account, known } }: { folder: Folder }) {
  return (
    <td title={known ? account : `${account} is not an account: claude does not start here`}>
      {account}
      {!known && <div className="unknown">Unknown account</div>}
    </td>
  )
}
