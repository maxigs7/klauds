package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

func TestDesktopOwners(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	p := config.Paths{Home: filepath.Join(home, "cfg"), UserHome: home}
	projects := filepath.Join(home, ".claude", "projects", "-p")
	desktop := filepath.Join(home, "desktop")
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	accts := []config.Account{{Name: "now", Dir: filepath.Join(home, "now")}}

	// Desktop and the account are signed in as u-now; the sessions before that were u-past's.
	for _, f := range []string{filepath.Join(home, "now", ".claude.json"), filepath.Join(home, ".claude.json")} {
		writeFile(t, f, `{"oauthAccount":{"accountUuid":"u-now"}}`)
	}

	listed := func(uuid, sid string, activity int64, written time.Time, extra string) {
		t.Helper()

		f := filepath.Join(desktop, "claude-code-sessions", uuid, "org", "local_"+sid+".json")
		writeFile(t, f, `{"cliSessionId":"`+sid+`","lastActivityAt":`+itoa(activity)+extra+`}`)

		if err := os.Chtimes(f, written, written); err != nil {
			t.Fatal(err)
		}
	}

	day := func(d int) time.Time { return time.Date(2026, 12, d, 0, 0, 0, 0, time.UTC) }

	listed("u-now", "mine", 5, day(9), "")
	listed("u-past", "past", 5, day(5), `,"priorCliSessionIds":["before"]`)
	listed("u-past", "copied", 5, day(5), "") // same activity: the older file is the original
	listed("u-now", "copied", 5, day(11), "")
	listed("u-past", "continued", 5, day(5), "")
	listed("u-now", "continued", 9, day(11), "")
	writeFile(t, filepath.Join(desktop, "claude-code-sessions", "u-now", "org", "local_bad.json"), `[]`)

	want := map[string]string{
		"mine": "now", "past": "", "before": "", "copied": "", "continued": "now",
		"unlisted": "", // Desktop ran it and does not list it
		"terminal": "now",
	}

	for sid := range want {
		line := assistant("m", "2026-12-12T14:00:00Z", 1, 0, 0, 1)
		if sid != "terminal" {
			line = strings.Replace(line, `"cwd"`, `"entrypoint":"claude-desktop","cwd"`, 1)
		}

		writeFile(t, filepath.Join(projects, sid+".jsonl"), line)
	}

	b := Builder{Paths: p, Now: func() time.Time { return now }, Sessions: func(string) int { return 0 }, DesktopDir: desktop}

	check := func() {
		t.Helper()

		sessions := b.transcriptSessions(accts, epoch(now))
		for sid, name := range want {
			if s := sessions[sid]; s == nil || s.owner != name {
				t.Errorf("%s: %+v, want owner %q", sid, s, name)
			}
		}
	}

	check()

	unknown := b.UnknownOwners(accts)
	if len(unknown) != 1 || unknown[0].UUID != "u-past" || unknown[0].Sessions != 3 {
		t.Fatalf("unknown owners: %+v", unknown)
	}

	if got, want := unknown[0].Describe(home, time.UTC), "u-past  3 sessions, 2026-12-12, in /p"; got != want {
		t.Errorf("describe = %q, want %q", got, want)
	}

	if o := b.Build(accts); o.Retired != nil {
		t.Errorf("retired without an owners file: %+v", o.Retired)
	}

	if err := config.SetOwner(p, "u-past", "old"); err != nil {
		t.Fatal(err)
	}

	want["past"], want["before"], want["copied"] = "old", "old", "old"

	check()

	if unknown := b.UnknownOwners(accts); len(unknown) != 0 {
		t.Errorf("still unknown: %+v", unknown)
	}

	o := b.Build(accts)
	if len(o.Retired) != 1 || o.Retired[0].Name != "old" || o.Retired[0].Activity.Week.Sessions != 3 || o.Accounts[0].Activity.Week.Sessions != 3 {
		t.Errorf("overview: %+v", o)
	}

	if text := Render(o, Style{}, false, home); !strings.Contains(text, "old         no longer an account\n  Today         3 sessions") {
		t.Errorf("render:\n%s", text)
	}

	// An owner can be named after an account: its sessions are that account's.
	if err := config.SetOwner(p, "u-past", "now"); err != nil {
		t.Fatal(err)
	}

	if o := b.Build(accts); o.Retired != nil || o.Accounts[0].Activity.Week.Sessions != 6 {
		t.Errorf("owner named after an account: %+v", o)
	}

	// Without a list (Desktop not installed, or too old) its sessions are the ~/.claude login's.
	b.DesktopDir = filepath.Join(home, "none")
	if s := b.transcriptSessions(accts, epoch(now))["unlisted"]; s.owner != "now" {
		t.Errorf("no list: owner %q", s.owner)
	}
}

func TestDesktopDir(t *testing.T) {
	t.Parallel()

	env := map[string]string{"APPDATA": "roaming", "XDG_CONFIG_HOME": "xdg"}
	dirs := map[string]string{
		"darwin":  filepath.Join("h", "Library", "Application Support", "Claude"),
		"windows": filepath.Join("roaming", "Claude"),
		"linux":   filepath.Join("xdg", "Claude"),
	}

	for goos, want := range dirs {
		if got := DesktopDir(goos, "h", func(k string) string { return env[k] }); got != want {
			t.Errorf("%s: %q, want %q", goos, got, want)
		}
	}
}
