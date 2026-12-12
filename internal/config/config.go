// Package config locates klauds' config home and parses the plain-text accounts and routes files.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxigs7/klauds/internal/pathutil"
)

// Marker is the per-folder file naming the account for that folder and everything below it.
const Marker = ".klauds-account"

// DefaultDir is the accounts-file value for an account that uses Claude Code's own default config dir.
const DefaultDir = "default"

// ErrNoAccounts is returned when the accounts file does not exist.
var ErrNoAccounts = errors.New("accounts file missing")

// Paths are the files klauds reads, derived from the environment.
type Paths struct {
	Home     string // config home: KLAUDS_HOME, else per-OS default
	UserHome string // the user's home, for "~" expansion
}

// Accounts is the accounts file.
func (p Paths) Accounts() string { return filepath.Join(p.Home, "accounts") }

// Routes is the routes file.
func (p Paths) Routes() string { return filepath.Join(p.Home, "routes") }

// DebugFlag enables route.log when it exists.
func (p Paths) DebugFlag() string { return filepath.Join(p.Home, "debug") }

// RouteLog is where the router logs each launch when debugging is on.
func (p Paths) RouteLog() string { return filepath.Join(p.Home, "route.log") }

// PathsFromEnv resolves Paths with getenv (os.Getenv in production).
func PathsFromEnv(getenv func(string) string) (Paths, error) {
	userHome := userHomeFromEnv(getenv)
	if userHome == "" {
		return Paths{}, errors.New("cannot determine the user's home directory")
	}

	home := getenv("KLAUDS_HOME")
	if home == "" {
		home = defaultHome(getenv, userHome)
	}

	return Paths{Home: pathutil.Expand(home, userHome), UserHome: userHome}, nil
}

// Hub is the shared ~/.claude dir: Claude Code's default config dir, and the config dir of a "default" account.
func (p Paths) Hub() string { return filepath.Join(p.UserHome, ".claude") }

// ConfigDir is the dir Claude Code uses for an account: its own dir, or the hub for a "default" account.
func (p Paths) ConfigDir(a Account) string {
	if a.IsDefault() {
		return p.Hub()
	}

	return a.Dir
}

// Account is one line of the accounts file.
type Account struct {
	Name string
	Dir  string // DefaultDir, or the expanded config dir
}

// IsDefault reports whether the account uses Claude Code's default config dir (CLAUDE_CONFIG_DIR unset).
func (a Account) IsDefault() bool { return a.Dir == DefaultDir }

// Route is one line of the routes file.
type Route struct {
	Prefix  string // "*" or the expanded path prefix (not canonicalized)
	Account string
}

// IsFallback reports whether this is the "*" route.
func (r Route) IsFallback() bool { return r.Prefix == "*" }

// ParseAccounts reads "<name> <dir>" lines; blank lines and lines starting with '#' are skipped and fields past
// the second are ignored, as in the bash implementation.
func ParseAccounts(r io.Reader, userHome string) ([]Account, error) {
	var out []Account

	err := eachLine(r, func(f []string) {
		if len(f) < 2 {
			return
		}

		dir := f[1]
		if dir != DefaultDir {
			dir = pathutil.Expand(dir, userHome)
		}

		out = append(out, Account{Name: f[0], Dir: dir})
	})

	return out, err
}

// ParseRoutes reads "<prefix> <account>" lines with the same rules as ParseAccounts.
func ParseRoutes(r io.Reader, userHome string) ([]Route, error) {
	var out []Route

	err := eachLine(r, func(f []string) {
		if len(f) < 2 {
			return
		}

		prefix := f[0]
		if prefix != "*" {
			prefix = pathutil.Expand(prefix, userHome)
		}

		out = append(out, Route{Prefix: prefix, Account: f[1]})
	})

	return out, err
}

// LoadAccounts parses the accounts file; ErrNoAccounts when it does not exist.
func LoadAccounts(p Paths) ([]Account, error) {
	f, err := os.Open(p.Accounts())
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNoAccounts
	}

	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	return ParseAccounts(f, p.UserHome)
}

// LoadRoutes parses the routes file; no file means no routes.
func LoadRoutes(p Paths) ([]Route, error) {
	f, err := os.Open(p.Routes())
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	defer func() { _ = f.Close() }()

	return ParseRoutes(f, p.UserHome)
}

// FindAccount returns the first account named name.
func FindAccount(accounts []Account, name string) (Account, bool) {
	for _, a := range accounts {
		if a.Name == name {
			return a, true
		}
	}

	return Account{}, false
}

// ReadMarker returns the account named by a marker file: the first field of its first line, "" if none.
func ReadMarker(path string) (string, error) {
	f, err := os.Open(path) // #nosec G304 -- reading the marker of the folder being routed is the point
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()

	line, err := bufio.NewReader(io.LimitReader(f, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", fmt.Errorf("read %s: %w", path, err)
	}

	if f := Fields(line); len(f) > 0 {
		return f[0], nil
	}

	return "", nil
}

func eachLine(r io.Reader, fn func([]string)) error {
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		f := Fields(sc.Text())
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}

		fn(f)
	}

	return sc.Err()
}

// Fields splits a line on whitespace like bash `read`, and also keeps a double-quoted field whole, so paths with
// spaces (common under Windows user profiles) can be written as "C:\Users\Ana Ruiz\DEV". Bash never wrote quotes,
// so existing files parse the same.
func Fields(line string) []string {
	var (
		out     []string
		cur     strings.Builder
		inQuote bool
		started bool
	)

	flush := func() {
		if started {
			out = append(out, cur.String())
		}

		cur.Reset()

		started = false
	}

	for _, r := range line {
		switch {
		case r == '"':
			inQuote, started = !inQuote, true
		case !inQuote && (r == ' ' || r == '\t' || r == '\r' || r == '\n'):
			flush()
		default:
			cur.WriteRune(r)

			started = true
		}
	}

	flush()

	return out
}
