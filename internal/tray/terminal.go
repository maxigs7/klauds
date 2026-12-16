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

// macTerminals are the terminal apps offered on macOS, Terminal first.
var macTerminals = []string{"Terminal", "iTerm", "Warp", "Ghostty"}

// PowerShell is the Windows choice that skips Windows Terminal.
const PowerShell = "powershell"

// TerminalOption is a terminal the settings offer; ID "" is the OS default.
type TerminalOption struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// TerminalOptions are the terminals installed here: hasApp reports a macOS app by name, lookPath is
// exec.LookPath.
func TerminalOptions(goos string, hasApp func(string) bool, lookPath func(string) (string, error)) []TerminalOption {
	switch goos {
	case darwin:
		out := []TerminalOption{{ID: "", Name: "Terminal"}}

		for _, app := range macTerminals[1:] {
			if hasApp(app) {
				out = append(out, TerminalOption{ID: app, Name: app})
			}
		}

		return out
	case windows:
		out := []TerminalOption{{ID: "", Name: "Automatic"}}
		if _, err := lookPath("wt.exe"); err == nil {
			out[0].Name = "Windows Terminal"
		}

		return append(out, TerminalOption{ID: PowerShell, Name: "PowerShell"})
	default:
		out := []TerminalOption{{ID: "", Name: "Automatic ($TERMINAL, then the first one found)"}}

		for _, t := range linuxTerminals {
			if _, err := lookPath(t.name); err == nil {
				out = append(out, TerminalOption{ID: t.name, Name: t.name})
			}
		}

		return out
	}
}

// Terminal is the launch that opens a terminal running argv in dir, then leaves an interactive shell there.
// choice is the settings' terminal ("" for the OS default); lookPath and getenv are exec.LookPath and os.Getenv.
func Terminal(goos, choice, dir string, argv []string, lookPath func(string) (string, error), getenv func(string) string) (Launch, error) {
	switch goos {
	case darwin:
		if choice == "" {
			choice = macTerminals[0]
		}

		// The terminal echoes the path of the temporary script; it is cleared so only the session shows.
		return Launch{
			Args:   []string{"open", "-a", choice},
			Script: "#!/bin/zsh -l\nrm -f -- \"$0\"\nprintf '\\033[H\\033[2J\\033[3J'\n" + unixScript(dir, argv),
		}, nil
	case windows:
		ps := "Set-Location -LiteralPath " + psQuote(dir) + "; & " + psJoin(argv)
		if wt, err := lookPath("wt.exe"); err == nil && choice != PowerShell {
			return Launch{Args: []string{wt, "-d", dir, "powershell.exe", "-NoExit", "-Command", ps}}, nil
		}

		return Launch{Args: []string{"powershell.exe", "-NoExit", "-Command", ps}}, nil
	default:
		sh := []string{"sh", "-c", unixScript(dir, argv)}

		for _, t := range linuxTerminals {
			if t.name != choice {
				continue
			}

			if path, err := lookPath(t.name); err == nil {
				return Launch{Args: append(append([]string{path}, t.prefix...), sh...)}, nil
			}
		}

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
