// Package integration wires hosts that launch claude (shells, editors, the Windows shim) to klauds-route and
// reports whether that wiring is in place. Port of lib/integrations and lib/klauds_integrations.py.
package integration

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/pathutil"
)

// Host states, as `klauds integrations` prints them.
const (
	NotInstalled = "not installed"
	Available    = "available"
	Configured   = "configured"
	Drift        = "drift"
	Error        = "error"
)

// Env is what every host needs to know about this install.
type Env struct {
	Home       string // the user's home
	ConfigHome string // klauds' config home (backups go under it)
	// Router is the path hosts should launch: the klauds-route on PATH, else the one next to klauds.
	Router       string
	RouterOnPath bool
	Getenv       func(string) string
	LookPath     func(string) (string, error)
}

// Tilde shortens the user's home to ~.
func (e Env) Tilde(path string) string {
	if e.Home == "" {
		return path
	}

	if path == e.Home || strings.HasPrefix(path, e.Home+"/") || strings.HasPrefix(path, e.Home+string(filepath.Separator)) {
		return "~" + path[len(e.Home):]
	}

	return path
}

// IsRouter reports whether path (~ allowed) is the router: same resolved path or, for hardlinks, same file.
func (e Env) IsRouter(path string) bool {
	a := resolve(pathutil.Expand(path, e.Home))
	b := resolve(e.Router)

	if a == b {
		return true
	}

	sa, err1 := os.Stat(a)
	sb, err2 := os.Stat(b)

	return err1 == nil && err2 == nil && os.SameFile(sa, sb)
}

func resolve(p string) string {
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}

	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}

	return p
}

// Check is a host's state.
type Check struct {
	Status string
	Where  string // file (and line) the host reads and writes
	Detail string
}

// Host is one app that launches claude.
type Host interface {
	Name() string
	Title() string
	Notes() []string // printed after apply: reload steps, known limits
	Check() Check
	Apply(ctx *Ctx) error
	Remove(ctx *Ctx) error
}

// Ctx carries one `klauds integrate` run: output, dry run, and the backup stamp.
type Ctx struct {
	Env   Env
	Out   io.Writer
	Dry   bool
	stamp string
}

// NewCtx starts a run at now.
func NewCtx(env Env, out io.Writer, dry bool, now time.Time) *Ctx {
	return &Ctx{Env: env, Out: out, Dry: dry, stamp: now.Format("20060102-150405")}
}

// Printf writes a line of output.
func (c *Ctx) Printf(format string, a ...any) { _, _ = fmt.Fprintf(c.Out, format+"\n", a...) }

// Act announces msg ("  would ..." on a dry run) and reports whether to go ahead.
func (c *Ctx) Act(msg string) bool {
	if c.Dry {
		c.Printf("  would %s", msg)
	} else {
		c.Printf("  %s", msg)
	}

	return !c.Dry
}

// WriteText backs path up to <config home>/backups/<stamp>/integrations/<owner>/, then replaces it atomically.
// A symlinked file (dotfile repos) is written through, keeping the link.
func (c *Ctx) WriteText(owner, path, text string) error {
	target := path
	if r, err := filepath.EvalSymlinks(path); err == nil {
		target = r
	}

	mode := fs.FileMode(0o644)

	if st, err := os.Stat(target); err == nil && st.Mode().IsRegular() {
		mode = st.Mode().Perm()
		dst := filepath.Join(c.Env.ConfigHome, "backups", c.stamp, "integrations", owner, filepath.Base(target))

		if err := backup(target, dst, st); err != nil {
			return err
		}
	}

	if err := os.MkdirAll(filepath.Dir(target), 0o750); err != nil {
		return err
	}

	tmp := target + ".klauds.tmp"
	if err := os.WriteFile(tmp, []byte(text), mode); err != nil { // #nosec G306 -- keeps the file's own mode
		return err
	}

	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)

		return err
	}

	if err := os.Rename(tmp, target); err != nil {
		_ = os.Remove(tmp)

		return err
	}

	return nil
}

// backup copies src to dst keeping its mode and modification time (shutil.copy2).
func backup(src, dst string, st fs.FileInfo) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	b, err := os.ReadFile(src) // #nosec G304 -- a host config file being edited
	if err != nil {
		return err
	}

	if err := os.WriteFile(dst, b, st.Mode().Perm()); err != nil { // #nosec G306 G703 -- a backup of a host config file, same mode
		return err
	}

	return os.Chtimes(dst, st.ModTime(), st.ModTime())
}

// readText returns a file's text; a missing file reads as def.
func readText(path, def string) (string, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- a host config file
	if errors.Is(err, fs.ErrNotExist) {
		return def, nil
	}

	return string(b), err
}

func isDir(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.Mode().IsRegular()
}

const (
	goosDarwin  = "darwin"
	goosWindows = "windows"
)

// All returns every host this OS knows, in listing order.
func All(env Env) []Host {
	hosts := platformHosts(env)
	hosts = append(hosts, shellHosts(env)...)

	hosts = append(hosts, vscodeHosts(env)...)

	return append(hosts, newZed(env))
}
