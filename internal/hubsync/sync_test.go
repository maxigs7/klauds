package hubsync

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/fslink"
)

func write(t *testing.T, p, s string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()

	b, err := os.ReadFile(p) // #nosec G304 -- test fixture
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

type tree struct{ user, home, hub, work string }

func newTree(t *testing.T) tree {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	tr := tree{
		user: filepath.Join(root, "u"), home: filepath.Join(root, "cfg"),
		hub: filepath.Join(root, "u", ".claude"), work: filepath.Join(root, "u", ".klauds", "work"),
	}

	write(t, filepath.Join(tr.hub, "skills", "alpha", "SKILL.md"), "alpha\n")
	write(t, filepath.Join(tr.hub, "agents", "a.md"), "agent\n")
	write(t, filepath.Join(tr.hub, "CLAUDE.md"), "# hub\n@RTK.md\n")
	write(t, filepath.Join(tr.hub, "RTK.md"), "rtk\n")
	write(t, filepath.Join(tr.work, "CLAUDE.md"), "# mine\r\n@RTK.md\r\nmore\r\n")
	write(t, filepath.Join(tr.work, "RTK.md"), "rtk\n")
	write(t, filepath.Join(tr.work, "ide", "1.lock"), "lock\n")
	write(t, filepath.Join(tr.work, "settings.json"), `{"theme": "dark", "permissions": {"allow": ["Read"]}}`)
	write(t, filepath.Join(tr.home, "settings.shared.json"), `{"model": "opus", "permissions": {"allow": ["Bash(ls)"]}}`)

	return tr
}

func (tr tree) run(t *testing.T, dry bool, fn func(*Syncer) error) string {
	t.Helper()

	var out bytes.Buffer

	s := New(Options{
		Home: tr.home, UserHome: tr.user, Hub: tr.hub, HubState: filepath.Join(tr.user, ".claude.json"),
		Out: &out, Dry: dry, Now: time.Date(2026, 12, 12, 10, 0, 0, 0, time.UTC),
	})

	if err := fn(s); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}

	return out.String()
}

func TestSyncLinksAndSettings(t *testing.T) {
	t.Parallel()

	tr := newTree(t)
	accounts := []Account{{Name: "work", Dir: tr.work}}
	sync := func(s *Syncer) error { return s.Sync(t.Context(), accounts, "") }

	if out := tr.run(t, true, sync); !strings.Contains(out, "would link skills/alpha") || exists(filepath.Join(tr.work, "skills")) {
		t.Fatalf("dry run:\n%s", out)
	}

	out := tr.run(t, false, sync)

	for _, rel := range []string{"skills/alpha", "agents/a.md", "ide", "projects", "file-history"} {
		dst, want := filepath.Join(tr.work, filepath.FromSlash(rel)), filepath.Join(tr.hub, filepath.FromSlash(rel))

		copied := rel == "agents/a.md" && fslink.CopiesFiles() && sameContent(dst, want)
		if !copied && !fslink.Points(dst, want) {
			t.Errorf("%s does not lead to the hub's\n%s", rel, out)
		}
	}

	if got := read(t, filepath.Join(tr.hub, "ide", "1.lock")); got != "lock\n" {
		t.Errorf("lock file not moved to the hub: %q", got)
	}

	if got, want := read(t, filepath.Join(tr.work, "CLAUDE.md")), importMark+"\n@~/.claude/CLAUDE.md\n\n# mine\nmore\n"; got != want {
		t.Errorf("CLAUDE.md = %q, want %q", got, want)
	}

	if got, want := read(t, filepath.Join(tr.work, "settings.json")), "{\n  \"theme\": \"dark\",\n  \"permissions\": {\n    \"allow\": [\n      \"Read\",\n      \"Bash(ls)\"\n    ]\n  },\n  \"model\": \"opus\"\n}\n"; got != want {
		t.Errorf("settings.json = %q, want %q", got, want)
	}

	backups, _ := filepath.Glob(filepath.Join(tr.home, "backups", "20261212-100000", "work", "*"))
	if len(backups) != 2 {
		t.Errorf("backups = %v, want CLAUDE.md and settings.json", backups)
	}

	if out := tr.run(t, false, sync); !strings.HasSuffix(out, "done (0 changes)\n") {
		t.Errorf("second sync is not a no-op:\n%s", out)
	}

	// Dropping a shared setting takes it out of the account again; the account's own stay.
	write(t, filepath.Join(tr.home, "settings.shared.json"), `{"model": "opus"}`)
	tr.run(t, false, sync)

	if got, want := read(t, filepath.Join(tr.work, "settings.json")), "{\n  \"theme\": \"dark\",\n  \"permissions\": {\n    \"allow\": [\n      \"Read\"\n    ]\n  },\n  \"model\": \"opus\"\n}\n"; got != want {
		t.Errorf("settings.json after unsharing = %q, want %q", got, want)
	}

	// An entry gone from the hub goes from the account.
	if err := os.Remove(filepath.Join(tr.hub, "agents", "a.md")); err != nil {
		t.Fatal(err)
	}

	if out := tr.run(t, false, sync); !strings.Contains(out, "unlink agents/a.md (gone from hub)") || lexists(filepath.Join(tr.work, "agents", "a.md")) {
		t.Errorf("stale link kept:\n%s", out)
	}
}

