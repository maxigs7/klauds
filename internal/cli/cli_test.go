package cli

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/version"
)

type fixture struct {
	root, user, cfg, project, realClaude string
	env                                  map[string]string
	cwd                                  string
	execBin                              string
	execArgs, execEnv                    []string
	execCode                             int
	stdin                                string
}

func homeVar() string {
	if runtime.GOOS == "windows" {
		return "USERPROFILE"
	}

	return "HOME"
}

func newFixture(t *testing.T) *fixture {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	f := &fixture{
		root: root, user: filepath.Join(root, "u"), cfg: filepath.Join(root, "cfg"),
		project: filepath.Join(root, "u", "DEV", "client"),
	}
	for _, d := range []string{f.cfg, f.project, filepath.Join(root, "bin")} {
		mkdir(t, d)
	}

	claude := "claude"
	if runtime.GOOS == "windows" {
		claude += ".exe"
	}

	f.realClaude = filepath.Join(root, "bin", claude)
	writeFile(t, f.realClaude, "#!/bin/sh\n", 0o755)
	writeFile(t, filepath.Join(f.cfg, "accounts"), "work ~/.klauds/work\nclient /elsewhere/client\nme default\n", 0o600)
	writeFile(t, filepath.Join(f.cfg, "routes"), "~/DEV/client client\n*  work\n", 0o600)
	mkdir(t, filepath.Join(f.user, ".klauds", "work"))
	writeFile(t, filepath.Join(f.user, ".klauds", "work", ".claude.json"), `{"oauthAccount":{"emailAddress":"ana@work.test","organizationName":"Work"}}`, 0o600)
	writeFile(t, filepath.Join(f.user, ".claude.json"), `{"oauthAccount":{"emailAddress":"ana@me.test"}}`, 0o600)

	f.env = map[string]string{"KLAUDS_HOME": f.cfg, homeVar(): f.user, "PATH": filepath.Join(root, "bin")}
	f.cwd = f.project

	return f
}

func mkdir(t *testing.T, d string) {
	t.Helper()

	if err := os.MkdirAll(d, 0o750); err != nil {
		t.Fatal(err)
	}
}

func writeFile(t *testing.T, p, s string, mode os.FileMode) {
	t.Helper()

	if err := os.WriteFile(p, []byte(s), mode); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) app() *App {
	return &App{
		Getenv: func(k string) string { return f.env[k] },
		Environ: func() []string {
			var out []string
			for k, v := range f.env {
				out = append(out, k+"="+v)
			}

			return out
		},
		Getwd: func() (string, error) { return f.cwd, nil },
		Self:  filepath.Join(f.root, "klauds"),
		Exec: func(bin string, args, env []string) int {
			f.execBin, f.execArgs, f.execEnv = bin, args, env

			return f.execCode
		},
	}
}

func (f *fixture) run(t *testing.T, args ...string) (string, error) {
	t.Helper()

	var out bytes.Buffer

	root := NewRootCmd(f.app())
	root.SetOut(&out)
	root.SetErr(&out)
	root.SetIn(strings.NewReader(f.stdin))

	err := execute(root, args)

	return out.String(), err
}

func exitCode(err error) int {
	if e, ok := errors.AsType[*ExitError](err); ok {
		return e.Code
	}

	if err != nil {
		return 1
	}

	return 0
}

