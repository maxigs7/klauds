package core

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/hubsync"
)

func TestAccount(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "work ~/.klauds/work\nme default\n")

	if _, a, err := k.Account("work"); err != nil || a.Name != "work" {
		t.Fatalf("Account(work) = %v, %v", a, err)
	}

	if _, _, err := k.Account(""); err == nil || err.Error() != "account name required" {
		t.Errorf("Account(\"\") err = %v", err)
	}

	want := "unknown account 'nope' (see " + filepath.Join(cfg, "accounts") + ")"
	if _, _, err := k.Account("nope"); err == nil || err.Error() != want {
		t.Errorf("Account(nope) err = %v, want %q", err, want)
	}
}

func TestClaude(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\nme default\n")

	bin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	environ := k.Environ
	k.Environ = func() []string { return append(environ(), "KLAUDS_REAL_BIN="+bin) }

	_, acct, err := k.Account("work")
	if err != nil {
		t.Fatal(err)
	}

	c, err := k.Claude(acct, "auth", "status")
	if err != nil {
		t.Fatal(err)
	}

	if c.Path != bin || !slices.Equal(c.Args, []string{"auth", "status"}) {
		t.Errorf("command = %s %v", c.Path, c.Args)
	}

	if !slices.ContainsFunc(c.Env, func(kv string) bool {
		return strings.HasPrefix(kv, "CLAUDE_CONFIG_DIR=") && strings.HasSuffix(kv, filepath.Join(".klauds", "work"))
	}) {
		t.Errorf("env has no CLAUDE_CONFIG_DIR for work: %v", c.Env)
	}
}

func TestClaudeMissing(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\n")
	k.Environ = func() []string { return []string{"PATH=" + t.TempDir()} }

	_, acct, err := k.Account("work")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := k.Claude(acct); !errors.Is(err, ErrNoClaude) {
		t.Errorf("err = %v, want ErrNoClaude", err)
	}
}

func TestPin(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\n")

	p, acct, err := k.Account("work")
	if err != nil {
		t.Fatal(err)
	}

	// Relative to the working directory, the user home in the fixture.
	if err := os.MkdirAll(filepath.Join(p.UserHome, "src", "api"), 0o750); err != nil {
		t.Fatal(err)
	}

	pinned, err := k.Pin(t.Context(), p, acct, filepath.Join("src", "api"))
	if err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(filepath.Join(pinned.Dir, config.Marker))
	if err != nil || string(b) != "work\n" {
		t.Errorf("marker = %q, %v", b, err)
	}

	if pinned.Account != "work" || pinned.NotIgnored {
		t.Errorf("pinned = %+v", pinned)
	}

	if _, err := k.Pin(t.Context(), p, acct, "missing"); err == nil || !strings.HasPrefix(err.Error(), "not a directory: ") {
		t.Errorf("pin missing dir err = %v", err)
	}
}

func TestSyncUnknownAccount(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\n")

	var out strings.Builder

	err := k.Sync(t.Context(), &out, "nope")
	if r, ok := errors.AsType[hubsync.RefusalError](err); !ok || string(r) != "unknown account 'nope'" {
		t.Errorf("err = %v, want refusal for the unknown account", err)
	}
}
