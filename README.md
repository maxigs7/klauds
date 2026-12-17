<p align="center">
  <img src="docs/klauds.svg" width="160" alt="klauds logo: a bot in front of two others">
</p>

<h1 align="center">klauds</h1>

<p align="center">Run several Claude accounts side by side on macOS, Windows and Linux, picked automatically by project folder.</p>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/menubar-dark.png">
    <img src="docs/menubar-light.png" width="360" alt="Menu bar icon: a bot head that fills up as the busiest account's usage grows">
  </picture>
  <br>
  <sub>The menu bar icon fills up with the busiest account's usage.</sub>
</p>

## How it works

Claude Code keeps everything account-specific under `CLAUDE_CONFIG_DIR`:

| Item | Default (`CLAUDE_CONFIG_DIR` unset) | Custom dir `D` |
|---|---|---|
| Credentials (Keychain) | `Claude Code-credentials` | `Claude Code-credentials-<sha256(D)[0:8]>` |
| Account state / MCP | `~/.claude.json` | `D/.claude.json` |
| Settings, history, projects | `~/.claude/` | `D/` |

Different dirs never share a token or a lock, so sessions of different accounts run in parallel.
The "one session at a time" limit only applies to processes sharing the same dir.

`klauds-route` sets `CLAUDE_CONFIG_DIR` from the working directory, then `exec`s the real binary.
Every host that launches `claude` (a shell, an editor) goes through it; see [Hosts](#hosts).

## Layout

```
~/.claude/                     hub: shared skills, agents, CLAUDE.md, history (projects/, file-history/), ide/
                               + the config Claude Desktop and the VS Code panel read
~/.klauds/<account>/           one per account: login, .claude.json (MCP, project state),
                               org policy caches, synced/ skills, plugins, settings overrides
~/.config/klauds/              accounts, routes, owners, settings.shared.json, state/, backups/
```

`default` is still accepted as an account dir (= `~/.claude` with `CLAUDE_CONFIG_DIR` unset).

Resolution order:

1. `KLAUDS_ACCOUNT=<name>` in the environment
2. `CLAUDE_CONFIG_DIR` already set → passed through untouched (nested Claude processes keep their account)
3. Nearest `.klauds-account` file in the folder or a parent (first word = account)
4. Longest matching prefix in `~/.config/klauds/routes`, then the `*` route

## Install

> **Coming from 0.2.x** (bash, macOS only)? `klauds update` installs this version and keeps your accounts, routes and
> sign-ins. It also replaces the menu bar app, if you have it, with the [Klauds app](#klauds-app).

A release is a single binary for macOS (universal), Linux and Windows (amd64, arm64); it needs nothing else.

**macOS, Linux** (recommended):

```bash
curl -fsSL https://github.com/maxigs7/klauds/releases/latest/download/klauds-install.sh | bash
```

It downloads `klauds_<os>_<arch>.tar.gz`, checks it against `SHA256SUMS`, installs it in
`~/Library/Application Support/Klauds/klauds` (Linux: `~/.local/share/klauds`), links `klauds` and `klauds-route`
into `~/.local/bin` and starts `klauds setup`. `KLAUDS_VERSION=v0.3.0` pins a release; `KLAUDS_NO_SETUP=1` skips
the wizard.

**Windows** (PowerShell):

```powershell
irm https://github.com/maxigs7/klauds/releases/latest/download/install.ps1 | iex
```

It downloads `klauds_windows_<arch>.zip`, checks it, puts `klauds.exe` and its router `klauds-route.exe` (a
hardlink) in `%LOCALAPPDATA%\Klauds\bin`, adds that folder to your user PATH and starts `klauds setup`, which offers
the `claude.exe` shim (`klauds integrate shim`) so every shell routes `claude`.

Update with:

```bash
klauds update            # latest release; --check only reports
```

`klauds update` runs the new release's installer (checked against its `SHA256SUMS`) for the install folder.
On macOS and Windows it also replaces the [Klauds app](#klauds-app) when the release is newer (in `~/Applications` or
`/Applications`; `%LOCALAPPDATA%\Programs\Klauds`; or `KLAUDS_APP`) and restarts it if it was running.

**From a clone** (to work on klauds):

```bash
make install
```

Builds the clone into `build/` and links `build/klauds` and `build/klauds-route` into `~/.local/bin` (`BIN_DIR`
to change it); run `klauds setup` after. Update with `git pull && make install`; the installer, `klauds update` and
the app all leave a clone's links alone.

### Setup

`klauds setup` walks through everything else. Each step shows what is already in place and changes nothing
without a yes, so it is safe to re-run; `--yes` takes every default without asking (and skips sign-in).

1. **Accounts**: offers to adopt a Claude Code login already on this Mac (`~/.claude`, or an old
   `~/.claude-*` folder) as an account, then asks for new ones. A login in `~/.claude` can stay there (still
   signed in, shared with Claude Desktop) or move to `~/.klauds/<name>` (sign in again). An old folder is
   registered where it is, so its login keeps working.
2. **Routes**: the account for every other folder (`*`), then folders that go to other accounts.
3. **Hosts**: wires each shell and editor it finds (`klauds integrate`).
4. **Shared settings**: `klauds init-shared` if `settings.shared.json` doesn't exist yet.
5. **Usage tracking**: puts `klauds statusline` in `settings.shared.json`, wrapping your status line if you have one.
6. **Sync**, 7. **Sign in** for accounts without a login.
8. **Past logins**: asks whose the sessions of a login without an account are (see [Past logins](#past-logins)).
9. `klauds doctor` and what is left to do.

## Hosts

A host is an app that launches `claude`. Each one is wired to `klauds-route` by an integration:

```bash
klauds integrations              # every known host: configured / available / drift / not installed
klauds integrate zsh vscode      # wire them (--dry-run to preview, --remove to undo)
klauds doctor                    # router on PATH, real claude found, every host in use; exit 1 on problems
```

| Host | What `integrate` writes |
|---|---|
| `zsh`, `bash` | A marked `claude() { klauds-route "$@"; }` block in `.zshrc` / `.bashrc`. A definition written by hand is reported, never edited. |
| `vscode`, `vscode-insiders`, `cursor`, `windsurf`, `vscodium` | `claudeCode.claudeProcessWrapper` in the default profile's `settings.json`, plus `workbench.settings.applyToAllProfiles` so every profile routes. Comments and formatting are kept; the result is re-parsed and compared with the intended settings before writing. Cursor, Windsurf and VSCodium are untested. |
| `zed` | `CLAUDE_CODE_EXECUTABLE` in the `env` of `agent_servers.claude-acp` (Claude Agent, over ACP), adding the agent if it isn't there. Each thread routes by its project folder. Needs Claude Code 2.1.327 or newer on PATH: threads run that one, not the copy bundled with the adapter. Tested on macOS only. |

Changed files are backed up to `~/.config/klauds/backups/<timestamp>/integrations/` first.
In editors, reload the window afterwards; each window routes by its workspace folder, and windows of different
accounts run at the same time.

Zed's threads are ordinary Claude Code sessions: same transcripts, so they can be resumed from the terminal and back,
and they count as open sessions of their account. They draw no status line, so klauds gets their tokens from the
transcript but not their cost, and they don't refresh the plan limits. The adapter itself runs outside the router and
reads `~/.claude`; only the `claude` it launches is routed.

### Launch contract

What `klauds-route` reads, so any host that can run a command (optionally with env) can use it:

| Input | Meaning |
|---|---|
| `$1` | When it is an executable named `claude*`: the real binary (VS Code-style process wrapper) |
| `KLAUDS_REAL_BIN` | Real binary otherwise; default: first `claude` on PATH that is not the router |
| `KLAUDS_CWD` | Folder to route by, for hosts that don't launch in the project; default: cwd |
| `KLAUDS_HOST` | Label in `route.log`; default `vscode` (wrapper style) or `cli` |

`KLAUDS_CWD` and `KLAUDS_HOST` are cleared before `exec`, so `claude` processes started from the session route
on their own.

### Adding a host

Implement `integration.Host` in `internal/integration/` (`Name`, `Title`, `Notes` printed after it is applied,
`Check`, `Apply(ctx)`, `Remove(ctx)`) and add it to `All`. Write files through `ctx.WriteText` for backups and
`--dry-run`, and announce changes with `ctx.Act`. One file can register several hosts (see `vscode.go`).

## Usage

```bash
klauds list                    # accounts + signed-in identity (* = current folder)
klauds which ~/DEV/client      # account, reason, config dir
klauds add personal            # registers ~/.klauds/personal
klauds sync personal           # share skills, agents, CLAUDE.md, settings
klauds login personal
klauds pin personal ~/DEV/foo  # writes ~/DEV/foo/.klauds-account
klauds unpin ~/DEV/foo         # removes it
klauds route add client ~/DEV/client  # that folder and everything below it; route remove <path> drops it
klauds route list              # routes, and the pins klauds knows about
klauds default personal        # account for every other folder (the * route); no arg: show it
klauds run client -p "…"       # one-off run under another account
KLAUDS_ACCOUNT=personal claude      # same, through routing
```

`klauds route list` knows the folders pinned with `klauds pin` or the app (recorded in `state/pins`). Pins made by hand,
or before this record existed, are listed only when a session ran in or below them in the last 30 days.

`touch ~/.config/klauds/debug` logs every routed launch to `route.log` (useful to confirm VS Code picks the right account).

### Usage dashboard

```bash
klauds usage                   # every account: session (5h) and weekly limits, % left, time to reset
klauds usage client            # only some accounts
klauds usage --details         # + 7-day activity and recent folders
klauds usage --watch           # live panel, refresh every 60s (--watch 300 for 5 min)
klauds usage --json            # for scripts (same shape as `klauds overview`)
```

It reads what each account's status line recorded (see [Klauds app](#klauds-app)), so it starts no
`claude` process and returns instantly; `claude -p /usage` no longer prints plan limits. Bars turn yellow at 60%
and red at 80%, and accounts at 80% or more are listed under "Near the limit". A window whose reset time has passed
since it was last seen shows 0%.

### Past logins

History is shared, so it can hold sessions of a login that no account has, such as one you removed. They count for no
account until you name it:

```bash
klauds owners                  # named logins, then the ones without a name: sessions, dates and folders (last 30 days)
klauds owners 1a2b3c4d old-job # its sessions show as old-job, "no longer an account", in klauds usage
```

Use an account's name to give it those sessions. `klauds setup` asks the same, `klauds remove` names the account it
removes, and the names are in `~/.config/klauds/owners`. Claude Desktop's sessions are matched through the list
Desktop keeps per claude.ai account. The Klauds app doesn't show past logins yet.

### Klauds app

A tray app for macOS (menu bar), Windows and Linux, in `app/` (Go + [Wails](https://v3.wails.io)). Download it from the
release page:

| OS | Asset |
|---|---|
| macOS (universal) | `Klauds.dmg`: drag Klauds to Applications |
| Windows (amd64) | `Klauds-windows-amd64-setup.exe`: installs for your user, without admin rights |
| Linux (amd64) | `klauds-app_amd64.deb` or `klauds-app_x86_64.rpm` |

The packages are not signed by an identified developer yet, so the first time you open a downloaded one:

- **macOS** blocks the app: open it once, then allow it in System Settings > Privacy & Security > **Open Anyway**.
- **Windows** SmartScreen warns about the setup: **More info** > **Run anyway**.

The release's `SHA256SUMS` has the checksum of each one. On macOS and Windows you can also add `KLAUDS_APP=1` to the
installers' environment.

The app carries the klauds CLI and offers to install it on first run.

The tray icon shows the session (5h) usage of the account that has used the most; a setting switches it to the weekly
limit or the highest of both. The panel has one card per account with:

- email, organization and the number of open Claude sessions
- session (5h) and weekly limit bars, with time to reset
- **＋ New** (⌘1-9, Ctrl elsewhere): opens `claude` as that account in a terminal, in a recent folder, a route
  folder or one you pick
- a menu for sign in / out, login status, sync, pin a folder, make default, copy email, open the config folder or `settings.<account>.json`,
  and **Show Details**

**Open Klauds** opens the main window. Its Overview compares the accounts in a table: limits, open sessions, and today /
7-day activity (tokens, sessions), with totals. Past logins that still have sessions are listed too.

Each account has its own view, from the sidebar, its Overview row or **Show Details**: limits and activity, the open
sessions with folder and status, the sessions of the last 30 days with model and tokens, and its routes and pins.
**Resume** opens a past session again (`claude --resume`) as that account, in its folder.

**＋ Add…** in the sidebar asks for a name, adds the account in `~/.klauds/<name>`, syncs it and opens a terminal to sign in.
**Remove Account…**, in the `⋯` of an account's view, first shows what [`klauds remove`](#removing-an-account) would do, which
pinned folders it leaves behind and, for its routes, which account gets them.

**Folders** lists every pin and route with its account, and answers "Which account runs here?" for a folder you pick. It
pins and unpins folders, adds and removes routes, changes the default account, and marks the ones that name an account that no longer exists. Pins are
found as in `klauds route list`.

Settings (gear, in the main window): terminal, refresh interval, the percentage next to the icon (macOS), a
notification when an account reaches 80% of a limit (off by default; once per 5-hour window and per week), launch at
login and the check for new releases (at start and every 12 hours). **Update** in the panel runs `klauds update`; a deb
/ rpm install of the app is updated by its package manager.

**Coming from 0.2.x** (macOS): **Update** in the old menu bar app, or `klauds update`, replaces it with this one in the
same place. Its settings start over: pick the terminal again and turn Open Klauds at login back on.

The app shows what `klauds overview` prints (JSON). Plan limits and activity come from the status line, which has to pass its
JSON to `klauds record-usage` on every render. Either make `klauds statusline` the status line, wrapping yours if you
have one, in `settings.shared.json` (then `klauds sync`):

```jsonc
"statusLine": { "type": "command", "command": "~/.local/bin/klauds statusline" }
// or, keeping your own:  "~/.local/bin/klauds statusline -- bash ~/.claude/statusline-command.sh"
```

or add this line to your status line script, right after it reads its input:

```bash
printf '%s' "$input" | "$HOME/.local/bin/klauds" record-usage >/dev/null 2>&1 &
```

Only Claude Code in a terminal draws a status line: Claude Desktop and Cowork record nothing (they also run under
`~/.claude`, not a klauds account).

It stores one file per session in `~/.config/klauds/state/usage/<account>/` (pruned after 30 days). Claude only
sends `rate_limits` to the status line on plans that have them, and an account shows limits once one of its sessions
has drawn the status line since its last reset. Open sessions are found with `ps -E` (`CLAUDE_CONFIG_DIR` of each
`claude` process), so the `default` account shows none.

#### Distributing

`scripts/release-app.sh darwin|windows|linux` builds the packages of one OS, on that OS, into `dist-app/`. Each carries the
klauds CLI (macOS: in `Contents/Resources/klauds`). Where klauds is missing, the panel offers to install it: it copies it
to the folder the installers use and links `klauds` and `klauds-route`, as they do. A newer app updates that copy at
start, but never replaces a newer release that `klauds update` installed. A `klauds` that resolves anywhere else, such as
a git checkout, is never touched. With no accounts yet, `klauds setup` then opens in a terminal (it is also under
**Setup…** in the panel).

Signing (macOS; the Windows setup is unsigned, so SmartScreen warns):

- **Ad-hoc (default)**: macOS blocks the downloaded app on first open; each recipient allows it once in
  System Settings > Privacy & Security > Open Anyway.
- **Developer ID**: needs an Apple Developer Program membership. With the certificate in the keychain and notary
  credentials stored once, the DMG is signed, notarized and stapled, and opens without warnings:

```bash
xcrun notarytool store-credentials klauds --apple-id <apple id> --team-id <TEAMID>
SIGN_IDENTITY="Developer ID Application: <Name> (<TEAMID>)" NOTARY_PROFILE=klauds scripts/release-app.sh darwin
```

The version comes from `VERSION`.

#### Releasing

```bash
scripts/release.sh                 # dist/: klauds_<os>_<arch> archives, Klauds.dmg, both installers, SHA256SUMS (on macOS)
scripts/release.sh --cli-only      # same without the app (no wails3 or pnpm needed)
```

Asset names are fixed, so `releases/latest/download/<name>` always points at the newest release. To publish,
bump `VERSION` in a PR (`chore: prepare 0.3.0`), merge it, then tag that commit on `main`:

```bash
git switch main && git pull
git tag v0.3.0 && git push origin v0.3.0
```

`.github/workflows/release.yml` checks the tag against `VERSION`, builds the app's packages on
each OS and the rest on macOS (GoReleaser cross-compiles the binaries), and creates the GitHub release (`scripts/release.sh --publish`).
Without a tag, `scripts/release.sh` builds a GoReleaser snapshot. Without signing secrets the app is ad-hoc signed and the release
notes say so; the secrets for Developer ID signing and notarization are listed at the top of the workflow.
A local `KLAUDS_BASE_URL=file://$PWD/dist bash dist/klauds-install.sh` tests the installer against a build (add
`HOME=<scratch>` to keep it off your own setup); `make integration` installs, reinstalls and updates a local release
with this OS's installer. On Windows, CI also installs the app and updates it while it is open
(`scripts/test-app-windows.sh`).

## Shared config

`~/.claude` is the hub: skill installers (`~/.agents/skills`, your own folders) and Claude Desktop already write there.
`klauds sync [account] [--dry-run]` propagates it to every other account:

| What | How |
|---|---|
| `skills/`, `agents/`, `commands/`, `output-styles/` | One symlink per entry (pointing at the hub entry's real target). `synced/` (claude.ai account skills) and `.trash/` stay per account. An entry the account already has as its own copy or link is left alone. |
| `CLAUDE.md` | Gets `@~/.claude/CLAUDE.md` at the top; account-specific lines below it keep working. Relative imports the hub already makes (e.g. `@RTK.md`, same file content) are dropped so they don't load twice. |
| `settings.json` | `settings.shared.json` + optional `settings.<account>.json` merged in, hub included: dicts recurse, lists union, scalars overwrite. |
| MCP servers | `mcp.shared.json` servers are added at user scope through `claude mcp add-json` (Claude rewrites `.claude.json` constantly, so the file is never edited directly), hub included. Removing one from the file removes it everywhere. |
| `projects/`, `file-history/` | A fresh account links them to the hub's, so `/resume`, the VS Code history list and `/rewind` checkpoints are shared from day one. Existing dirs are left alone (see below). |
| `ide/` | Symlink to `~/.claude/ide`, where VS Code writes one lock file per window. Without it, a terminal `claude` running under another account can't find the editor (`/ide`, diffs, selection). Existing lock files are moved over. |

`klauds init-shared` seeds `settings.shared.json` and `mcp.shared.json` with only what every account (and the hub)
already has in common (permission lists intersected), so the first sync changes no behavior. Each file is written only
if missing. From then on edit them and re-run `sync`.

### Global tools

Tools that are global to you, not to an account, live once and are referenced from the shared files:

| Tool | Where it lives | How accounts get it |
|---|---|---|
| rtk | `rtk` binary, state in `~/Library/Application Support/rtk` | `PreToolUse` hook in `settings.shared.json`; `RTK.md` through the hub `CLAUDE.md` import |
| semble | `uvx` package, gate state in `~/.cache/semble-gate` | MCP server in `mcp.shared.json`; `semble-gate` hook in `settings.shared.json`; skill and agent from the hub |
| status line | `~/.claude/statusline-command.sh` | `statusLine` in `settings.shared.json` |
| notifications | `~/.local/bin/agent-notify` | hooks in `settings.shared.json` |

Installers that write into `~/.claude/settings.json` (e.g. `rtk init -g`) only reach the hub: copy what they add into
`settings.shared.json` and run `sync`.

Sync records what it added in `~/.config/klauds/state/<account>.json` and only ever removes that:
permissions Claude writes on "always allow", `/config` changes and per-account keys (model, statusLine, autoMode…)
are never touched. Every file it rewrites is copied to `~/.config/klauds/backups/<timestamp>/` first.

Run `klauds sync` after installing a skill, and after editing the shared settings.

Not synced: MCP servers that carry credentials (keep them per account, e.g. Neon's `Authorization` header) and
marketplace plugins. Put `enabledPlugins` / `extraKnownMarketplaces` in `settings.shared.json` to share plugins.

### Starting an account from scratch

```bash
klauds add personal      # or edit the dir of an existing account in `accounts`
klauds sync personal     # creates the dir: links, CLAUDE.md, settings, MCP, history
klauds login personal
```

### Moving an account

`klauds move <account> <dir> [--dry-run]` relocates an account and updates `accounts`:

- **From a dir**: renames it and rewrites the absolute paths stored in `settings.json`, the plugin registries and
  `.claude.json`. Refuses while that account has sessions open. The old Keychain item becomes unused; the command
  prints the `security delete-generic-password` line to remove it.
- **From `default`**: copies the account's own parts (`~/.claude.json`, `settings.json`, prompt history, plugins,
  `synced/` skills) into the new dir and links its `projects/` to the hub, so its history stays where it was.
  `~/.claude` keeps its login for Claude Desktop and the VS Code panel.

The Keychain item is keyed by the dir path, so log in again afterwards (`klauds login <account>`),
then run `klauds sync <account>`.

### Removing an account

`klauds remove <account> [--route-to <account>] [--keep-dir] [--dry-run]` unregisters an account, e.g. when its
subscription ends:

- **Routes** that name it go to `--route-to`, or are dropped so those folders fall back to `*`. If it is the `*`
  account, `--route-to` is required (or switch it first with `klauds default <account>`).
- **History** it still keeps in its own `projects/` / `file-history/` is moved into the hub first (never
  overwriting), so `/resume` keeps listing those sessions under the folder's new account.
- It **signs out** (`claude auth logout`, which deletes its Keychain item) and its **dir** is moved to
  `~/.config/klauds/backups/<timestamp>/<account>/dir` (`--keep-dir` leaves it where it is). Its usage records,
  `state/<account>.json` and `settings.<account>.json` go to the same backup.
- Refuses while that account has sessions open. A `default` account (`~/.claude`) is only unregistered: the hub,
  its login and its history stay.

`.klauds-account` markers that name the account stay: re-pin those folders with `klauds pin`, or `klauds unpin` them. The app lists the ones
it knows before removing.
Claude Desktop keeps its own session list per claude.ai account; `remove` doesn't touch it.

### Shared history

Transcripts (`projects/`, keyed by project path) and edit checkpoints (`file-history/`, keyed by session id)
live once in `~/.claude`. `/resume` in a folder lists every session of that folder whatever account made it,
the VS Code panel lists the same, and resuming goes through the router, so it runs under the folder's account.

- `klauds share-history <account> [--dry-run]`: moves an account's own `projects/` and `file-history/` into
  the hub and replaces them with symlinks. Close that account's sessions first (the command checks).
- `klauds import-history <old dir> [--dry-run]`: copies them from a config dir that is no longer an account
  (e.g. `~/.claude-work`) into the hub, leaving the source untouched; delete it afterwards.

Both never overwrite: identical files are skipped, differing ones are reported and the hub copy kept.

## Development

### Tools

| Tool | For | Install (macOS) |
|---|---|---|
| Go 1.26+ | the CLI (`cmd/`, `internal/`) | `brew install go` |
| wails3, Node 24, pnpm | `app/` (the tray app: Go + Wails v3, React) | `go install github.com/wailsapp/wails/v3/cmd/wails3@v3.1.0`, `brew install node pnpm` |
| golangci-lint v2, GoReleaser, govulncheck, gosec | `make lint`, `make snapshot`, `make vuln`, gosec | `brew install golangci-lint goreleaser`, then `go install golang.org/x/vuln/cmd/govulncheck@latest` and `go install github.com/securego/gosec/v2/cmd/gosec@latest` |
| ShellCheck | linting `scripts/` | `brew install shellcheck` |
| PowerShell 7 | running `scripts/install.ps1` off Windows | `brew install powershell` |
| actionlint | linting `.github/workflows/` | `brew install actionlint` |
| gh | releases (`scripts/release.sh --publish`), reading CI runs | `brew install gh` |

### Working on the CLI

One Go binary is the CLI and, run as `klauds-route` or `claude`, the router. The plan it was ported by is
[docs/plans/multiplatform.md](docs/plans/multiplatform.md). `make help` lists the targets:

```bash
make build        # build/klauds for this OS (version from VERSION + -dev)
make router       # build/klauds plus build/klauds-route and build/claude (the router names)
make install      # make router, then link klauds and klauds-route into BIN_DIR (default ~/.local/bin)
make test         # go test -race -shuffle=on ./...
make integration  # the built binary as router against a stub claude, and install / update from a local release
make lint         # go vet + golangci-lint (.golangci.yml)
make fmt          # gofumpt + goimports via golangci-lint
make vuln         # govulncheck
make tidy         # fails if go mod tidy changes go.mod / go.sum
make snapshot     # GoReleaser cross-build of every target into dist-go/, nothing published
```

Run it without touching your real setup: every command takes `KLAUDS_HOME` (accounts, routes, state; default
`~/.config/klauds`).

```bash
make build
KLAUDS_HOME="$PWD/.dev/config" build/klauds list
PATH="$PWD/build:$PATH" command claude   # the router in one shell; `command` skips the claude() function
```

Checks before a commit:

```bash
make test integration lint vuln tidy
gosec -quiet ./...
shellcheck scripts/*.sh
actionlint
(cd app && wails3 task package) # if app/ changed
scripts/release.sh --cli-only  # packaging still works
```

### Branches and pull requests

The repo follows GitHub Flow: `main` is always releasable and changes only through pull requests.

1. Branch from `main` with a short-lived branch (`feat/…`, `fix/…`, `chore/…`).
2. Open a PR whose title is a [conventional commit](https://www.conventionalcommits.org): it becomes the commit on `main`.
3. Squash-merge once `ci` is green and the conversations are resolved. The branch is deleted on merge.

`.github/workflows/ci.yml` runs what the changed files need: `go-test.yml` (Linux and Windows × Go 1.26 and stable, macOS
with stable, plus the snapshot), `go-lint.yml`, `go-security.yml` (govulncheck, gosec; also weekly) and `app.yml` (the app's packages).
Its last job, `ci`, is the only required check. When it fails only because GitHub had no runner free
(usually macOS), `ci-retry.yml` re-runs those jobs, up to three times.

Dependabot opens weekly PRs for Go modules, npm packages and actions (pinned by commit SHA). Wails is upgraded by hand:
`go.mod`, `@wailsio/runtime`, `WAILS_VERSION` in `app.yml` and `release.yml`, and the version under [Tools](#tools) move together.

## Limits

- **VS Code**: the panel's own account display and sign-in button read `~/.claude`, not the routed account; check
  `/status` in a session instead. Its history list reads `~/.claude/projects` (shared, see above).
  With a process wrapper set, the extension hides its auto-mode setup.
- **Plugins** are installed per account: a project that enables plugins warns until they are installed in the
  account that opens it (`klauds run <account> plugin install <plugin>@<marketplace>`).
- **Claude Desktop / Cowork**: one signed-in account per macOS user. Signed builds ignore `CLAUDE_USER_DATA_DIR`,
  and a second instance on another data folder is unsupported. To use two accounts in Desktop at once, run the
  second one in another macOS user (Fast User Switching); otherwise sign out and in. Cowork skills and plugins
  live in each claude.ai account: upload them per account.
