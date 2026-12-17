# Klauds tray app (macOS, Windows, Linux) — plan

Status: done (A0 to A6), released in 1.0.0. Windows and Linux panels were not checked by eye. Next: "After 1.0.0" below. Follows [multiplatform.md](multiplatform.md) phase 8. Baseline: klauds 1.0.0-alpha.1 (Go CLI).

## Goal

One tray / menu bar app for macOS, Windows and Linux, built with Go + Wails v3, with the features of today's
KlaudsBar (Swift, macOS only). It replaces KlaudsBar (deleted in A6; its code is in git up to v1.0.0-alpha.2).

Non-goals: new features beyond KlaudsBar (they come after the cutover), plan limits from the OAuth usage endpoint
(multiplatform phase 6 B, separate), mobile.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Framework | Wails v3 (stable since v3.0.0, Oct 2026) | Go like the CLI; tray with a window attached to the icon; native webview, small binary. |
| Module | Same Go module, `main` package in `app/` | `internal/` packages are importable inside the module: no `pkg/` API to maintain. |
| Data | In-process calls to the domain packages, no `klauds overview` subprocess | One build, one version; typed results instead of parsing JSON or command output. |
| CLI stays the installer | The app bundles the `klauds` binary and installs it in the managed dir, as KlaudsBar does | The router (`klauds-route`) must exist on `PATH` without the app running. |
| Frontend | React + TypeScript (strict), Vite, pnpm, in `app/frontend` | Team stack; Wails generates TS bindings for the Go services. |
| CGO | App only. `klauds` / `klauds-route` keep `CGO_ENABLED=0` and GoReleaser | The router must stay a static, cross-compiled binary. |
| Builds | One native runner per OS (macos, windows, ubuntu) | Webview + CGO do not cross-compile. |

## Branches and releases

