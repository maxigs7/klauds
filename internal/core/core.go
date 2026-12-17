// Package core holds the use cases the klauds CLI and the tray app share: what a command does once its arguments
// are known, returning typed results instead of printing them.
package core

import (
	"errors"
	"fmt"
	"runtime"
	"time"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/session"
	"github.com/maxigs7/klauds/internal/usage"
)

// Klauds reads what it needs from the process through its fields; tests pin them.
type Klauds struct {
	Getenv  func(string) string
	Environ func() []string
	Getwd   func() (string, error)
	Self    string // the running executable, skipped when looking for claude
	// Now and Sessions pin the clock and the open sessions; nil means the real ones.
	Now      func() time.Time
	Sessions func(configDir string) ([]session.Session, error)
}

// NoAccountsError is returned when the accounts file does not exist yet.
type NoAccountsError struct {
	File string
}

func (e *NoAccountsError) Error() string {
	return fmt.Sprintf("missing %s (run `klauds setup`)", e.File)
}

func (e *NoAccountsError) Unwrap() error { return config.ErrNoAccounts }

// Paths are the files klauds reads, from the environment.
func (k Klauds) Paths() (config.Paths, error) { return config.PathsFromEnv(k.Getenv) }

// Accounts is Paths plus the registered accounts; a missing accounts file is a NoAccountsError.
func (k Klauds) Accounts() (config.Paths, []config.Account, error) {
	p, err := k.Paths()
	if err != nil {
		return p, nil, err
	}

	accts, err := config.LoadAccounts(p)
	if errors.Is(err, config.ErrNoAccounts) {
		return p, nil, &NoAccountsError{File: p.Accounts()}
	}

	return p, accts, err
}

func (k Klauds) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}

	return time.Now()
}

// Usage is the builder of the overview and the usage dashboard for p.
func (k Klauds) Usage(p config.Paths) usage.Builder {
	b := usage.Builder{Paths: p, Now: k.Now, DesktopDir: usage.DesktopDir(runtime.GOOS, p.UserHome, k.Getenv)}
	if b.Now == nil {
		b.Now = time.Now
	}

	b.Sessions = func(dir string) int {
		s, _ := k.openSessions(dir)

		return len(s)
	}

	return b
}

func (k Klauds) openSessions(configDir string) ([]session.Session, error) {
	if k.Sessions != nil {
		return k.Sessions(configDir)
	}

	return session.NewLister().Open(configDir)
}

// Overview is identity, open sessions, routes, plan limits and activity per account: `klauds overview` and the
// tray app's panel.
func (k Klauds) Overview() (usage.Overview, error) {
	p, accts, err := k.Accounts()
	if err != nil {
		return usage.Overview{}, err
	}

	return k.Usage(p).Build(accts), nil
}
