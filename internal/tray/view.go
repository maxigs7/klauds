// Package tray is the tray app's logic that needs no window: the overview as the panel shows it, the peak usage
// and the tray icon. cmd glue in app/ binds it to Wails.
package tray

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/usage"
)

// Overview is usage.Overview with plain types for the frontend: no raw JSON, no int/float tracking. Times are
// RFC 3339 strings as klauds writes them.
type Overview struct {
	GeneratedAt string    `json:"generatedAt"`
	ConfigHome  string    `json:"configHome"`
	Home        string    `json:"home"` // the user's home folder, shown as ~
	Accounts    []Account `json:"accounts"`
	// Retired are past logins that still have sessions in the last days; they count in Total.
	Retired []Retired `json:"retired"`
	Total   Total     `json:"total"`
}

// Retired is a login that is no longer an account: only its activity is known.
type Retired struct {
	Name     string   `json:"name"`
	Activity Activity `json:"activity"`
}

// Total adds up every account and past login.
type Total struct {
	// Sessions are the open ones, of the accounts where that is known; nil when it is of none.
	Sessions *int   `json:"sessions"`
	Today    Totals `json:"today"`
	Week     Totals `json:"week"`
}

// Account is one account card.
type Account struct {
	Name      string `json:"name"`
	ConfigDir string `json:"configDir"`
	// IsDefault is set on the account of the "*" route, which runs claude where no other route matches. It is not
	// usage.AccountState.IsDefault: that one says the account lives in ~/.claude.
	IsDefault    bool     `json:"isDefault"`
	Email        *string  `json:"email"`
	Organization *string  `json:"organization"`
	Sessions     *int     `json:"sessions"`
	Routes       []string `json:"routes"`
	RecentDirs   []string `json:"recentDirs"`
	// SessionFolders are where New Session offers to open: recent folders, then route prefixes, never "*".
	SessionFolders   []string `json:"sessionFolders"`
	SettingsOverride *string  `json:"settingsOverride"`
	Limits           *Limits  `json:"limits"`
	Activity         Activity `json:"activity"`
}

// Limits are the plan limits a session last reported.
type Limits struct {
	FiveHour  *Window `json:"fiveHour"`
	SevenDay  *Window `json:"sevenDay"`
	UpdatedAt string  `json:"updatedAt"`
}

// Window is one plan limit: used percent and when it resets.
type Window struct {
	Used        float64 `json:"used"`
	ResetsAt    *string `json:"resetsAt"`
	ResetPassed bool    `json:"resetPassed"`
}

// Activity is the account's recent sessions.
type Activity struct {
	Today      Totals  `json:"today"`
	Week       Totals  `json:"week"`
	LastActive *string `json:"lastActive"`
}

