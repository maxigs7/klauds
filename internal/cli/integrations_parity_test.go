//go:build !windows

package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"testing"
)

var (
	goBinOnce  sync.Once
	goBinPath  string
	errGoBuild error
	goBinDir   string
)

func TestMain(m *testing.M) {
	code := m.Run()

	if goBinDir != "" {
		_ = os.RemoveAll(goBinDir)
	}

	os.Exit(code)
}

// goBinary builds cmd/klauds once for the tests that go through bin/klauds' dispatch.
func goBinary(t *testing.T) string {
	t.Helper()

	goBinOnce.Do(func() {
		if goBinDir, errGoBuild = os.MkdirTemp("", "klauds-bin"); errGoBuild != nil { //nolint:usetesting // shared by every test, removed in TestMain
			return
		}

		goBinPath = filepath.Join(goBinDir, "klauds")

		out, err := exec.CommandContext(t.Context(), "go", "build", "-o", goBinPath, "../../cmd/klauds").CombinedOutput()
		if err != nil {
			errGoBuild = &ExitError{Code: 1, Err: bareError(string(out))}
		}
	})

	if errGoBuild != nil {
		t.Fatal(errGoBuild)
	}

	return goBinPath
}

const (
	vscodeSettings = "// my settings\n{\n    \"editor.fontSize\": 14, // keep\n    /* block */\n    \"files.exclude\": {\"**/.git\": true},\n}\n"
	driftSettings  = "{\n  \"claudeCode.claudeProcessWrapper\": \"/opt/other-wrapper\",\n  \"workbench.settings.applyToAllProfiles\": [\"editor.fontSize\"]\n}\n"
)

// integrationScenario writes shell profiles and editor settings into a fixture home.
func integrationScenario(t *testing.T, f *fixture, name string) {
	t.Helper()

	// The Python helpers use the macOS editor paths everywhere; Go uses ~/.config on Linux, so editors are only
	// set up where both look in the same place.
	support := filepath.Join(f.user, "Library", "Application Support")
	settings := func(dir, text string) {
		if runtime.GOOS != "darwin" {
			return
		}

		mkdir(t, filepath.Join(support, dir, "User"))
		writeFile(t, filepath.Join(support, dir, "User", "settings.json"), text, 0o600)
	}

	switch name {
	case "fresh":
		if runtime.GOOS == "darwin" {
			mkdir(t, filepath.Join(support, "Code"))
		}
	case "mixed":
		writeFile(t, filepath.Join(f.user, ".zshrc"), "export X=1\n", 0o600)
		writeFile(t, filepath.Join(f.user, ".bashrc"), "alias ll='ls -l'\nclaude() {\n  /x/claude \"$@\"\n}", 0o600)
		settings("Code", vscodeSettings)
		settings("Cursor", driftSettings)
		settings("Windsurf", "{\"a\": ")

		if runtime.GOOS == "darwin" {
			mkdir(t, filepath.Join(f.user, ".vscode", "extensions", "anthropic.claude-code-2.1.0-darwin-arm64"))
		}
	}
}

// parseErr is the JSON library's own message, which differs between Python and Go.
var parseErr = regexp.MustCompile(`(can't parse settings\.json: )[^"\n]*`)

var emptySuggestion = regexp.MustCompile(`\n\nsuggested: klauds integrate(\n|$)`)

// dropPwsh removes the PowerShell host, which the Python helpers do not know.
func dropPwsh(s string) string {
	var out []string

	for l := range strings.SplitSeq(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "pwsh") || strings.HasPrefix(l, "  -    pwsh:") || strings.Contains(l, "  FIX  pwsh:") {
			continue
		}

		out = append(out, strings.Replace(strings.Replace(l, ", pwsh", "", 1), " pwsh", "", 1))
	}

	s = parseErr.ReplaceAllString(strings.Join(out, "\n"), "$1<error>")
	s = emptySuggestion.ReplaceAllString(s, "$1") // pwsh was the only suggestion

	var rows []map[string]string
	if json.Unmarshal([]byte(s), &rows) == nil {
		kept := rows[:0]

		for _, r := range rows {
			if r["name"] != "pwsh" {
				kept = append(kept, r)
			}
		}

		b, _ := json.MarshalIndent(kept, "", "  ")
		s = string(b) + "\n"
	}

	return s
}

