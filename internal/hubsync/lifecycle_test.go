package hubsync

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/fslink"
)

func TestReplacePath(t *testing.T) {
	t.Parallel()

	tests := []struct{ text, want string }{
		{`"/a/work"`, `"/b/new"`},
		{`/a/work/x /a/work2 /a/work`, `/b/new/x /a/work2 /b/new`},
		{"/a/work\n", "/b/new\n"},
		{"/a/work\n\n", "/a/work\n\n"},
		{`/a/work\x`, `/b/new\x`},
		{`/a/work/a/work"`, `/b/new/b/new"`},
		{`/a/workx/a/work`, `/a/workx/b/new`},
	}

	for _, tt := range tests {
		if got := replacePath(tt.text, "/a/work", "/b/new"); got != tt.want {
			t.Errorf("replacePath(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}

func TestRewritePathsEscaped(t *testing.T) {
	t.Parallel()

	p := filepath.Join(t.TempDir(), "settings.json")
	write(t, p, `{"a": "C:\\Users\\ana\\.klauds\\work\\bin", "b": "C:\\Users\\ana\\.klauds\\work2"}`)

	changed, err := rewritePaths(p, `C:\Users\ana\.klauds\work`, `D:\k\work`)
	if err != nil || !changed {
		t.Fatalf("changed = %v, err = %v", changed, err)
	}

	if got, want := read(t, p), `{"a": "D:\\k\\work\\bin", "b": "C:\\Users\\ana\\.klauds\\work2"}`; got != want {
		t.Errorf("got %s, want %s", got, want)
	}

	write(t, p, `{"a": "C:/Users/ana/.klauds/work/bin", "b": "C:/Users/ana/.klauds/work2", "c": "C:\\Users\\ana\\.klauds\\work"}`)

	if changed, err := rewritePaths(p, `C:\Users\ana\.klauds\work`, `D:\k\work`); err != nil || !changed {
		t.Fatalf("forward slashes: changed = %v, err = %v", changed, err)
	}

	if got, want := read(t, p), `{"a": "D:/k/work/bin", "b": "C:/Users/ana/.klauds/work2", "c": "D:\\k\\work"}`; got != want {
		t.Errorf("forward slashes: got %s, want %s", got, want)
	}

	if !mentions(p, `D:\k\work`) || mentions(p, `E:\none`) {
		t.Error("mentions misses a spelling")
	}
}

func TestKeychainService(t *testing.T) {
	t.Parallel()

	// Values from claude_sync.keychain_service.
	for dir, want := range map[string]string{
		"/Users/ana/.klauds/work": "Claude Code-credentials-ab814016",
		"/Users/ana/.claude":      "Claude Code-credentials-333f6253",
		"/Users/ana/ñ dir":        "Claude Code-credentials-af439daf",
	} {
		if got := keychainService(dir); got != want {
			t.Errorf("keychainService(%q) = %q, want %q", dir, got, want)
		}
	}
}

// lifecycle builds a hub with history, an account with history of its own, accounts and routes files.
func lifecycle(t *testing.T, running func(string) []int, dry bool) (tree, *Syncer, *bytes.Buffer) {
	t.Helper()

	tr := newTree(t)
	write(t, filepath.Join(tr.hub, "projects", "-p1", "s.jsonl"), "hub\n")
	write(t, filepath.Join(tr.work, "projects", "-p1", "s.jsonl"), "work\n")
	write(t, filepath.Join(tr.work, "projects", "-p2", "n.jsonl"), "new\n")
	write(t, filepath.Join(tr.work, "settings.json"), `{"statusLine": {"command": "`+filepath.ToSlash(tr.work)+`/bin/s"}}`)
	write(t, filepath.Join(tr.work, ".claude.json"), `{"oauthAccount": {"emailAddress": "ana@work.test"}}`)
	write(t, filepath.Join(tr.home, "accounts"), "work ~/.klauds/work\nme default\n")
	write(t, filepath.Join(tr.home, "routes"), "# routes\n~/DEV work\n*  me\n")

	var out bytes.Buffer

	s := New(Options{
		Home: tr.home, UserHome: tr.user, Hub: tr.hub, HubState: filepath.Join(tr.user, ".claude.json"), Out: &out,
		Dry: dry, Now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC), Running: running, GOOS: "linux",
	})

	return tr, s, &out
}

func accountsOf(tr tree) []Account {
	return []Account{{Name: "work", Dir: tr.work}, {Name: "me", Dir: tr.hub}}
}

func TestSessionGate(t *testing.T) {
	t.Parallel()

	running := func(string) []int { return []int{41, 42} }

	tr, s, _ := lifecycle(t, running, false)

	for name, run := range map[string]func() error{
		"share-history": func() error { return s.ShareHistory(accountsOf(tr), "work") },
		"move":          func() error { return s.Move(accountsOf(tr), "work", filepath.Join(tr.user, "new")) },
		"remove":        func() error { return s.Remove(t.Context(), accountsOf(tr), "work", RemoveOptions{}) },
	} {
		var r RefusalError
		if err := run(); !errors.As(err, &r) || !strings.Contains(string(r), "(pids: 41 42)") {
			t.Errorf("%s: err = %v, want a refusal naming the pids", name, err)
		}
	}

	if !isFile(filepath.Join(tr.work, "projects", "-p2", "n.jsonl")) {
		t.Error("a refused command changed the account")
	}

	tr, s, out := lifecycle(t, running, true)
	if err := s.ShareHistory(accountsOf(tr), "work"); err != nil || !strings.Contains(out.String(), "  note: close Claude sessions") {
		t.Errorf("dry run: err = %v\n%s", err, out)
	}
}

func TestShareHistory(t *testing.T) {
	t.Parallel()

	tr, s, out := lifecycle(t, nil, false)
	if err := s.ShareHistory(accountsOf(tr), "work"); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if !fslink.Points(filepath.Join(tr.work, "projects"), filepath.Join(tr.hub, "projects")) {
		t.Errorf("projects/ not linked to the hub's\n%s", out)
	}

	if got := read(t, filepath.Join(tr.hub, "projects", "-p2", "n.jsonl")); got != "new\n" {
		t.Errorf("new file not moved: %q", got)
	}

	if got := read(t, filepath.Join(tr.hub, "projects", "-p1", "s.jsonl")); got != "hub\n" {
		t.Errorf("hub copy overwritten: %q", got)
	}

	conflict := filepath.Join(tr.home, "backups", "20261212-100000", "work", "projects", "-p1", "s.jsonl")
	if got := read(t, conflict); got != "work\n" {
		t.Errorf("conflicting file not kept in backups: %q", got)
	}
}

func TestMoveAccount(t *testing.T) {
	t.Parallel()

	tr, s, out := lifecycle(t, nil, false)
	newDir := filepath.Join(tr.user, "new", "work")

	if err := s.Move(accountsOf(tr), "work", newDir); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if lexists(tr.work) {
		t.Error("old dir still there")
	}

	if got := read(t, filepath.Join(newDir, "settings.json")); !strings.Contains(got, filepath.ToSlash(newDir)+"/bin/s") {
		t.Errorf("settings.json paths not rewritten: %s", got)
	}

	if got := read(t, filepath.Join(tr.home, "accounts")); !strings.HasPrefix(got, "work          ~"+string(filepath.Separator)+"new") {
		t.Errorf("accounts = %q", got)
	}

	if !strings.Contains(out.String(), "klauds status work") || strings.Contains(out.String(), "Keychain") {
		t.Errorf("linux hints:\n%s", out)
	}
}

func TestRemoveAccount(t *testing.T) {
	t.Parallel()

	tr, s, out := lifecycle(t, nil, false)

	if err := s.Remove(t.Context(), accountsOf(tr), "me", RemoveOptions{}); err == nil {
		t.Error("removing the * account without --route-to was not refused")
	}

	err := s.Remove(t.Context(), accountsOf(tr), "work", RemoveOptions{KeepDir: true})
	if !errors.Is(err, ErrNoClaude) {
		t.Fatalf("signed-in account without claude: err = %v\n%s", err, out)
	}

	write(t, filepath.Join(tr.work, ".claude.json"), `{}`)
	out.Reset()

	if err := s.Remove(t.Context(), accountsOf(tr), "work", RemoveOptions{}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if got, want := read(t, filepath.Join(tr.home, "routes")), "# routes\n*  me\n"; got != want {
		t.Errorf("routes = %q, want %q", got, want)
	}

	if got, want := read(t, filepath.Join(tr.home, "accounts")), "me default\n"; got != want {
		t.Errorf("accounts = %q, want %q", got, want)
	}

	if lexists(tr.work) || !isDir(filepath.Join(tr.home, "backups", "20261212-100000", "work", "dir")) {
		t.Errorf("account dir not moved to backups\n%s", out)
	}
}

func TestRemoveQuotedRoute(t *testing.T) {
	t.Parallel()

	tr, s, out := lifecycle(t, nil, false)
	write(t, filepath.Join(tr.work, ".claude.json"), `{}`)
	write(t, filepath.Join(tr.home, "routes"), "\"~/my dir\" work\n*  me\n")

	if err := s.Remove(t.Context(), accountsOf(tr), "work", RemoveOptions{RouteTo: "me", HasRouteTo: true}); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}

	if got, want := read(t, filepath.Join(tr.home, "routes")), "\"~/my dir\"               me\n*  me\n"; got != want {
		t.Errorf("routes = %q, want %q", got, want)
	}
}

func TestRemoveKeepsOwner(t *testing.T) {
	t.Parallel()

	for _, dry := range []bool{true, false} {
		tr, s, out := lifecycle(t, nil, dry)
		write(t, filepath.Join(tr.user, ".claude.json"), `{"oauthAccount": {"accountUuid": "u-me"}}`)

		if err := s.Remove(t.Context(), accountsOf(tr), "me", RemoveOptions{RouteTo: "work", HasRouteTo: true}); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}

		owners := filepath.Join(tr.home, "owners")
		if dry {
			if lexists(owners) || !strings.Contains(out.String(), "would keep its past sessions under 'me' (owners)") {
				t.Errorf("dry run:\n%s", out)
			}

			continue
		}

		if got := read(t, owners); !strings.HasSuffix(got, "\nu-me                                 me\n") {
			t.Errorf("owners:\n%s", got)
		}
	}
}
