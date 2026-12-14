//go:build integration

package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// The test binary doubles as a fake claude: copied to real/claude and run with KLAUDS_TEST_STUB=1, it prints what
// it received as JSON on stdout and exits with $STUB_EXIT.
func TestMain(m *testing.M) {
	if os.Getenv("KLAUDS_TEST_STUB") == "1" {
		stub()
	}

	os.Exit(m.Run())
}

type stubReport struct {
	Args  []string          `json:"args"`
	Cwd   string            `json:"cwd"`
	Env   map[string]string `json:"env"`
	Stdin string            `json:"stdin"`
}

func stub() {
	if os.Getenv("STUB_MODE") == "ctrl" {
		stubWaitInterrupt()
	}

	cwd, _ := os.Getwd()
	if r, err := filepath.EvalSymlinks(cwd); err == nil {
		cwd = r
	}

	rep := stubReport{Args: os.Args[1:], Cwd: cwd, Env: map[string]string{}}

	for _, k := range []string{"CLAUDE_CONFIG_DIR", "KLAUDS_ACCOUNT_ACTIVE", "KLAUDS_CWD", "KLAUDS_ROUTE_HOP", "CLAUDE_CODE_USER_EMAIL"} {
		if v, ok := os.LookupEnv(k); ok {
			rep.Env[k] = v
		}
	}

	if os.Getenv("STUB_STDIN") == "1" {
		b, _ := io.ReadAll(os.Stdin)
		rep.Stdin = string(b)
	}

	_ = json.NewEncoder(os.Stdout).Encode(rep)

	code, _ := strconv.Atoi(os.Getenv("STUB_EXIT"))
	os.Exit(code)
}

type env struct {
	root, bin, shims, real, user, cfg string
}

func exeName(n string) string {
	if runtime.GOOS == "windows" {
		return n + ".exe"
	}

	return n
}