// TestIntegrationsParityWithPython runs the same commands through bin/klauds twice, once kept in Python and once
// dispatched to the Go binary (KLAUDS_GO_BIN), on twin fixtures, and compares output, exit codes and edited files.
func TestIntegrationsParityWithPython(t *testing.T) {
	t.Parallel()

	script, bash := parityTools(t)
	bin := goBinary(t)

	steps := [][]string{
		{"integrations"},
		{"integrations", "--json"},
		{"doctor"},
		{"integrate"},
		{"integrate", "nope", "zsh", "other"},
		{"integrate", "zsh", "bash", "--dry-run"},
		{"integrate", "zsh", "bash"},
		{"integrate", "zsh"},
		{"integrations"},
		{"integrate", "--remove", "zsh", "bash"},
		{"integrate", "bash", "--remove"},
	}

	if runtime.GOOS == "darwin" {
		steps = append(steps,
			[]string{"integrate", "vscode", "--dry-run"},
			[]string{"integrate", "vscode"},
			[]string{"integrate", "vscode"},
			[]string{"integrations", "--json"},
			[]string{"integrate", "cursor"},
			[]string{"integrate", "windsurf"},
			[]string{"integrate", "vscode-insiders"},
			[]string{"doctor"},
			[]string{"integrate", "--remove", "vscode", "cursor"},
			[]string{"integrate", "--remove", "vscode"},
		)
	}

	for _, scenario := range []string{"fresh", "mixed"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()

			fb, fg := newFixture(t), newFixture(t)
			integrationScenario(t, fb, scenario)
			integrationScenario(t, fg, scenario)

			env := map[string]string{"SHELL": "/bin/zsh"}
			goEnv := map[string]string{"SHELL": "/bin/zsh", "KLAUDS_GO_BIN": bin}

			for _, args := range steps {
				bOut, bErr, bCode := runBashIn(t, bash, script, fb, env, "", args)
				gOut, gErr, gCode := runBashIn(t, bash, script, fg, goEnv, "", args)

				norm := func(s string, f *fixture) string { return dropPwsh(strings.ReplaceAll(s, f.root, "{root}")) }

				if norm(bOut, fb) != norm(gOut, fg) || norm(bErr, fb) != norm(gErr, fg) || bCode != gCode {
					t.Errorf("%v:\npython %d %s%s\ngo     %d %s%s", args, bCode, norm(bOut, fb), norm(bErr, fb), gCode, norm(gOut, fg), norm(gErr, fg))
				}

				if bOut == "" && bErr == "" {
					t.Errorf("%v: python printed nothing", args)
				}

				compareTrees(t, args, fb.user, fg.user)
			}

			for _, f := range []*fixture{fb, fg} {
				if entries, _ := os.ReadDir(filepath.Join(f.cfg, "backups")); len(entries) == 0 {
					t.Errorf("no backups written under %s", f.cfg)
				}
			}
		})
	}
}

// compareTrees requires the same files with the same content under two homes.
func compareTrees(t *testing.T, step []string, a, b string) {
	t.Helper()

	read := func(root string) map[string]string {
		out := map[string]string{}

		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil //nolint:nilerr // compare what can be read
			}

			rel, _ := filepath.Rel(root, p)
			c, _ := os.ReadFile(p) // #nosec G304 -- test fixture
			out[rel] = strings.ReplaceAll(string(c), root, "{home}")

			return nil
		})

		return out
	}

	fa, fb := read(a), read(b)
	for k, v := range fa {
		if fb[k] != v {
			t.Errorf("%v: %s differs:\npython %q\ngo     %q", step, k, v, fb[k])
		}
	}

	for k := range fb {
		if _, ok := fa[k]; !ok {
			t.Errorf("%v: go wrote %s, python did not", step, k)
		}
	}
}

func TestDropPwsh(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"  zsh   not installed\n  pwsh  available  ~/.config/powershell/p.ps1  -> klauds integrate pwsh\n\nsuggested: klauds integrate pwsh\n": "  zsh   not installed\n",
		"  zsh   available  ~/.zshrc\n  pwsh  available\n\nsuggested: klauds integrate zsh pwsh\n":                                             "  zsh   available  ~/.zshrc\n\nsuggested: klauds integrate zsh\n",
		"router:\n  -    pwsh: available (~/p.ps1)\n  ok   zsh: configured\n":                                                                  "router:\n  ok   zsh: configured\n",
	}

	for in, want := range tests {
		if got := dropPwsh(in); got != want {
			t.Errorf("dropPwsh(%q) = %q, want %q", in, got, want)
		}
	}
}
