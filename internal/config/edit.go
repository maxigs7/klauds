package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/maxigs7/klauds/internal/pathutil"
)

// ExpandDir is an accounts-file dir as a path ("~" expanded).
func ExpandDir(dir, userHome string) string { return pathutil.Expand(dir, userHome) }

// Headers written to a new file, as klauds setup writes them.
const (
	AccountsHeader = `# <account>   <config dir>
# Every dir gets its own login, .claude.json, org policies and settings, so accounts run at the
# same time. "default" maps an account onto ~/.claude itself. Edit with ` + "`klauds setup`" + ` or by hand.
`
	RoutesHeader = `# <path prefix>          <account>
# Longest matching prefix wins; "*" is the account for every other folder. A .klauds-account file
# in a folder (or a parent) overrides these; KLAUDS_ACCOUNT=<name> overrides everything.
`
)

var validName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// ValidateName rejects names the line-based files and markers cannot hold (whitespace, '#', '*', separators).
func ValidateName(name string) error {
	if !validName.MatchString(name) || name == DefaultDir {
		return fmt.Errorf("invalid account name %q (letters, digits, '.', '_', '-'; not %q)", name, DefaultDir)
	}

	return nil
}

// AddAccount appends "<name> <dir>" to the accounts file (created empty if missing, as `klauds add` did).
func AddAccount(p Paths, name, dir string) error {
	if err := os.MkdirAll(p.Home, 0o700); err != nil {
		return err
	}

	return appendLine(p.Accounts(), fmt.Sprintf("%-12s %s", name, dir), "")
}

// DefaultRoute returns the account of the first "*" route, "" if none.
func DefaultRoute(p Paths) (string, error) {
	routes, err := LoadRoutes(p)
	if err != nil {
		return "", err
	}

	for _, r := range routes {
		if r.IsFallback() {
			return r.Account, nil
		}
	}

	return "", nil
}

// SetDefaultRoute replaces the first "*" line of the routes file, or appends one (port of set_default_route).
func SetDefaultRoute(p Paths, account string) error {
	return setRoute(p, "*", account, func(prefix string) bool { return prefix == "*" })
}

// SetRoute replaces the first line of the routes file for the folder prefix ("~" allowed), or appends one.
func SetRoute(p Paths, prefix, account string) error {
	if strings.ContainsAny(prefix, "\"\r\n") {
		return fmt.Errorf("the routes file cannot hold %q", prefix)
	}

	return setRoute(p, prefix, account, sameFolder(p, prefix))
}

// RemoveRoute drops every line of the routes file for the folder prefix and returns the accounts they named.
func RemoveRoute(p Paths, prefix string) ([]string, error) {
	b, err := os.ReadFile(p.Routes())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var (
		accounts []string
		keep     strings.Builder
	)

	same := sameFolder(p, prefix)

	for line := range strings.Lines(string(b)) {
		if f := routeFields(line); len(f) >= 2 && same(f[0]) {
			accounts = append(accounts, f[1])

			continue
		}

		keep.WriteString(line)
	}

	if len(accounts) == 0 {
		return nil, nil
	}

	return accounts, writeAtomic(p.Routes(), []byte(keep.String()))
}

// RouteLine is a line of the routes file; a prefix with spaces is quoted, as Fields reads it.
func RouteLine(prefix, account string) string {
	if strings.ContainsAny(prefix, " \t") {
		prefix = `"` + prefix + `"`
	}

	return fmt.Sprintf("%-24s %s", prefix, account)
}

func setRoute(p Paths, prefix, account string, same func(prefix string) bool) error {
	line := RouteLine(prefix, account)

	b, err := os.ReadFile(p.Routes())
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	lines := strings.Split(strings.TrimSuffix(string(b), "\n"), "\n")
	for i, l := range lines {
		if f := routeFields(l); len(f) > 0 && same(f[0]) {
			lines[i] = line

			return writeAtomic(p.Routes(), []byte(strings.Join(lines, "\n")+"\n"))
		}
	}

	if err := os.MkdirAll(p.Home, 0o700); err != nil {
		return err
	}

	return appendLine(p.Routes(), line, RoutesHeader)
}

// routeFields are the fields of a line, none for a comment.
func routeFields(line string) []string {
	f := Fields(line)
	if len(f) > 0 && strings.HasPrefix(f[0], "#") {
		return nil
	}

	return f
}

// sameFolder matches the prefixes that are the folder prefix, however they are written; never "*".
func sameFolder(p Paths, prefix string) func(string) bool {
	want := pathutil.Canon(prefix, p.UserHome)

	return func(other string) bool {
		if other == "*" {
			return false
		}

		got := pathutil.Canon(other, p.UserHome)

		return pathutil.Under(got, want) && pathutil.Under(want, got)
	}
}

// AppendLine adds line to a klauds config file, starting a new file with header (AccountsHeader, RoutesHeader).
func AppendLine(path, line, header string) error { return appendLine(path, line, header) }

// WriteAtomic replaces path via a temp file in the same dir, keeping an existing file's permissions.
func WriteAtomic(path string, data []byte) error { return writeAtomic(path, data) }

// appendLine adds line to path, starting a new file with header and never gluing onto an unterminated last line.
func appendLine(path, line, header string) error {
	text := header

	b, err := os.ReadFile(path) // #nosec G304 -- klauds' own config file
	switch {
	case err == nil:
		text = string(b)
	case !errors.Is(err, fs.ErrNotExist):
		return err
	}

	if text != "" && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}

	return writeAtomic(path, []byte(text+line+"\n"))
}

// writeAtomic replaces path via a temp file in the same dir, keeping an existing file's permissions.
func writeAtomic(path string, data []byte) error {
	mode := os.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".tmp*")
	if err != nil {
		return err
	}

	_, err = tmp.Write(data)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Chmod(tmp.Name(), mode)
	}

	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}

	if err != nil {
		_ = os.Remove(tmp.Name())
	}

	return err
}
