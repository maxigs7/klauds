package usage

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const bar = 20

// Style wraps text in ANSI codes when On (a terminal, no NO_COLOR, not --json).
type Style struct{ On bool }

func (s Style) c(code, text string) string {
	if !s.On {
		return text
	}

	return "\033[" + code + "m" + text + "\033[0m"
}

// Dim is text in the dim style.
func Dim(st Style, text string) string { return st.c("2", text) }

func colorFor(pct float64) string {
	switch {
	case pct >= 80:
		return "31"
	case pct >= 60:
		return "33"
	default:
		return "32"
	}
}

func parseISO(s string) time.Time {
	t, _ := time.Parse("2006-01-02T15:04:05-07:00", s)

	return t
}

// until is the time left to when: "2d 3h", "4h 05m", "12m" or "now".
func until(when, now time.Time) string {
	left := int64(when.Sub(now).Seconds())
	if left <= 0 {
		return "now"
	}

	d, h, m := left/86400, left%86400/3600, left%3600/60

	switch {
	case d > 0:
		return fmt.Sprintf("%dd %dh", d, h)
	case h > 0:
		return fmt.Sprintf("%dh %02dm", h, m)
	default:
		return fmt.Sprintf("%dm", m)
	}
}

func ago(when, now time.Time) string {
	if now.Sub(when).Seconds() < 60 {
		return "just now"
	}

	return until(now, when) + " ago"
}

func tokens(n Num) string {
	switch {
	case n.F >= 1_000_000:
		return fmt.Sprintf("%.1fM", n.F/1e6)
	case n.F >= 1000:
		return Num{F: math.Floor(n.F / 1000), Float: n.Float}.String() + "k"
	default:
		return n.String()
	}
}

func totalsLine(t Totals) string {
	plural := "s"
	if t.Sessions == 1 {
		plural = ""
	}

	return fmt.Sprintf("%d session%s · %s tokens · ≈$%.2f · +%s/−%s", t.Sessions, plural,
		tokens(t.InputTokens.Add(t.OutputTokens)), t.CostUSD.F, t.LinesAdded, t.LinesRemoved)
}

// shortPath replaces the user's home with ~ (also before a '\' on Windows).
func shortPath(p, home string) string {
	if home != "" && (p == home || strings.HasPrefix(p, home+"/") || strings.HasPrefix(p, home+string(filepath.Separator))) {
		return "~" + p[len(home):]
	}

	return p
}

// truthy is Python truthiness of a JSON value (null, "", 0, false are false).
func truthy(raw json.RawMessage) (string, bool) {
	var v any
	if json.Unmarshal(raw, &v) != nil || v == nil {
		return "", false
	}

	switch x := v.(type) {
	case string:
		return x, x != ""
	case bool:
		return strconv.FormatBool(x), x
	case float64:
		return fmt.Sprint(x), x != 0
	default:
		return string(raw), true
	}
}

// Render is lib/claude_usage.py's dashboard; userHome shortens recent folders.
func Render(o Overview, st Style, details bool, userHome string) string {
	now := parseISO(o.GeneratedAt)
	lines := []string{st.c("1", "Claude accounts") + st.c("2", "  ·  "+now.Format("Mon 02 Jan 15:04")), ""}

	var hints []string

	for _, a := range o.Accounts {
		l, h := accountLines(a, st, details, now, userHome)
		lines, hints = append(lines, l...), append(hints, h...)
	}

	for _, r := range o.Retired {
		a := activityLines(AccountState{RecentDirs: r.RecentDirs, Activity: r.Activity}, st, details, now, userHome)
		if len(a) > 0 {
			lines = append(append(lines, st.c("1;36", fmt.Sprintf("%-12s", r.Name))+st.c("2", "no longer an account")), append(a, "")...)
		}
	}

	if len(hints) > 0 {
		lines = append(lines, st.c("1;33", "Near the limit"))
		for _, h := range hints {
			lines = append(lines, "  "+h)
		}

		lines = append(lines, "")
	}

	if !details {
		lines = append(lines, st.c("2", "(--details for 7-day activity and recent folders)"))
	}

	return strings.TrimRight(strings.Join(lines, "\n"), " \t\n\r\v\f")
}

