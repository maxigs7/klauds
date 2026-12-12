//go:build !windows

package cli

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// setupScenario: "fresh" has no klauds config, a login in ~/.claude and one in ~/.claude-old; "existing" has a
// signed-in account with a status line script that records usage, a signed-out one, routes and shared settings.
func setupScenario(t *testing.T, f *fixture, fresh bool) {
	t.Helper()

	u := f.user
	files := map[string]string{
		u + "/.claude/settings.json":        `{"model": "opus", "statusLine": {"type": "command", "command": "~/bin/line.sh"}}`,
		u + "/.claude/skills/s/SKILL.md":    "skill\n",
		u + "/bin/line.sh":                  "#!/bin/sh\necho line\n",
		u + "/.zshrc":                       "# zsh\n",
		filepath.Join(f.root, "bin/claude"): claudeStub,
	}

	if fresh {
		_ = os.Remove(filepath.Join(f.cfg, "accounts"))
		_ = os.Remove(filepath.Join(f.cfg, "routes"))
		files[u+"/.claude.json"] = `{"oauthAccount": {"emailAddress": "ana@acme.test", "organizationName": "Acme Corp"}}`
		files[u+"/.claude-old/.claude.json"] = `{"oauthAccount": {"emailAddress": "ana@gmail.com", "organizationName": "ana@gmail.com's Organization"}}`
		files[u+"/.claude-same/.claude.json"] = `{"oauthAccount": {"emailAddress": "ana@acme.test"}}`
	} else {
		files[f.cfg+"/accounts"] = "# accounts\nwork    ~/.klauds/work\nclient  ~/.klauds/client\n"
		files[f.cfg+"/routes"] = "# routes\n~/DEV/client client\n"
		files[f.cfg+"/settings.shared.json"] = `{"env": {"A": "1"}}`
		files[u+"/.klauds/work/settings.json"] = `{"statusLine": {"command": "sh ~/bin/rec.sh --x"}}`
		files[u+"/bin/rec.sh"] = "#!/bin/sh\nklauds record-usage\n"
		files[u+"/.claude-gone"] = "a file, not a dir\n"
	}

	for p, text := range files {
		mkdir(t, filepath.Dir(p))
		writeFile(t, p, text, 0o755)
	}
}

// TestSetupParityWithPython runs `klauds setup` through bin/klauds kept in Python and dispatched to Go on twin
// fixtures: argument errors, the terminal check, and --yes runs (twice, to check a re-run offers only what is
// missing). The steps call klauds itself (init-shared, sync, doctor), so those go the same way.
func TestSetupParityWithPython(t *testing.T) {
	t.Parallel()

	script, bash := parityTools(t)
	bin := goBinary(t)

	steps := [][]string{
		{"setup", "-h"},
		{"setup", "--nope", "x"},
		{"setup", "--", "--yes"},
		{"setup"},
		{"setup", "--yes"},
		{"setup", "--ye"},
	}

	for _, fresh := range []bool{true, false} {
		name := "existing"
		if fresh {
			name = "fresh"
		}

		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fb, fg := newFixture(t), newFixture(t)
			setupScenario(t, fb, fresh)
			setupScenario(t, fg, fresh)

			sys := systemPathWithoutPwsh(t)

			for i, args := range steps {
				bOut, bErr, bCode := runBashIn(t, bash, script, fb, map[string]string{"PATH": filepath.Join(fb.root, "bin") + ":" + sys}, "", args)
				gOut, gErr, gCode := runBashIn(t, bash, script, fg, map[string]string{"PATH": filepath.Join(fg.root, "bin") + ":" + sys, "KLAUDS_GO_BIN": bin}, "", args)

				norm := func(s string, f *fixture) string {
					s = strings.Replace(s, "\noptions:\n", "\noptional arguments:\n", 1) // argparse ≥ 3.10; Go follows macOS's 3.9
					return stampRe.ReplaceAllString(strings.ReplaceAll(s, f.root, "{root}"), "{stamp}")
				}

				if norm(bOut, fb) != norm(gOut, fg) || norm(bErr, fb) != norm(gErr, fg) || bCode != gCode {
					t.Errorf("%v:\npython %d %s%s\ngo     %d %s%s", args, bCode, norm(bOut, fb), norm(bErr, fb), gCode, norm(gOut, fg), norm(gErr, fg))
				}

				if bOut == "" && bErr == "" {
					t.Errorf("%v: python printed nothing", args)
				}

				mergeBackups(t, fb, i)
				mergeBackups(t, fg, i)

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

// mergeBackups moves every backup a step wrote to cfg/bk/<step>: setup runs several commands, and each may take
// its own stamp.
func mergeBackups(t *testing.T, f *fixture, step int) {
	t.Helper()

	stamps := filepath.Join(f.cfg, "backups")
	dest := filepath.Join(f.cfg, "bk", strconv.Itoa(step))

	err := filepath.WalkDir(stamps, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, _ := filepath.Rel(stamps, p)
		_, rel, _ = strings.Cut(rel, string(filepath.Separator))
		mkdir(t, filepath.Dir(filepath.Join(dest, rel)))

		return os.Rename(p, filepath.Join(dest, rel))
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}

	if err := os.RemoveAll(stamps); err != nil {
		t.Fatal(err)
	}
}

// systemPathWithoutPwsh is /usr/bin:/bin, or where PowerShell is installed (GitHub's Linux runners), a dir of links
// to everything there but pwsh: Go offers the pwsh host, which the Python setup does not know.
func systemPathWithoutPwsh(t *testing.T) string {
	t.Helper()

	sys := []string{"/usr/bin", "/bin"}
	if _, err := exec.LookPath("pwsh"); err != nil {
		return strings.Join(sys, ":")
	}

	dir := filepath.Join(t.TempDir(), "sysbin")
	mkdir(t, dir)

	for _, d := range sys {
		entries, _ := os.ReadDir(d)
		for _, e := range entries {
			if e.Name() == "pwsh" {
				continue
			}

			if err := os.Symlink(filepath.Join(d, e.Name()), filepath.Join(dir, e.Name())); err != nil && !errors.Is(err, fs.ErrExist) {
				t.Fatal(err)
			}
		}
	}

	return dir
}
