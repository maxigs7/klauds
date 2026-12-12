//go:build !windows

package cli

import (
	"bytes"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestParityWithBash runs the ported commands through bin/klauds (with KLAUDS_GO_BIN unset, so bash handles
// them) and through the Go tree on twin fixtures, and requires the same stdout, error line, exit code and files.
func TestParityWithBash(t *testing.T) {
	t.Parallel()

	script, err := filepath.Abs(filepath.Join("..", "..", "bin", "klauds"))
	if err != nil {
		t.Fatal(err)
	}

	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("bin/klauds needs /usr/bin/python3")
	}

	tests := []struct {
		name  string
		args  []string
		env   map[string]string
		files []string // fixture-relative files compared after the command
	}{
		{name: "list", args: []string{"list"}},
		{name: "ls", args: []string{"ls"}},
		{name: "which cwd", args: []string{"which"}},
		{name: "which home", args: []string{"which", "{user}"}},
		{name: "which relative", args: []string{"which", ".."}},
		{name: "which env", args: []string{"which"}, env: map[string]string{"KLAUDS_ACCOUNT": "me"}},
		{name: "which explicit", args: []string{"which"}, env: map[string]string{"CLAUDE_CONFIG_DIR": "/x"}},
		{name: "which unknown env", args: []string{"which"}, env: map[string]string{"KLAUDS_ACCOUNT": "ghost"}},
		{name: "default show", args: []string{"default"}},
		{name: "default set", args: []string{"default", "client"}, files: []string{"cfg/routes"}},
		{name: "default unknown", args: []string{"default", "ghost"}, files: []string{"cfg/routes"}},
		{name: "add", args: []string{"add", "new"}, files: []string{"cfg/accounts"}},
		{name: "add dir", args: []string{"add", "other", "~/x/other"}, files: []string{"cfg/accounts"}},
		{name: "add duplicate", args: []string{"add", "work"}, files: []string{"cfg/accounts"}},
		{name: "pin", args: []string{"pin", "me"}, files: []string{"u/DEV/client/.klauds-account"}},
		{name: "pin no account", args: []string{"pin"}},
		{name: "pin unknown", args: []string{"pin", "ghost"}},
		{name: "pin not a dir", args: []string{"pin", "me", "{root}/nope"}},
		{name: "run unknown", args: []string{"run", "ghost"}},
		{name: "login missing", args: []string{"login"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fb, fg := newFixture(t), newFixture(t)

			bashOut, bashErr, bashCode := runBash(t, bash, script, fb, tt.env, expand(tt.args, fb))
			if bashOut == "" && bashErr == "" {
				t.Fatal("bash printed nothing: the comparison would pass vacuously")
			}

			maps.Copy(fg.env, tt.env)

			goOut, goErr := fg.run(t, expand(tt.args, fg)...)
			goCode, goLine := exitCode(goErr), ""

			if goErr != nil && goErr.Error() != "" {
				goLine = errLine(goErr)
			}

			norm := func(s string, f *fixture) string { return strings.ReplaceAll(s, f.root, "{root}") }

			if norm(bashOut, fb) != norm(goOut, fg) {
				t.Errorf("stdout:\nbash %q\ngo   %q", norm(bashOut, fb), norm(goOut, fg))
			}

			if norm(bashErr, fb) != norm(goLine, fg) || bashCode != goCode {
				t.Errorf("error:\nbash %d %q\ngo   %d %q", bashCode, norm(bashErr, fb), goCode, norm(goLine, fg))
			}

			for _, rel := range tt.files {
				b, _ := os.ReadFile(filepath.Join(fb.root, rel))
				g, _ := os.ReadFile(filepath.Join(fg.root, rel))

				if norm(string(b), fb) != norm(string(g), fg) {
					t.Errorf("%s:\nbash %q\ngo   %q", rel, b, g)
				}
			}
		})
	}
}

func expand(args []string, f *fixture) []string {
	out := make([]string, len(args))
	for i, a := range args {
		out[i] = strings.NewReplacer("{user}", f.user, "{root}", f.root).Replace(a)
	}

	return out
}

func runBash(t *testing.T, bash, script string, f *fixture, extra map[string]string, args []string) (stdout, stderr string, code int) {
	t.Helper()

	return runBashIn(t, bash, script, f, extra, "", args)
}

// runBashIn runs bin/klauds in the fixture with stdin; extra overrides the base environment (PATH included).
func runBashIn(t *testing.T, bash, script string, f *fixture, extra map[string]string, stdin string, args []string) (stdout, stderr string, code int) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), bash, append([]string{script}, args...)...) // #nosec G204 -- test fixture
	cmd.Dir = f.cwd
	cmd.Stdin = strings.NewReader(stdin)

	env := map[string]string{"HOME": f.user, "KLAUDS_HOME": f.cfg, "PATH": "/usr/bin:/bin"}
	if tz, ok := os.LookupEnv("TZ"); ok {
		env["TZ"] = tz // an empty TZ means UTC, not local
	}

	maps.Copy(env, extra)

	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}

	var out, errb bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errb

	err := cmd.Run()

	if ee, ok := errors.AsType[*exec.ExitError](err); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}

	return out.String(), errb.String(), code
}

// errLine is what main prints for err on stderr.
func errLine(err error) string {
	e, ok := errors.AsType[*ExitError](err)

	switch {
	case err == nil, ok && e.Err == nil:
		return ""
	case ok && e.Bare:
		return e.Err.Error() + "\n"
	default:
		return "klauds: " + err.Error() + "\n"
	}
}
