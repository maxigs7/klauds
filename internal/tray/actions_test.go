package tray

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func found(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		if slices.Contains(names, name) {
			return "/usr/bin/" + name, nil
		}

		return "", exec.ErrNotFound
	}
}

func env(kv map[string]string) func(string) string { return func(k string) string { return kv[k] } }

func TestTerminalDarwin(t *testing.T) {
	t.Parallel()

	l, err := Terminal("darwin", "", "/Users/ana/it's", []string{"/Users/ana/.local/bin/klauds", "run", "work"}, found(), env(nil))
	if err != nil {
		t.Fatal(err)
	}

	if !slices.Equal(l.Args, []string{"open", "-a", "Terminal"}) {
		t.Errorf("args = %q", l.Args)
	}

	want := "#!/bin/zsh -l\nrm -f -- \"$0\"\nprintf '\\033[H\\033[2J\\033[3J'\ncd -- '/Users/ana/it'\\''s' || exit 1\n" +
		"'/Users/ana/.local/bin/klauds' 'run' 'work'\nexec \"${SHELL:-/bin/sh}\" -l\n"
	if l.Script != want {
		t.Errorf("script =\n%s\nwant\n%s", l.Script, want)
	}

	if l, _ := Terminal("darwin", "iTerm", "/", []string{"x"}, found(), env(nil)); l.Args[2] != "iTerm" {
		t.Errorf("app = %q, want iTerm", l.Args[2])
	}
}

func TestTerminalWindows(t *testing.T) {
	t.Parallel()

	argv := []string{`C:\Users\Ana\AppData\Local\Klauds\bin\klauds.exe`, "run", "o'neil"}
	ps := `Set-Location -LiteralPath 'C:\src'; & 'C:\Users\Ana\AppData\Local\Klauds\bin\klauds.exe' 'run' 'o''neil'`

	l, err := Terminal("windows", "", `C:\src`, argv, found("wt.exe"), env(nil))
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"/usr/bin/wt.exe", "-d", `C:\src`, "powershell.exe", "-NoExit", "-Command", ps}; !slices.Equal(l.Args, want) {
		t.Errorf("wt args = %q\nwant %q", l.Args, want)
	}

	l, _ = Terminal("windows", "", `C:\src`, argv, found(), env(nil))
	if want := []string{"powershell.exe", "-NoExit", "-Command", ps}; !slices.Equal(l.Args, want) || l.Script != "" {
		t.Errorf("powershell args = %q\nwant %q", l.Args, want)
	}
}

func TestTerminalLinux(t *testing.T) {
	t.Parallel()

	script := "cd -- '/home/ana' || exit 1\n'klauds' 'login' 'work'\nexec \"${SHELL:-/bin/sh}\" -l\n"
	argv := []string{"klauds", "login", "work"}

	tests := []struct {
		name  string
		found []string
		env   map[string]string
		want  []string
	}{
		{"$TERMINAL first", []string{"foot", "gnome-terminal"}, map[string]string{"TERMINAL": "foot"}, []string{"/usr/bin/foot", "-e"}},
		{"$TERMINAL missing", []string{"gnome-terminal"}, map[string]string{"TERMINAL": "nope"}, []string{"/usr/bin/gnome-terminal", "--"}},
		{"debian alternative", []string{"x-terminal-emulator", "konsole"}, nil, []string{"/usr/bin/x-terminal-emulator", "-e"}},
		{"konsole", []string{"konsole", "xterm"}, nil, []string{"/usr/bin/konsole", "-e"}},
		{"kitty takes the command as is", []string{"kitty"}, nil, []string{"/usr/bin/kitty"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			l, err := Terminal("linux", "", "/home/ana", argv, found(tt.found...), env(tt.env))
			if err != nil {
				t.Fatal(err)
			}

			if want := slices.Concat(tt.want, []string{"sh", "-c", script}); !slices.Equal(l.Args, want) {
				t.Errorf("args = %q\nwant %q", l.Args, want)
			}
		})
	}

	if _, err := Terminal("linux", "", "/", argv, found(), env(nil)); !errors.Is(err, ErrNoTerminal) {
		t.Errorf("no terminal err = %v", err)
	}
}

func TestBinDirAndCLI(t *testing.T) {
	t.Parallel()

	if got := CLI("darwin", BinDir("darwin", "/Users/ana", "")); got != filepath.Join("/Users/ana", ".local", "bin", "klauds") {
		t.Errorf("darwin CLI = %q", got)
	}

	if got := BinDir("windows", `C:\Users\Ana`, `D:\Local`); got != filepath.Join(`D:\Local`, "Klauds", "bin") {
		t.Errorf("windows BinDir = %q", got)
	}

	if got := BinDir("windows", "home", ""); got != filepath.Join("home", "AppData", "Local", "Klauds", "bin") {
		t.Errorf("windows BinDir without LOCALAPPDATA = %q", got)
	}

	if got := CLI("windows", "bin"); got != filepath.Join("bin", "klauds.exe") {
		t.Errorf("windows CLI = %q", got)
	}
}

func TestEnviron(t *testing.T) {
	t.Parallel()

	in := []string{"HOME=/Users/ana", "PATH=/usr/bin:/custom", "CLAUDE_CONFIG_DIR=/x", "CLAUDECODE=1", "KLAUDS_ACCOUNT=work", "KLAUDS_HOME=/k"}
	got := Environ("darwin", "/Users/ana/.local/bin", in)

	want := []string{
		"HOME=/Users/ana", "KLAUDS_HOME=/k",
		"PATH=/Users/ana/.local/bin:/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin:/usr/sbin:/sbin:/custom",
	}
	if !slices.Equal(got, want) {
		t.Errorf("environ = %q\nwant %q", got, want)
	}

	got = Environ("windows", `C:\k\bin`, []string{`Path=C:\Windows;C:\k\bin`})
	if !slices.Equal(got, []string{`PATH=C:\k\bin;C:\Windows`}) {
		t.Errorf("windows environ = %q", got)
	}
}

func TestReport(t *testing.T) {
	t.Parallel()

	if r := NewReport("Sync", "", nil); !r.OK || r.Title != "Sync" || r.Text != "Done." {
		t.Errorf("empty ok = %+v", r)
	}

	var long []string
	for i := range 30 {
		long = append(long, fmt.Sprint("line ", i))
	}

	r := NewReport("Sync", strings.Join(long, "\n")+"\n", nil)
	if lines := strings.Split(r.Text, "\n"); len(lines) != reportLines || lines[0] != "line 5" || lines[24] != "line 29" {
		t.Errorf("tail = %q", lines)
	}

	r = NewReport("Sign out", "boom\n", errors.New("refused"))
	if r.OK || r.Title != "Sign out failed" || r.Text != "boom\nrefused" {
		t.Errorf("failure = %+v", r)
	}
}
