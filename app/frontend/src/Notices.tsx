import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import { INSTALL_CLI, UPDATE } from './actions'
import { ago } from './format'
import type { Klauds } from './useKlauds'

/** What needs attention before the accounts: an update, the CLI, setup, a failed refresh. */
export function Notices({ snapshot, refresh, refreshing, actions, selfUpdates, runSetup, installCLI }: Klauds) {
  const overview = snapshot?.overview ?? null
  const update = snapshot?.update ?? null

  return (
    <>
      {update?.newer && (
        <div className="notice setup">
          <span>
            klauds {update.latest} is available (this is {update.current}).
            {selfUpdates && ' Klauds restarts when it is installed.'}
          </span>
          <button
            onClick={() => actions.report(UPDATE, () => Panel.Update())}
            disabled={actions.busy(UPDATE)}
            title={
              selfUpdates
                ? 'Runs klauds update: installs the latest CLI and this app'
                : 'Runs klauds update: installs the latest CLI (update this app with your package manager)'
            }
          >
            {actions.busy(UPDATE) ? 'Updating…' : selfUpdates ? 'Update' : 'Update CLI'}
          </button>
        </div>
      )}

      {(snapshot?.cli === 'missing' || snapshot?.cli === 'outdated') && (
        <div className="notice setup">
          <span>
            {snapshot.cli === 'missing'
              ? 'The klauds command is not installed. Klauds carries it and can install it for your account.'
              : 'This app carries a newer klauds than the one installed.'}
          </span>
          <button onClick={installCLI} disabled={actions.busy(INSTALL_CLI)}>
            {actions.busy(INSTALL_CLI) ? 'Installing…' : snapshot.cli === 'missing' ? 'Install' : 'Update'}
          </button>
        </div>
      )}

      {snapshot?.needsSetup && (
        <div className="notice setup">
          <span>
            No accounts yet. <code>klauds setup</code> adds them; it asks before each change.
          </span>
          <button onClick={runSetup}>Run Setup…</button>
        </div>
      )}
      {snapshot && !snapshot.needsSetup && snapshot.error && (
        <div className="notice setup error" role="alert">
          <div className="notice-text">
            <strong>
              {overview ? `Could not refresh. This is from ${ago(overview.generatedAt)}.` : 'Could not read the accounts.'}
            </strong>
            <span className="muted">{snapshot.error}</span>
          </div>
          <button onClick={refresh} disabled={refreshing}>
            {refreshing ? 'Retrying…' : 'Retry'}
          </button>
        </div>
      )}
      {!snapshot && <p className="muted">Loading…</p>}
      {overview?.accounts?.length === 0 && <p className="muted">No accounts yet.</p>}
    </>
  )
}
