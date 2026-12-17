# Klauds app: lighter panel and main window — plan

Status: U1 to U5 done, and of U6 the limit alert and resuming a session. Follows [app.md](app.md), "After 1.0.0". UX rules: `.claude/skills/wails-tray-ux`.

## Goal

- The panel stays a glance: limits and New Session per account, readable with six accounts.
- A main window holds what needs room: usage across accounts, one account in detail, folders, settings.
- Managing accounts and folders no longer needs the CLI or editing files.

Non-goals: opening sessions inside the app (they stay in a terminal), editing `settings.json` in the UI, plan limits from
the OAuth endpoint.

## Panel audit

Measured on the real frontend with mock data in Chrome, 380 px wide. "Source" means read in the code, not reproduced
in the running app.

| # | Finding | Evidence | Fix |
|---|---|---|---|
| 1 | The panel outgrows the screen: no maximum height and `overflow: hidden`, so the last cards and the footer (with Quit) are unreachable | Height: 2 accounts 527 px, 4 accounts 911, 6 accounts 1351; settings add about 230 | Cap to the work area, scroll the cards only |
| 2 | The "default" badge is wrong: its tooltip means the `*` route, but `isDefault` means "uses `~/.claude`". With `* personal` no card has it | Source, and a real config | In `tray.FromUsage`, derive it from the `*` route |
| 3 | Esc with a menu, sheet or settings open likely hides the whole panel: `HideOnEscape` is a window binding, and sheets and settings do not handle Esc | Source | Drop `HideOnEscape`; the frontend closes the top layer, then calls a `Hide` method |
| 4 | White on the dark accent (Done, Update, Run Setup, OK) is hard to read | 2.2:1 in dark | An `--on-accent` token |
| 5 | Secondary text is too faint: "updated", "Limits seen", shortcuts | 2.6:1 light, 3.5:1 dark | Raise `--faint` to 4.5:1 |
| 6 | The warning percentage and the open-sessions count are below 4.5:1 | 2.6:1 and 2.9:1 light; 4.3:1 and 3.8:1 dark | Separate text and bar colors |
| 7 | A failed refresh drops the cards and shows the raw Go error, with no way to act | Source, screenshot | Keep the last overview, mark it stale, say what failed, add Retry |
| 8 | On Windows the panel can grow behind the taskbar: `SetSize` keeps the top-left corner | Source | Reposition after a resize |
| 9 | Refresh, Settings and `⋯` are small targets | 18–24 × 20 px | 24 × 24 px minimum |
| 10 | Menus ignore the arrow keys, results are not announced, spinners ignore reduced motion | Source | Roving focus, `role="status"` / `"alert"`, media query |
| 11 | Quit, Setup and Open Config Folder take as much room as daily actions | Screenshot | Footer: Sync All and Open Klauds; the rest in a `⋯` menu |

### Lighter card

Move Today / 7 days to the window. Show "Limits seen" only when they are old. Put New Session on the header line, with
its folder list. Estimate: from about 220 px to about 130 px per account.

```
work  default  ● 2                 [＋ New ▾]  ⋯
work@example.com · Example Org
Session (5h)                resets in 1h 56m  42%
▓▓▓▓▓▓▓▓▓▓░░░░░░░░░░░░░░░
Week                         resets in 2d 7h  63%
▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓░░░░░░░░░░
```

## Main window

One window, 900 × 620 (minimum 720 × 480), with a sidebar. It opens from the panel footer, a card's `⋯` (on that
account), the tray menu, and `Cmd/Ctrl+,` (on Settings).

```
┌──────────────┬──────────────────────────────────────────┐
│ Overview     │ proactive            default  ● 2 open   │
│              │ email · organization          [New ▾] ⋯  │
│ ACCOUNTS     │                                          │
│ ● proactive  │ Limits      5h 42%        Week 63%       │
│ ● personal   │ Activity    Today · 7 days               │
│ ＋ Add…       │ Open now    folder · status · since      │
│              │ Recent      folder · model · tokens      │
│ Folders      │ Folders     routes and pins              │
│ Settings     │                                          │
└──────────────┴──────────────────────────────────────────┘
```

| View | Shows | Data |
|---|---|---|
| Overview | Table: account, login, open sessions, 5 h, week, today, 7 days; totals | Exists in `Snapshot` |
| Account | Identity, limits, open sessions with folder and status, recent sessions, folders, actions | Open sessions: `session.Lister` returns them, only the count is exposed. Recent sessions: the records exist, not exposed |
| Folders | Every route and pin with its account; "Which account runs here?" for a folder | Routes exist. `route.Resolver` answers the question. Pins are not indexed |
| Settings | General, Sessions (terminal), Updates (version, CLI state) | Exists |

Settings move here for good: two places to edit them would drift. The panel keeps the `⚙`, which opens the window.

### Design

- Same Vite bundle; the window loads `/?view=main`. Split `App.tsx` into `PanelApp` and `MainApp`, sharing the actions,
  sheets, formatting and tokens.
