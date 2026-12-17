---
name: wails-tray-ux
description: UX/UI and window-lifecycle rules for the Klauds tray app (Wails v3, Go + React) on macOS, Windows and Linux. Use when designing, changing or reviewing anything the user sees or touches in app/ or internal/tray - the panel, account cards, settings, sheets, tray icon, tray menu, shortcuts, notifications, copy, or when adding a window.
---

# Klauds tray app UX

Rules for `app/` (Wails glue, React panel) and `internal/tray` (view model, icon, reports). Decisions and their
reasons are in `docs/plans/app.md`; if a change contradicts one, say so and update the plan in the same change.

API names below are Wails **v3.1.0**. Check others in the module source (`go list -m -f '{{.Dir}}'
github.com/wailsapp/wails/v3`), not from memory: v2 names and examples do not apply.

## 1. Panel, window or terminal

| Surface | For | Limits |
|---|---|---|
| Tray icon and menu | State at a glance; a way in when the panel cannot open | No long text; a short percentage on macOS only |
| Panel (380 px) | Glance and one-click actions, under about 10 s | No multi-step navigation, wide tables or horizontal scroll |
| Sheet in the panel | Confirmations, short reports | One at a time; `Report` keeps the last 25 lines |
| Terminal | Interactive CLI flows: `login`, `setup`, `run` | Do not rebuild these prompts in the UI |
| Main window (900 × 620, min 720 × 480) | Settings, and what needs room: tables, history, multi-pane work | One window with a sidebar, opened on request, never at start |

- Settings live only in the main window and save on each change. The panel's `⚙` opens it.
- A card shows identity, limits and the primary action (`＋ New`, on the header line). Everything else goes in its `⋯`
  menu, and activity in the window's Overview. Adding a line to a card means removing or merging one.
- The panel's footer has Sync All and Open Klauds; rare actions (setup, config folder, quit) go in its `⋯` menu.

## 2. Panel lifecycle

- The panel is created once, hidden, and reused. Closing hides it (the `WindowClosing` hook cancels). Only Quit
  ends the process.
- It hides on focus loss (`HideOnFocusLost`) and Esc. Anything that takes the focus hides it:
  - Use sheets, not native message dialogs.
  - The folder picker is the exception. Its result must still reach the user: show it when the panel reopens, or
    reopen the panel.
  - On Linux with focus-follows-mouse window managers Wails disables hide-on-blur, so Esc and the tray toggle must
    be enough to close it.
- Esc closes the innermost layer first: menu, then sheet, then the panel. The frontend handles it
  (`onEscape` in `PanelApp.tsx`, then `Panel.Hide`): do not bring back `HideOnEscape`, a window binding that skips the
  layers. Add each new layer there and test it in the real app.
- Work continues when the panel hides. Reopening shows the running or finished state, never a blank reset.
- Height follows the content through `FitHeight`. Measure the element that carries the padding.
  It caps the height to the screen's work area; `.panel-body` scrolls, header, sheet and footer stay put.
  - `SetSize` keeps the top-left corner on Windows, so `FitHeight` repositions the panel there after a resize.
- Position through the `SystemTray` (`AttachWindow`, `ShowWindow`), never with hand-computed coordinates. Check a
  second monitor, mixed DPI, a Windows icon in the overflow flyout and a taskbar that is not at the bottom.

### Main window (`app/window.go`)

- One instance, built when first opened: `OpenWindow(view)` shows and focuses it on that view (`""` keeps the
  current one). Closing hides it and keeps its state; Esc only closes a sheet.
