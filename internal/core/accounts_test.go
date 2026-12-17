package core

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/hubsync"
	"github.com/maxigs7/klauds/internal/session"
)

func TestAdd(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "work ~/.klauds/work\n")

	if dir, err := k.Add("new", ""); err != nil || dir != "~/.klauds/new" {
		t.Fatalf("add = %q, %v", dir, err)
	}

	p, acct, err := k.Account("new")
	if err != nil {
		t.Fatal(err)
	}

	if st, err := os.Stat(p.ConfigDir(acct)); err != nil || !st.IsDir() {
		t.Errorf("dir not created: %v", err)
	}

	before, _ := os.ReadFile(filepath.Join(cfg, "accounts"))

	for name, dir := range map[string]string{"new": "", "bad name": "", "": "", "other": "~/.klauds/work"} {
		if _, err := k.Add(name, dir); err == nil {
			t.Errorf("add %q %q accepted", name, dir)
		}
	}

	if after, _ := os.ReadFile(filepath.Join(cfg, "accounts")); string(after) != string(before) {
		t.Errorf("accounts changed: %q", after)
	}
}

func TestSetDefault(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\nme default\n")

	if err := k.SetDefault("me"); err != nil {
		t.Fatal(err)
	}

	p, err := k.Paths()
	if err != nil {
		t.Fatal(err)
	}

	if got, err := config.DefaultRoute(p); err != nil || got != "me" {
		t.Errorf("default = %q, %v", got, err)
	}

	if err := k.SetDefault("nope"); err == nil {
		t.Error("unknown account accepted")
	}
}

func TestRemove(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "work ~/.klauds/work\nme default\n")
	put(t, filepath.Join(cfg, "routes"), "~/src work\n* work\n")

	p, acct, err := k.Account("work")
	if err != nil {
		t.Fatal(err)
	}

	mkdirs(t, filepath.Join(p.UserHome, "a"), p.Hub())

	pinned, err := k.Pin(t.Context(), p, acct, "a")
	if err != nil {
		t.Fatal(err)
	}

	// The default account needs another one for its folders.
	if _, err := k.PreviewRemove(t.Context(), "work", ""); err == nil || !strings.Contains(err.Error(), "--route-to") {
		t.Errorf("preview of the default account = %v", err)
	}

	got, err := k.PreviewRemove(t.Context(), "work", "me")
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(got.Text, "route * to 'me'") || !slices.Equal(got.Pins, []string{pinned.Dir}) || got.OpenSessions != 2 {
		t.Errorf("preview = %+v", got)
	}

	if _, _, err := k.Account("work"); err != nil {
		t.Fatalf("the preview removed it: %v", err)
	}

	if err := k.Remove(t.Context(), io.Discard, "work", "me"); err != nil {
		t.Fatal(err)
	}

	if _, _, err := k.Account("work"); err == nil {
		t.Error("still registered")
	}

	if _, err := os.Stat(p.ConfigDir(acct)); !os.IsNotExist(err) {
		t.Errorf("dir still there: %v", err)
	}

	if name, err := config.DefaultRoute(p); err != nil || name != "me" {
		t.Errorf("default = %q, %v", name, err)
	}

	if err := k.Remove(t.Context(), io.Discard, "nope", ""); err == nil {
		t.Error("unknown account accepted")
	}

	if _, ok := errors.AsType[hubsync.RefusalError](k.Remove(t.Context(), io.Discard, "me", "")); !ok {
		t.Error("the only account was removed")
	}
}

func TestPreviewRemoveHub(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\nme default\n")
	k.Sessions = func(string) ([]session.Session, error) { return []session.Session{{PID: 1}}, nil }

	if got, err := k.PreviewRemove(t.Context(), "me", ""); err != nil || got.OpenSessions != 0 {
		t.Errorf("preview = %+v, %v", got, err)
	}
}
