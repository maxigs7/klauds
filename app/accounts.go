package main

import (
	"bytes"
	"context"

	"github.com/maxigs7/klauds/internal/tray"
)

// AddAccount registers an account in ~/.klauds/<name>. The frontend shows the error next to the name, then syncs and
// signs in.
func (p *Panel) AddAccount(name string) error {
	if _, err := p.core.Add(name, ""); err != nil {
		return err
	}

	p.refresh()

	return nil
}

// MakeDefault makes account the one for every folder no route matches.
func (p *Panel) MakeDefault(account string) tray.Report {
	title := "Make " + account + " the default"

	return p.exclusive(tray.KeyFolders, title, func() tray.Report {
		if err := p.core.SetDefault(account); err != nil {
			return tray.NewReport(title, "", err)
		}

		go p.refresh()

		return tray.Report{Title: title, OK: true, Text: account + " is now the default account."}
	})
}

// PreviewRemove says what RemoveAccount would do, without changing anything.
func (p *Panel) PreviewRemove(account, routeTo string) (tray.Removal, error) {
	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	defer cancel()

	r, err := p.core.PreviewRemove(ctx, account, routeTo)
	if err != nil {
		return tray.Removal{}, err
	}

	return tray.FromRemoval(r), nil
}

// RemoveAccount unregisters account, sending its routes to routeTo or dropping them when it is "". It touches the
// routes and the accounts, so nothing that writes them runs meanwhile.
func (p *Panel) RemoveAccount(account, routeTo string) tray.Report {
	title := "Remove " + account

	run := func() tray.Report {
		ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
		defer cancel()

		var out bytes.Buffer

		err := p.core.Remove(ctx, &out, account, routeTo)

		go p.refresh()

		return tray.NewReport(title, out.String(), err)
	}

	for _, key := range []string{tray.KeyAllAccounts, tray.KeyFolders, account} {
		next := run
		run = func() tray.Report { return p.exclusive(key, title, next) }
	}

	return run()
}
