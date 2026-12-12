package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

func TestPyFloat(t *testing.T) {
	t.Parallel()

	for f, want := range map[float64]string{
		0: "0.0", 2: "2.0", 1.0 / 3: "0.3333333333333333", 1234567: "1234567.0", 1e16: "1e+16",
		1.5e-5: "1.5e-05", 0.0001: "0.0001", -3.25: "-3.25", 123456789012345680: "1.2345678901234568e+17",
	} {
		if got := (Num{F: f, Float: true}).String(); got != want {
			t.Errorf("Num(%v) = %q, want %q", f, got, want)
		}
	}
}

func TestNum(t *testing.T) {
	t.Parallel()

	n, _ := numOf(json.Number("3"))
	f, _ := numOf(json.Number("2.0"))

	if n.String() != "3" || f.String() != "2.0" || n.Add(n).String() != "6" || n.Add(f).String() != "5.0" {
		t.Errorf("int/float arithmetic: %s %s %s %s", n, f, n.Add(n), n.Add(f))
	}

	if _, ok := numOf("3"); ok {
		t.Error("string accepted as number")
	}

	if round4(0.12345) != 0.1235 && round4(0.12345) != 0.1234 {
		t.Errorf("round4 = %v", round4(0.12345))
	}
}

func TestToEpoch(t *testing.T) {
	t.Parallel()

	loc := time.FixedZone("X", -3*3600)
	want := float64(time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC).Unix())

	for _, v := range []any{
		json.Number("1767323045"), "1767323045", "2026-01-02T03:04:05Z", "2026-01-02T03:04:05+00:00",
		"2026-01-02T00:04:05-03:00", "2026-01-02T00:04:05", "2026-01-02 00:04:05.000",
	} {
		if got, ok := toEpoch(v, loc); !ok || got != want {
			t.Errorf("toEpoch(%v) = %v %v, want %v", v, got, ok, want)
		}
	}

	for _, v := range []any{nil, "", "soon", true} {
		if _, ok := toEpoch(v, loc); ok {
			t.Errorf("toEpoch(%v) accepted", v)
		}
	}
}

func TestStatusLine(t *testing.T) {
	t.Parallel()

	tests := []struct{ in, want string }{
		{`{"workspace":{"current_dir":"/a/proj"},"model":{"display_name":"Opus"},"rate_limits":{"five_hour":{"used_percentage":41.5},"seven_day":{"used_percentage":7.2}}}`, "proj · Opus · 5h 42% · 7d 7%"},
		{`{"cwd":"C:\\Users\\ana\\DEV\\app"}`, "app"},
		{`{"cwd":"/a/"}`, ""},
		{`{}`, ""},
	}

	for _, tt := range tests {
		if got, ok := StatusLine([]byte(tt.in)); !ok || got != tt.want {
			t.Errorf("StatusLine(%s) = %q %v, want %q", tt.in, got, ok, tt.want)
		}
	}

	if _, ok := StatusLine([]byte(`{"rate_limits":{"five_hour":{"used_percentage":"x"}}}`)); ok {
		t.Error("non-numeric percentage should print nothing, like jq's error")
	}
}

func TestRecordAndBuild(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	p := config.Paths{Home: filepath.Join(home, "cfg"), UserHome: home}
	accts := []config.Account{{Name: "work", Dir: filepath.Join(home, "w")}, {Name: "me", Dir: config.DefaultDir}}
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)

	if a, ok := AccountFor(accts, ""); !ok || a.Name != "me" {
		t.Fatalf("AccountFor default = %v %v", a, ok)
	}

	homeJSON, _ := json.Marshal(home)

	in := `{"session_id":"s","workspace":{"current_dir":` + string(homeJSON) + `},"cost":{"total_cost_usd":0.5},` +
		`"rate_limits":{"five_hour":{"used_percentage":90,"resets_at":` + itoa(now.Unix()+600) + `}}}`
	if err := Record(p, "work", []byte(in), now.Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{`{"session_id":".x"}`, `{"session_id":"a\\b"}`, `{}`, `[`} {
		if err := Record(p, "work", []byte(bad), now); err == nil {
			t.Errorf("Record(%s) accepted", bad)
		}
	}

	o := Builder{Paths: p, Now: func() time.Time { return now }, Sessions: func(string) int { return 2 }}.Build(accts)

	w := o.Accounts[0]
	if *w.Sessions != 2 || o.Accounts[1].Sessions != nil {
		t.Errorf("sessions: %v %v", w.Sessions, o.Accounts[1].Sessions)
	}

	if w.Limits == nil || w.Limits.FiveHour.Used.String() != "90.0" || *w.Limits.FiveHour.ResetsAt != "2026-12-12T15:10:00+00:00" {
		t.Fatalf("limits: %+v", w.Limits)
	}

	if w.Activity.Today.Sessions != 1 || w.Activity.Today.CostUSD.String() != "0.5" || len(w.RecentDirs) != 1 {
		t.Errorf("activity: %+v dirs %v", w.Activity, w.RecentDirs)
	}

	b, err := o.JSON()
	if err != nil || !strings.Contains(string(b), `"email": null,`) || !strings.Contains(string(b), `"routes": [],`) {
		t.Errorf("json: %v\n%s", err, b)
	}

	text := Render(o, Style{}, true, home)
	for _, want := range []string{"Session (5h)  ██████████████████░░  90%  10% left  resets Sat 15:10 (in 10m)", "Recent        ~", "work: session (5h) at 90%, resets in 10m"} {
		if !strings.Contains(text, want) {
			t.Errorf("render lacks %q:\n%s", want, text)
		}
	}

	if _, err := os.Stat(filepath.Join(Dir(p, "work"), "s.json")); err != nil {
		t.Error(err)
	}
}
