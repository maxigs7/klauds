# Multiplatform klauds (macOS, Windows, Linux) — plan

Status: phases 0–5 and 7 done, phase 6 in part (activity, not limits): the repo is Go only and releases ship the Go binary for macOS, Linux and Windows (from 0.3.0). Branch: `plan/multiplatform`. Baseline: klauds 0.2.1 (`main` at ec8bf26).

## Goal

Run klauds on Windows (and Linux for free) with the same model as today: one `CLAUDE_CONFIG_DIR` per account,
picked by folder. Replace the bash + `/usr/bin/python3` implementation with a single Go binary per platform,
keeping macOS behavior and the `klauds overview` JSON contract the menu bar app reads.

Non-goals for this plan: the Windows tray app (own plan, step 8), patching Claude Desktop.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Language | Go | Cross-compiles every OS from one runner, static binary, ms startup (the router runs on every `claude` launch). |
| Architecture | Flat, one package per domain under `internal/` | ~2.7k lines today; layers would add indirection without payoff. |
| DI | Manual constructor injection; small interfaces only at OS seams (FS links, credentials, processes) | Zero deps; tests inject fakes through constructors. |
| CLI | `spf13/cobra` for `klauds`; **no cobra on the router path** | The router must pass argv to `claude` verbatim, never parse flags. |
| Config | Keep the plain-text `accounts` / `routes` files and `KLAUDS_*` env vars; no Viper | Existing format, hand-edited, read by the app; Viper adds deps for nothing here. |
| Binaries | One `klauds` binary, dispatch on `argv[0]`: `klauds-route` / `claude` → router, else CLI | One artifact; on Windows the router names are hardlinks (copy fallback) of `klauds.exe`. |
| Release | GoReleaser (darwin universal, windows amd64/arm64, linux amd64/arm64) | Checksums, archives and GitHub release in one config. |

## Layout

```
cmd/klauds/main.go        argv[0] dispatch → route.Main() or cli.Execute(); nothing else
internal/
  cli/                    cobra tree, one file per command (list.go, which.go, sync.go, …)
  config/                 paths (KLAUDS_HOME, XDG, %APPDATA%), accounts + routes parsing, account dirs
  route/                  resolution (env > CLAUDE_CONFIG_DIR > marker > routes > *), launch
                          launch_unix.go (syscall.Exec), launch_windows.go (spawn + Job Object)
  pathutil/               canonicalization: case folding, separators, drive letters, UNC, ~
  fslink/                 dir/file links: link_unix.go (symlink), link_windows.go (junction / symlink / tracked copy)
  credential/             where a login lives: keychain_darwin.go, file_other.go (.credentials.json); read-only
  session/                reads Claude's `sessions/<pid>.json` per account + liveness, replaces `ps -E`
  account/                identity from .claude.json, add / move / pin
  sync/                   hub → accounts: links, CLAUDE.md import, settings merge, MCP via `claude mcp add-json`
  history/                share-history, import-history
  usage/                  record-usage, statusline, usage dashboard, overview JSON
  integration/            registry; shell (zsh, bash, pwsh, cmd shim), vscode family (per-OS settings paths)
  jsonc/                  comment-preserving JSONC edits (port of lib/integrations/jsonc.py)
  setup/                  wizard
  selfupdate/             `klauds update`
  version/                ldflags-injected version / commit / date
```

Tests sit next to the code (`foo.go` → `foo_test.go`), fixtures in `testdata/`.

## Platform differences to design for

