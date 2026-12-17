package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/hubsync"
)

// Add registers an account and creates its dir, "" being ~/.klauds/<name>. It returns the dir as the accounts file has
// it. The account still needs a Sync and a login.
func (k Klauds) Add(name, dir string) (string, error) {
	p, err := k.Paths()
	if err != nil {
		return "", err
	}

	if err := config.ValidateName(name); err != nil {
		return "", err
	}

	accts, err := config.LoadAccounts(p)
	if err != nil && !errors.Is(err, config.ErrNoAccounts) {
		return "", err
	}

	if _, ok := config.FindAccount(accts, name); ok {
		return "", fmt.Errorf("account '%s' already exists", name)
	}

	if dir == "" {
		dir = "~/.klauds/" + name
	}

	path := config.ExpandDir(dir, p.UserHome)

	if dir != config.DefaultDir {
		if owner := ownerOf(p, accts, path); owner != "" {
			return "", fmt.Errorf("%s is already the dir of account '%s'", dir, owner)
		}
	}

	if err := config.AddAccount(p, name, dir); err != nil {
		return "", err
	}

	if dir == config.DefaultDir {
		return dir, nil
	}

	return dir, os.MkdirAll(path, 0o700)
}

// ownerOf is the account that already lives in dir, "" for none. Names that differ only in case share a dir on macOS
// and Windows, and removing one account would take the other's login with it.
func ownerOf(p config.Paths, accts []config.Account, dir string) string {
	st, err := os.Stat(dir)
	if err != nil {
		return ""
	}

	for _, a := range accts {
		if other, err := os.Stat(p.ConfigDir(a)); err == nil && os.SameFile(st, other) {
			return a.Name
		}
	}

	return ""
}

// SetDefault makes the account the one for every other folder (the * route).
func (k Klauds) SetDefault(name string) error {
	p, acct, err := k.Account(name)
	if err != nil {
		return err
	}

	return config.SetDefaultRoute(p, acct.Name)
}

// Removal is what removing an account would do.
type Removal struct {
	Text string // the dry run's output
	// Pins are the known folders whose marker names the account: they keep it, and claude stops starting there.
	Pins []string
	// OpenSessions are the ones to close first: Remove refuses while there are any.
	OpenSessions int
}

// PreviewRemove is `klauds remove <account> --dry-run`; its routes would go to routeTo, or be dropped when it is "".
func (k Klauds) PreviewRemove(ctx context.Context, account, routeTo string) (Removal, error) {
	var out bytes.Buffer

	if err := k.remove(ctx, &out, account, routeTo, true); err != nil {
		return Removal{}, err
	}

	p, acct, err := k.Account(account)
	if err != nil {
		return Removal{}, err
	}

	folders, err := k.Folders()
	if err != nil {
		return Removal{}, err
	}

	r := Removal{Text: strings.TrimSpace(out.String())}

	for _, pin := range folders.Pins {
		if pin.Account == account {
			r.Pins = append(r.Pins, pin.Dir)
		}
	}

	// The hub stays, and so do its sessions.
	if dir := p.ConfigDir(acct); dir != p.Hub() {
		open, _ := k.openSessions(dir)
		r.OpenSessions = len(open)
	}

	return r, nil
}

// Remove is `klauds remove <account>`, with --route-to when routeTo is not "". Progress goes to out.
func (k Klauds) Remove(ctx context.Context, out io.Writer, account, routeTo string) error {
	return k.remove(ctx, out, account, routeTo, false)
}

func (k Klauds) remove(ctx context.Context, out io.Writer, account, routeTo string, dry bool) error {
	p, accts, err := k.Accounts()
	if err != nil {
		return err
	}

	if _, err := FindAccount(p, accts, account); err != nil {
		return err
	}

	s, accounts, err := k.Hubsync(p, accts, out, dry)
	if err != nil {
		return err
	}

	return s.Remove(ctx, accounts, account, hubsync.RemoveOptions{RouteTo: routeTo, HasRouteTo: routeTo != ""})
}
