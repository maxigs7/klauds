package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
)

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()

	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}
}

func put(t *testing.T, path, text string) {
	t.Helper()
	mkdirs(t, filepath.Dir(path))

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUnpin(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\n")

	p, acct, err := k.Account("work")
	if err != nil {
		t.Fatal(err)
	}

	mkdirs(t, filepath.Join(p.UserHome, "src", "api"))

	pinned, err := k.Pin(t.Context(), p, acct, "src")
	if err != nil {
		t.Fatal(err)
	}

	if _, err := k.Unpin(p, filepath.Join("src", "api")); err == nil || !strings.HasSuffix(err.Error(), "(the pin is in "+pinned.Dir+")") {
		t.Errorf("unpin below the pin: %v", err)
	}

	got, err := k.Unpin(p, "src")
	if err != nil || got != (Unpinned{Dir: pinned.Dir, Account: "work"}) {
		t.Errorf("unpin = %+v, %v", got, err)
	}

	if _, err := os.Stat(filepath.Join(pinned.Dir, config.Marker)); !os.IsNotExist(err) {
		t.Errorf("marker still there: %v", err)
	}

	if dirs, _ := config.LoadPins(p); len(dirs) != 0 {
		t.Errorf("record = %q", dirs)
	}

	if _, err := k.Unpin(p, "src"); err == nil || err.Error() != "not pinned: "+pinned.Dir {
		t.Errorf("unpin twice: %v", err)
	}

	// A recorded folder that lost its marker is only forgotten.
	if err := config.RecordPin(p, pinned.Dir); err != nil {
		t.Fatal(err)
	}

	if got, err := k.Unpin(p, "src"); err != nil || got.Account != "" {
		t.Errorf("unpin without a marker = %+v, %v", got, err)
	}
}

func TestFolders(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "work ~/.klauds/work\n")
	put(t, filepath.Join(cfg, "routes"), "~/src work\n* work\n")

	p, acct, err := k.Account("work")
	if err != nil {
		t.Fatal(err)
	}

	home, err := filepath.EvalSymlinks(p.UserHome)
	if err != nil {
		t.Fatal(err)
	}

	mkdirs(t, filepath.Join(home, "a"), filepath.Join(home, "gone"), filepath.Join(home, "hand", "sub"))

	for _, d := range []string{"a", "gone"} {
		if _, err := k.Pin(t.Context(), p, acct, d); err != nil {
			t.Fatal(err)
		}
	}

	if err := os.Remove(filepath.Join(home, "gone", config.Marker)); err != nil {
		t.Fatal(err)
	}

	// Pinned by hand, above the folder of a recent session.
	put(t, filepath.Join(home, "hand", config.Marker), "other\n")

	cwd := strings.ReplaceAll(filepath.Join(home, "hand", "sub"), `\`, `\\`)
	put(t, filepath.Join(cfg, "state", "usage", "work", "s.json"), `{"session_id":"s","updated_at":`+"1797249600"+`,"cwd":"`+cwd+`"}`)

	got, err := k.Folders()
	if err != nil {
		t.Fatal(err)
	}

	want := []Pin{{Dir: filepath.Join(home, "a"), Account: "work"}, {Dir: filepath.Join(home, "hand"), Account: "other"}}
	if !slices.Equal(got.Pins, want) {
		t.Errorf("pins = %+v, want %+v", got.Pins, want)
	}

	if len(got.Routes) != 2 || !got.Routes[1].IsFallback() {
		t.Errorf("routes = %+v", got.Routes)
	}
}

func TestRoutes(t *testing.T) {
	t.Parallel()

	k, cfg := newKlauds(t, "work ~/.klauds/work\nme default\n")

	p, me, err := k.Account("me")
	if err != nil {
		t.Fatal(err)
	}

	mkdirs(t, filepath.Join(p.UserHome, "my dir"))

	dir, err := k.AddRoute(p, me, "my dir")
	if err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(filepath.Join(cfg, "routes"))
	if line := config.RouteLine(filepath.Join("~", "my dir"), "me") + "\n"; !strings.HasSuffix(string(b), line) {
		t.Errorf("routes = %q, want it to end in %q", b, line)
	}

	if got, err := k.Which(p, filepath.Join("my dir", "x")); err != nil || got.Account != "me" || got.Source != "route" {
		t.Errorf("which = %+v, %v", got, err)
	}

	if got, err := k.RemoveRoute(p, "my dir"); err != nil || got != dir {
		t.Errorf("remove = %q, %v", got, err)
	}

	if got, err := k.Which(p, "my dir"); err != nil || got.Account != "" {
		t.Errorf("which without routes = %+v, %v", got, err)
	}

	if _, err := k.RemoveRoute(p, "my dir"); err == nil || err.Error() != "no route for "+dir {
		t.Errorf("remove twice: %v", err)
	}

	put(t, filepath.Join(p.UserHome, "file"), "x")

	for _, d := range []string{"*", "file"} {
		if _, err := k.AddRoute(p, me, d); err == nil {
			t.Errorf("route to %q accepted", d)
		}
	}
}