- Both windows get the same `snapshot` event. Busy state is React state in the panel today: move it to Go so that both show
  an action that is running and neither starts it twice.
- `p.window.Hide()` after opening a terminal applies to the panel only.
- Closing hides the window and keeps its state. `Cmd/Ctrl+W` closes it. Size and position are saved and checked against
  the current screens.
- Dock icon through `services/dock` while the window is open. Its macOS calls use `dispatch_sync` to the main queue: from
  the main thread they deadlock, so call them from a goroutine.
- The window needs an application menu on macOS, or Copy, Paste and `Cmd+W` do not work in it. Check it in the first PR.
- Detail is loaded per account on demand (`AccountDetail(name)`), not added to the 60 s snapshot.

## Phases

Each is one PR or more, and can ship alone.

### U1. Panel fixes
Findings 1 to 10. No new features.

As built:
- `FitHeight` caps the panel to the screen's work area less 24 px and returns that limit; the cards scroll in
  `.panel-body`. It is measured again on focus, since the panel can open on another screen. On Windows it repositions
  the panel after a resize.
- `HideOnEscape` is gone: the frontend closes the menu, the sheet or the settings first, then calls `Panel.Hide`.
- `isDefault` comes from the `*` route. `usage.AccountState.IsDefault` and the CLI's JSON are unchanged.
- A failed refresh keeps the last overview (`tray.FailedSnapshot`) and shows its age, the error and Retry.
- Menus are `position: fixed` (the scrolling cards would clip them), with arrow keys, Home and End.
- Checked in Chrome with mock data: 6 accounts at 860 px, Esc layers, focus, contrast, 24 px targets. Then by hand
  in the running app on macOS. Not checked yet: Windows and Linux.

### U2. Window, Overview and Settings
Window lifecycle on the three OSes, `MainApp`, the Overview table, settings moved. The panel gets the lighter card and
footer (finding 11) here, since Today / 7 days need the window first.

Two PRs: first the window and Settings, then the Overview and the lighter panel.

As built (window and Settings):
- `app/window.go`: the window is built when first opened, then hidden and shown. The sidebar has only Settings for now.
  It opens from `⚙`, `Cmd/Ctrl+,` and Settings… in the tray menu.
- Bounds go to `window.json`, next to `app.json`, once the window stays still. `tray.PlaceWindow` fits them to the
  current screens, or centers the window when its screen is gone.
- The Dock icon follows the window. The Dock calls are in `dock_darwin.go`: on Windows `services/dock` needs font
  modules and does nothing for the icon.
- macOS gets its own menu bar (Settings…, Close, Edit, Window) without Wails' Reload. A Dock click is handled here:
  Wails' own handler would show every hidden window, the panel too.
- No full screen on macOS: hiding a full-screen window may leave its empty space behind.
- Running actions are in Go (`tray.Running`) and travel in `Snapshot.busy`; an action already running is refused.
- Checked in Chrome with mock data, then by hand in the running app on macOS. Not checked yet: Windows and Linux.

As built (Overview and the lighter panel):
- `OpenWindow(view)` opens the window on `overview` or `settings`: in the URL when it is built, with the `view` event
  after that. Open Klauds and Overview (tray menu) go to the first; `⚙`, `Cmd/Ctrl+,` and Settings… to the second.
- The table has tokens and sessions per period (cost too at first, removed in U3), and totals added up in Go (`Overview.total`). Past logins with
  sessions in the last 7 days get a row and count in the totals. Open sessions of the account in `~/.claude` are not
  counted: the row says `—`.
- Lines changed are only in a cell's tooltip. The Overview has no actions: they come with the account detail (U3).
- "Limits seen" shows from one hour on, in the card and the table.
- A card went from about 220 px to 125 (145 with "Limits seen"); one account makes a 226 px panel.
- A menu opens above its button when there is no room below.
- The notices (update, CLI, setup, failed refresh) are shared by the panel and the Overview.
- Checked in Chrome with mock data, then by hand in the running app on macOS. Not checked yet: Windows and Linux.

### U3. Account detail
`core.AccountDetail`: open and recent sessions (up to 30 days: older records are deleted). Actions: New Session in a
folder, Sign In / Out, Sync, Login Status.

As built:
- The view is `account:<name>` for `OpenWindow`. It opens from the sidebar, the Overview row and Show Details in a card's
  `⋯`. An account that is gone falls back to the Overview.
- `core.AccountDetail` gives the open sessions and, without those, the ones of the last 30 days. The view reads it when it
  shows and after each snapshot, and keeps the old lists meanwhile. On two real accounts: 0.1 and 0.35 s.
- The window refreshes when it gets the focus, so a session just opened or a sign-in shows without waiting for the timer.
- An open session shows what runs it when it is not a terminal (Claude Desktop, VS Code, Agent SDK). The account in
  `~/.claude` lists its open sessions here, though the Overview does not count them.
- No cost anywhere in the app: on a subscription it is an API-equivalent estimate nobody pays, and half of the
  sessions do not report it. `klauds usage` still has it. Model ids read as in the status line ("Opus 5.5").