| Area | macOS (today) | Windows |
|---|---|---|
| Router | bash `exec` | `klauds-route.exe`. Must be an `.exe`: VS Code's `claudeProcessWrapper` spawns without a shell and Node refuses `.cmd`/`.bat` (CVE-2024-27980). No `exec()`: spawn child, inherit stdio, forward exit code, ignore Ctrl+C in the parent (`signal.Notify` + drain; `signal.Ignore` is not enough, see S3), Job Object with kill-on-close. |
| `claude` in shells | function in `.zshrc` / `.bashrc` | **Primary:** shim dir `%LOCALAPPDATA%\Klauds\shims` with `claude.exe` (= router) first on user PATH; covers cmd, PowerShell, Git Bash and any program. **Optional:** `$PROFILE` function, Git Bash `.bashrc` block, cmd `doskey` via `HKCU\…\Command Processor\AutoRun`. Real-binary lookup skips self by canonical path + a recursion-guard env var. |
| Credentials | Keychain item keyed by dir hash | Windows Credential Manager, `<config dir>/.credentials.json` only as plaintext fallback (S1). Target name not known yet, so assume `move` cannot carry the login (log in again, as on macOS); `remove` relies on `claude auth logout`. Linux: plaintext file. |
| Links | `os.symlink` | Dirs: junctions (no privilege, absolute targets). Files: symlink if allowed (Developer Mode), else copy recorded in sync state and refreshed on every `sync` (no hardlinks: atomic saves break them, S4). |
| Open sessions | `ps -Eww` reads `CLAUDE_CONFIG_DIR` (overview count, and the safety gate of `move`, `share-history`, `remove`) | Read Claude's own `<config dir>/sessions/<pid>.json` on every OS; liveness via `OpenProcess` / `kill(pid,0)` + `procStart` check against pid reuse (S6). No router registry. A rename of the config dir **succeeds** on Windows while `claude` runs, so it is not a guard. |
| Paths in routes / markers | POSIX prefix match | Case-insensitive, `\` and `/`, drive roots, UNC; marker walk stops at the volume root. |
| Config home | `~/.config/klauds` | `%APPDATA%\klauds` (overridable by `KLAUDS_HOME`). Hub stays `%USERPROFILE%\.claude`, accounts `%USERPROFILE%\.klauds\<name>`. |
| Editor settings | `~/Library/Application Support/<Code…>/User` | `%APPDATA%\<Code…>\User`; Linux `~/.config/<Code…>/User`. |
| Install | `~/Library/Application Support/Klauds`, `~/.local/bin` | `%LOCALAPPDATA%\Klauds`, user PATH, `install.ps1` (`irm … \| iex`). |
| Status line | `~/.local/bin/klauds statusline` | Absolute path to `klauds.exe`; written by setup per OS. |

## Phases

Each phase ends with something mergeable; bash/Python keep working until step 7.

### 0. Spikes (answer before coding)

- **S1** Windows credential storage for a custom `CLAUDE_CONFIG_DIR` (file name, location, refresh behavior).
- **S2** VS Code on Windows: `claudeProcessWrapper` pointing at an `.exe`; what argv / env / cwd it gets.
- **S3** Ctrl+C, resize and exit-code behavior of `claude` under a Go parent with a Job Object (Windows Terminal, cmd, VS Code terminal).
- **S4** Symlink availability without Developer Mode; junction behavior with Claude Code's own file watchers.
- **S5** The OAuth usage endpoint Claude Code uses for `/usage`: path, headers, response shape, token scope (only needed for step 6).
- **S6** What a running `claude` leaves in its config dir (lock / pid files) that `move`, `share-history` and `remove` can check for open sessions without `ps`; and what `claude auth logout` deletes on each OS.

Output: a short findings section appended to this file; adjust the plan where an assumption fails.
**Done:** see [Phase 0 findings](#phase-0-findings); probes were in `spikes/phase0/` with CI `spike-phase0.yml` (removed in phase 7; see git history).

### 1. Scaffold

- `go.mod` (`github.com/maxigs7/klauds`), `cmd/klauds`, `internal/version`, Makefile, `.golangci.yml`, `.gitignore` additions.
- CI `test.yml`: matrix `ubuntu / macos / windows`, `go test -race -shuffle=on`, `go mod tidy && git diff --exit-code`, `fail-fast: false`, least-privilege `permissions`.
- CI `lint.yml` (golangci-lint) and `security.yml` (govulncheck, gosec).
- `.goreleaser.yml` in snapshot mode only; the existing `release.yml` is untouched.
- Add the `golang-how-to` always-load directive to the project's CLAUDE.md when the module is created.

Exit: empty binary builds and CI is green on three OSes.

### 2. Config + routing core + router

- `config`, `pathutil`, `route` resolution with table-driven tests (named subtests) covering Windows paths.
- **Parity tests:** fixtures of `accounts` / `routes` / markers run through `ca_resolve` (bash) and Go, outputs compared (macOS/Linux CI).
- Router launch per OS; integration tests behind `//go:build integration` with a stub `claude` that echoes argv, env and cwd.
- macOS opt-in: `make router` builds `build/klauds-route` and `build/claude`; put `build/` first on `PATH` in one
  shell to try it. No switch in the bash tree.

