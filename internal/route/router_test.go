package route

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	root, home, user, real, self, work, project string
}

func exe(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}

	return name
}

func newFixture(t *testing.T) fixture {
	t.Helper()

	root := tree(t, []string{"cfg", "user/DEV/client/p", "user/DEV/other", "real", "shims"}, nil)
	f := fixture{
		root:    root,
		home:    filepath.Join(root, "cfg"),
		user:    filepath.Join(root, "user"),
		real:    filepath.Join(root, "real", exe("claude")),
		self:    filepath.Join(root, "shims", exe("claude")),
		work:    filepath.Join(root, "user", ".klauds", "work"),
		project: filepath.Join(root, "user", "DEV", "client", "p"),
	}

	writeFile(t, f.real, "real", 0o755)
	writeFile(t, f.self, "router", 0o755)
	writeFile(t, filepath.Join(f.home, "accounts"), "work ~/.klauds/work\nclient ~/.klauds/client\nme default\n", 0o600)
	writeFile(t, filepath.Join(f.home, "routes"), "~/DEV/client client\n* work\n", 0o600)

	return f
}

func writeFile(t *testing.T, path, content string, mode os.FileMode) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) environ(extra ...string) []string {
	homeVar := "HOME"
	if runtime.GOOS == "windows" {
		homeVar = "USERPROFILE"
	}

	base := []string{
		"KLAUDS_HOME=" + f.home,
		homeVar + "=" + f.user,
		"PATH=" + filepath.Join(f.root, "shims") + string(os.PathListSeparator) + filepath.Join(f.root, "real"),
	}

	return append(base, extra...)
}

func (f fixture) proc(args []string, extra ...string) Proc {
	return Proc{Args: args, Environ: f.environ(extra...), Self: f.self, Cwd: f.user, Pid: 42}
}

func envOf(l Launch, key string) (string, bool) {
	for _, kv := range l.Env {
		if k, v, _ := strings.Cut(kv, "="); k == key {
			return v, true
		}
	}

	return "", false
}

func TestPlanAccounts(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	client := filepath.Join(f.user, ".klauds", "client")

	tests := []struct {
		name       string
		cwd        string
		extra      []string
		wantDir    string // "" = CLAUDE_CONFIG_DIR unset
		wantActive string
	}{
		{"fallback route", f.user, nil, f.work, "work"},
		{"prefix route", f.project, nil, client, "client"},
		{"KLAUDS_CWD routes", f.user, []string{"KLAUDS_CWD=~/DEV/client/p"}, client, "client"},
		{"KLAUDS_ACCOUNT", f.project, []string{"KLAUDS_ACCOUNT=me"}, "", "me"},
		{"explicit dir passes through", f.project, []string{"CLAUDE_CONFIG_DIR=/x"}, "/x", ""},
		{"KLAUDS_ACCOUNT beats explicit dir", f.user, []string{"CLAUDE_CONFIG_DIR=/x", "KLAUDS_ACCOUNT=client"}, client, "client"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := f.proc([]string{"--x"}, tt.extra...)
			p.Cwd = tt.cwd

			l, err := Plan(p)
			if err != nil {
				t.Fatal(err)
			}

			if dir, _ := envOf(l, configVar); dir != tt.wantDir {
				t.Errorf("CLAUDE_CONFIG_DIR = %q, want %q", dir, tt.wantDir)
			}

			if a, _ := envOf(l, activeVar); a != tt.wantActive {
				t.Errorf("%s = %q, want %q", activeVar, a, tt.wantActive)
			}

			if _, ok := envOf(l, "KLAUDS_CWD"); ok {
				t.Error("KLAUDS_CWD leaked to claude")
			}

			if tt.wantDir != "" && tt.wantDir != "/x" {
				if st, err := os.Stat(tt.wantDir); err != nil || !st.IsDir() {
					t.Errorf("config dir not created: %v", err)
				}
			}
		})
	}
}