func setup(t *testing.T) env {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	e := env{
		root: root, bin: filepath.Join(root, "bin"), shims: filepath.Join(root, "shims"),
		real: filepath.Join(root, "real"), user: filepath.Join(root, "user"), cfg: filepath.Join(root, "cfg"),
	}
	for _, d := range []string{e.bin, e.shims, e.real, filepath.Join(e.user, "DEV", "client", "p"), e.cfg} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	build := exec.CommandContext(t.Context(), "go", "build", "-o", filepath.Join(e.bin, exeName("klauds")), ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	copyFile(t, filepath.Join(e.bin, exeName("klauds")), filepath.Join(e.bin, exeName("klauds-route")))
	copyFile(t, filepath.Join(e.bin, exeName("klauds")), filepath.Join(e.shims, exeName("claude")))

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	copyFile(t, self, filepath.Join(e.real, exeName("claude")))

	write(t, filepath.Join(e.cfg, "accounts"), "work ~/.klauds/work\nclient ~/.klauds/client\n")
	write(t, filepath.Join(e.cfg, "routes"), "~/DEV/client client\n* work\n")

	return e
}

func copyFile(t *testing.T, from, to string) {
	t.Helper()

	b, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(to, b, 0o755); err != nil {
		t.Fatal(err)
	}
}

func write(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

// run executes a binary with a clean environment rooted in the fixture.
func (e env) run(t *testing.T, dir, stdin, bin string, args []string, extra ...string) (stubReport, string, int) {
	t.Helper()

	homeVar := "HOME"
	if runtime.GOOS == "windows" {
		homeVar = "USERPROFILE"
	}

	cmd := exec.CommandContext(t.Context(), bin, args...)
	cmd.Dir = dir

	cmd.Env = append([]string{
		"KLAUDS_TEST_STUB=1", "KLAUDS_HOME=" + e.cfg, homeVar + "=" + e.user,
		"PATH=" + e.shims + string(os.PathListSeparator) + e.real,
		"SystemRoot=" + os.Getenv("SystemRoot"),
	}, extra...)
	cmd.Stdin = strings.NewReader(stdin)

	var stdout, stderr bytes.Buffer

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	err := cmd.Run()

	code := 0
	if ee := (*exec.ExitError)(nil); errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}

	var rep stubReport

	_ = json.Unmarshal(stdout.Bytes(), &rep)

	return rep, stdout.String() + stderr.String(), code
}

func TestRouterIntegration(t *testing.T) {
	t.Parallel()

	e := setup(t)
	shim := filepath.Join(e.shims, exeName("claude"))
	router := filepath.Join(e.bin, exeName("klauds-route"))
	realBin := filepath.Join(e.real, exeName("claude"))
	project := filepath.Join(e.user, "DEV", "client", "p")
	clientDir := filepath.Join(e.user, ".klauds", "client")
	workDir := filepath.Join(e.user, ".klauds", "work")

	t.Run("PATH shim routes by cwd", func(t *testing.T) {
		t.Parallel()

		rep, out, code := e.run(t, project, "", shim, []string{"--x", "a b", `q"t`, `x\y`})
		if code != 0 || !slices.Equal(rep.Args, []string{"--x", "a b", `q"t`, `x\y`}) || rep.Cwd != project {
			t.Fatalf("code %d, report %+v\n%s", code, rep, out)
		}

		if rep.Env["CLAUDE_CONFIG_DIR"] != clientDir || rep.Env["KLAUDS_ACCOUNT_ACTIVE"] != "client" {
			t.Errorf("env %v", rep.Env)
		}
	})

	t.Run("wrapper style", func(t *testing.T) {
		t.Parallel()

		rep, out, code := e.run(t, e.user, "", router, []string{realBin, "--resume"}, "KLAUDS_CWD="+project)
		if code != 0 || !slices.Equal(rep.Args, []string{"--resume"}) {
			t.Fatalf("code %d, report %+v\n%s", code, rep, out)
		}

		if rep.Env["CLAUDE_CONFIG_DIR"] != clientDir {
			t.Errorf("KLAUDS_CWD not used: %v", rep.Env)
		}

		if _, ok := rep.Env["KLAUDS_CWD"]; ok {
			t.Error("KLAUDS_CWD leaked")
		}
	})

	t.Run("exit code forwarded", func(t *testing.T) {
		t.Parallel()

		_, out, code := e.run(t, e.user, "", shim, nil, "STUB_EXIT=42")
		if code != 42 {
			t.Errorf("code %d, want 42\n%s", code, out)
		}
	})

	t.Run("stdin piped", func(t *testing.T) {
		t.Parallel()

		rep, out, _ := e.run(t, e.user, "hello\n", shim, nil, "STUB_STDIN=1")
		if rep.Stdin != "hello\n" || rep.Env["CLAUDE_CONFIG_DIR"] != workDir {
			t.Errorf("report %+v\n%s", rep, out)
		}
	})

	t.Run("recursion refused", func(t *testing.T) {
		t.Parallel()

		_, out, code := e.run(t, e.user, "", shim, nil, "KLAUDS_REAL_BIN="+shim)
		if code != 126 || !strings.Contains(out, "refusing") {
			t.Errorf("code %d, want 126\n%s", code, out)
		}
	})

	t.Run("CLI under its own name", func(t *testing.T) {
		t.Parallel()

		_, out, code := e.run(t, e.user, "", filepath.Join(e.bin, exeName("klauds")), []string{"version", "--long"})
		if code != 0 || !strings.HasPrefix(out, "klauds ") {
			t.Errorf("code %d\n%s", code, out)
		}
	})

	t.Run("klauds run ignores routing and forwards the exit code", func(t *testing.T) {
		t.Parallel()

		rep, out, code := e.run(t, e.user, "", filepath.Join(e.bin, exeName("klauds")), []string{"run", "client", "-p", "a b"},
			"KLAUDS_REAL_BIN="+realBin, "STUB_EXIT=7", "CLAUDE_CODE_USER_EMAIL=host@x.test")
		if code != 7 || !slices.Equal(rep.Args, []string{"-p", "a b"}) {
			t.Fatalf("code %d, report %+v\n%s", code, rep, out)
		}

		if rep.Env["CLAUDE_CONFIG_DIR"] != clientDir || rep.Env["KLAUDS_ACCOUNT_ACTIVE"] != "client" {
			t.Errorf("env %v", rep.Env)
		}

		if _, ok := rep.Env["CLAUDE_CODE_USER_EMAIL"]; ok {
			t.Error("host identity leaked")
		}
	})

	t.Run("klauds status runs claude auth status", func(t *testing.T) {
		t.Parallel()

		rep, out, code := e.run(t, project, "", filepath.Join(e.bin, exeName("klauds")), []string{"status", "work"},
			"KLAUDS_REAL_BIN="+realBin)
		if code != 0 || !slices.Equal(rep.Args, []string{"auth", "status"}) || rep.Env["CLAUDE_CONFIG_DIR"] != workDir {
			t.Errorf("code %d, report %+v\n%s", code, rep, out)
		}
	})
}

// stubWaitInterrupt writes its pid to $STUB_PIDFILE, then exits 130 on Ctrl+C / Ctrl+Break, or 124 after 20 s.
func stubWaitInterrupt() {
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt)

	_ = os.WriteFile(os.Getenv("STUB_PIDFILE"), []byte(strconv.Itoa(os.Getpid())), 0o600)

	select {
	case <-sigs:
		fmt.Println("got-signal")
		os.Exit(130)
	case <-time.After(20 * time.Second):
		fmt.Println("no-signal")
		os.Exit(124)
	}
}
