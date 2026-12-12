package integration

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func testEnv(t *testing.T) Env {
	t.Helper()

	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	router := filepath.Join(home, "bin", "klauds-route")
	if err := os.MkdirAll(filepath.Dir(router), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(router, []byte("router"), 0o700); err != nil { // #nosec G306 -- test binary stand-in
		t.Fatal(err)
	}

	vars := map[string]string{}

	return Env{
		Home: home, ConfigHome: filepath.Join(home, "cfg"), Router: router,
		Getenv:   func(k string) string { return vars[k] },
		LookPath: func(string) (string, error) { return "", exec.ErrNotFound },
	}
}

func ctx(env Env, dry bool) (*Ctx, *bytes.Buffer) {
	var out bytes.Buffer

	return NewCtx(env, &out, dry, time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC)), &out
}

func TestPwshProfile(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	profile := filepath.Join(env.Home, "Documents", "PowerShell", "Microsoft.PowerShell_profile.ps1")
	h := pwshShell(env, "pwsh", "PowerShell 7", profile, "pwsh")

	if h.Check().Status != NotInstalled {
		t.Fatalf("no profile, no pwsh: %+v", h.Check())
	}

	if err := os.MkdirAll(filepath.Dir(profile), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(profile, []byte("Set-Alias ll Get-ChildItem\r\nSet-Alias -Name claude -Value C:\\x\\claude.exe\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if c := h.Check(); c.Status != Drift || !strings.HasSuffix(c.Where, ":2") {
		t.Fatalf("hand alias: %+v", c)
	}

	c, _ := ctx(env, false)
	if err := h.Apply(c); err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(profile) // #nosec G304 -- test file
	want := "\r\n# >>> klauds >>>\r\n# Claude account picked by folder (see `klauds which`)\r\nfunction claude { & '" + env.Router + "' @args }\r\n# <<< klauds <<<\r\n"

	if !strings.HasSuffix(string(b), want) || strings.Count(string(b), "\n") != strings.Count(string(b), "\r\n") {
		t.Errorf("profile (CRLF kept, block appended):\n%q", b)
	}

	if h.Check().Status != Configured {
		t.Errorf("after apply: %+v", h.Check())
	}

	if err := h.Remove(c); err != nil {
		t.Fatal(err)
	}

	if b, _ := os.ReadFile(profile); !strings.HasSuffix(string(b), "claude.exe\r\n") { // #nosec G304 -- test file
		t.Errorf("after remove: %q", b)
	}

	if backups, _ := filepath.Glob(filepath.Join(env.ConfigHome, "backups", "20261212-100000", "integrations", "pwsh", "*")); len(backups) != 1 {
		t.Errorf("backups: %v", backups)
	}
}

func TestPosixWord(t *testing.T) {
	t.Parallel()

	if got := posixFunction("klauds-route"); got != `claude() { klauds-route "$@"; }` {
		t.Errorf("on PATH: %s", got)
	}

	if got := posixWord("/Users/Ana Ruiz/it's/klauds-route"); got != `'/Users/Ana Ruiz/it'\''s/klauds-route'` {
		t.Errorf("quoted: %s", got)
	}

	if got := pwshFunction(`C:\Users\O'Neil\klauds-route.exe`); got != `function claude { & 'C:\Users\O''Neil\klauds-route.exe' @args }` {
		t.Errorf("pwsh: %s", got)
	}
}

type fakeStore struct {
	user, machine []string
	err           error
}

func (f *fakeStore) User() ([]string, error)    { return slices.Clone(f.user), f.err }
func (f *fakeStore) SetUser(d []string) error   { f.user = slices.Clone(d); return f.err }
func (f *fakeStore) Machine() ([]string, error) { return slices.Clone(f.machine), nil }

func TestShim(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	other := filepath.Join(env.Home, "other")
	store := &fakeStore{user: []string{other}}
	s := &shim{env: env, dir: filepath.Join(env.Home, "shims"), store: store}

	if c := s.Check(); c.Status != Available {
		t.Fatalf("fresh: %+v", c)
	}

	c, out := ctx(env, true)
	if err := s.Apply(c); err != nil || store.user[0] != other || !strings.Contains(out.String(), "would put") {
		t.Fatalf("dry run changed something: %v %v\n%s", err, store.user, out)
	}

	c, _ = ctx(env, false)
	if err := s.Apply(c); err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(store.user, []string{s.dir, other}) {
		t.Errorf("user PATH = %v", store.user)
	}

	if st, err := os.Stat(s.file()); err != nil || !env.IsRouter(s.file()) {
		t.Errorf("shim not a hardlink of the router: %v %v", st, err)
	}

	if c := s.Check(); c.Status != Configured {
		t.Errorf("after apply: %+v", c)
	}

	store.machine = []string{other}
	if err := os.MkdirAll(other, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(other, "claude.exe"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if c := s.Check(); c.Status != Drift || !strings.Contains(c.Detail, "comes first") {
		t.Errorf("shadowed by machine PATH: %+v", c)
	}

	store.machine = nil

	if err := s.Remove(c); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(s.file()); !errors.Is(err, os.ErrNotExist) || !slices.Equal(store.user, []string{other}) {
		t.Errorf("after remove: %v %v", err, store.user)
	}

	store.err = errors.New("denied")

	if c := s.Check(); c.Status == Configured {
		t.Errorf("unreadable PATH: %+v", c)
	}
}

func TestShimLeavesForeignClaude(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	store := &fakeStore{}
	s := &shim{env: env, dir: filepath.Join(env.Home, "shims"), store: store}

	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(s.file(), []byte("someone else's"), 0o600); err != nil {
		t.Fatal(err)
	}

	if c := s.Check(); c.Status != Drift {
		t.Errorf("foreign claude.exe: %+v", c)
	}

	c, out := ctx(env, false)
	if err := s.Remove(c); err != nil || !strings.Contains(out.String(), "is not klauds-route; leaving it") {
		t.Errorf("remove: %v %s", err, out)
	}

	if _, err := os.Stat(s.file()); err != nil {
		t.Error("foreign claude.exe deleted")
	}
}

func TestVSCodeUnknownTopLevel(t *testing.T) {
	t.Parallel()

	env := testEnv(t)

	h, ok := vscodeHosts(env)[0].(*vscode)
	if !ok {
		t.Fatal("first host is not VS Code")
	}

	if err := os.MkdirAll(filepath.Dir(h.settings), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.settings, []byte("[1]"), 0o600); err != nil {
		t.Fatal(err)
	}

	if c := h.Check(); c.Status != Error || !strings.Contains(c.Detail, "not an object") {
		t.Errorf("array settings: %+v", c)
	}

	c, _ := ctx(env, false)
	if err := h.Apply(c); err == nil {
		t.Error("apply on broken settings succeeded")
	}
}

func TestIntegrateUnknown(t *testing.T) {
	t.Parallel()

	env := testEnv(t)
	c, _ := ctx(env, false)

	var unknown *UnknownHostError
	if err := Integrate(c, All(env), []string{"nope"}, false); !errors.As(err, &unknown) || unknown.Unknown[0] != "nope" {
		t.Errorf("unknown host: %v", err)
	}
}
