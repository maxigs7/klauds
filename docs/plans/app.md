# Klauds tray app (macOS, Windows, Linux) — plan

Status: A0 and A1 done (A0: macOS checked by hand; Windows and Linux built and packaged by CI, checked by hand in A2). Follows [multiplatform.md](multiplatform.md) phase 8. Baseline: klauds 1.0.0-alpha.1 (Go CLI).

## Goal

One tray / menu bar app for macOS, Windows and Linux, built with Go + Wails v3, with the features of today's
KlaudsBar (Swift, macOS only). It replaces KlaudsBar once it matches it on macOS; until then both ship.

Non-goals: new features beyond KlaudsBar (they come after the cutover), plan limits from the OAuth usage endpoint
(multiplatform phase 6 B, separate), mobile.

## Decisions

| Topic | Decision | Why |
|---|---|---|
| Framework | Wails v3 (stable since v3.0.0, Oct 2026) | Go like the CLI; tray with a window attached to the icon; native webview, small binary. |
| Module | Same Go module, new `cmd/klauds-app` | `internal/` packages are importable inside the module: no `pkg/` API to maintain. |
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
- README on `main` says 1.0 is in alpha and how to install it (`KLAUDS_VERSION`), until 1.0.0.

## Layout

```
cmd/klauds-app/main.go     Wails application: tray, window, services; embeds app/frontend/dist
internal/
  core/                    use cases shared by cli and app (new, see Architecture)
  app/                     Wails services (bindings), tray icon rendering, OS glue (terminal, autostart)
    terminal_{darwin,windows,linux}.go
    autostart_{darwin,windows,linux}.go
  cli/                     cobra only: flags, output; calls core
app/
  frontend/                React + TS: panel, account cards, settings
  build/                   Wails build assets: icons, Info.plist, NSIS, .desktop (whatever the spike shows is needed)
menubar/                   KlaudsBar (Swift), deleted at the cutover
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

### A3. Actions

Extract to core and wire in the app: sync (one / all), status, logout, pin. Terminal launchers per OS for
run / login / setup. Confirm dialogs and output reports.

### A4. Settings and system

Settings window: terminal, refresh interval, launch at login. Update check and install through `selfupdate`
(app and CLI together, as today). First-run install of the bundled CLI. Single instance.

### A5. Distribution

- CI: `app.yml` on the three runners: build, Go tests with CGO for `internal/app`, `tsc --noEmit`, frontend lint.
  Linux job installs the webkit2gtk dev package.
- Release: per-OS app jobs upload their artifacts; one final job writes `SHA256SUMS` over all assets. `release.sh`
  stops building the Swift app.
- Installers: `klauds-install.sh` (macOS / Linux) and `install.ps1` install the app next to the CLI, opt-out by env.
- Signing: macOS Developer ID + notarization (existing secrets); Windows signing open (see Open questions).

### A6. Cutover

The app matches KlaudsBar on macOS (checklist from the Features table, run by hand). Delete `menubar/`, release
1.0.0.

## Testing

- `internal/core`: unit tests with the existing fixtures; CLI tests unchanged prove the extraction.
- `internal/app`: tests for icon rendering and terminal command building (pure functions); OS calls behind small
  interfaces.
- Frontend: type-check and lint; component tests only where there is logic (formatting, ordering).
- Manual checklist per OS per release candidate (tray, panel, each action).

## Open questions

- Linux: if the tray click is not delivered, is a menu item "Show Klauds" enough, or is a normal window better?
- Windows code signing: none for the alpha (SmartScreen warning) or a certificate before 1.0.0?
- Does the app need the CLI on `PATH` at all on Windows, or only `klauds-route` for the shims?
- Minimum OS versions (KlaudsBar: macOS 14).
