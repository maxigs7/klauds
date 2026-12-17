package usage

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

// keepDays is how long a session record is kept (by mtime) before overview deletes it.
const keepDays = 30

// Overview is the JSON of `klauds overview` / `klauds usage --json`. Field order is the wire order.
type Overview struct {
	GeneratedAt string         `json:"generated_at"`
	ConfigHome  string         `json:"config_home"`
	Accounts    []AccountState `json:"accounts"`
	// Retired are the names of the owners file that are not accounts, with the sessions they ran.
	Retired []RetiredState `json:"retired,omitempty"`
}

// RetiredState is an owner without an account: it has sessions in the shared history, but no login, routes or limits.
type RetiredState struct {
	Name       string   `json:"name"`
	RecentDirs []string `json:"recent_dirs"`
	Activity   Activity `json:"activity"`
}

// AccountState is one account of the overview.
type AccountState struct {
	Name             string          `json:"name"`
	ConfigDir        string          `json:"config_dir"`
	IsDefault        bool            `json:"is_default"`
	Email            json.RawMessage `json:"email"`
	Organization     json.RawMessage `json:"organization"`
	Sessions         *int            `json:"sessions"`
	Routes           []string        `json:"routes"`
	RecentDirs       []string        `json:"recent_dirs"`
	SettingsOverride *string         `json:"settings_override"`
	Limits           *Limits         `json:"limits"`
	Activity         Activity        `json:"activity"`
}

// Limits are the plan limits of the newest record that has any.
type Limits struct {
	FiveHour  *Window `json:"five_hour"`
	SevenDay  *Window `json:"seven_day"`
	UpdatedAt string  `json:"updated_at"`
}

// Window is one plan limit; a reset time already past means the window started over (used 0).
type Window struct {
	Used        Num     `json:"used"`
	ResetsAt    *string `json:"resets_at"`
	ResetPassed bool    `json:"reset_passed"`
}

// Activity sums the session records of today and of the last 7 days.
type Activity struct {
	Today      Totals  `json:"today"`
	Week       Totals  `json:"week"`
	LastActive *string `json:"last_active"`
}

// Totals is the sum of the records updated since a point in time.
type Totals struct {
	Sessions     int `json:"sessions"`
	CostUSD      Num `json:"cost_usd"`
	InputTokens  Num `json:"input_tokens"`
	OutputTokens Num `json:"output_tokens"`
	LinesAdded   Num `json:"lines_added"`
	LinesRemoved Num `json:"lines_removed"`
}

// Builder gathers the overview; Now and Sessions are fields so tests can pin them.
type Builder struct {
	Paths config.Paths
	Now   func() time.Time
	// DesktopDir is Claude Desktop's data dir, "" to leave its session list out.
	DesktopDir string
	// Sessions counts the open sessions of a config dir.
	Sessions func(configDir string) int
}

// Build is lib/klauds_overview.py's overview(). It deletes records older than 30 days, as that did.
func (b Builder) Build(accounts []config.Account) Overview {
	nowT := b.Now()
	now := epoch(nowT)
	y, m, d := nowT.Date()
	midnight := epoch(time.Date(y, m, d, 0, 0, 0, 0, nowT.Location()))

	routes := readTable(b.Paths.Routes())
	out := Overview{GeneratedAt: iso(now, nowT.Location()), ConfigHome: b.Paths.Home, Accounts: []AccountState{}}

	byAccount, retired := b.records(accounts, now)

	activity := func(records []record) Activity {
		return Activity{
			Today: totals(records, midnight), Week: totals(records, now-7*86400),
			LastActive: lastActive(records, nowT.Location()),
		}
	}

	for _, a := range accounts {
		dir := b.Paths.ConfigDir(a)
		records := byAccount[a.Name]
		email, org := identity(b.Paths, a)

		st := AccountState{
			Name: a.Name, ConfigDir: dir, IsDefault: a.IsDefault(), Email: email, Organization: org,
			Routes: []string{}, RecentDirs: recentDirs(records),
			Limits: limits(records, now, nowT.Location()), Activity: activity(records),
		}

		if !a.IsDefault() {
			n := b.Sessions(dir)
			st.Sessions = &n
		}

		for _, r := range routes {
			if r[1] == a.Name {
				st.Routes = append(st.Routes, r[0])
			}
		}

		if f := filepath.Join(b.Paths.Home, "settings."+a.Name+".json"); isFile(f) {
			st.SettingsOverride = &f
		}

		out.Accounts = append(out.Accounts, st)
	}

	for _, name := range retired {
		records := byAccount[name]
		out.Retired = append(out.Retired, RetiredState{Name: name, RecentDirs: recentDirs(records), Activity: activity(records)})
	}

	return out
}

