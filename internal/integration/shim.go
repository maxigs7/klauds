package integration

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// PathStore reads and writes the user's PATH (on Windows: HKCU\Environment\Path) and reads the PATH that comes
// before it (the machine one).
type PathStore interface {
	User() ([]string, error)
	SetUser(dirs []string) error
	Machine() ([]string, error)
}

// shim is the Windows default: a claude.exe hardlink of klauds-route.exe in its own folder, first on the user's
// PATH, so cmd, PowerShell, Git Bash and every program that runs `claude` go through the router.
type shim struct {
	env   Env
	dir   string
	store PathStore
}

func (s *shim) Name() string  { return "shim" }
func (s *shim) Title() string { return "claude.exe shim (cmd, PowerShell, any program)" }
func (s *shim) Notes() []string {
	return []string{"Open a new terminal: programs already running keep the PATH they started with."}
}

func (s *shim) file() string { return filepath.Join(s.dir, "claude.exe") }

// sameAsRouter: a hardlink (same file) or an identical copy of the router.
func (s *shim) sameAsRouter() (exists, same bool) {
	st, err := os.Stat(s.file())
	if err != nil {
		return false, false
	}

	if rt, err := os.Stat(s.env.Router); err == nil && os.SameFile(st, rt) {
		return true, true
	}

	a, err1 := os.ReadFile(s.file())     // #nosec G304 -- the shim klauds manages
	b, err2 := os.ReadFile(s.env.Router) // #nosec G304 -- the router binary

	return true, err1 == nil && err2 == nil && bytes.Equal(a, b)
}

func samePath(a, b string) bool {
	return strings.EqualFold(filepath.Clean(a), filepath.Clean(b))
}

// shadowedBy is the first PATH dir ahead of the shim (machine PATH, then the user's) with a claude program.
func (s *shim) shadowedBy(user []string) string {
	machine, _ := s.store.Machine()

	for _, d := range append(slices.Clone(machine), user...) {
		if samePath(d, s.dir) {
			return ""
		}

		for _, name := range []string{"claude.exe", "claude.cmd", "claude.bat"} {
			if isFile(filepath.Join(os.ExpandEnv(d), name)) {
				return d
			}
		}
	}

	return ""
}

func (s *shim) Check() Check {
	where := s.env.Tilde(s.file())

	exists, same := s.sameAsRouter()
	if !exists {
		return Check{Status: Available, Where: where}
	}

	if !same {
		return Check{Status: Drift, Where: where, Detail: "claude.exe there is not klauds-route (an older copy?)"}
	}

	user, err := s.store.User()
	if err != nil {
		return Check{Status: Error, Where: where, Detail: fmt.Sprintf("can't read the user PATH: %v", err)}
	}

	if !slices.ContainsFunc(user, func(d string) bool { return samePath(d, s.dir) }) {
		return Check{Status: Drift, Where: where, Detail: s.env.Tilde(s.dir) + " is not on the user PATH"}
	}

	if d := s.shadowedBy(user); d != "" {
		return Check{Status: Drift, Where: where, Detail: d + " comes first on PATH and has its own claude"}
	}

	return Check{Status: Configured, Where: where}
}

func (s *shim) Apply(ctx *Ctx) error {
	state := s.Check()
	if state.Status == Configured {
		ctx.Printf("  already configured (%s)", state.Where)

		return nil
	}

	if state.Status == Error {
		return errors.New(state.Detail)
	}

	if exists, same := s.sameAsRouter(); !same {
		verb := "link"
		if exists {
			verb = "replace"
		}

		if ctx.Act(fmt.Sprintf("%s %s -> %s", verb, s.env.Tilde(s.file()), s.env.Tilde(s.env.Router))) {
			if err := s.link(); err != nil {
				return err
			}
		}
	}

	user, err := s.store.User()
	if err != nil {
		return err
	}

	rest := slices.DeleteFunc(slices.Clone(user), func(d string) bool { return samePath(d, s.dir) })
	if len(rest) == len(user) || !samePath(user[0], s.dir) {
		if ctx.Act("put " + s.env.Tilde(s.dir) + " first on the user PATH") {
			if err := s.store.SetUser(append([]string{s.dir}, rest...)); err != nil {
				return err
			}
		}
	}

	if d := s.shadowedBy(append([]string{s.dir}, rest...)); d != "" {
		ctx.Printf("  note: %s (machine PATH) comes before the user PATH and has its own claude", d)
	}

	return nil
}

// link makes claude.exe a hardlink of the router. A copy would not do: the router skips itself by file
// identity, so a copied shim would be taken for the real claude.
func (s *shim) link() error {
	if err := os.MkdirAll(s.dir, 0o750); err != nil {
		return err
	}

	tmp := s.file() + ".klauds.tmp"
	_ = os.Remove(tmp)

	if err := os.Link(s.env.Router, tmp); err != nil {
		return fmt.Errorf("can't hardlink %s into %s (same drive needed): %w", s.env.Router, s.dir, err)
	}

	if err := os.Rename(tmp, s.file()); err != nil {
		_ = os.Remove(tmp)

		return err
	}

	return nil
}

func (s *shim) Remove(ctx *Ctx) error {
	exists, same := s.sameAsRouter()

	user, err := s.store.User()
	if err != nil {
		return err
	}

	onPath := slices.ContainsFunc(user, func(d string) bool { return samePath(d, s.dir) })

	if !exists && !onPath {
		ctx.Printf("  nothing to remove")

		return nil
	}

	if exists && !same {
		ctx.Printf("  %s is not klauds-route; leaving it", s.env.Tilde(s.file()))
	}

	if exists && same && ctx.Act("delete "+s.env.Tilde(s.file())) {
		if err := os.Remove(s.file()); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}

	if onPath && ctx.Act("take "+s.env.Tilde(s.dir)+" off the user PATH") {
		return s.store.SetUser(slices.DeleteFunc(slices.Clone(user), func(d string) bool { return samePath(d, s.dir) }))
	}

	return nil
}
