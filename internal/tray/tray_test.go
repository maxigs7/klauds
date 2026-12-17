package tray

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/maxigs7/klauds/internal/usage"
)

func TestFromUsage(t *testing.T) {
	t.Parallel()

	resets := "2026-12-15T10:00:00Z"
	in := usage.Overview{
		GeneratedAt: "2026-12-14T12:00:00Z",
		ConfigHome:  "/cfg",
		Accounts: []usage.AccountState{
			{
				Name: "work", ConfigDir: "/u/.klauds/work",
				Email: json.RawMessage(`"ana@work.test"`), Organization: json.RawMessage(`"Work"`),
				Sessions: new(2), RecentDirs: []string{"/u/src/api"}, Routes: []string{"~/src", "*", "/u/src/api"},
				Limits: &usage.Limits{
					FiveHour:  &usage.Window{Used: usage.Num{F: 91}, ResetPassed: true},
					SevenDay:  &usage.Window{Used: usage.Num{F: 42.5, Float: true}, ResetsAt: &resets},
					UpdatedAt: "2026-12-14T11:00:00Z",
				},
				Activity: usage.Activity{
					Today: usage.Totals{Sessions: 1, CostUSD: usage.Num{F: 1.25, Float: true}, InputTokens: usage.Num{F: 1200}},
				},
			},
			{Name: "me", IsDefault: true, Email: json.RawMessage(`null`)},
			{Name: "fresh"},
		},
	}

	o := FromUsage(in, "/u")

	if o.GeneratedAt != in.GeneratedAt || o.ConfigHome != "/cfg" || o.Home != "/u" || len(o.Accounts) != 3 {
		t.Fatalf("overview = %+v", o)
	}

	work, me, fresh := o.Accounts[0], o.Accounts[1], o.Accounts[2]

	// "me" lives in ~/.claude, but the * route is work's.
	if !work.IsDefault || me.IsDefault || fresh.IsDefault {
		t.Errorf("default = %v / %v / %v, want only work", work.IsDefault, me.IsDefault, fresh.IsDefault)
	}

	if work.Email == nil || *work.Email != "ana@work.test" || work.Organization == nil || *work.Organization != "Work" {
		t.Errorf("work identity = %v / %v", work.Email, work.Organization)
	}

	if me.Email != nil || fresh.Email != nil || fresh.Organization != nil {
		t.Error("null or missing identity should be nil")
	}

	if fresh.Routes == nil || fresh.RecentDirs == nil {
		t.Error("lists should be empty, not nil (JSON [] for the frontend)")
	}

	if w := work.Limits.SevenDay; w.Used != 42.5 || w.ResetsAt == nil || *w.ResetsAt != resets {
		t.Errorf("seven day = %+v", w)
	}

	if work.Activity.Today.CostUSD != 1.25 || work.Activity.Today.InputTokens != 1200 {
		t.Errorf("today = %+v", work.Activity.Today)
	}

	if want := []string{"/u/src/api", filepath.Join("/u", "src")}; !slices.Equal(work.SessionFolders, want) {
		t.Errorf("session folders = %q, want %q", work.SessionFolders, want)
	}

	if fresh.SessionFolders == nil {
		t.Error("session folders should be empty, not nil")
	}
}

func TestFromUsageTotals(t *testing.T) {
	t.Parallel()

	used := func(today, week int) usage.Activity {
		of := func(n int) usage.Totals {
			return usage.Totals{
				Sessions: n, CostUSD: usage.Num{F: float64(n) / 2, Float: true},
				InputTokens: usage.Num{F: float64(n) * 100}, OutputTokens: usage.Num{F: float64(n) * 10},
				LinesAdded: usage.Num{F: float64(n) * 3}, LinesRemoved: usage.Num{F: float64(n)},
			}
		}

		return usage.Activity{Today: of(today), Week: of(week)}
	}

	o := FromUsage(usage.Overview{
		Accounts: []usage.AccountState{
			{Name: "work", Sessions: new(2), Activity: used(1, 4)},
			{Name: "home", Activity: used(0, 2)}, // ~/.claude: its open sessions are not counted
			{Name: "idle", Sessions: new(1)},
		},
		Retired: []usage.RetiredState{{Name: "old", Activity: used(0, 3)}, {Name: "gone"}},
	}, "/u")

	if len(o.Retired) != 1 || o.Retired[0].Name != "old" || o.Retired[0].Activity.Week.Sessions != 3 {
		t.Errorf("retired = %+v, want only old: gone has no sessions this week", o.Retired)
	}

	if o.Total.Sessions == nil || *o.Total.Sessions != 3 {
		t.Errorf("open sessions = %v, want 3", o.Total.Sessions)
	}

	if want := (Totals{Sessions: 1, CostUSD: 0.5, InputTokens: 100, OutputTokens: 10, LinesAdded: 3, LinesRemoved: 1}); o.Total.Today != want {
		t.Errorf("today = %+v, want %+v", o.Total.Today, want)
	}

	if want := (Totals{Sessions: 9, CostUSD: 4.5, InputTokens: 900, OutputTokens: 90, LinesAdded: 27, LinesRemoved: 9}); o.Total.Week != want {
		t.Errorf("week = %+v, want %+v", o.Total.Week, want)
	}

	none := FromUsage(usage.Overview{Accounts: []usage.AccountState{{Name: "home"}}}, "/u")
	if none.Total.Sessions != nil || none.Retired == nil {
		t.Errorf("unknown open sessions = %v, retired = %v, want nil and an empty list", none.Total.Sessions, none.Retired)
	}
}

