//go:build !windows

package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// lifecycleScenario: a hub with history and plugins, a signed-in account "work" with history of its own (one
// file identical to the hub's, one different, one new, one link), "client" with routes and klauds state, and an
// old config dir to import from.
func lifecycleScenario(t *testing.T, f *fixture) {
	t.Helper()

	u, hub := f.user, filepath.Join(f.user, ".claude")
	work, client := filepath.Join(u, ".klauds", "work"), filepath.Join(u, ".klauds", "client")

	files := map[string]string{
		hub + "/projects/-p1/s1.jsonl":            "hub s1\n",
		hub + "/projects/-p1/same.jsonl":          "same\n",
		hub + "/file-history/x/1":                 "h\n",
		hub + "/settings.json":                    `{"model": "opus"}`,
		hub + "/history.jsonl":                    "{}\n",
		hub + "/plugins/installed_plugins.json":   `{"plugins": {"a": {"installPath": "` + hub + `/plugins/cache/a"}}}`,
		hub + "/plugins/known_marketplaces.json":  `{"m": {"installLocation": "` + hub + `/plugins/marketplaces/m"}}`,
		hub + "/plugins/cache/a/x":                "x\n",
		hub + "/skills/synced/s.md":               "synced\n",
		u + "/.claude.json":                       `{"oauthAccount": {"emailAddress": "ana@me.test"}, "mcpServers": {}}`,
		work + "/.claude.json":                    `{"oauthAccount": {"emailAddress": "ana@work.test"}, "dir": "` + work + `"}`,
		work + "/settings.json":                   `{"statusLine": {"command": "` + work + `/bin/s"}, "other": "` + work + `2/x"}`,
		work + "/projects/-p1/s1.jsonl":           "work s1\n",
		work + "/projects/-p1/same.jsonl":         "same\n",
		work + "/projects/-p2/s2.jsonl":           "work s2\n",
		work + "/file-history/y/1":                "y\n",
		u + "/elsewhere/l.jsonl":                  "linked\n",
		client + "/.claude.json":                  `{}`,
		client + "/projects/-p3/a.jsonl":          "client a\n",
		u + "/old-claude/projects/-p9/z.jsonl":    "old z\n",
		u + "/old-claude/projects/-p1/same.jsonl": "same\n",
		u + "/DEV/keep.txt":                       "not empty\n",
		f.cfg + "/state/client.json":              `{"links": []}`,
		f.cfg + "/state/usage/client/r.json":      `{}`,
		f.cfg + "/settings.client.json":           `{}`,
		f.cfg + "/accounts":                       "# accounts\nwork    ~/.klauds/work\nclient  ~/.klauds/client\nme      default\n",
		f.cfg + "/routes":                         "# routes\n~/DEV/client client\n~/DEV/other  client\n*  work\n",
		filepath.Join(f.root, "bin/claude"):       claudeStub,
	}

	for p, text := range files {
		mkdir(t, filepath.Dir(p))
		writeFile(t, p, text, 0o755)
	}

	links := map[string]string{
		work + "/projects/l.jsonl":     u + "/elsewhere/l.jsonl",
		u + "/old-claude/file-history": u + "/elsewhere",
	}

	for link, target := range links {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
}

var (
	stampRe = regexp.MustCompile(`\d{8}-\d{6}`)
	// keychainRe: the item name hashes the config dir, which differs between twin fixtures (TestKeychainService).
	keychainRe = regexp.MustCompile(`Claude Code-credentials-[0-9a-f]{8}`)
	// loginHints are the lines that name the macOS Keychain; elsewhere klauds prints its own.
	loginHints = regexp.MustCompile(`(?m)^.*(Keychain|security delete-generic-password|klauds login|klauds status).*\n`)
)

// TestLifecycleParityWithPython runs share-history, import-history, move and remove through bin/klauds kept in
// Python and dispatched to Go on twin fixtures, and compares output, exit codes, every file and link, the claude
// calls and the backups.
func TestLifecycleParityWithPython(t *testing.T) {
	t.Parallel()

	script, bash := parityTools(t)
	bin := goBinary(t)

	scenarios := map[string][][]string{
		"history": {
			{"share-history"},
			{"share-history", "ghost"},
			{"share-history", "me"},
			{"share-history", "work", "--dry-run"},
			{"share-history", "work"},
			{"share-history", "work"},
			{"import-history"},
			{"import-history", "~/.claude"},
			{"import-history", "~/nope"},
			{"import-history", "~/old-claude", "--dry-run"},
			{"import-history", "~/old-claude"},
		},
		"move": {
			{"move", "work"},
			{"move", "ghost", "~/x"},
			{"move", "work", "~/.klauds/work/"},
			{"move", "work", "~/.claude/x"},
			{"move", "work", "~/DEV"},
			{"move", "work", "~/new/work", "--dry-run"},
			{"move", "work", "~/new/work"},
			{"move", "me", "~/.klauds/me", "--dry-run"},
			{"move", "me", "~/.klauds/me"},
		},
		"remove": {
			{"remove"},
			{"remove", "work"},
			{"remove", "client", "--route-to", "client"},
			{"remove", "client", "--route-to=ghost"},
			{"remove", "client", "--dry-run"},
			{"remove", "client"},
			{"remove", "work", "--route-to", "me", "--dry-run"},
			{"remove", "work", "--route-to", "me"},
			{"remove", "me"},
		},
	}

	for name, steps := range scenarios {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fb, fg := newFixture(t), newFixture(t)
			lifecycleScenario(t, fb)
			lifecycleScenario(t, fg)

			for i, args := range steps {
				bOut, bErr, bCode := runBashIn(t, bash, script, fb, map[string]string{"PATH": filepath.Join(fb.root, "bin") + ":/usr/bin:/bin"}, "", args)
				gOut, gErr, gCode := runBashIn(t, bash, script, fg, map[string]string{"PATH": filepath.Join(fg.root, "bin") + ":/usr/bin:/bin", "KLAUDS_GO_BIN": bin}, "", args)

				norm := func(s string, f *fixture) string {
					s = stampRe.ReplaceAllString(strings.ReplaceAll(s, f.root, "{root}"), "{stamp}")
					s = keychainRe.ReplaceAllString(s, "Claude Code-credentials-{hash}")

					if runtime.GOOS != "darwin" {
						s = loginHints.ReplaceAllString(s, "")
					}

					return s
				}

				if norm(bOut, fb) != norm(gOut, fg) || norm(bErr, fb) != norm(gErr, fg) || bCode != gCode {
					t.Errorf("%v:\npython %d %s%s\ngo     %d %s%s", args, bCode, norm(bOut, fb), norm(bErr, fb), gCode, norm(gOut, fg), norm(gErr, fg))
				}

				if bOut == "" && bErr == "" {
					t.Errorf("%v: python printed nothing", args)
				}

				stepBackups(t, fb, i)
				stepBackups(t, fg, i)

				tb, tg := readTree(t, fb.root), readTree(t, fg.root)
				for k, v := range tb {
					if tg[k] != v {
						t.Errorf("%v: %s differs:\npython %q\ngo     %q", args, k, v, tg[k])
					}
				}

				for k := range tg {
					if _, ok := tb[k]; !ok {
						t.Errorf("%v: go wrote %s, python did not", args, k)
					}
				}
			}
		})
	}
}