// accountLines is one account's block (ending with a blank line) and its near-the-limit hints.
func accountLines(a AccountState, st Style, details bool, now time.Time, userHome string) (lines, hints []string) {
	email, signedIn := truthy(a.Email)

	who := "not signed in"

	if signedIn {
		org, ok := truthy(a.Organization)
		if !ok {
			org = "personal"
		}

		who = email + " · " + org
	}

	line := st.c("1;36", fmt.Sprintf("%-12s", a.Name)) + st.c("2", who)
	if a.Sessions != nil && *a.Sessions != 0 {
		line += st.c("32", fmt.Sprintf("  ● %d open", *a.Sessions))
	}

	lines = append(lines, line)

	switch {
	case a.Limits != nil:
		for _, w := range []struct {
			win   *Window
			label string
		}{{a.Limits.FiveHour, "Session (5h)"}, {a.Limits.SevenDay, "Week"}} {
			if w.win == nil {
				continue
			}

			l, hint := windowLine(a.Name, w.label, *w.win, st, now)
			lines = append(lines, l)

			if hint != "" {
				hints = append(hints, hint)
			}
		}

		lines = append(lines, st.c("2", "  limits seen "+ago(parseISO(a.Limits.UpdatedAt), now)))
	case signedIn:
		lines = append(lines, st.c("2", "  no plan limits recorded yet (they come from this account's status line)"))
	}

	lines = append(lines, activityLines(a, st, details, now, userHome)...)

	return append(lines, ""), hints
}

// windowLine is the bar of one plan limit, and a hint when it is at 80% or more.
func windowLine(account, label string, w Window, st Style, now time.Time) (line, hint string) {
	used := w.Used.F
	filled := min(bar, int(math.RoundToEven(used/100*bar)))
	b := st.c(colorFor(used), strings.Repeat("█", max(filled, 0))) + st.c("2", strings.Repeat("░", bar-filled))

	var resets time.Time
	if w.ResetsAt != nil {
		resets = parseISO(*w.ResetsAt)
	}

	reset := ""

	switch {
	case w.ResetPassed:
		reset = "reset since last seen"
	case w.ResetsAt != nil:
		reset = fmt.Sprintf("resets %s (in %s)", resets.Format("Mon 15:04"), until(resets, now))
	}

	line = fmt.Sprintf("  %-14s%s %s  %s  %s", label, b, st.c(colorFor(used), fmt.Sprintf("%3.0f%%", used)),
		st.c("2", fmt.Sprintf("%.0f%% left", math.Max(0, 100-used))), st.c("2", reset))

	if used >= 80 {
		hint = fmt.Sprintf("%s: %s at %.0f%%", account, strings.ToLower(label), used)
		if w.ResetsAt != nil {
			hint += ", resets in " + until(resets, now)
		}
	}

	return line, hint
}

func activityLines(a AccountState, st Style, details bool, now time.Time, userHome string) []string {
	var lines []string

	act := a.Activity
	if act.Today.Sessions > 0 {
		lines = append(lines, fmt.Sprintf("  %-14s%s", "Today", totalsLine(act.Today)))
	}

	if details && act.Week.Sessions > act.Today.Sessions {
		lines = append(lines, fmt.Sprintf("  %-14s%s", "7 days", totalsLine(act.Week)))
	}

	if act.Week.Sessions == 0 && act.LastActive != nil {
		lines = append(lines, st.c("2", "  last active "+ago(parseISO(*act.LastActive), now)))
	}

	if details && len(a.RecentDirs) > 0 {
		short := make([]string, len(a.RecentDirs))
		for i, d := range a.RecentDirs {
			short[i] = shortPath(d, userHome)
		}

		lines = append(lines, st.c("2", fmt.Sprintf("  %-14s", "Recent")+strings.Join(short, ", ")))
	}

	return lines
}