func TestSyncWithoutClaude(t *testing.T) {
	t.Parallel()

	tr := newTree(t)
	write(t, filepath.Join(tr.home, "mcp.shared.json"), `{"mcpServers": {"fs": {"command": "npx"}}}`)

	var out bytes.Buffer

	s := New(Options{Home: tr.home, UserHome: tr.user, Hub: tr.hub, Out: &out, Now: time.Now()})
	if err := s.Sync(t.Context(), []Account{{Name: "work", Dir: tr.work}}, "work"); err != ErrNoClaude { //nolint:errorlint // returned as is
		t.Errorf("err = %v, want ErrNoClaude", err)
	}
}

func TestInitShared(t *testing.T) {
	t.Parallel()

	tr := newTree(t)
	write(t, filepath.Join(tr.hub, "settings.json"), `{"model": "opus", "theme": "light", "permissions": {"allow": ["Read", "Bash(ls)"]}}`)
	write(t, filepath.Join(tr.user, ".claude.json"), `{"mcpServers": {"fs": {"command": "npx", "env": {}}, "x": {"url": "u"}}}`)
	write(t, filepath.Join(tr.work, ".claude.json"), `{"mcpServers": {"fs": {"type": "stdio", "command": "npx"}}}`)
	write(t, filepath.Join(tr.home, "settings.shared.json"), "{}")

	accounts := []Account{{Name: "work", Dir: tr.work}}

	out := tr.run(t, false, func(s *Syncer) error { return s.InitShared(accounts, false) })
	if strings.Count(out, "keep ") != 1 || !strings.Contains(out, "MCP servers identical in 2 accounts: ['fs']") {
		t.Errorf("init-shared:\n%s", out)
	}

	tr.run(t, false, func(s *Syncer) error { return s.InitShared(accounts, true) })

	if got, want := read(t, filepath.Join(tr.home, "settings.shared.json")), "{\n  \"permissions\": {\n    \"allow\": [\n      \"Read\"\n    ]\n  }\n}\n"; got != want {
		t.Errorf("settings.shared.json = %q, want %q", got, want)
	}

	if got, want := read(t, filepath.Join(tr.home, "mcp.shared.json")), "{\n  \"mcpServers\": {\n    \"fs\": {\n      \"type\": \"stdio\",\n      \"command\": \"npx\"\n    }\n  }\n}\n"; got != want {
		t.Errorf("mcp.shared.json = %q, want %q", got, want)
	}
}

func TestSplitLines(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"":            nil,
		"a":           {"a"},
		"a\n":         {"a"},
		"a\r\nb\rc\n": {"a", "b", "c"},
		"a\n\nb":      {"a", "", "b"},
		"a b\fc":      {"a", "b", "c"},
	}

	for in, want := range tests {
		if got := splitLines(in); !slices.Equal(got, want) {
			t.Errorf("splitLines(%q) = %q, want %q", in, got, want)
		}
	}
}
