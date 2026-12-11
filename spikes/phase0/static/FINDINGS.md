# Phase 0 — static analysis findings (macOS, read-only)

Sources: Claude Code 2.1.346 (`~/.local/share/claude/versions/2.1.346`, Bun-compiled, mostly bytecode: only string
tables are readable) and the VS Code extension 2.1.345 (`extension.js`, readable JS). Extracted with `extract.py`.

## S1 — credential storage

Evidence (string table of the binary):

- Storage backends: `keychain`, `windows-credman`, `plaintext`, and the composites
  `keychain-with-plaintext-fallback`, `windows-credman-with-plaintext-fallback`.
- Sign-in error text: "your credentials could not be saved to … Windows Credential Manager or the credentials file".
- Telemetry/state keys: `tengu_windows_credman`, `tooLongForWindows`, `plaintext_fallback_used`,
  `plaintext_fallback_primary_not_cleared`, `Warning: Storing credentials in plaintext.`
- Files next to the credentials: `.credentials.json`, `.credentials.json.sealed`, `.storage-write.lock`,
  `.oauth_refresh.lock.owner`; macOS-only: `keychain_sealing_paused`, `wasSealed`, `-overflow-` items.
- PowerShell / Win32 names in a command-safety list (`CredWrite`, `CredDelete`, `CredEnumerate`, `ProtectedData.Unprotect`)
  are about blocking shell access to secrets, not Claude's own storage.

Verdict: **assumption changed.** On Windows the primary store is **Windows Credential Manager**, with
`<config dir>/.credentials.json` only as a plaintext fallback (e.g. blob too long, Credential Manager unavailable).
The target name format (and whether it embeds a hash of `CLAUDE_CONFIG_DIR` like the macOS item
`Claude Code-credentials-<sha256(dir)[0:8]>`) is not readable statically → runner check (`cmdkey /list` diff).
What `.sealed` is (macOS keychain sealing vs. a file format) stays open; it only matters for the plaintext path.

Impact on the plan:
- `credential/`: Windows reads Credential Manager (`CredReadW`/`CredEnumerateW` via `golang.org/x/sys/windows` +
  advapi32), then falls back to `.credentials.json`. Linux: likely plaintext file only (no `libsecret` string found).
- `move` on Windows probably cannot carry the login if the target is keyed by dir (same as macOS): log in again.
- `remove`: `claude auth logout` stays the way to delete it; the cleanup hint becomes `cmdkey /delete:<target>`.

## S2 — VS Code `claudeProcessWrapper`

Evidence (`extension.js`):

- `mg()`: with `claudeCode.claudeProcessWrapper` set, the launch is
  `{pathToClaudeCodeExecutable: <wrapper>, executableArgs: [<bundled claude>], viaProcessWrapper: true}`;
  `Ji()` turns it into `command = <wrapper>`, `args = [<bundled claude>, ...launchArgs, ...args]`.
  → klauds' contract (`$1` = real binary when it is named `claude*`) holds.
- The setting is read from **global (user) settings only** (`s5t` set → `inspect().globalValue ?? defaultValue`),
  so workspace settings can't set it: matches what `klauds integrate vscode` writes.
- Main session spawn (`spawnLocalProcess`): `spawn(command, args, {cwd, env, stdio: ["pipe","pipe","pipe"], windowsHide: true})`,
  **no `shell`** → a `.cmd`/`.bat` wrapper fails on current Node (CVE-2024-27980) → the router must be an `.exe`.
  Other helper spawns (`auth status --json`, `auth login`, `design-login`) also go through `Ji()` with `shell: false`.
- stdio are pipes, not a console: on Windows the extension stops a session with `child.kill()` = `TerminateProcess`
  on the **router**; nothing reaches `claude` unless the router's Job Object (`KILL_ON_JOB_CLOSE`) takes it down.
- Workspace-trust is read **without** the wrapper ("Reading trust … without the process wrapper", `RWe`), running the
  bundled binary with the extension's env; the ripgrep-over-transcripts helper is skipped when a wrapper is set.
  Neither routes by account; both read the hub (`~/.claude`) — consistent with today's macOS behavior.

Verdict: **confirmed**, plus a requirement made explicit: Job Object kill-on-close is mandatory, not optional.
Residual: one manual VS Code session on real Windows.

## S5 — OAuth usage endpoint

Evidence (string table of the binary):

- `GET https://api.anthropic.com/api/oauth/usage` with query variants (`?skip_spend=1`, `?at_wall=1&skip_spend=1`,
  `?cedar_ember=1&skip_spend=1`, `?kind_fountain=1`); OAuth beta marker `oauth-2025-04-20` sits next to the OAuth
  URLs (token endpoint `https://platform.claude.com/v1/oauth/token`).
- Response vocabulary: `five_hour`, `seven_day`, `seven_day_opus`, `seven_day_sonnet`, `seven_day_overage_included`,
  `utilization`, `utilization_precise`, `resets_at`, `weekly_resets_at`, plus overage / spend-cap fields.
- "401 during another read's token refresh; re-sending with the refreshed bearer": Claude refreshes on 401 and retries.
- The same windows also arrive as API response headers (`anthropic-ratelimit-unified-5h-utilization`, `-5h-reset`,
  `-7d-reset`, grace variants), which is what the status line's `rate_limits` reflects.

Verdict: **confirmed, undocumented.** klauds may read it with the account's current access token and must treat a 401
as "stale" (never call the token endpoint: rotating the refresh token would sign Claude Code out). Response shape still
to be checked once against a real answer (user-run command, not Claude). Phase 6 stays optional.

## S6 — open-session signal, logout

Evidence (this Mac, read-only listing; no `.key` file opened):

- Every running Claude Code process keeps `<config dir>/sessions/<pid>.json` (seen in `~/.claude` and in
  `~/.klauds/<account>/`), with `pid`, `procStart` (process start time, `ps -o lstart` format, UTC), `pidDomain`
  (`darwin`), `sessionId`, `cwd`, `kind` (`interactive` / `bg`), `entrypoint` (`cli`, `claude-desktop`), `status`
  (`idle` / `busy` / `waiting`), `version`. All files found belonged to live pids: Claude removes them on exit.
  Next to them: `<pid>.<hash>.key` (secret, not read) and `ide/<port>.lock` from editors.
- `.oauth_refresh.lock.owner` and `.storage-write.lock` are short-lived write locks, not a session signal.

Verdict: **assumption replaced, simpler.** Open sessions per account = `sessions/*.json` whose pid is alive and whose
start time matches `procStart`. It covers sessions started without the router, Desktop sessions and the `default`
account (which `ps -E` couldn't see), and needs no router-written registry. Windows: confirm the file is written there
too and the `procStart` format (runner, S6 driver). Logout: `claude auth logout` deletes the store entry (Keychain /
Credential Manager / file); the runner can't sign in, so what it deletes on Windows stays a residual.

Impact on the plan: drop `session/` registry writes from the router; `session/` becomes a reader of Claude's own files
(also usable now on macOS for `overview` and for the gate of `move` / `share-history` / `remove`).
