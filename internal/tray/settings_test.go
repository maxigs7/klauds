package tray

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestTerminalChoice(t *testing.T) {
	t.Parallel()

	l, _ := Terminal("windows", PowerShell, `C:\`, []string{"klauds"}, found("wt.exe"), env(nil))
	if l.Args[0] != "powershell.exe" {
		t.Errorf("windows powershell choice = %q", l.Args)
	}

	l, _ = Terminal("linux", "konsole", "/", []string{"klauds"}, found("konsole", "foot"), env(map[string]string{"TERMINAL": "foot"}))
	if l.Args[0] != "/usr/bin/konsole" {
		t.Errorf("linux konsole choice = %q, want it before $TERMINAL", l.Args)
	}

	l, _ = Terminal("linux", "kitty", "/", []string{"klauds"}, found("xterm"), env(nil))
	if l.Args[0] != "/usr/bin/xterm" {
		t.Errorf("linux missing choice = %q, want the first one found", l.Args)
	}
}

func TestTerminalOptions(t *testing.T) {
	t.Parallel()

	ids := func(opts []TerminalOption) []string {
		out := make([]string, len(opts))
		for i, o := range opts {
			out[i] = o.ID
		}

		return out
	}

	mac := TerminalOptions("darwin", func(app string) bool { return app == "Ghostty" }, found())
	if got := ids(mac); !slices.Equal(got, []string{"", "Ghostty"}) || mac[0].Name != "Terminal" {
		t.Errorf("darwin = %v", mac)
	}

	win := TerminalOptions("windows", nil, found("wt.exe"))
	if got := ids(win); !slices.Equal(got, []string{"", PowerShell}) || win[0].Name != "Windows Terminal" {
		t.Errorf("windows = %v", win)
	}

	if got := ids(TerminalOptions("linux", nil, found("xterm", "konsole"))); !slices.Equal(got, []string{"", "konsole", "xterm"}) {
		t.Errorf("linux = %v", got)
	}
}

func TestSettings(t *testing.T) {
	t.Parallel()

	path := SettingsFile(t.TempDir())

	s, err := LoadSettings(path)
	if err != nil || s != DefaultSettings() {
		t.Fatalf("missing file = %+v, %v; want defaults", s, err)
	}

	want := Settings{Terminal: "iTerm", RefreshSeconds: 120, ShowPercentage: true, UsageLimit: LimitSevenDay, AlertLimits: true}
	if err := SaveSettings(path, want); err != nil {
		t.Fatal(err)
	}

	if s, err = LoadSettings(path); err != nil || s != want {
		t.Errorf("round trip = %+v, %v; want %+v", s, err, want)
	}

	if err := os.WriteFile(path, []byte(`{"terminal":"Warp","refreshSeconds":5}`), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err = LoadSettings(path)
	if err != nil || s.Terminal != "Warp" || s.RefreshSeconds != MinRefresh || s.UsageLimit != LimitFiveHour || !s.CheckUpdates || s.AlertLimits {
		t.Errorf("partial file = %+v, %v; want Warp, %d s, missing fields at their defaults", s, err, MinRefresh)
	}

	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}

	if s, err = LoadSettings(path); err == nil || s != DefaultSettings() {
		t.Errorf("broken file = %+v, %v; want defaults and an error", s, err)
	}

	if got := (Settings{RefreshSeconds: 99999}).Normalized().RefreshSeconds; got != MaxRefresh {
		t.Errorf("max refresh = %d", got)
	}

	if got := (Settings{UsageLimit: "monthly"}).Normalized().UsageLimit; got != LimitFiveHour {
		t.Errorf("unknown usage limit = %q, want %q", got, LimitFiveHour)
	}

	if filepath.Base(path) != "app.json" {
		t.Errorf("settings file = %s", path)
	}
}
