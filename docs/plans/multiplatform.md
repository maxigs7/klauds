# Multiplatform klauds (macOS, Windows, Linux) — plan

Status: draft, nothing implemented. Branch: `plan/multiplatform`. Baseline: klauds 0.2.1 (`main` at ec8bf26).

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
  fslink/                 dir/file links: link_unix.go (symlink), link_windows.go (junction / symlink / hardlink / tracked copy)
  credential/             where a login lives: keychain_darwin.go, file_other.go (.credentials.json); read-only
  session/                registry of routed sessions (pid → account) + liveness, replaces `ps -E`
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
| Router | bash `exec` | `klauds-route.exe`. Must be an `.exe`: VS Code's `claudeProcessWrapper` spawns without a shell and Node refuses `.cmd`/`.bat` (CVE-2024-27980). No `exec()`: spawn child, inherit stdio, forward exit code, ignore Ctrl+C in the parent, Job Object with kill-on-close. |
| `claude` in shells | function in `.zshrc` / `.bashrc` | **Primary:** shim dir `%LOCALAPPDATA%\Klauds\shims` with `claude.exe` (= router) first on user PATH; covers cmd, PowerShell, Git Bash and any program. **Optional:** `$PROFILE` function, Git Bash `.bashrc` block, cmd `doskey` via `HKCU\…\Command Processor\AutoRun`. Real-binary lookup skips self by canonical path + a recursion-guard env var. |
| Credentials | Keychain item keyed by dir hash | Believed to be `<config dir>/.credentials.json`, possibly `.credentials.json.sealed` (verify, spike S1). `move` can carry the login; `remove` relies on `claude auth logout` deleting it; no Keychain cleanup hints on Windows/Linux. |
| Links | `os.symlink` | Dirs: junctions (no privilege, absolute targets). Files: symlink if allowed (Developer Mode), else hardlink, else copy recorded in sync state and refreshed on every `sync`. |
| Open sessions | `ps -Eww` reads `CLAUDE_CONFIG_DIR` (overview count, and the safety gate of `move`, `share-history`, `remove`) | Router writes `state/sessions/<pid>.json`; liveness via `OpenProcess` / `kill(pid,0)` + start-time check against pid reuse. Same code on every OS, but it only sees routed sessions: the gate also needs a signal Claude itself leaves in the config dir (lock files, spike S6). On Windows, moves use a same-volume rename first so an open handle fails the whole move instead of leaving it half done. |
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
- Session registry written by the router.
- macOS opt-in: `KLAUDS_ROUTER=go` or a manual relink to try the Go router.

Exit: Go router routes correctly on all three OSes, with exit codes and signals verified (S3).

### 3. Platform layer

`fslink`, `credential`, `session` liveness, per-OS paths. Interfaces live where they are consumed (`sync` declares the `Linker` it needs). Fakes for tests, `t.TempDir()` for real FS tests on each OS.

### 4. Port commands (strangler)

`bin/klauds` (bash) dispatches already-ported commands to the Go binary, so each port is a small PR and can be rolled back.

Order, simple → risky:

1. `version`, `list`, `which`, `run`, `login` / `logout` / `status`, `add`, `pin`, `default` (show / set the `*` route; port `set_default_route` from `klauds_setup.py`)
2. `record-usage`, `statusline`, `usage`, `overview`: **golden-file test of the `overview` JSON** against the Python output on the same state fixtures (the Swift app depends on it)
3. `integrations`, `integrate`, `doctor`: port `jsonc` with its round-trip tests; add `pwsh`, the Windows shim and Windows editor paths
4. `sync`, `init-shared`: settings merge semantics (dicts recurse, lists union, scalars overwrite) under table tests; backups before every write
5. `share-history`, `import-history`, `move`, `remove` (routes rewrite / `--route-to`, history merge into the hub, `auth logout`, dir and state to `backups/`; all behind the open-session gate)
6. `setup`, `update`

Cobra rules: `RunE` only, `SilenceUsage` + `SilenceErrors`, `Args` validators, all output through `cmd.OutOrStdout()` / `ErrOrStderr()`, fresh command tree per test, `--json` where it exists today. Exit codes: 0 / 1 / 2 (usage); the router forwards the child's code untouched.

### 5. Distribution

- GoReleaser publishes `klauds_<os>_<arch>` archives + `SHA256SUMS`; `klauds-install.sh` picks the darwin/linux archive, new `install.ps1` the Windows zip (verifies checksum, installs to `%LOCALAPPDATA%\Klauds`, creates router hardlinks and shims, adds PATH, runs `klauds setup`).
- `menubar/package.sh` embeds the darwin universal Go binary instead of the bash/Python tree; `KlaudsCLI.swift` keeps `~/.local/bin/klauds`.
- `release.yml`: GoReleaser job (ubuntu) + existing macOS job for the DMG.
- macOS no longer needs the Command Line Tools.

### 6. Usage without a terminal session (optional)

- Account-level limits from the OAuth usage endpoint (S5), so Desktop / web usage shows without a status line. Read-only: use the access token only while valid, **never refresh it** (rotating the refresh token would sign Claude Code out), never log it; mark the account stale otherwise. Status line records stay as fallback.
- Activity from `projects/*.jsonl` (`message.usage`), read incrementally with stored offsets, to cover Desktop's Code tab.

### 7. Cutover

Remove `bin/*` bash, `lib/*.py`, `lib/common.sh`, `install.sh` (replaced by `klauds install --dev` or a Makefile target); update README (per-OS install, hosts, limits).

### 8. Windows tray app

Separate plan. Reads `klauds overview` like the Swift app; candidates: Go + systray, Wails, or .NET. Reuses the bot
logo (`menubar/icon/klauds.svg`) and the usage-filled tray icon idea from the macOS app.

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