- Folders lists the routes only. Pins come with U4, and the view says they are missing.
- Checked in Chrome with mock data, then by hand in the running app on macOS (before the cost was removed). Not checked
  yet: Windows and Linux.

### U4. Folders
CLI and core first, then the view: `klauds unpin`, `klauds route add|remove|list`, and a record of the pins klauds writes.
Pins made before it, or by hand, are found only in recent folders; the view says so.

As built (CLI and core):
- The record is `state/pins` in the config home, one folder per line. The marker still names the account: a recorded
  folder without one is not listed, and `unpin` forgets it.
- `core.Folders` gives the routes and the known pins: the recorded ones, and markers in or above the folders of the
  sessions of the last 30 days. `core.Which` answers "Which account runs here?", `KLAUDS_ACCOUNT` aside.
- `route add` replaces the folder's route and says when a pin still wins. The `*` route stays with `klauds default`.
- Folders with spaces are quoted in `routes`. `remove` and `setup` did not read those quotes; now they do.

As built (view):
- Folders is above Settings in the sidebar, and behind Manage Folders in an account's view, which now lists its pins.
- Pins come first, as they win. A route that a pin makes useless says so, and an account that is gone is marked: claude
  does not start in those folders.
- Unpin and Remove do not ask: both can be undone. The notice says which account runs there now. Pin a Folder… and
  Add Route… pick the account, then the folder.
- The answer to "Which account runs here?" stays and is asked again after each change.
- The default account (`*`) is shown but not changed here: Make Default comes with U5.
- Checked in Chrome with mock data, then by hand in the running app on macOS. Not checked yet: Windows and Linux.

### U5. Accounts
Add Account… (name, then sync, then sign in through the terminal), Make Default, Remove Account… (shows the dry run, asks
for `--route-to` when it is the default, then confirms). `add` and `default` move from `internal/cli` to `core`.

As built:
- ＋ Add… is under the accounts in the sidebar. A wrong or taken name is answered in the sheet; after that the window goes to
  the new account, and a failed sync stops before the sign-in. With no accounts yet, Run Setup… is still the way.
- `add` refuses a dir that another account already uses: `Work` and `work` share one on macOS and Windows, and removing one
  would take the other's login.
- Make Default is in the account menu (card and view), and in Folders on the default account's row. It does not ask: it
  can be undone.
- Remove Account… is only in the account's view. The sheet shows the dry run, read again when the route-to account or the
  snapshot changes, and the known pins that name the account. With open sessions the button is off, as `remove` would refuse.
- Removing holds Sync All and the folder actions meanwhile. Its report stays on screen: it says where the backup is.
- Checked in Chrome with mock data, then by hand in the running app on macOS. Not checked yet: Windows and Linux.

### U6. Later, if wanted
- Alert when a limit passes 80 %, off by default, once per window. Built, see below.
- Daily usage chart. Not possible from today's data: records hold a running total per session with one timestamp.
  Tokens per day and model could come from the transcripts (a new `transcriptsVersion`); cost could not.
- Resume a recent session (`claude --resume <id>`) in its folder and account. Built, see below.

As built (limit alert):
- `tray.Alerts` decides after each refresh and remembers the reset time it alerted for, per account and limit, in
  `alerts.json` next to `app.json`: restarting the app does not repeat an alert. One that could not be sent stays due.
- The numbers are the ones a session last reported, so an account used only elsewhere does not alert.
- The notification has the account's name and the reset time; a click opens the account's view.
- Wails' notifications service is started when the alerts are first used, not registered with the app: where it cannot
  start (no bundle on macOS, no session bus on Linux) it would stop the app. macOS asks for permission when the setting is
  turned on; if it is refused, the setting stays off and says where to allow it.
- It adds `go-toast` to `go.mod`, used only on Windows.
- To try it on macOS, open a signed bundle with `open`, outside the temporary folders: macOS refuses the permission to a
  binary run directly, without asking.
- Checked in Chrome with mock data (the setting), then by hand on macOS. Not checked yet: Windows and Linux.

As built (resume):
- Resume is on each row of "Last 30 days" in an account's view and runs `klauds run <account> --resume <id>` in the terminal.
- It is off, and the row says why, when the folder is gone or the account has no transcript of the session.
- The folder is the last one the session was in, not always the one it started in. Claude Code 2.1.352 finds an id from any
  folder (checked with `claude -p --resume` and an isolated config).
- Checked in Chrome with mock data. Not checked yet: the running app.

## Testing

- `internal/tray`, `internal/core`: view models, default badge, stale overview, window bounds, account detail, pins record.
- Frontend: keep the mock used for the audit as a dev-only preview (1, 2 and 6 accounts; error; signed out; dark), so
  layout is checked without the app.
- By hand on each OS: Esc layers, resize, positioning, close and reopen, Dock / taskbar icon, quitting.

## Decisions

- Settings live only in the window (from U2).
- The window opens on request, never at start.
- Account detail (U3) goes before folders (U4).
- The app shows tokens, not cost (from U3).