- Add a view in `views.ts` and `MainApp.tsx`, and in `window.go` if Go opens it. An account's view is `account:<name>`.
- What only one view needs (an account's sessions) is loaded by that view, again after each snapshot, not added to it.
- macOS: the app is an accessory (`ActivationPolicyAccessory`, `LSUIElement`). Show the Dock icon only while the
  window is open (`showDockIcon` / `hideDockIcon`). They wait for the main thread: call them from a goroutine.
- Windows and Linux: do not set `HiddenOnTaskbar` on it. Wails quits there when the last window is *closed*: keep the
  hidden panel alive or set `DisableQuitOnLastWindowClosed`. On macOS
  `ApplicationShouldTerminateAfterLastWindowClosed` is already false by default.
- Remember its size and position, and bring it back on screen if its monitor is gone.
- For a simple dialog disable maximize. On macOS `MaximiseButtonState` and `FullscreenButtonState` drive the same
  green button: set both alike.
- `Cmd/Ctrl+W` closes the window, not the app.

## 3. Tray icon and menu

- The icon is drawn in Go (`tray.Icon`), filled by peak usage. Do not add image files for its states.
  - macOS: `SetTemplateIcon`, alpha only, so it follows the menu bar's appearance. No color, not even for errors.
  - Windows and Linux: `SetIcon` plus `SetDarkModeIcon`. On Linux Wails treats both as the same icon (the last call
    wins), so the one set last must read on light and dark panels.
- Show a state (stale data, error, signed out) by shape, and repeat it in the tooltip. Check it at 16 px.
- Never animate the icon for routine refreshes.
- Left click toggles the panel; right click opens the native menu. Some Linux hosts only open the menu, so **Show
  Klauds** stays its first item, and no essential action may depend on the left click.
- Keep the menu short: Show, Overview, Settings…, Refresh, Open Config Folder, Quit. Call `menu.Update()` after
  changing items at runtime.

## 4. Data and feedback

- Open instantly: render the last `Snapshot()` from memory, then refresh in the background. Never wait for disk,
  a process or the network before painting.
- Refreshing must not move things under the pointer: keep the card order, keep old values until new ones arrive,
  reserve room for values that come and go.
- Design every state: loading, CLI missing or outdated, no accounts, signed out, no limits yet, stale, error, and
  many accounts with long names.
- Unknown is not zero. Say "No limits yet" or "—", and show how old the data is ("Limits seen 2 hours ago").
- Every action answers within 100 ms: disable its control and show it as busy (`actions.report` with a key, and
  `Panel.exclusive` with the same key in Go, so both windows show it). Block
  only that account, not the whole panel.
- Success is a short inline notice. Failure is a sheet that stays until dismissed.
- Errors: first line says what failed and what to do next, with a button when there is one (Retry, Sign In, Run
  Setup). Command output goes below it as detail. No raw Go errors or stack traces as the headline.
- Use an OS notification only for something the user asked for that finished while the panel was hidden, or for a
  threshold they opted into. Never for refreshes.

## 5. Destructive and account-changing actions

- Confirm in a sheet that names the account and the effect. The button is the verb ("Sign Out"), and Cancel has the
  initial focus.
- When the CLI has a `--dry-run` (e.g. `klauds remove`), show its result before asking.
- Do not confirm actions that are reversible or harmless (Unpin, Remove route): say what changed in the notice.
- Emails, organizations and paths are personal data: keep them out of the tray label, tooltip and notifications. Use
  the account name.

## 6. Keyboard and accessibility

- Shortcuts use `Cmd` on macOS and `Ctrl` elsewhere, written as the OS does (`⌘R`, `Ctrl+R`) in the `title`.
  Taken: `1-9` new session, `R` refresh, `,` settings window, `Q` quit, `W` close the window. `Esc` is the panel's.
- A global hotkey must be off by default and configurable.
- Everything works without a mouse: visible `:focus-visible`, logical tab order, focus moves into a sheet when it opens
  and back to its trigger when it closes. Menus with `role="menu"` need arrow keys, Home and End.
- Icon-only buttons have an `aria-label`. Announce async results with `role="status"`, failures with `role="alert"`.
- A `title` tooltip only adds detail: never put needed information only there.
- Contrast: 4.5:1 for text, 3:1 for bars and control edges, in light and dark. For text use `--warn-text` and
  `--high-text`, not the bar colors; on accent backgrounds use `--on-accent`.
- Never signal by color alone: the 60 % and 80 % levels always come with the number.
- Respect `prefers-reduced-motion` (spinners, transitions) and Windows high contrast (`forced-colors`: bars drawn only
  with a background disappear).
- Click targets are at least 24 × 24 px.

## 7. Look

- Reuse the tokens and classes in `app/frontend/public/style.css`. New colors are variables defined for light and dark,
  never literals in a component.
- System font, 13 px base, `color-scheme: light dark`. No web fonts, UI kits or icon packs for a few glyphs.
- `font-variant-numeric: tabular-nums` on every number that changes: percentages, countdowns, tokens.
- Truncate long names, emails and paths with an ellipsis and put the full value in `title`. Shorten home to `~`.
- Keep a solid `--bg` behind text. If translucency is tried, it needs a solid fallback and a contrast check over light
  and dark wallpapers. On macOS a see-through webview needs `-tags private_mac_apis`.

## 8. Copy

- English, short, concrete. Use the CLI's words: account, session, pin, route, sync, shared config.
- Buttons and menu items are verbs in Title Case; sentences elsewhere. `…` means more input follows before it acts.
- Show tokens, not cost: on a subscription the cost is an estimate nobody pays. Format dates and relative times with `Intl`, through `format.ts`.

## 9. Before finishing a UI change

1. Right surface? Does it fit in 380 px with one account and with six?
2. Are loading, empty, stale, error and busy all handled?
3. Light and dark; keyboard only; reduced motion?
4. Esc closes one layer at a time; closing a window leaves the tray alive?
5. Does an action's result survive the panel hiding halfway?
6. Windows and Linux: click, position, resize, icon?
7. Logic in `internal/tray` with tests, not in `app/`? `make test lint` and the frontend type-check pass?

Report which platforms were checked in the running app and which were not. A browser preview does not prove tray,
focus, Esc or positioning behavior.