- Merge `plan/multiplatform` into `main` once 1.0.0-alpha.1 is published. Until 1.0.0 every release from `main` is a
  pre-release (`1.0.0-alpha.N`, `-beta.N`), so `releases/latest` (installers, `klauds update`, KlaudsBar's check)
  stays on 0.2.2.
- Cut `release/0.2` from `v0.2.2` for bash fixes, if any are needed before 1.0.0. Released from there as 0.2.x.
- App work goes on short branches off `main` (`feat/app-*`), merged by PR, one phase or less each. No long-lived
  `v1` branch: two lines in parallel mean fixing everything twice (as the panel fix already was).
- From 1.0.0 on, a release from `main` is the latest one.

## Layout

```
internal/
  core/                    use cases shared by cli and app (new, see Architecture)
  tray/                    app logic without Wails: panel view model, tray icon rendering; later terminal and
                           autostart commands (pure, tested with CGO off)
  cli/                     cobra only: flags, output; calls core
app/
  main.go, *.go            package main: Wails application, tray, window, the Panel service; embeds frontend/dist
  frontend/                React + TS: panel, account cards, settings
  build/                   Wails build assets: icons, Info.plist, NSIS, nfpm, .desktop
  Taskfile.yml             wails3 task build / package per OS
```

## Architecture

The CLI's commands mix three things: finding paths and accounts from the environment (`cli.App`), the use case
(mostly already in domain packages: `usage`, `hubsync`, `config`, `route`, `credential`) and printing. The app needs
the middle part without cobra or stdout.

- New `internal/core`: a `Klauds` type built from what `cli.App` holds today (env, clock, session counter, self
  path), with one method per use case: `Overview()`, `Sync(account)`, `Status(account)`, `Logout(account)`,
  `Pin(account, dir)`, `Update(check)`, … Each returns a typed result and an error. Progress text goes to an
  `io.Writer` passed in: the CLI passes stdout, the app a buffer whose tail it shows (as KlaudsBar does today).
- Extract one use case at a time, when the app needs it; the CLI command switches to it in the same change and
  its tests must still pass unchanged. No big-bang refactor.
- Refusals stay typed errors (`hubsync.RefusalError`); the app shows them as dialogs.
- Interactive flows stay in a terminal: `login`, `setup`, `run` (open a session). The app opens a terminal running
  the CLI, as KlaudsBar does.

## Features (KlaudsBar → app)

| Feature | macOS | Windows | Linux |
|---|---|---|---|
| Panel with account cards (identity, sessions, today/week totals, limits) | ✓ | ✓ | ✓ (opened from the menu if click is not delivered) |
| Tray icon filled by peak usage | template icon | colored icon | colored icon |
| Refresh every N s | ✓ | ✓ | ✓ |
| Open session / sign in / setup in a terminal | `.command` file (Terminal, iTerm, Warp, Ghostty) | Windows Terminal, else PowerShell | `$TERMINAL`, `x-terminal-emulator`, gnome-terminal, konsole |
| Sign out, auth status, sync, sync all | core | core | core |
| Pin a folder (folder picker) | ✓ | ✓ | ✓ |
| Open config folder, edit settings override, copy email | ✓ | ✓ | ✓ |
| Launch at login | Wails option or LaunchAgent | `HKCU\…\Run` | XDG autostart `.desktop` |
| Check for / install updates | `selfupdate` | `selfupdate` | `selfupdate` |
| First run: install the bundled CLI | ✓ | ✓ | ✓ |

## Phases

### A0. Spike (answer before coding)

The Wails v3 docs could not be read while writing this plan (v3.wails.io answers 403 to automated fetches); every
API name below is from release notes and must be checked against the v3.x source.

A throwaway `spikes/app` app, built on the three CI runners and run by hand on macOS, Windows and Linux (GNOME
with AppIndicator, KDE):
- Tray: `SystemTray` + `AttachWindow(window)` + `WindowOffset`: the window opens under the icon on click.
  Linux: is the click delivered, or only the menu?
- Icon changed at runtime from PNG bytes rendered in Go; macOS template icon in light / dark.
- Frameless window that hides on focus loss and fits its height to the content (the bug KlaudsBar's
  `WindowFitter` works around).
- macOS: no Dock icon (accessory policy / `LSUIElement`).
- Packaging: what Wails produces per OS (`.app` / `.dmg`, NSIS or MSIX, AppImage / deb), size, signing and
  notarization hooks, Linux runtime deps (webkit2gtk version).
- Single instance; launch at login support.

Done when each item has a verdict in a "A0 findings" section here, and the plan is adjusted where it fails.

#### A0 findings

Wails v3.1.0 (latest, 2026-11-01), read from the module source; the spike is `spikes/app`, built by
`.github/workflows/app-spike.yml`.

| Item | Verdict | Evidence |
|---|---|---|
| Tray + panel | Confirmed in source | `SystemTray.AttachWindow(w).WindowOffset(n)`; with a window attached, left click toggles it (`ToggleWindow`), right click opens the menu. `WindowDebounce` for Windows. |
| Linux click | Confirmed in source, to test by hand | The SNI `Activate` (primary click) carries x/y and positions the window there; hosts without it fall back to the screen center. A "Show panel" menu item covers hosts that only open the menu. |
| Icon at runtime | Confirmed in source | `SetIcon([]byte)`, `SetTemplateIcon` (macOS), `SetDarkModeIcon`; the spike redraws a PNG every 3 s. |
| Panel window | Confirmed in source | `Frameless`, `Hidden`, `AlwaysOnTop`, `HideOnFocusLost`, `HideOnEscape`, `Windows.HiddenOnTaskbar`; height set from the frontend through a service calling `SetSize` (spike: `ResizeObserver` → `FitHeight`). Measure the element that carries the padding: measuring the content inside it cut the panel short by the padding. |
| No Dock icon | Confirmed in source | `MacOptions.ActivationPolicy: ActivationPolicyAccessory`. The generated `Info.plist` has no `LSUIElement`; the spike adds it so the Dock icon never shows, even before the policy applies. |
| Launch at login | Confirmed in source | `app.Autostart.Enable/Disable/Status`: SMAppService (bundled .app, macOS 13+) or LaunchAgent, `HKCU\…\Run`, XDG `.desktop`. Same mechanisms the plan listed; no own code needed. |
| Single instance | Confirmed in source | `Options.SingleInstance{UniqueID, OnSecondInstanceLaunch}`. |
| Bindings | Confirmed by build | `wails3 build` generates TS from the services. Struct fields without `json` tags keep their Go names (`Enabled`, not `enabled`): tag every type the app exposes. |
| CGO / runners | Confirmed in source | Windows builds without CGO by default (cross-compiles anywhere). macOS and Linux need CGO; an experimental CGO-free backend exists (`-tags purego`), not used. |
| Linux deps | Confirmed in source | Default GTK4 + WebKitGTK 6.0 (`libgtk-4-dev libwebkitgtk-6.0-dev`); GTK3 + WebKit2GTK 4.1 with `-tags gtk3`. |
| Packaging | Confirmed by CI | macOS: `.app` (8.7 MB binary, ad-hoc signed, min macOS 12) and `.dmg` (5.2 MB). Windows: `klauds-spike.exe` (10 MB, no CGO) and an NSIS installer (5.8 MB); MSIX also available. Linux: binary (9.8 MB), `.deb` (4.1 MB), `.rpm` (4.3 MB) and AppImage (80 MB: it bundles GTK and WebKit). Ship deb / rpm; the AppImage only if a distro without them asks. |
| Project name | Lesson | `wails3 init -n` writes the name into `Info.plist` (`CFBundleExecutable`), nfpm, NSIS, the `.desktop` file and MSIX; renaming later means editing each. The spike's deb broke on `./bin/app` and its `.app` would not open ("executable is missing"). Init the real app with its final name. |
| Manual checks, macOS | Confirmed | Packaged `.app` opened from Finder: click opens the panel under the icon and toggles it, panel grows and shrinks with its content, hides on focus loss and Esc, right-click menu, template icon follows the usage, launch at login on and off, no Dock icon. |
| Manual checks, Windows / Linux | Moved to A2 | Same list on Windows, GNOME + AppIndicator and KDE, with the read-only app instead of the spike. |

### A1. Core: read path

`internal/core` with `Overview()`; `klauds overview` calls it (JSON unchanged, KlaudsBar keeps working).

As built:
- `core.Klauds{Getenv, Now, Sessions}` with `Paths()`, `Accounts()`, `Usage(paths)` (the `usage.Builder` with real
  defaults) and `Overview()`. A missing accounts file is a `*core.NoAccountsError` that unwraps to
  `config.ErrNoAccounts`, with the CLI's message.
- `cli.App.core()` builds it from the same fields; `paths()`, `accounts()` and `builder()` delegate to it, so every
  command already goes through core for config and accounts. `klauds overview` calls `Overview()`.
- `klauds overview` output is identical to 1.0.0-alpha.1 on the same config (checked by diffing both binaries);
  CLI tests unchanged.
- For A2: `usage.AccountState.Email` / `Organization` are `json.RawMessage` (JSON `null` or a string), which the
  Wails bindings type as `any`; the app service should expose its own typed struct.

### A2. Read-only app

`cmd/klauds-app` with the panel, account cards, refresh loop, usage-filled tray icon, open config folder. Same
look as KlaudsBar (bot logo `menubar/icon/klauds.svg`). Runs from a dev build on the three OSes, where it also
goes through the A0 manual checks (Windows, GNOME + AppIndicator, KDE). Delete `spikes/app` and its workflow.

As built:
- `app/` is the `main` package, not `cmd/klauds-app`: `//go:embed` cannot reach `../app/frontend/dist`, and the
  Wails Taskfile builds from the folder that holds `main.go`. Initialized as `klauds-app` (bundle id
  `dev.klauds.app`, KlaudsBar keeps `dev.klauds.menubar` until the cutover), `LSUIElement` set, app icon from
  `menubar/icon/main.swift`; the template's Icon Composer files are dropped so the `.icns` comes from that PNG.
- `internal/tray`: `FromUsage` turns `usage.Overview` into a typed, camelCase `Overview` (email and organization
  `*string`, numbers plain), plus `Peak(limit)` (the highest live usage over the accounts of the limit chosen in
  the settings: 5 h by default, week, or the highest of both as KlaudsBar's `peakUsage`; windows that reset
  ignored). `Icon(usage, style)` draws KlaudsBar's `BotMark` in pure Go (signed-distance shapes, 4x4 supersampling):
  a 44 px template image on macOS, 64 px light and dark icons elsewhere (`SetIcon` + `SetDarkModeIcon`).
- `app.Panel` service: `Snapshot()`, `Refresh()`, `FitHeight(h)`, `OpenConfigFolder()`, `OpenPath(p)`, `Quit()`.
  It refreshes every 60 s and when the panel opens (one build at a time) and sends each result as the typed
  `snapshot` event; no accounts file is `needsSetup` (the panel tells to run `klauds setup`).
- Panel: header with "updated … ago" and refresh, one card per account (default badge, open sessions, identity,
  5 h and week bars with reset times and KlaudsBar's 60 / 80 % colors, today / 7 days totals), footer with Open
  Config Folder and Quit. Tray menu: Show, Refresh, Open Config Folder, Quit. Single instance: a second launch
  opens the panel.
- `frontend/dist/.gitkeep` is committed (vite copies it back from `public/`) so `go build ./...` works without
  a frontend build. The Go workflows install GTK4 / WebKitGTK 6.0 on Linux, since `./...` now includes `app/`;
  gosec runs from `go install` instead of its container for the same reason. `app.yml` packages the app on the
  three runners (replaces `app-spike.yml`).
- Checked on macOS against a scratch config: panel under the icon, height follows the content, icon filled to
  the peak. Still open: the A0 manual checks on Windows, GNOME + AppIndicator and KDE with the CI packages.

### A3. Actions

Extract to core and wire in the app: sync (one / all), status, logout, pin. Terminal launchers per OS for
run / login / setup. Confirm dialogs and output reports.

As built:
- `core.Klauds` gains `Environ`, `Getwd`, `Self` and: `FindAccount` / `Account(name)`, `Cwd` / `Canon`,
  `Claude(acct, args...)` (the account's environment and the real claude, as a `Command`), `ClaudeBin`,
  `Pin(ctx, paths, acct, dir)` (returns `Pinned{Dir, Account, NotIgnored}`), `Hubsync(paths, accts, out, dry)` and
  `Sync(ctx, out, account)`. The CLI's `run` / auth commands, `pin`, the sync commands and `integrate` go through
  them; CLI tests unchanged.
- Status and sign out run `claude auth status|logout` under the account (what `klauds status|logout` exec) and
  show its output; the app's `Self` is the installed CLI, so a router installed as `claude` is skipped as when the
  CLI runs.
- `internal/tray`: `Terminal(goos, app, dir, argv, lookPath, getenv)` builds the launch per OS: macOS a
  self-deleting `.command` script opened with `open -a Terminal`; Windows `wt.exe -d dir powershell -NoExit` or
  plain PowerShell; Linux `$TERMINAL`, then x-terminal-emulator, gnome-terminal, konsole, xfce4-terminal, kgx,
  alacritty, kitty, wezterm, foot, xterm, each running `sh -c 'cd dir && klauds …; exec $SHELL'`. `BinDir` / `CLI`
  (`~/.local/bin`, `%LOCALAPPDATA%\Klauds\bin`), `Environ` (KlaudsBar's GUI PATH, Claude session variables
  dropped; the app sets PATH from it at start) and `Report` (title, ok, last 25 output lines).
- Panel service: `OpenSession(account, dir)`, `SignIn`, `RunSetup` (terminal); `AuthStatus`, `SignOut`, `Sync`,
  `PinFolder` (native folder picker) return a `Report`; `CopyText`, `OpenFile`. View model adds `sessionFolders`
  (recent folders, then route prefixes, never `*`) and `home`.
- Panel: a ⋯ menu per card (Sign In / Sign Out…, Login Status, Sync Shared Config, Pin a Folder…, Copy Email, Open
  Config Folder, Edit `settings.<acct>.json`), New Session with a folder list, Sync All and Run Setup. Confirmations
  and reports are sheets inside the panel, not native dialogs, which would take the focus and hide it; a short
  "Synced" / "Signed out" notice in the card when an action works.
- Checked: unit tests for every new core and tray function; the frontend renders (browser preview) and
  type-checks. Not checked by hand yet: the actions in the running app on the three OSes (a window capture of the
  panel came out blank on macOS for the A2 build too, so the check is the user's).

### A4. Settings and system

Settings window: terminal, refresh interval, launch at login. Update check and install through `selfupdate`
(app and CLI together, as today). First-run install of the bundled CLI. Single instance.

As built (the bundled CLI and the app's own update moved to A5, which ships the app in the releases: today
`klauds update` with `KLAUDS_APP` installs `Klauds.dmg`, which is KlaudsBar):
- Settings in `<user config dir>/Klauds/app.json` (`tray.Settings`): terminal, refresh interval (15 s to 1 h,
  default 60 s), percentage next to the menu bar icon (macOS), release checks. A missing or broken file gives the
  defaults; saved in one step. Shown in the panel (⚙), not a window of its own, and saved on each change.
- Terminal choice: `tray.TerminalOptions` lists what is installed (macOS Terminal / iTerm / Warp / Ghostty;
  Windows Terminal or PowerShell; Linux the known emulators found, else automatic); `Terminal` takes it first.
- Refresh timer restarts on a settings change. Launch at login through Wails' Autostart (SMAppService or a
  LaunchAgent, the `Run` key, an XDG autostart entry).
- Version: app builds put `VERSION` into `internal/version` (Taskfile `-ldflags -X`), as the CLI's; dev builds
  say `dev` and are never out of date. `selfupdate.Latest` reads the latest release; the app checks at start and
  every 12 h, and on Check Now. A newer release shows a banner whose Update CLI runs `klauds update`
  (`KLAUDS_APP_RELAUNCH=0`) and shows its output.
- Single instance has been there since A2.

### A5. Distribution

- CI: `app.yml` (packages on the three runners since A2) adds frontend lint; `tsc` already runs in the build.
- Release: per-OS app jobs upload their artifacts; one final job writes `SHA256SUMS` over all assets. `release.sh`
  stops building the Swift app.
- Installers: `klauds-install.sh` (macOS / Linux) and `install.ps1` install the app next to the CLI, opt-out by env.
- Signing: macOS Developer ID + notarization (existing secrets); Windows signing open (see Open questions).
- From A4: the `klauds` binary inside each package and its first-run install where no installer puts it (macOS
  `.dmg`, as KlaudsBar's `KlaudsInstall`; deb / rpm / NSIS can install it themselves), and the app's own update:
  `selfupdate` and the installers learn the new app, so Update installs the app and the CLI together again.

As built (decisions: both apps ship until A6; the app is "Klauds"; macOS universal, Windows and Linux amd64;
Windows unsigned):
- Assets, beside KlaudsBar's `Klauds.dmg`: `KlaudsApp.dmg` (holds `Klauds (new).app`, so it never replaces
  KlaudsBar's `Klauds.app` before A6), `KlaudsApp-windows-amd64-setup.exe` (NSIS, per user in
  `%LOCALAPPDATA%\Programs\Klauds`, no UAC), `klauds-app_amd64.deb`, `klauds-app_x86_64.rpm`. Built by
  `scripts/release-app.sh <os>`: the release workflow runs it on Windows and Linux runners, uploads, and the macOS job
  (which signs and notarizes as for KlaudsBar) builds the macOS one and publishes everything with one `SHA256SUMS`.
- Bundled CLI: `app/build/bundlecli` builds the tree the packages carry (`bin/klauds`, universal on macOS, README,
  LICENSE, VERSION, `.bundle-id`): `Contents/Resources/klauds`, `klauds\` next to the exe,
  `/usr/local/lib/klauds-app/klauds`. `tray.CLIState` compares it with the installed CLI (KlaudsInstall's rules: never
  a klauds outside the managed folder, never a downgrade); the panel offers Install / Update, and `tray.InstallCLI`
  copies it into the managed folder file by file (a running `klauds.exe` is renamed aside), makes `klauds-route` and
  the links (`~/.local/bin`; on Windows the hard link, the shim if any, and the user PATH).
- Updates: `klauds update` also updates the app (`KLAUDS_DESKTOP`, else found by bundle id `dev.klauds.app` in
  `/Applications` / `~/Applications`, or the per-user Windows install), its version being its bundled CLI's.
  `klauds-install.sh` swaps the `.app` in from `KlaudsApp.dmg`, `install.ps1` runs the setup with `/S`; both quit a
  running app and start it again. From the app, Update runs `klauds update` detached (it outlives the app) and logs
  to a file. A deb / rpm install is the package manager's: there the app updates the CLI only.
- Not built: an AppImage (Wails' needs linuxdeploy to carry GTK4 / WebKitGTK; packages cover Linux for now), arm64
  for Windows and Linux, Windows signing, `release.sh` still builds KlaudsBar (until A6).

### A6. Cutover

The app matches KlaudsBar on macOS (checklist from the Features table, run by hand). Delete `menubar/`, release
1.0.0.

Parity (comparing the code of both, on `feat/app-parity`): added the shortcuts (⌘1-9 new session, ⌘R, ⌘, and ⌘Q; Ctrl
elsewhere), Choose Folder… for a new session, Setup… always at hand, setup right after the first CLI install, an
outdated CLI updated at start, and the percentage shown by default. Left out: the right-click menu on a card (the ⋯
menu has the same actions) and KlaudsBar's saved preferences (terminal, refresh, percentage), which start over.

Cutover, as built on `feat/app-cutover`:
- Names: `Klauds.dmg` holds `Klauds.app` (the Wails app), `Klauds-windows-amd64-setup.exe`; the Linux packages keep theirs.
- One app in `selfupdate` and the installers, `KLAUDS_APP` (1 installs it). Updates that arrive there:
  - 0.2.x sends `KLAUDS_APP=<its Klauds.app>`: the installer swaps the new app in at that path. KlaudsBar's own Update
    also sends `KLAUDS_APP_RELAUNCH=0` and reopens the path itself.
  - an alpha sends `KLAUDS_DESKTOP=<.../Klauds (new).app>`, with `KLAUDS_APP` when KlaudsBar is there too: the result is
    one `Klauds.app`, and the alpha's bundle goes. `KLAUDS_DESKTOP` can be dropped after 1.0.0.
- The bundle id changes (`dev.klauds.menubar` to `dev.klauds.app`), so KlaudsBar's login item does not carry over: the
  user turns Launch at login on again.
- `menubar/` deleted; its logo is `docs/klauds.svg`.
- Open at login: macOS ties a login item to the signature, and an ad-hoc one is the build's hash, so it refused the next
  build. The app is signed with a requirement on its identifier, and falls back to a LaunchAgent.

Not checked before 1.0.0: a first install on a Mac without klauds (skipped: few installs expected), the app starting
after a real login, and KlaudsBar 0.2.2's Update against the published release (only against local builds).

### After 1.0.0: accounts and folders in the panel

Today the panel only pins a folder; the rest is `klauds setup`, the CLI or editing files. In order:
1. Folders per account: list its pins and routes, add and remove them. Pins are `.klauds-account` files that nothing
   indexes, so listing them needs a record of the ones klauds writes; the CLI has no unpin or route command yet.
2. Add Account… and Make Default (`klauds add`, `klauds default`).
3. Remove Account… (`klauds remove`): show its `--dry-run` first, ask for `--route-to` when it is the default account,
   and confirm, since it signs the account out and moves its folder to the backups.
4. A lighter panel: the cards feel crowded (feedback on alpha.2).

## Testing

- `internal/core`: unit tests with the existing fixtures; CLI tests unchanged prove the extraction.
- `internal/tray`: tests for the view model, the peak, icon rendering, terminal launches, the GUI environment
  and reports (pure functions); OS calls behind small interfaces.
- Frontend: type-check and lint; component tests only where there is logic (formatting, ordering).
- Manual checklist per OS per release candidate (tray, panel, each action).

## Open questions

- Linux: if the tray click is not delivered, is a menu item "Show Klauds" enough, or is a normal window better?
- Code signing: 1.0.0 ships unsigned on macOS and Windows (decided); the README says how to open it. Revisit if more
  people use it.
- Does the app need the CLI on `PATH` at all on Windows, or only `klauds-route` for the shims?
- Minimum OS versions (KlaudsBar required macOS 14).