func TestVersion(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	got, err := f.run(t, "version")
	if err != nil || got != version.Version+"\n" {
		t.Errorf("version = %q, %v", got, err)
	}

	got, _ = f.run(t, "version", "--long")
	if got != version.String()+"\n" {
		t.Errorf("version --long = %q", got)
	}

	if got, err := f.run(t, "--version"); err != nil || got != version.Version+"\n" {
		t.Errorf("--version = %q, %v", got, err)
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	got, err := f.run(t, "list")
	if err != nil {
		t.Fatal(err)
	}

	want := "  work         ~" + string(filepath.Separator) + filepath.Join(".klauds", "work") + strings.Repeat(" ", 28-len("~/.klauds/work")) + " ana@work.test  [Work]\n" +
		"* client       /elsewhere/client            (not signed in)\n" +
		"  me           default                      ana@me.test  [-]\n"
	if got != want {
		t.Errorf("list =\n%q\nwant\n%q", got, want)
	}

	if alias, _ := f.run(t, "ls"); alias != got {
		t.Errorf("ls differs from list")
	}
}

func TestWhich(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	sep := string(filepath.Separator)

	tests := []struct {
		name string
		args []string
		env  map[string]string
		want string
	}{
		{"cwd", []string{"which"}, nil, "client\t(route)\t/elsewhere/client\t(not signed in)\n"},
		{"path", []string{"which", f.user}, nil, "work\t(route *)\t~" + sep + filepath.Join(".klauds", "work") + "\tana@work.test  [Work]\n"},
		{"relative", []string{"which", ".."}, nil, "work\t(route *)\t~" + sep + filepath.Join(".klauds", "work") + "\tana@work.test  [Work]\n"},
		{"env account", []string{"which"}, map[string]string{"KLAUDS_ACCOUNT": "me"}, "me\t(env KLAUDS_ACCOUNT)\tdefault\tana@me.test  [-]\n"},
		{"explicit dir", []string{"which"}, map[string]string{"CLAUDE_CONFIG_DIR": "/x"}, "explicit CLAUDE_CONFIG_DIR=/x (routing bypassed in this shell)\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			g := newFixture(t)
			maps.Copy(g.env, tt.env)

			args := slices.Clone(tt.args)
			for i, a := range args {
				args[i] = strings.Replace(a, f.user, g.user, 1)
			}

			got, err := g.run(t, args...)
			if err != nil {
				t.Fatal(err)
			}

			if got != tt.want {
				t.Errorf("got %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRunAndAuth(t *testing.T) {
	t.Parallel()

	tests := []struct {
		args     []string
		wantArgs []string
		wantDir  string // "" = CLAUDE_CONFIG_DIR unset
	}{
		{[]string{"run", "work", "-p", "--model", "x"}, []string{"-p", "--model", "x"}, "work"},
		{[]string{"login", "work"}, []string{"auth", "login"}, "work"},
		{[]string{"logout", "me"}, []string{"auth", "logout"}, ""},
		{[]string{"status", "work", "--json"}, []string{"auth", "status", "--json"}, "work"},
	}

	for _, tt := range tests {
		t.Run(strings.Join(tt.args, " "), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			f.env["CLAUDE_CODE_USER_EMAIL"] = "host@x.test"

			if _, err := f.run(t, tt.args...); err != nil {
				t.Fatal(err)
			}

			if f.execBin != f.realClaude || !slices.Equal(f.execArgs, tt.wantArgs) {
				t.Errorf("exec %q %q, want %q %q", f.execBin, f.execArgs, f.realClaude, tt.wantArgs)
			}

			wantDir := ""
			if tt.wantDir != "" {
				wantDir = filepath.Join(f.user, ".klauds", tt.wantDir)
			}

			gotDir := ""

			for _, kv := range f.execEnv {
				if v, ok := strings.CutPrefix(kv, "CLAUDE_CONFIG_DIR="); ok {
					gotDir = v
				}

				if strings.HasPrefix(kv, "CLAUDE_CODE_USER_EMAIL=") {
					t.Error("host identity leaked")
				}
			}

			if gotDir != wantDir {
				t.Errorf("CLAUDE_CONFIG_DIR = %q, want %q", gotDir, wantDir)
			}
		})
	}
}

func TestRunExitCode(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.execCode = 42

	if _, err := f.run(t, "run", "work"); exitCode(err) != 42 {
		t.Errorf("exit = %d (%v), want 42", exitCode(err), err)
	}
}

func TestAdd(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	got, err := f.run(t, "add", "new")
	if err != nil || got != "added new -> ~/.klauds/new\nnext: klauds sync new && klauds login new\n" {
		t.Fatalf("add = %q, %v", got, err)
	}

	if st, err := os.Stat(filepath.Join(f.user, ".klauds", "new")); err != nil || !st.IsDir() {
		t.Errorf("dir not created: %v", err)
	}

	b, _ := os.ReadFile(filepath.Join(f.cfg, "accounts"))
	if !strings.HasSuffix(string(b), "\nnew          ~/.klauds/new\n") {
		t.Errorf("accounts file = %q", b)
	}

	if _, err := f.run(t, "add", "new"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("duplicate: %v", err)
	}

	if _, err := f.run(t, "add", "bad name"); err == nil {
		t.Error("invalid name accepted")
	}

	if _, err := f.run(t, "add"); exitCode(err) != 2 {
		t.Errorf("no args: exit %d", exitCode(err))
	}
}

func TestAddWithoutAccountsFile(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.env["KLAUDS_HOME"] = filepath.Join(f.root, "fresh")

	if _, err := f.run(t, "add", "solo", "default"); err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(filepath.Join(f.root, "fresh", "accounts"))
	if string(b) != "solo         default\n" {
		t.Errorf("accounts = %q", b)
	}
}

func TestDefault(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	if got, err := f.run(t, "default"); err != nil || got != "work\n" {
		t.Errorf("default = %q, %v", got, err)
	}

	if got, err := f.run(t, "default", "client"); err != nil || got != "every other folder (*) -> client\n" {
		t.Errorf("default client = %q, %v", got, err)
	}

	b, _ := os.ReadFile(filepath.Join(f.cfg, "routes"))
	if string(b) != "~/DEV/client client\n*                        client\n" {
		t.Errorf("routes = %q", b)
	}

	if _, err := f.run(t, "default", "ghost"); err == nil || !strings.Contains(err.Error(), "unknown account 'ghost'") {
		t.Errorf("unknown: %v", err)
	}

	writeFile(t, filepath.Join(f.cfg, "routes"), "~/x work", 0o600)

	if _, err := f.run(t, "default"); err == nil || !strings.Contains(err.Error(), "no * route") {
		t.Errorf("no * route: %v", err)
	}

	if _, err := f.run(t, "default", "me"); err != nil {
		t.Fatal(err)
	}

	b, _ = os.ReadFile(filepath.Join(f.cfg, "routes"))
	if string(b) != "~/x work\n*                        me\n" {
		t.Errorf("appended routes = %q", b)
	}
}

func TestDefaultCreatesRoutes(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	if err := os.Remove(filepath.Join(f.cfg, "routes")); err != nil {
		t.Fatal(err)
	}

	if _, err := f.run(t, "default", "work"); err != nil {
		t.Fatal(err)
	}

	b, _ := os.ReadFile(filepath.Join(f.cfg, "routes"))
	if !strings.HasPrefix(string(b), "# <path prefix>") || !strings.HasSuffix(string(b), "\n*                        work\n") {
		t.Errorf("routes = %q", b)
	}
}

func TestPin(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	got, err := f.run(t, "pin", "me")
	if err != nil || !strings.HasPrefix(got, "pinned "+f.project+" -> me\n") {
		t.Fatalf("pin = %q, %v", got, err)
	}

	if b, _ := os.ReadFile(filepath.Join(f.project, ".klauds-account")); string(b) != "me\n" {
		t.Errorf("marker = %q", b)
	}

	if _, err := f.run(t, "pin", "me", filepath.Join(f.root, "nope")); err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Errorf("missing dir: %v", err)
	}

	if _, err := f.run(t, "pin"); err == nil || err.Error() != "account name required" {
		t.Errorf("no account: %v", err)
	}
}

func TestUnpin(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	if _, err := f.run(t, "pin", "me"); err != nil {
		t.Fatal(err)
	}

	if got, err := f.run(t, "unpin"); err != nil || got != "unpinned "+f.project+" (was me)\nnow runs as client (route)\n" {
		t.Errorf("unpin = %q, %v", got, err)
	}

	if _, err := f.run(t, "unpin"); exitCode(err) != 1 {
		t.Errorf("unpin twice: %v", err)
	}
}

func TestRoute(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	foo := filepath.Join(f.user, "foo")

	if got, err := f.run(t, "route", "add", "me", foo); err != nil || got != "routed "+foo+" -> me\nnote: the folder does not exist yet\n" {
		t.Errorf("route add = %q, %v", got, err)
	}

	if _, err := f.run(t, "pin", "me"); err != nil {
		t.Fatal(err)
	}

	if got, err := f.run(t, "route", "add", "work"); err != nil || !strings.Contains(got, "note: it still runs as me (marker ") {
		t.Errorf("route add under a pin = %q, %v", got, err)
	}

	tilde := func(elem ...string) string { return filepath.Join(append([]string{"~"}, elem...)...) }
	want := fmt.Sprintf("route  %-40s  work\nroute  %-40s  work\nroute  %-40s  me\npin    %-40s  me\n",
		tilde("DEV", "client"), "*", tilde("foo"), tilde("DEV", "client"))

	if got, err := f.run(t, "route", "list"); err != nil || got != want {
		t.Errorf("route list = %q, %v\nwant %q", got, err, want)
	}

	if got, err := f.run(t, "route", "remove", foo); err != nil || got != "removed the route of "+foo+"\nnow runs as work (route *)\n" {
		t.Errorf("route remove = %q, %v", got, err)
	}

	if _, err := f.run(t, "route", "add", "ghost"); err == nil || !strings.Contains(err.Error(), "unknown account 'ghost'") {
		t.Errorf("unknown account: %v", err)
	}

	if _, err := f.run(t, "route", "add"); err == nil || err.Error() != "account name required" {
		t.Errorf("no account: %v", err)
	}

	for _, args := range [][]string{{"route"}, {"route", "bogus"}} {
		if _, err := f.run(t, args...); exitCode(err) != 2 {
			t.Errorf("%v: exit %d", args, exitCode(err))
		}
	}
}

func TestMissingConfigAndUsage(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.env["KLAUDS_HOME"] = filepath.Join(f.root, "none")

	if _, err := f.run(t, "list"); err == nil || !strings.Contains(err.Error(), "run `klauds setup`") {
		t.Errorf("list without accounts: %v", err)
	}

	if _, err := f.run(t, "nope"); exitCode(err) != 2 {
		t.Errorf("unknown command: exit %d", exitCode(err))
	}

	if _, err := f.run(t, "list", "--bogus"); exitCode(err) != 2 {
		t.Errorf("bad flag: exit %d", exitCode(err))
	}
}

func TestOwners(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	projects := filepath.Join(f.user, ".claude", "projects", "-p")
	mkdir(t, projects)

	for sid, uuid := range map[string]string{"a": "aaaa-1111", "b": "aaaa-1111", "c": "aaab-2222"} {
		writeFile(t, filepath.Join(projects, sid+".jsonl"), `{"type":"session-owner","accountUuid":"`+uuid+`"}`+"\n"+
			`{"type":"user","timestamp":"`+time.Now().UTC().Format(time.RFC3339)+`","cwd":"/p"}`+"\n", 0o600)
	}

	out, err := f.run(t, "owners")
	if err != nil || !strings.Contains(out, "without a name:\n  aaaa-111  2 sessions, ") || !strings.Contains(out, "  aaab-222  1 session, ") {
		t.Errorf("list: %v\n%s", err, out)
	}

	if _, err := f.run(t, "owners", "aaa", "old"); err == nil || !strings.Contains(err.Error(), "matches 2 logins") {
		t.Errorf("ambiguous id: %v", err)
	}

	if _, err := f.run(t, "owners", "aaaa"); err == nil {
		t.Error("an id without a name was accepted")
	}

	if out, err := f.run(t, "owners", "aaaa", "old"); err != nil || out != "aaaa -> old\n" {
		t.Errorf("name: %v\n%s", err, out)
	}

	out, err = f.run(t, "owners")
	if err != nil || !strings.HasPrefix(out, "aaaa-111  old\nwithout a name:\n  aaab-222") {
		t.Errorf("list after naming: %v\n%s", err, out)
	}
}
