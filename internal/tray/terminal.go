package tray

import (
	"errors"
	"strings"
)

const (
	darwin  = "darwin"
	windows = "windows"
)

// ErrNoTerminal means no terminal emulator was found (Linux).
var ErrNoTerminal = errors.New("no terminal found: set $TERMINAL or install one (gnome-terminal, konsole, xterm…)")

// Launch is how to open a terminal that runs a command in a folder. Script, when set, is written to a temporary
// file (its name appended to Args) that the terminal runs and that deletes itself; this is the macOS way, which
// works with any terminal app and needs no Automation permission.
type Launch struct {
	Args   []string
	Script string
}

// linuxTerminals are tried in order after $TERMINAL; each runs `sh -c <script>` given after its prefix.
var linuxTerminals = []struct {
	name   string
	prefix []string
}{
	{"x-terminal-emulator", []string{"-e"}},
	{"gnome-terminal", []string{"--"}},
	{"konsole", []string{"-e"}},
	{"xfce4-terminal", []string{"-x"}},
	{"kgx", []string{"-e"}},
	{"alacritty", []string{"-e"}},
	{"kitty", nil},
	{"wezterm", []string{"start", "--"}},
	{"foot", nil},
	{"xterm", []string{"-e"}},
}

// Terminal is the launch that opens a terminal running argv in dir, then leaves an interactive shell there.
// lookPath and getenv are exec.LookPath and os.Getenv; app is the macOS terminal app ("" for Terminal).
func Terminal(goos, app, dir string, argv []string, lookPath func(string) (string, error), getenv func(string) string) (Launch, error) {
	switch goos {
	case darwin:
		if app == "" {
			app = "Terminal"
		}

		return Launch{Args: []string{"open", "-a", app}, Script: "#!/bin/zsh -l\nrm -f -- \"$0\"\n" + unixScript(dir, argv)}, nil
	case windows:
		ps := "Set-Location -LiteralPath " + psQuote(dir) + "; & " + psJoin(argv)
		if wt, err := lookPath("wt.exe"); err == nil {
			return Launch{Args: []string{wt, "-d", dir, "powershell.exe", "-NoExit", "-Command", ps}}, nil
		}

		return Launch{Args: []string{"powershell.exe", "-NoExit", "-Command", ps}}, nil
	default:
		sh := []string{"sh", "-c", unixScript(dir, argv)}

		if t := getenv("TERMINAL"); t != "" {
			if path, err := lookPath(t); err == nil {
				return Launch{Args: append([]string{path, "-e"}, sh...)}, nil
			}
		}

		for _, t := range linuxTerminals {
			if path, err := lookPath(t.name); err == nil {
				return Launch{Args: append(append([]string{path}, t.prefix...), sh...)}, nil
			}
		}

		return Launch{}, ErrNoTerminal
	}
}

// unixScript runs argv in dir, then execs the user's shell so the window stays open.
func unixScript(dir string, argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = shQuote(a)
	}

	return "cd -- " + shQuote(dir) + " || exit 1\n" + strings.Join(quoted, " ") + "\nexec \"${SHELL:-/bin/sh}\" -l\n"
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

func psJoin(argv []string) string {
	quoted := make([]string, len(argv))
	for i, a := range argv {
		quoted[i] = psQuote(a)
	}

	return strings.Join(quoted, " ")
}
