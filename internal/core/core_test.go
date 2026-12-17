package core

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/session"
)

func newKlauds(t *testing.T, accounts string) (Klauds, string) {
	t.Helper()

	root := t.TempDir()
	cfg, user := filepath.Join(root, "cfg"), filepath.Join(root, "u")

	for _, d := range []string{cfg, filepath.Join(user, ".klauds", "work")} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	if accounts != "" {
		if err := os.WriteFile(filepath.Join(cfg, "accounts"), []byte(accounts), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	env := map[string]string{"KLAUDS_HOME": cfg, "HOME": user, "USERPROFILE": user}
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	return Klauds{
		Getenv: func(k string) string { return env[k] },
		Environ: func() []string {
			out := make([]string, 0, len(env))
			for k, v := range env {
				out = append(out, k+"="+v)
			}

			return out
		},
		Getwd: func() (string, error) { return user, nil },
		Now:   func() time.Time { return now },
		Sessions: func(string) ([]session.Session, error) {
			return []session.Session{{PID: 1, SessionID: "first", StartedAt: 1000}, {PID: 2, SessionID: "second", StartedAt: 2000}}, nil
		},
	}, cfg
}

func TestOverview(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "work ~/.klauds/work\nme default\n")

	o, err := k.Overview()
	if err != nil {
		t.Fatal(err)
	}

	if o.ConfigHome != cfg {
		t.Errorf("ConfigHome = %q, want %q", o.ConfigHome, cfg)
	}

	if len(o.Accounts) != 2 {
		t.Fatalf("accounts = %d, want 2", len(o.Accounts))
	}

	work, me := o.Accounts[0], o.Accounts[1]
	if work.Name != "work" || me.Name != "me" || !me.IsDefault || work.IsDefault {
		t.Errorf("accounts = %q (default %v), %q (default %v)", work.Name, work.IsDefault, me.Name, me.IsDefault)
	}

	if work.Sessions == nil || *work.Sessions != 2 {
		t.Errorf("work sessions = %v, want 2 (the pinned ones)", work.Sessions)
	}
}

func TestOverviewWithoutAccounts(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "")

	_, err := k.Overview()

	var missing *NoAccountsError
	if !errors.As(err, &missing) || missing.File != filepath.Join(cfg, "accounts") {
		t.Fatalf("err = %v, want NoAccountsError for %s", err, filepath.Join(cfg, "accounts"))
	}

	if !errors.Is(err, config.ErrNoAccounts) {
		t.Error("NoAccountsError does not unwrap to config.ErrNoAccounts")
	}

	want := "missing " + filepath.Join(cfg, "accounts") + " (run `klauds setup`)"
	if err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}
}

func TestUsageDefaults(t *testing.T) {
	t.Parallel()

	b := Klauds{Getenv: func(string) string { return "" }}.Usage(config.Paths{})
	if b.Now == nil || b.Sessions == nil {
		t.Fatal("Usage left Now or Sessions nil")
	}
}