// records are the sessions of the last 30 days by the account or past login that ran them, and the past logins:
// status line records (cost, lines, limits), with tokens and the sessions without one from the transcripts.
func (b Builder) records(accounts []config.Account, now float64) (map[string][]record, []string) {
	byAccount := map[string][]record{}
	for _, a := range accounts {
		byAccount[a.Name] = loadRecords(Dir(b.Paths, a.Name), now)
	}

	retired := b.retiredNames(accounts)
	for _, name := range retired {
		byAccount[name] = nil
	}

	withTranscripts(byAccount, b.transcriptSessions(accounts, now))

	return byAccount, retired
}

// JSON is json.dumps(indent=2, ensure_ascii=False) plus print's newline.
func (o Overview) JSON() ([]byte, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")

	err := enc.Encode(o)

	return buf.Bytes(), err
}

type record struct {
	updatedAt float64
	fields    map[string]any
}

func epoch(t time.Time) float64 { return float64(t.UnixNano()) / 1e9 }

// iso is datetime.fromtimestamp(ts).astimezone().isoformat(timespec="seconds").
func iso(ts float64, loc *time.Location) string {
	return time.Unix(int64(math.Floor(ts)), 0).In(loc).Format("2006-01-02T15:04:05-07:00")
}

func isFile(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.Mode().IsRegular()
}

func isDir(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.IsDir()
}

// readTable is the raw "<first> <second>" rows of a config file (routes keep their prefix as written).
func readTable(path string) [][2]string {
	b, err := os.ReadFile(path) // #nosec G304 -- klauds' own config file
	if err != nil {
		return nil
	}

	var rows [][2]string

	for line := range strings.SplitSeq(string(b), "\n") {
		if f := config.Fields(line); len(f) >= 2 && !strings.HasPrefix(f[0], "#") {
			rows = append(rows, [2]string{f[0], f[1]})
		}
	}

	return rows
}