Exit: Go router routes correctly on all three OSes, with exit codes and signals verified (S3).

As built:
- Same contract, precedence, error texts and `route.log` line as `bin/klauds-route`; the config dir of a new account
  is created `0700` (bash: umask).
- Loop guard: refuse when the real binary is this executable, or when `KLAUDS_ROUTE_HOP` (the binary the previous
  router launched) is this executable. Replaces the spike's depth counter, which nested sessions would trip.
- `accounts` / `routes` fields may be double-quoted, for Windows paths with spaces; bash never wrote quotes.
- Windows looks only for `claude.exe` on `PATH` (no `.cmd`: it would need a shell).
- Intentional difference: a `/` route matches everything in Go; in bash it never matches (`"$dir/"` vs `//*`).
  Not covered by the parity fixtures.

### 3. Platform layer

`fslink`, `credential`, `session` liveness, per-OS paths. Interfaces live where they are consumed (`sync` declares the `Linker` it needs). Fakes for tests, `t.TempDir()` for real FS tests on each OS.

As built:
- `session`: reads `<config dir>/sessions/*.json`; a session is live when its pid runs and the process start time
  matches `procStart` (±2 s; `ps -o lstart` format in UTC). Start time from `sysctl kern.proc.pid` (macOS),
  `/proc/<pid>/stat` + `btime` (Linux), `GetProcessTimes` (Windows). An unknown `procStart` format falls back to
  the pid alone (Windows' format is a phase 0 residual). No `ps` subprocess.
- `credential`: `KeychainService` (`Claude Code-credentials` for the hub, else `-<sha256(dir)[:8]>`, checked
  against real items), `Lookup` asks `security find-generic-password` without `-w` (no secret read), then
  `.credentials.json`. Windows reports `unknown` until the Credential Manager target name is known.
- `fslink`: `LinkDir` = symlink on Unix, native junction on Windows (reparse point via `DeviceIoControl`, no
  `mklink` subprocess); `LinkFile` = symlink, or an atomic copy on Windows when symlinks are not allowed;
  `Remove` refuses anything that is not a link.
- `config`: `Paths.Hub()` and `Paths.ConfigDir(account)` (hub for a `default` account).

### 4. Port commands (strangler)

`bin/klauds` (bash) dispatches already-ported commands to the Go binary, so each port is a small PR and can be rolled back.

Order, simple → risky:

1. `version`, `list`, `which`, `run`, `login` / `logout` / `status`, `add`, `pin`, `default` (show / set the `*` route; port `set_default_route` from `klauds_setup.py`)
2. `record-usage`, `statusline`, `usage`, `overview`: **golden-file test of the `overview` JSON** against the Python output on the same state fixtures (the Swift app depends on it)
3. `integrations`, `integrate`, `doctor`: port `jsonc` with its round-trip tests; add `pwsh`, the Windows shim and Windows editor paths
4. `sync`, `init-shared`: settings merge semantics (dicts recurse, lists union, scalars overwrite) under table tests; backups before every write
5. `share-history`, `import-history`, `move`, `remove` (routes rewrite / `--route-to`, history merge into the hub, `auth logout`, dir and state to `backups/`; all behind the open-session gate)
6. `setup` (`update` moved to phase 5: it installs release archives, which phase 5 defines)

As built (group 1):
- `bin/klauds` hands the group 1 commands to `$KLAUDS_GO_BIN` when it is set and executable; unset keeps bash.
  Phase 5 sets it in the installed wrapper.
- `cli.App` carries getenv / environ / getwd / exec, so commands run against fixtures; `route` exports
  `AccountEnv`, `FindClaude` and `Exec` (the router's exec / Job Object launch) for `run` and the auth commands.
- `account.Display` reads `oauthAccount` from `.claude.json` (`~/.claude.json` for a `default` account), same
  strings as the Python one-liner. `config` gains `AddAccount`, `DefaultRoute`, `SetDefaultRoute` (atomic rewrite,
  header on a new file) and `ValidateName` (bash accepted any name; Go refuses whitespace, `#`, `*`, separators).
- `internal/cli/parity_test.go` (not Windows) runs bash and Go on twin fixtures: stdout, `klauds: ` error line, exit
  code and written files must match. `version` prints the bare version like bash (`--long` adds commit, date,
  platform); a `make build` binary says `<VERSION>-dev`.
- Difference kept: like bash, the real claude lookup skips only the klauds binary itself. A `claude` shim that is a
  copy (not a link) of klauds would re-route `klauds run` by cwd; phase 5 installs links or sets `KLAUDS_REAL_BIN`.

As built (group 2):
- `internal/usage`: `Record` (record-usage), `StatusLine` (the default line), `Builder.Build` (overview) and
  `Render` (the `usage` dashboard). JSON numbers keep Python's int / float split (`Num`, `repr` formatting), so
  `overview` is byte-identical to `klauds_overview.py` apart from `generated_at`; the Swift app reads it unchanged.
- `internal/cli/usage_parity_test.go` (not Windows) compares `overview`, `usage` (plain, `--details`, `--json`,
  filtered, unknown accounts), `record-usage` and `statusline` with bash / Python / jq on the same records,
  including the 30-day cleanup. On the real config, `overview` and `usage` matched too.
- Open sessions come from `session.Lister` (sessions/<pid>.json + start time) instead of `ps -E`; a `default`
  account still reports `null`, as before.
- No jq: `record-usage` and the default status line parse JSON in Go, so they work on Windows. `statusline`
  records in-process (bash forked `klauds record-usage`). The default line also splits Windows paths on `\`.

As built (group 3):
- `internal/jsonc` ports `jsonc.py`; its parity test runs 216 parse / set / remove cases through both and a
  round-trip test re-parses every edit. `internal/pyjson` holds the Python-compatible output (float `repr`,
  `json.dumps` escaping, `repr()` of values) that `usage` and `integration` share.
- `internal/integration`: same states, texts and backups (`backups/<stamp>/integrations/<host>/`) as the Python
  helpers. bin/klauds still computes the router and passes `CA_ROUTER`, `CA_ROUTER_ON_PATH`, `CA_CLAUDE_BIN`;
  without them Go uses the `klauds-route` next to its binary (on PATH when the same file is there).
- `internal/cli/integrations_parity_test.go` (not Windows) runs every step through bin/klauds twice, kept in
  Python and dispatched to a built Go binary, and compares output, exit codes and the edited `.zshrc`,
  `.bashrc` and `settings.json` (VS Code steps on macOS, where the Python paths apply). Only parse-error texts
  differ (each JSON library words its own).
- New hosts: `pwsh` (PowerShell 7 `$PROFILE`, also on macOS / Linux), and on Windows `powershell` (5.1),
  Git Bash through `bash` (`~/.bashrc`, router path with forward slashes, quoted when needed) and `shim`:
  `%LOCALAPPDATA%\Klauds\shims\claude.exe` as a hardlink of `klauds-route.exe` (no copy: the router skips
  itself by file identity), that folder first on the user PATH (`HKCU\Environment`, `WM_SETTINGCHANGE`); doctor
  reports a machine-PATH `claude` that still wins. Profiles written with CRLF keep CRLF.
- VS Code family paths per OS: Application Support + `/Applications` (macOS), `%APPDATA%` +
  `%LOCALAPPDATA%\Programs` (Windows), `$XDG_CONFIG_HOME` + launcher on PATH (Linux).
- Not done: cmd `doskey` AutoRun (the shim covers cmd). The shim and Windows profiles are unit-tested with a fake
  PATH store; a real Windows run of `klauds integrate shim` is still to do.

As built (group 4):
- `internal/hubsync` ports `sync` and `init-shared` from `claude_sync.py`: links to the hub's skills, agents,
  commands and output styles, the CLAUDE.md import (and dropping imports the hub already makes), `ide/` and a
  fresh account's history pointed at the hub, settings merged with the state in `state/<account>.json`, MCP servers
  through `claude mcp`. Same messages, backups (`backups/<stamp>/<account>/`) and state files.
- `internal/ojson` keeps JSON key order and Python's equality (`1 == 1.0 == true`, objects unordered), so a
  rewritten `settings.json` is byte-identical to the Python one. `MergeInto`, `Subtract`, `RemoveFrom` and
  `Common` have table tests and a parity test that runs 324 cases through the Python functions.
- `internal/cli/sync_parity_test.go` (not Windows) runs 14 steps (dry run, one account, all, again, after
  unsharing, `init-shared` with and without `--force`, argparse errors) through bin/klauds kept in Python and
  dispatched to Go, with and without a `default` account, and compares output, exit codes, every file and link,
  the `claude mcp` calls and the backups. On the real config both dry runs match.
- Windows: directories link as junctions; a hub file links as a symlink where allowed, else as a copy that later
  syncs refresh and remove like a link (state keeps it as managed). The CLAUDE.md import stays
  `@~/.claude/CLAUDE.md`. `internal/hubsync` tests run on every OS without Python.
- Differences kept small: argparse `-h` prints cobra's help; `settings.json` and the state files keep their mode
  (Python rewrote them 0644) and new ones are 0600.

As built (group 5):
- `internal/hubsync` gains `ShareHistory`, `ImportHistory`, `Move` (and the default account's detach from the
  hub) and `Remove`: same messages, refusals, backups and file edits as `claude_sync.py`. bin/klauds hands all
  six `claude_sync.py` commands to Go; `lib/claude_sync.py` is no longer reached when `KLAUDS_GO_BIN` is set.
- Open-session gate: `move`, `share-history` and `remove` refuse while `session.Lister` sees live sessions in the
  account's `sessions/<pid>.json` (a dry run notes them); `import-history` only notes them. This replaces `ps -E`,
  so it also sees sessions started without the router, but on Windows it depends on residual 1.
- Path rewrites keep Python's rule (old dir followed by `/`, `"`, `\` or the end) and, for Windows paths, also rewrite
  the JSON-escaped (`C:\\Users`) and forward-slash (`C:/Users`) spellings. `remove` signs out through `claude auth logout`, as before.
- Login hints: macOS keeps the Keychain lines (item name checked against Python). Linux and Windows say to check
  `klauds status` after `move` (the login file moves with the dir on Linux; Windows is residual 2) and to sign in
  after detaching the default account; `remove` prints no Keychain line there.
- `internal/cli/lifecycle_parity_test.go` (not Windows) runs 29 steps in three scenarios (history, move, remove:
  refusals, dry runs, conflicts, links, signed-in logout, `--route-to`, the default account) through bin/klauds kept
  in Python and dispatched to Go, and compares output, exit codes, every file and link, the claude calls and the
  backups. `internal/hubsync` tests the same paths on every OS without Python. On the real config the dry runs of
  all four commands match.

As built (group 6):
- `internal/setup` ports `klauds_setup.py`: the same eight steps, prompts, defaults and notes. Hosts come from
  `integration.All`, and the steps that call klauds (`move`, `init-shared`, `sync`, `login`, `doctor`) run
  `$KLAUDS_BIN` (bin/klauds while it dispatches), else the Go binary itself. bin/klauds now hands `setup` to Go too.
- Same refusals: argparse's usage errors (exit 2) and "run it in a terminal (or with --yes)" without a terminal
  (exit 1). End of input or Ctrl+C prints the resume note and exits 130. The `~/.local/bin` PATH note is skipped
  on Windows; `install.ps1` adds PATH there (phase 5).
- `internal/cli/setup_parity_test.go` (not Windows) runs argument errors, the terminal check and two `--yes` runs
  on a fresh and an existing config through bin/klauds kept in Python and dispatched to Go, and compares output,
  exit codes, every file and link, and the backups. Python only answers questions in a terminal, so
  `internal/setup` tests the interactive answers (new accounts, routes, moving the `~/.claude` login, sign-in, end
  of input) on every OS, and checks `shlex.split` and the name suggestion against Python's results.
- `update` stays in bash until phase 5, which rewrites it against the GoReleaser archives and `SHA256SUMS`.

Cobra rules: `RunE` only, `SilenceUsage` + `SilenceErrors`, `Args` validators, all output through `cmd.OutOrStdout()` / `ErrOrStderr()`, fresh command tree per test, `--json` where it exists today. Exit codes: 0 / 1 / 2 (usage); the router forwards the child's code untouched.

### 5. Distribution

- GoReleaser publishes `klauds_<os>_<arch>` archives + `SHA256SUMS`; `klauds-install.sh` picks the darwin/linux archive, new `install.ps1` the Windows zip (verifies checksum, installs to `%LOCALAPPDATA%\Klauds`, creates router hardlinks and shims, adds PATH, runs `klauds setup`).
- `menubar/package.sh` embeds the darwin universal Go binary instead of the bash/Python tree; `KlaudsCLI.swift` keeps `~/.local/bin/klauds`.
- `release.yml`: GoReleaser job (ubuntu) + existing macOS job for the DMG.
- `klauds update` (moved from phase 4): reads the latest release, compares versions, downloads the archive for this
  OS / arch, checks it against `SHA256SUMS` and replaces the binary in place (Windows: rename the running exe aside
  first). The Klauds.app update stays macOS-only. `--check` only reports.
- macOS no longer needs the Command Line Tools.

As built (phase 5):
- Releases are Go only (`VERSION` 0.3.0): `klauds_darwin_all.tar.gz` (universal), `klauds_linux_{amd64,arm64}.tar.gz`,
  `klauds_windows_{amd64,arm64}.zip` (binary, README, LICENSE, VERSION), `Klauds.dmg`, `klauds-install.sh`,
  `install.ps1` and one `SHA256SUMS`. Names carry no version, so `releases/latest/download/<name>` keeps working.
- One macOS job builds it all (`scripts/release.sh`: GoReleaser cross-compiles, Xcode builds the app), instead
  of an extra ubuntu job, so a single `SHA256SUMS` covers the DMG too. Without a tag it is a GoReleaser snapshot.
- Install layout, the same on every OS: `<install dir>/bin/klauds` plus `klauds-route` (a symlink; a hardlink on
  Windows), with README, LICENSE and VERSION next to `bin/`. The macOS install dir stays
  `~/Library/Application Support/Klauds/klauds`, so links and hosts wired by 0.2.x keep their paths, and an old app
  reads the new VERSION and leaves the newer install alone. Linux: `${XDG_DATA_HOME:-~/.local/share}/klauds`.
  `~/.local/bin/{klauds,klauds-route}` link to it. Accounts and routes are no longer seeded: `klauds setup` writes
  them, and a missing accounts file now says "run `klauds setup`".
- `install.ps1` (Windows PowerShell 5.1 and 7): `%LOCALAPPDATA%\Klauds\bin`, renames a running exe aside
  (`*.old`, removed on the next run), relinks the `claude.exe` shim if there is one, adds `bin` to the user PATH as
  REG_EXPAND_SZ and broadcasts the change (`KLAUDS_NO_PATH=1` skips it), errors with `throw` so `irm | iex` keeps
  the shell open.
- `klauds update` (`internal/selfupdate`): same checks and lines as the bash one (only a release install updates;
  Klauds.app in `~/Applications`, `/Applications` or `KLAUDS_APP` on macOS), then it downloads the release's
  installer, checks it against `SHA256SUMS` and runs it with `KLAUDS_NO_SETUP=1` for the install folder, instead of
  replacing the binary itself: one install path for first install, update and the app. 0.2.x's bash `update` and
  app updater run the new `klauds-install.sh` the same way, which moves them to the Go binary.
- Klauds.app embeds the universal binary (signed with the app's identity, hardened runtime for notarization) in
  `Resources/klauds` and links `~/.local/bin` itself; it no longer runs `install.sh`.
- Tests: `internal/selfupdate` (fake GitHub API: versions, app, refusals, tampered checksum) on every OS;
  `cmd/klauds/install_integration_test.go` builds a local release, installs it twice with this OS's installer and
  has the installed binary update itself (on Windows while `klauds.exe` runs). A full snapshot release installed
  into a scratch home on macOS gave the universal binary, the links and the app.

### 6. Usage without a terminal session (optional)

- Account-level limits from the OAuth usage endpoint (S5), so Desktop / web usage shows without a status line. Read-only: use the access token only while valid, **never refresh it** (rotating the refresh token would sign Claude Code out), never log it; mark the account stale otherwise. Status line records stay as fallback.
- Activity from `projects/*.jsonl` (`message.usage`), read incrementally with stored offsets, to cover Desktop's Code tab.

As built (activity; limits not started):

- `internal/usage/transcripts.go`: `klauds overview` reads every distinct `projects/` (the hub's and any account's
  that is not a link to it): `<project>/<session>.jsonl` and `<project>/<session>/subagents/*.jsonl`. Offsets, per-file
  totals and the last message id live in `state/usage/transcripts.json` (versioned: a bump reads everything again); only complete lines are read, a shorter file
  is read again, files untouched for 30 days are dropped. First run over ~1 GB of transcripts: ~2.5 s; then ~20 ms.
- Tokens: input = `input_tokens + cache_creation_input_tokens` (cache reads left out: they are re-reads of the same
  context), output = `output_tokens`; a message's usage repeats on each of its lines, so consecutive lines with the same
  `message.id` count once. These are the token counts of every session, status line ones included (the status line's
  were a snapshot of the context window, not a total).
- Owner of a session: the account signed in (`oauthAccount.accountUuid`) as the `accountUuid` of the transcript's last
  `session-owner` line, `history.jsonl` deciding between accounts that share a login; else the name the `owners` file
  gives that `accountUuid`; else the account whose `history.jsonl` has its `sessionId`. Claude Desktop's transcripts
  have no `session-owner`: their `accountUuid` is the folder of Desktop's own session list,
  `<Desktop data dir>/claude-code-sessions/<accountUuid>/<organizationUuid>/local_*.json` (`cliSessionId`,
  `priorCliSessionIds`). Switching accounts in Desktop can copy those records, so of several the one with the latest
  `lastActivityAt` counts, then the oldest file. Any other transcript without an owner, or Desktop's when there is no
  list, goes to the hub's owner: a `default` account if there is one, else the account signed in as the same
  `accountUuid` as `~/.claude.json`. No match: not shown.
- `owners` (config home) names logins without an account: `klauds owners`, the setup's "Past logins" step and
  `klauds remove` write it. A name that is not an account's is listed under `retired` in the overview (left out when
  there is none). The tray app does not show it. Desktop's list was only checked on macOS. The transcripts' own `account` field is a hash of
  something else (matches none of the uuid, email or org uuid), so it is not used.
- A session with a status line record keeps it (cost, lines, limits, model) and takes only the tokens; any other
  becomes a record with `"source": "transcript"`, tokens, cwd and model, and no cost. JSON shape unchanged.

### 7. Cutover

Remove `bin/*` bash, `lib/*.py`, `lib/common.sh`, `install.sh` (replaced by `klauds install --dev` or a Makefile target); update README (per-OS install, hosts, limits).

As built:

- Removed `bin/`, `lib/`, `install.sh`, `spikes/` and `spike-phase0.yml`, and with them every parity test (the
  `*parity*_test.go` files in `internal/cli` and `internal/route`, and the Python checks in `jsonc` and `hubsync`).
  Accepted cost: `internal/cli` coverage went from 43% to 29%; the domain packages keep their own tests.
- The env hooks only `bin/klauds` set are gone: `CA_ROUTER`, `CA_ROUTER_ON_PATH`, `CA_CLAUDE_BIN`, `KLAUDS_BIN`.
  The router is the `klauds-route` next to the binary, claude is found as the router finds it, setup runs itself.
- `make install` builds the router names and links `klauds` / `klauds-route` into `BIN_DIR` (`~/.local/bin`).
- README: development is Go only; adding a host is an `integration.Host`.

### 8. Windows tray app

Separate plan: [app.md](app.md), one tray app for macOS, Windows and Linux with Go + Wails v3. Reuses the bot
logo (`docs/klauds.svg`) and the usage-filled tray icon idea from the macOS app.

## Phase 0 findings

Baseline: Claude Code 2.1.346, VS Code extension 2.1.345, GitHub Actions `windows-latest` / `ubuntu-latest` /
`macos-latest` (run 48900054912: all probes ok). Static details were in `spikes/phase0/static/FINDINGS.md` (removed in phase 7; see git history).

| Spike | Verdict | Evidence | Plan change |
|---|---|---|---|
| S1 credentials | **Changed** | Binary has `windows-credman-with-plaintext-fallback`; unsigned `auth status` writes nothing to Credential Manager; `auth status` honors `CLAUDE_CONFIG_DIR`. | `credential/` reads Credential Manager, then `.credentials.json`. Credentials table row updated. |
| S2 VS Code wrapper | **Confirmed** | `.exe` router gets argv (spaces, quotes, `\`), cwd, env and exit code; `.cmd` wrapper → `EINVAL`; killing the router kills `claude` (Job Object). | Job Object is mandatory. |
| S3 process semantics | **Confirmed, one fix** | Exit codes 0/1/42, crash, stdin pipe, PATH shim, recursion guard pass in Git Bash, pwsh and cmd. Ctrl+Break: `claude` gets it and exits 130; the router died with `STATUS_CONTROL_C_EXIT` under `signal.Ignore`, and forwards 130 with `signal.Notify` + drain. | Router uses `signal.Notify`. |
| S4 links | **Confirmed** | Junctions work unelevated; Node and Bun read and watch through them. Hardlinks see in-place writes, not atomic saves (all OSes). Symlinks worked, but the runner has Developer Mode on. | Files: symlink if allowed, else **copy** (hardlink dropped: editors save atomically). |
| S5 usage endpoint | **Confirmed, undocumented** | `GET /api/oauth/usage`, `five_hour` / `seven_day` / `utilization` / `resets_at`; Claude refreshes on 401. | klauds never refreshes; 401 = stale. |
| S6 sessions | **Replaced** | macOS: `sessions/<pid>.json` (pid, `procStart`, kind, entrypoint, status), removed on exit. Windows unsigned: only `sessions/<pid>.<hash>.key`, left behind after a forced kill. Renaming the config dir while `claude` runs succeeds on Windows. | Router registry dropped; `session/` reads Claude's files. Rename-first guard dropped. |

Residuals (need a real Windows user, signed in):

1. `sessions/<pid>.json` on Windows once signed in: written at all, `procStart` / `pidDomain` format.
2. Credential Manager target name, and whether it embeds a hash of `CLAUDE_CONFIG_DIR` (decides whether `move` carries the login).
3. What `claude auth logout` deletes on Windows.
4. One VS Code session through the router; console resize and TUI under the router in Windows Terminal.
5. Symlinks for a normal user without Developer Mode (expected to fail → copy path).
6. A real `/api/oauth/usage` response, run by the user (not Claude).

## Security notes

- Trust boundary is the local user; inputs are local config files, markers in project folders and editor settings.
  A `.klauds-account` in a cloned repo can pick an account: keep it to account names registered in `accounts`.
- Spawn with `exec.Command(path, args...)`, never via a shell; `statusline -- <cmd>` keeps passing argv.
- Tokens: read-only, in memory, never logged or written to `route.log` / state files.
- State and backup files `0600` / user-only ACL on Windows; backups before every rewrite (as today).
- `govulncheck` + `gosec` in CI; `-race` on every test run.

## Open questions

1. Windows ARM64 in the first release, or amd64 only?
2. Shim on PATH as the Windows default, or opt-in with shell functions as default?
3. Linux as a supported target from step 5, or "builds, untested"?
4. Keep the `default` account dir (account = `~/.claude`, `CLAUDE_CONFIG_DIR` unset) identical on Windows? (Not the
   `klauds default` command, which only edits the `*` route and ports as is.)
