package tray

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestAlerts(t *testing.T) {
	t.Parallel()

	const reset = "2026-12-17T14:30:00Z"

	one := func(used float64, resetsAt string) Overview {
		return Overview{Accounts: []Account{{Name: "work", Limits: &Limits{FiveHour: &Window{Used: used, ResetsAt: &resetsAt}}}}}
	}

	path := AlertsFile(t.TempDir())

	a, err := LoadAlerts(path)
	if err != nil || len(a) != 0 {
		t.Fatalf("missing file = %v, %v", a, err)
	}

	if due := a.Due(one(79.9, reset)); len(due) != 0 {
		t.Errorf("below the limit = %+v", due)
	}

	due := a.Due(one(83.4, reset))
	if len(due) != 1 || due[0].Account != "work" || due[0].Title != "work: session (5h) limit at 83%" {
		t.Fatalf("due = %+v", due)
	}

	at, _ := time.Parse(time.RFC3339, reset)
	if want := "Resets " + at.Local().Format("15:04") + "."; due[0].Body != want {
		t.Errorf("body = %q, want %q", due[0].Body, want)
	}

	// Until it is sent, it stays due.
	if again := a.Due(one(90, reset)); len(again) != 1 {
		t.Errorf("not sent = %+v", again)
	}

	a.Sent(due[0])

	if err := a.Save(path); err != nil {
		t.Fatal(err)
	}

	if a, err = LoadAlerts(path); err != nil {
		t.Fatal(err)
	}

	for name, tt := range map[string]struct {
		overview Overview
		want     int
	}{
		"same window":         {one(95, reset), 0},
		"reset moved a bit":   {one(95, "2026-12-17T14:30:01Z"), 0},
		"next window":         {one(85, "2026-12-17T19:30:00Z"), 1},
		"other account":       {Overview{Accounts: []Account{{Name: "me", Limits: &Limits{FiveHour: &Window{Used: 80}}}}}, 1},
		"window reset":        {Overview{Accounts: []Account{{Name: "me", Limits: &Limits{FiveHour: &Window{Used: 99, ResetPassed: true}}}}}, 0},
		"week, no reset time": {Overview{Accounts: []Account{{Name: "work", Limits: &Limits{SevenDay: &Window{Used: 80}}}}}, 1},
		"no limits":           {Overview{Accounts: []Account{{Name: "work"}}}, 0},
	} {
		if got := a.Due(tt.overview); len(got) != tt.want {
			t.Errorf("%s: due = %+v, want %d", name, got, tt.want)
		}
	}
}

func TestAlertsBrokenFile(t *testing.T) {
	t.Parallel()

	path := AlertsFile(t.TempDir())
	if err := (Alerts{}).Save(path); err != nil {
		t.Fatal(err)
	}

	for _, text := range []string{"{", "null"} {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}

		a, _ := LoadAlerts(path)
		a.Sent(LimitAlert{ID: "x"}) // usable, not nil

		if len(a) != 1 {
			t.Errorf("%q = %v", strings.TrimSpace(text), a)
		}
	}
}