// identity is the raw emailAddress / organizationName of oauthAccount, null when absent.
func identity(p config.Paths, a config.Account) (email, org json.RawMessage) {
	path := filepath.Join(a.Dir, ".claude.json")
	if a.IsDefault() {
		path = filepath.Join(p.UserHome, ".claude.json")
	}

	b, err := os.ReadFile(path) // #nosec G304 -- an account's own state file
	if err != nil {
		return nil, nil
	}

	var doc struct {
		OAuthAccount map[string]json.RawMessage `json:"oauthAccount"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil, nil
	}

	return doc.OAuthAccount["emailAddress"], doc.OAuthAccount["organizationName"]
}

func loadRecords(dir string, now float64) []record {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var out []record

	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".json") {
			continue
		}

		path := filepath.Join(dir, e.Name())

		info, err := os.Stat(path)
		if err != nil {
			continue
		}

		if now-epoch(info.ModTime()) > keepDays*86400 {
			_ = os.Remove(path)

			continue
		}

		b, err := os.ReadFile(path) // #nosec G304 -- records klauds wrote
		if err != nil {
			continue
		}

		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()

		var fields map[string]any
		if dec.Decode(&fields) != nil || fields == nil {
			continue
		}

		if n, ok := numOf(fields["updated_at"]); ok {
			out = append(out, record{updatedAt: n.F, fields: fields})
		}
	}

	return out
}

// newestFirst returns records sorted by updated_at, newest first (stable, like Python's sorted).
func newestFirst(records []record) []record {
	s := append([]record(nil), records...)
	sort.SliceStable(s, func(i, j int) bool { return s[i].updatedAt > s[j].updatedAt })

	return s
}

// toEpoch reads a reset time: a number, a numeric string, or an ISO 8601 time (naive = local).
func toEpoch(v any, loc *time.Location) (float64, bool) {
	if n, ok := numOf(v); ok {
		return n.F, true
	}

	s, ok := v.(string)
	if !ok || s == "" {
		return 0, false
	}

	if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		return f, true
	}

	s = strings.Replace(s, "Z", "+00:00", 1)
	for _, layout := range []string{"2006-01-02T15:04:05.999999999-07:00", "2006-01-02 15:04:05.999999999-07:00", "2006-01-02T15:04:05-07:00", "2006-01-02 15:04:05-07:00"} {
		if t, err := time.Parse(layout, s); err == nil {
			return epoch(t), true
		}
	}

	for _, layout := range []string{"2006-01-02T15:04:05.999999999", "2006-01-02 15:04:05.999999999", "2006-01-02T15:04", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, loc); err == nil {
			return epoch(t), true
		}
	}

	return 0, false
}

func window(raw any, now float64, loc *time.Location) *Window {
	m, ok := raw.(map[string]any)
	if !ok || m["used_percentage"] == nil {
		return nil
	}

	used, ok := numOf(m["used_percentage"])
	if !ok {
		s, isStr := m["used_percentage"].(string)
		f, err := strconv.ParseFloat(strings.TrimSpace(s), 64)

		if !isStr || err != nil {
			return nil
		}

		used = Num{F: f}
	}

	used.Float = true

	resets, ok := toEpoch(m["resets_at"], loc)
	if ok && resets <= now {
		return &Window{Used: Num{Float: true}, ResetPassed: true}
	}

	w := &Window{Used: used}

	if ok {
		s := iso(resets, loc)
		w.ResetsAt = &s
	}

	return w
}

func limits(records []record, now float64, loc *time.Location) *Limits {
	for _, r := range newestFirst(records) {
		rl, ok := r.fields["rate_limits"].(map[string]any)
		if !ok {
			continue
		}

		five, week := window(rl["five_hour"], now, loc), window(rl["seven_day"], now, loc)
		if five != nil || week != nil {
			return &Limits{FiveHour: five, SevenDay: week, UpdatedAt: iso(r.updatedAt, loc)}
		}
	}

	return nil
}

func totals(records []record, since float64) Totals {
	var t Totals

	for _, r := range records {
		if r.updatedAt < since {
			continue
		}

		t.Sessions++

		for key, dst := range map[string]*Num{
			"cost_usd": &t.CostUSD, "input_tokens": &t.InputTokens, "output_tokens": &t.OutputTokens,
			"lines_added": &t.LinesAdded, "lines_removed": &t.LinesRemoved,
		} {
			if n, ok := numOf(r.fields[key]); ok {
				*dst = dst.Add(n)
			}
		}
	}

	t.CostUSD = Num{F: round4(t.CostUSD.F), Float: true}

	return t
}

func recentDirs(records []record) []string {
	seen := []string{}

	for _, r := range newestFirst(records) {
		cwd, ok := r.fields["cwd"].(string)
		if !ok || slices.Contains(seen, cwd) || !isDir(cwd) {
			continue
		}

		if seen = append(seen, cwd); len(seen) == 5 {
			break
		}
	}

	return seen
}

func lastActive(records []record, loc *time.Location) *string {
	if len(records) == 0 {
		return nil
	}

	newest := newestFirst(records)[0].updatedAt
	s := iso(newest, loc)

	return &s
}
