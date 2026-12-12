//go:build !windows

package cli

import (
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// claudeStub logs each `claude mcp` call and fails the removal of the "old" server, like a server already gone.
const claudeStub = `#!/bin/sh
echo "${CLAUDE_CONFIG_DIR:-hub} $*" >> "$HOME/claude.log"
case "$*" in *"remove --scope user old"*) echo "No user-scoped MCP server found with name: old" >&2; exit 1;; esac
`

// syncScenario builds a hub with shared entries and an account with entries of its own, settings, MCP servers,
// a lock dir and earlier sync state; "client" is a fresh account.
func syncScenario(t *testing.T, f *fixture, withDefault bool) {
	t.Helper()

	u, hub, work := f.user, filepath.Join(f.user, ".claude"), filepath.Join(f.user, ".klauds", "work")

	files := map[string]string{
		hub + "/skills/alpha/SKILL.md":      "alpha\n",
		hub + "/skills/.hidden/x":           "x\n",
		hub + "/skills/synced/s.md":         "per account\n",
		hub + "/agents/a.md":                "agent\n",
		hub + "/commands/c.md":              "cmd\n",
		hub + "/CLAUDE.md":                  "# hub\n@RTK.md\n",
		hub + "/RTK.md":                     "rtk\n",
		hub + "/settings.json":              `{"model": "opus", "theme": "light"}`,
		hub + "/ide/b.lock":                 "hub b\n",
		u + "/.claude.json":                 `{"mcpServers": {"fs": {"type": "stdio", "command": "npx", "args": ["fs"], "env": {}}}}`,
		u + "/dotskills/beta/SKILL.md":      "beta\n",
		u + "/elsewhere/a.md":               "my agent\n",
		work + "/.claude.json":              `{"mcpServers": {"fs": {"command": "npx", "args": ["old"]}, "old": {"command": "x"}}}`,
		work + "/CLAUDE.md":                 "# mine\n@RTK.md\n\nmore\n",
		work + "/RTK.md":                    "rtk\n",
		work + "/skills/alpha/SKILL.md":     "mine\n",
		work + "/ide/a.lock":                "a\n",
		work + "/ide/b.lock":                "work b\n",
		work + "/projects/p/s.jsonl":        "{}\n",
		work + "/settings.json":             `{"theme": "dark", "gone": 1, "permissions": {"allow": ["Read"]}}`,
		f.cfg + "/settings.shared.json":     `{"model": "opus", "permissions": {"allow": ["Bash(ls)"]}, "env": {"A": "1"}}`,
		f.cfg + "/settings.work.json":       `{"env": {"B": "ñ"}}`,
		f.cfg + "/mcp.shared.json":          `{"mcpServers": {"fs": {"command": "npx", "args": ["fs"]}}}`,
		f.cfg + "/state/work.json":          `{"links": ["commands/old.md"], "settings": {"gone": 1}, "mcp": ["old"]}`,
		f.cfg + "/accounts":                 "work ~/.klauds/work\nclient ~/.klauds/client\n",
		filepath.Join(f.root, "bin/claude"): claudeStub,
	}

	if withDefault {
		files[f.cfg+"/accounts"] += "me default\n"
	}

	for p, text := range files {
		mkdir(t, filepath.Dir(p))
		writeFile(t, p, text, 0o755)
	}

	links := map[string]string{
		hub + "/skills/beta":      u + "/dotskills/beta",
		work + "/agents/a.md":     u + "/elsewhere/a.md",
		work + "/commands/old.md": hub + "/commands/old.md",
	}

	for link, target := range links {
		mkdir(t, filepath.Dir(link))

		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
}

// readTree maps every path under root to its content, link target or "dir", with root written as {root}.
func readTree(t *testing.T, root string) map[string]string {
	t.Helper()

	out := map[string]string{}

	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, _ := filepath.Rel(root, p)

		switch {
		case d.Type()&fs.ModeSymlink != 0:
			target, _ := os.Readlink(p)
			out[rel] = "-> " + strings.ReplaceAll(target, root, "{root}")
		case d.IsDir():
			out[rel] = "dir"
		default:
			c, _ := os.ReadFile(p) // #nosec G304 -- test fixture
			out[rel] = strings.ReplaceAll(string(c), root, "{root}")
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	return out
}

// stepBackups moves the backups a step wrote (one stamp dir per run) to cfg/bk/<step>, so trees compare.
func stepBackups(t *testing.T, f *fixture, step int) {
	t.Helper()

	stamps, _ := os.ReadDir(filepath.Join(f.cfg, "backups"))
	for _, s := range stamps {
		mkdir(t, filepath.Join(f.cfg, "bk"))

		if err := os.Rename(filepath.Join(f.cfg, "backups", s.Name()), filepath.Join(f.cfg, "bk", strconv.Itoa(step))); err != nil {
			t.Fatal(err)
		}
	}

	if len(stamps) > 1 {
		t.Errorf("step %d wrote %d backup stamps", step, len(stamps))
	}
}

// TestSyncParityWithPython runs sync and init-shared through bin/klauds kept in Python and dispatched to Go on
// twin fixtures, and compares output, exit codes, every file and link, the claude calls and the backups.
func TestSyncParityWithPython(t *testing.T) {
	t.Parallel()

	script, bash := parityTools(t)
	bin := goBinary(t)

	type step struct {
		args []string
		prep func(t *testing.T, f *fixture)
	}

	steps := []step{
		{args: []string{"sync", "--dry-run"}},
		{args: []string{"sync", "work"}},
		{args: []string{"sync"}},
		{args: []string{"sync"}},
		{args: []string{"sync", "client"}, prep: func(t *testing.T, f *fixture) {
			t.Helper()
			writeFile(t, filepath.Join(f.cfg, "settings.shared.json"), `{"model": "opus", "x": [1, 2.5]}`, 0o600)
			writeFile(t, filepath.Join(f.cfg, "mcp.shared.json"), `{"mcpServers": {}}`, 0o600)

			if err := os.Remove(filepath.Join(f.user, ".claude", "agents", "a.md")); err != nil {
				t.Fatal(err)
			}
		}},
		{args: []string{"sync", "--dry"}},
		{args: []string{"init-shared"}},
		{args: []string{"init-shared", "--force", "--dry-run"}},
		{args: []string{"init-shared", "--force"}},
		{args: []string{"sync", "ghost"}},
		{args: []string{"init-shared", "work", "--x"}},
		{args: []string{"sync", "a", "b", "c"}},
		{args: []string{"sync", "--route-to"}},
		{args: []string{"sync", "--force=1"}},
	}

	for _, withDefault := range []bool{false, true} {
		t.Run("default="+strconv.FormatBool(withDefault), func(t *testing.T) {
			t.Parallel()

			fb, fg := newFixture(t), newFixture(t)
			syncScenario(t, fb, withDefault)
			syncScenario(t, fg, withDefault)

			env := func(f *fixture, extra map[string]string) map[string]string {
				m := map[string]string{"PATH": filepath.Join(f.root, "bin") + ":/usr/bin:/bin"}
				maps.Copy(m, extra)

				return m
			}

			for i, st := range steps {
				if st.prep != nil {
					st.prep(t, fb)
					st.prep(t, fg)
				}

				bOut, bErr, bCode := runBashIn(t, bash, script, fb, env(fb, nil), "", st.args)
				gOut, gErr, gCode := runBashIn(t, bash, script, fg, env(fg, map[string]string{"KLAUDS_GO_BIN": bin}), "", st.args)

				norm := func(s string, f *fixture) string { return strings.ReplaceAll(s, f.root, "{root}") }

				if norm(bOut, fb) != norm(gOut, fg) || norm(bErr, fb) != norm(gErr, fg) || bCode != gCode {
					t.Errorf("%v:\npython %d %s%s\ngo     %d %s%s", st.args, bCode, norm(bOut, fb), norm(bErr, fb), gCode, norm(gOut, fg), norm(gErr, fg))
				}

				if bOut == "" && bErr == "" {
					t.Errorf("%v: python printed nothing", st.args)
				}

				stepBackups(t, fb, i)
				stepBackups(t, fg, i)

				tb, tg := readTree(t, fb.root), readTree(t, fg.root)
				for k, v := range tb {
					if tg[k] != v {
						t.Errorf("%v: %s differs:\npython %q\ngo     %q", st.args, k, v, tg[k])
					}
				}

				for k := range tg {
					if _, ok := tb[k]; !ok {
						t.Errorf("%v: go wrote %s, python did not", st.args, k)
					}
				}
			}

			for _, want := range []string{"u/claude.log", "cfg/bk", "u/.klauds/work/ide"} {
				if _, err := os.Lstat(filepath.Join(fb.root, want)); err != nil {
					t.Errorf("python run left no %s: the scenario does not exercise it", want)
				}
			}
		})
	}
}