func TestPeak(t *testing.T) {
	t.Parallel()

	accounts := func(limits ...*Limits) Overview {
		o := Overview{}
		for _, l := range limits {
			o.Accounts = append(o.Accounts, Account{Limits: l})
		}

		return o
	}
	two := accounts(
		&Limits{FiveHour: &Window{Used: 23}, SevenDay: &Window{Used: 30}},
		&Limits{FiveHour: &Window{Used: 25}, SevenDay: &Window{Used: 7}},
		nil,
	)
	reset := accounts(&Limits{FiveHour: &Window{Used: 91, ResetPassed: true}, SevenDay: &Window{Used: 42.5}})

	tests := []struct {
		name     string
		overview Overview
		limit    string
		want     *float64
	}{
		{"five hour", two, LimitFiveHour, new(25.0)},
		{"seven day", two, LimitSevenDay, new(30.0)},
		{"highest", two, LimitHighest, new(30.0)},
		{"reset window ignored", reset, LimitHighest, new(42.5)},
		{"only a reset window", reset, LimitFiveHour, nil},
		{"no limits", accounts(nil), LimitHighest, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.overview.Peak(tt.limit)
			if (got == nil) != (tt.want == nil) || got != nil && *got != *tt.want {
				t.Errorf("Peak(%q) = %v, want %v", tt.limit, got, tt.want)
			}
		})
	}
}

func alphaAt(t *testing.T, b []byte, gx, gy float64, s IconStyle) uint8 {
	t.Helper()

	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}

	if img.Bounds() != image.Rect(0, 0, s.Size, s.Size) {
		t.Fatalf("bounds = %v, want %dx%d", img.Bounds(), s.Size, s.Size)
	}

	// Grid units (y up) to pixels.
	unit := (grid + 2*s.Pad) / float64(s.Size)
	px := int(math.Floor((gx + s.Pad) / unit))
	py := int(math.Floor((grid - gy + s.Pad) / unit))
	_, _, _, a := img.At(px, py).RGBA()

	return uint8(a >> 8)
}

func TestIcon(t *testing.T) {
	t.Parallel()

	for _, s := range []IconStyle{MacTemplate, Light, Dark} {
		empty, full := Icon(nil, s), Icon(new(100.0), s)

		// Inside the head, low, away from the eyes: filled only when full.
		if a := alphaAt(t, empty, 6, 6, s); a != 0 {
			t.Errorf("size %d: empty head ink at (6,6) = %d", s.Size, a)
		}

		if a := alphaAt(t, full, 6, 6, s); a != 255 {
			t.Errorf("size %d: full head ink at (6,6) = %d", s.Size, a)
		}

		// The middle of an eye: solid above the fill, cut out of it.
		if a := alphaAt(t, empty, 9.1, 10.5, s); a != 255 {
			t.Errorf("size %d: eye on empty head = %d", s.Size, a)
		}

		if a := alphaAt(t, full, 9.1, 10.5, s); a != 0 {
			t.Errorf("size %d: eye on full head = %d", s.Size, a)
		}

		// Antenna tip and the corner outside the mark.
		if a := alphaAt(t, empty, 12, 20.4, s); a != 255 {
			t.Errorf("size %d: antenna tip = %d", s.Size, a)
		}

		if a := alphaAt(t, full, 1, 1, s); a != 0 {
			t.Errorf("size %d: outside corner = %d", s.Size, a)
		}
	}
}

func TestIconClampsUsage(t *testing.T) {
	t.Parallel()

	if !bytes.Equal(Icon(new(250.0), Light), Icon(new(100.0), Light)) {
		t.Error("usage above 100 should draw as 100")
	}

	if !bytes.Equal(Icon(new(-5.0), Light), Icon(nil, Light)) {
		t.Error("negative usage should draw as empty")
	}
}