// Totals adds up the sessions of a period.
type Totals struct {
	Sessions     int     `json:"sessions"`
	CostUSD      float64 `json:"costUsd"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	LinesAdded   int64   `json:"linesAdded"`
	LinesRemoved int64   `json:"linesRemoved"`
}

// Snapshot is what the panel shows after a refresh: the overview, or why there is none.
type Snapshot struct {
	Overview *Overview `json:"overview"`
	// Error is the message of a failed refresh: Overview is then the last good one, if any. NeedsSetup is set when
	// there are no accounts yet.
	Error      string `json:"error"`
	NeedsSetup bool   `json:"needsSetup"`
	// Update is the last release check; nil before the first one.
	Update *UpdateInfo `json:"update"`
	// CLI is the bundled klauds against the installed one: CLIReady, CLIMissing or CLIOutdated.
	CLI string `json:"cli"`
	// Busy are the keys of the actions in progress, so every window shows them.
	Busy []string `json:"busy"`
}

// FailedSnapshot is the snapshot after a refresh that failed with message: it keeps the last good overview, unless
// there are no accounts any more.
func FailedSnapshot(last Snapshot, message string, needsSetup bool) Snapshot {
	snap := Snapshot{Error: message, NeedsSetup: needsSetup}
	if !needsSetup {
		snap.Overview = last.Overview
	}

	return snap
}

// UpdateInfo is a release check: this build's version against the latest release's.
type UpdateInfo struct {
	Current string `json:"current"`
	Latest  string `json:"latest"`
	Newer   bool   `json:"newer"` // Latest is newer than Current
	Error   string `json:"error"`
}

// FromUsage converts the overview klauds builds into the panel's; home expands "~" in routes.
func FromUsage(o usage.Overview, home string) Overview {
	out := Overview{GeneratedAt: o.GeneratedAt, ConfigHome: o.ConfigHome, Home: home, Accounts: make([]Account, 0, len(o.Accounts)), Retired: []Retired{}}

	for _, a := range o.Accounts {
		acct := Account{
			Name: a.Name, ConfigDir: a.ConfigDir, IsDefault: slices.Contains(a.Routes, "*"),
			Email: rawString(a.Email), Organization: rawString(a.Organization),
			Sessions: a.Sessions, Routes: nonNil(a.Routes), RecentDirs: nonNil(a.RecentDirs),
			SettingsOverride: a.SettingsOverride, SessionFolders: sessionFolders(a, home),
			Activity: activity(a.Activity),
		}

		if l := a.Limits; l != nil {
			acct.Limits = &Limits{FiveHour: window(l.FiveHour), SevenDay: window(l.SevenDay), UpdatedAt: l.UpdatedAt}
		}

		out.Accounts = append(out.Accounts, acct)
		out.Total.add(acct.Activity)

		if acct.Sessions != nil {
			open := *acct.Sessions
			if out.Total.Sessions != nil {
				open += *out.Total.Sessions
			}

			out.Total.Sessions = &open
		}
	}

	for _, r := range o.Retired {
		if r.Activity.Week.Sessions == 0 {
			continue
		}

		past := Retired{Name: r.Name, Activity: activity(r.Activity)}
		out.Retired = append(out.Retired, past)
		out.Total.add(past.Activity)
	}

	return out
}

func (t *Total) add(a Activity) {
	t.Today = t.Today.plus(a.Today)
	t.Week = t.Week.plus(a.Week)
}

func (t Totals) plus(o Totals) Totals {
	return Totals{
		Sessions: t.Sessions + o.Sessions, CostUSD: t.CostUSD + o.CostUSD,
		InputTokens: t.InputTokens + o.InputTokens, OutputTokens: t.OutputTokens + o.OutputTokens,
		LinesAdded: t.LinesAdded + o.LinesAdded, LinesRemoved: t.LinesRemoved + o.LinesRemoved,
	}
}

// Peak is the highest usage in percent of limit (a Settings.UsageLimit) over every account, nil when none is known:
// windows that reset since they were seen say nothing about usage now.
func (o Overview) Peak(limit string) *float64 {
	var best *float64

	for _, a := range o.Accounts {
		if a.Limits == nil {
			continue
		}

		windows := []*Window{a.Limits.FiveHour, a.Limits.SevenDay}

		switch limit {
		case LimitFiveHour:
			windows = windows[:1]
		case LimitSevenDay:
			windows = windows[1:]
		}

		for _, w := range windows {
			if w == nil || w.ResetPassed {
				continue
			}

			if best == nil || w.Used > *best {
				used := w.Used
				best = &used
			}
		}
	}

	return best
}

func sessionFolders(a usage.AccountState, home string) []string {
	out := []string{}

	add := func(dir string) {
		if dir != "" && dir != "*" && !slices.Contains(out, dir) {
			out = append(out, dir)
		}
	}

	for _, d := range a.RecentDirs {
		add(d)
	}

	for _, r := range a.Routes {
		if r == "~" {
			r = home
		} else if rest, ok := strings.CutPrefix(r, "~/"); ok {
			r = filepath.Join(home, rest)
		}

		add(r)
	}

	return out
}

func window(w *usage.Window) *Window {
	if w == nil {
		return nil
	}

	return &Window{Used: w.Used.F, ResetsAt: w.ResetsAt, ResetPassed: w.ResetPassed}
}

func activity(a usage.Activity) Activity {
	return Activity{Today: totals(a.Today), Week: totals(a.Week), LastActive: a.LastActive}
}

func totals(t usage.Totals) Totals {
	return Totals{
		Sessions: t.Sessions, CostUSD: t.CostUSD.F,
		InputTokens: int64(t.InputTokens.F), OutputTokens: int64(t.OutputTokens.F),
		LinesAdded: int64(t.LinesAdded.F), LinesRemoved: int64(t.LinesRemoved.F),
	}
}

// rawString reads a JSON string; null, a missing value or anything else is nil.
func rawString(raw json.RawMessage) *string {
	var s *string
	if json.Unmarshal(raw, &s) != nil {
		return nil
	}

	return s
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}

	return s
}