func TestPlanBinaryAndArgs(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	tests := []struct {
		name     string
		args     []string
		extra    []string
		wantReal string
		wantArgs []string
	}{
		{"PATH skips the router", []string{"a b", `q"t`}, nil, f.real, []string{"a b", `q"t`}},
		{"wrapper argument", []string{f.real, "--resume"}, nil, f.real, []string{"--resume"}},
		{"KLAUDS_REAL_BIN", []string{"-p"}, []string{"KLAUDS_REAL_BIN=" + f.real}, f.real, []string{"-p"}},
		{"non-claude first arg stays", []string{f.self + "x"}, nil, f.real, []string{f.self + "x"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, err := Plan(f.proc(tt.args, tt.extra...))
			if err != nil {
				t.Fatal(err)
			}

			if l.Real != tt.wantReal || !slices.Equal(l.Args, tt.wantArgs) {
				t.Errorf("got %q %q, want %q %q", l.Real, l.Args, tt.wantReal, tt.wantArgs)
			}

			if hop, _ := envOf(l, hopVar); hop != tt.wantReal {
				t.Errorf("%s = %q", hopVar, hop)
			}
		})
	}
}

func TestPlanStripsHostIdentity(t *testing.T) {
	t.Parallel()

	f := newFixture(t)

	l, err := Plan(f.proc(nil, "CLAUDE_CODE_USER_EMAIL=host@example.com", "CLAUDE_CODE_ACCOUNT_UUID=u", "KLAUDS_HOST=desktop"))
	if err != nil {
		t.Fatal(err)
	}

	for _, k := range append([]string{"KLAUDS_HOST"}, hostIdentityVars...) {
		if _, ok := envOf(l, k); ok {
			t.Errorf("%s leaked to claude", k)
		}
	}
}

func TestPlanErrors(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	noRoutes := newFixture(t)
	writeFile(t, filepath.Join(noRoutes.home, "routes"), "~/elsewhere work\n", 0o600)

	noAccounts := newFixture(t)
	if err := os.Remove(filepath.Join(noAccounts.home, "accounts")); err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name  string
		p     Proc
		isErr error
		text  string
	}{
		{"real is the router", f.proc(nil, "KLAUDS_REAL_BIN="+f.self), ErrRecursion, ""},
		{"previous router launched us", f.proc(nil, hopVar+"="+f.self), ErrRecursion, ""},
		{"unknown account", f.proc(nil, "KLAUDS_ACCOUNT=ghost"), nil, "unknown account 'ghost'"},
		{"no route", noRoutes.proc(nil), nil, "no account for"},
		{"no accounts file", noAccounts.proc(nil), nil, "run `klauds setup`"},
		{"claude not on PATH", Proc{Args: nil, Environ: []string{"KLAUDS_HOME=" + f.home, "HOME=" + f.user, "USERPROFILE=" + f.user, "PATH="}, Self: f.self, Cwd: f.user}, nil, "not found on PATH"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			_, err := Plan(tt.p)
			if err == nil {
				t.Fatal("want error")
			}

			if tt.isErr != nil && !errors.Is(err, tt.isErr) {
				t.Errorf("err = %v, want %v", err, tt.isErr)
			}

			if tt.text != "" && !strings.Contains(err.Error(), tt.text) {
				t.Errorf("err = %v, want it to mention %q", err, tt.text)
			}
		})
	}
}

func TestPlanDebugLog(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFile(t, filepath.Join(f.home, "debug"), "", 0o600)

	p := f.proc(nil, "KLAUDS_HOST=jetbrains")
	p.Now = func() time.Time { return time.Date(2026, 12, 11, 9, 8, 7, 0, time.Local) }

	if _, err := Plan(p); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(filepath.Join(f.home, "route.log"))
	if err != nil {
		t.Fatal(err)
	}

	want := "2026-12-11 09:08:07 host=jetbrains pid=42 cwd=" + f.user + " account=work via=route * config_dir=" + f.work + "\n"
	if string(b) != want {
		t.Errorf("route.log = %q, want %q", b, want)
	}
}
