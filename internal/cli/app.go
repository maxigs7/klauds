package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/session"
)

// App is what commands read from the process; tests build one with fixtures.
type App struct {
	Getenv  func(string) string
	Environ func() []string
	Getwd   func() (string, error)
	Self    string // the klauds executable, symlinks resolved
	// Exec runs claude and returns its exit code (exec on Unix: does not return on success).
	Exec func(bin string, args, env []string) int
	// Now and Sessions pin the clock and the open sessions in tests; nil means the real ones.
	Now      func() time.Time
	Sessions func(configDir string) ([]session.Session, error)
}

// ExitError carries a child's exit code (klauds run) or a usage error (2) to main.
type ExitError struct {
	Code int
	Err  error // printed when non-nil
	Bare bool  // print Err as is, without the "klauds: " prefix
}

func (e *ExitError) Error() string {
	if e.Err != nil {
		return e.Err.Error()
	}

	return fmt.Sprintf("exit status %d", e.Code)
}

func (e *ExitError) Unwrap() error { return e.Err }

func usageErr(format string, a ...any) error {
	return &ExitError{Code: 2, Err: fmt.Errorf(format, a...)}
}

// core is the use cases shared with the tray app, reading the same process state as the commands.
func (a *App) core() core.Klauds {
	return core.Klauds{Getenv: a.Getenv, Environ: a.Environ, Getwd: a.Getwd, Self: a.Self, Now: a.Now, Sessions: a.Sessions}
}

func (a *App) paths() (config.Paths, error) { return a.core().Paths() }

// accounts is ca_require_config + the accounts file.
func (a *App) accounts() (config.Paths, []config.Account, error) { return a.core().Accounts() }

// needAccount is need_account: the name must be given and registered.
func needAccount(p config.Paths, accts []config.Account, args []string) (config.Account, error) {
	name := ""
	if len(args) > 0 {
		name = args[0]
	}

	return core.FindAccount(p, accts, name)
}

// cwd is `pwd -P`.
func (a *App) cwd() (string, error) { return a.core().Cwd() }

// canon is ca_canon relative to the working directory.
func (a *App) canon(p config.Paths, path string) (string, error) { return a.core().Canon(p, path) }

// dirDisplay is how list / which show an account dir: "default", or the dir with $HOME replaced by ~ (as the
// bash `sed "s|^$HOME|~|"` did).
func dirDisplay(p config.Paths, acct config.Account) string {
	if acct.IsDefault() {
		return config.DefaultDir
	}

	if p.UserHome != "" && strings.HasPrefix(acct.Dir, p.UserHome) {
		return "~" + acct.Dir[len(p.UserHome):]
	}

	return acct.Dir
}

// OSApp is the App of this process.
func OSApp(exec func(bin string, args, env []string) int) *App {
	self, err := os.Executable()
	if err == nil {
		if r, err := filepath.EvalSymlinks(self); err == nil {
			self = r
		}
	}

	return &App{Getenv: os.Getenv, Environ: os.Environ, Getwd: os.Getwd, Self: self, Exec: exec}
}
