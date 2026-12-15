package core

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/pathutil"
)

// FindAccount is need_account: the name must be given and registered.
func FindAccount(p config.Paths, accts []config.Account, name string) (config.Account, error) {
	if name == "" {
		return config.Account{}, errors.New("account name required")
	}

	acct, ok := config.FindAccount(accts, name)
	if !ok {
		return config.Account{}, fmt.Errorf("unknown account '%s' (see %s)", name, p.Accounts())
	}

	return acct, nil
}

// Account is Accounts plus FindAccount.
func (k Klauds) Account(name string) (config.Paths, config.Account, error) {
	p, accts, err := k.Accounts()
	if err != nil {
		return p, config.Account{}, err
	}

	acct, err := FindAccount(p, accts, name)

	return p, acct, err
}

// Cwd is `pwd -P`.
func (k Klauds) Cwd() (string, error) {
	wd, err := k.Getwd()
	if err != nil {
		return "", err
	}

	if r, err := filepath.EvalSymlinks(wd); err == nil {
		return r, nil
	}

	return wd, nil
}

// Canon is ca_canon relative to the working directory.
func (k Klauds) Canon(p config.Paths, path string) (string, error) {
	path = pathutil.Expand(path, p.UserHome)
	if !filepath.IsAbs(path) {
		wd, err := k.Cwd()
		if err != nil {
			return "", err
		}

		path = filepath.Join(wd, path)
	}

	return pathutil.Canon(path, p.UserHome), nil
}
