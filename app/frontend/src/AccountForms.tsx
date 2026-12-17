import { useState, type FormEvent } from 'react'
import type { Account } from '../bindings/github.com/maxigs7/klauds/internal/tray/models'
import { Panel } from '../bindings/github.com/maxigs7/klauds/app'
import type { Actions } from './actions'
import { errorText, plural, tilde } from './format'
import { useSheetFocus } from './Sheet'
import type { Klauds } from './useKlauds'
import { useLoaded } from './useLoaded'

type AddProps = { actions: Actions; onClose: () => void; onAdded: (name: string) => void }

/** Asks for the name, adds the account, then copies the shared config and opens the sign-in. */
export function AddAccount({ actions, onClose, onAdded }: AddProps) {
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const [adding, setAdding] = useState(false)
  const input = useSheetFocus<HTMLInputElement>()

  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (adding) return
    const account = name.trim()
    setAdding(true)
    try {
      await Panel.AddAccount(account)
    } catch (e: unknown) {
      setError(errorText(e))
      setAdding(false)
      return
    }
    onClose()
    onAdded(account)
    actions.report(
      account,
      async () => {
        const report = await Panel.Sync(account)
        if (report.ok) await Panel.SignIn(account)
        return report
      },
      'Added',
    )
  }

  return (
    <form className="sheet" role="dialog" aria-label="Add an account" onSubmit={(event) => void submit(event)}>
      <h2>Add an account</h2>
      <label className="field">
        <span>Name</span>
        <input
          ref={input}
          type="text"
          value={name}
          onChange={(event) => {
            setName(event.target.value)
            setError('')
          }}
          autoCapitalize="off"
          autoComplete="off"
          autoCorrect="off"
          spellCheck={false}
          aria-invalid={error !== ''}
          aria-describedby="add-help"
        />
      </label>
      <p id="add-help" className={error ? 'unknown' : 'muted'} role={error ? 'alert' : undefined}>
        {error || 'Letters, digits, dots, dashes and underscores. Klauds copies the shared config into it, then opens a terminal to sign in.'}
      </p>
      <div className="sheet-buttons">
        <button type="button" onClick={onClose}>
          Cancel
        </button>
        <button type="submit" className="primary" disabled={adding || name.trim() === ''}>
          {adding ? 'Adding…' : 'Add'}
        </button>
      </div>
    </form>
  )
}

type RemoveProps = { account: Account; klauds: Klauds; onClose: () => void }

/** Shows what removing the account does, and asks which account gets its routes. */
export function RemoveAccount({ account, klauds, onClose }: RemoveProps) {
  const { snapshot, actions } = klauds
  const { name, isDefault } = account
  const home = snapshot?.overview?.home ?? ''
  const others = (snapshot?.overview?.accounts ?? []).filter((a) => a.name !== name)
  const [routeTo, setRouteTo] = useState(isDefault && others.length === 1 ? (others[0]?.name ?? '') : '')
  const cancel = useSheetFocus<HTMLButtonElement>()

  // The default account's routes need another account before there is something to preview.
  const ready = !isDefault || routeTo !== ''
  const { data, error } = useLoaded(
    async () => (ready ? { routeTo, removal: await Panel.PreviewRemove(name, routeTo) } : null),
    [name, routeTo, ready, snapshot],
  )
  const removal = ready && data?.routeTo === routeTo ? data.removal : null
  const pins = removal?.pins ?? []
  const open = removal?.openSessions ?? 0

  return (
    <div className="sheet" role="alertdialog" aria-label={`Remove ${name}?`}>
      <h2>Remove {name}?</h2>
      {(account.routes ?? []).length > 0 && (
        <label className="field">
          <span>Its routes go to</span>
          <select value={routeTo} onChange={(event) => setRouteTo(event.target.value)}>
            <option value="" disabled={isDefault}>
              {isDefault ? 'Choose an account' : 'The default account'}
            </option>
            {others.map((other) => (
              <option key={other.name}>{other.name}</option>
            ))}
          </select>
        </label>
      )}
      {error ? (
        <p className="unknown" role="alert">
          {error}
        </p>
      ) : removal ? (
        <pre>{removal.text}</pre>
      ) : (
        <p className="muted">{ready ? 'Checking what changes…' : `${name} is the default account: another one has to take its place.`}</p>
      )}
      {pins.length > 0 && (
        <div className="muted">
          Pinned to {name}, so claude will not start there until you unpin them in Folders or pin them to another account:
          <ul className="routes">
            {pins.map((dir) => (
              <li key={dir}>{tilde(dir, home)}</li>
            ))}
          </ul>
        </div>
      )}
      {open > 0 && (
        <p className="unknown" role="status">
          Close its {plural(open, 'open session')} first.
        </p>
      )}
      <div className="sheet-buttons">
        <button onClick={onClose} ref={cancel}>
          Cancel
        </button>
        <button
          className="primary danger"
          disabled={!removal || error !== '' || open > 0}
          onClick={() => {
            onClose()
            actions.report(name, () => Panel.RemoveAccount(name, routeTo))
          }}
        >
          Remove
        </button>
      </div>
    </div>
  )
}
