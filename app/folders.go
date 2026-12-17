package main

import (
	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/tray"
)

// Folders reads the routes and the known pins, for their view in the main window.
func (p *Panel) Folders() (tray.Folders, error) {
	paths, accounts, err := p.core.Accounts()
	if err != nil {
		return tray.Folders{}, err
	}

	f, err := p.core.Folders()
	if err != nil {
		return tray.Folders{}, err
	}

	return tray.FromFolders(f, accounts, paths.UserHome), nil
}

// WhichAccount says which account runs in dir; "" asks for the folder first, and a cancelled picker has no Dir.
func (p *Panel) WhichAccount(dir string) (tray.FolderAccount, error) {
	if dir == "" {
		chosen, err := p.chooseFolder("Which account runs here?", "Show the account claude uses in:", "Choose")
		if err != nil || chosen == "" {
			return tray.FolderAccount{}, err
		}

		dir = chosen
	}

	paths, accounts, err := p.core.Accounts()
	if err != nil {
		return tray.FolderAccount{}, err
	}

	routed, err := p.core.Which(paths, dir)
	if err != nil {
		return tray.FolderAccount{}, err
	}

	return tray.FromRouted(routed, paths, accounts), nil
}

// AddRoute asks for a folder and routes it to account; a cancelled picker is an OK report with no text.
func (p *Panel) AddRoute(account string) tray.Report {
	title := "Route a folder to " + account

	return p.exclusive(tray.KeyFolders, title, func() tray.Report {
		dir, err := p.chooseFolder(title, "Claude sessions in this folder and below will run as "+account+".", "Add Route")
		if err != nil || dir == "" {
			return tray.Report{Title: title, OK: true}
		}

		paths, acct, err := p.core.Account(account)
		if err != nil {
			return tray.NewReport(title, "", err)
		}

		dir, err = p.core.AddRoute(paths, acct, dir)
		if err != nil {
			return tray.NewReport(title, "", err)
		}

		go p.refresh()

		text := "Routed " + core.Tilde(paths, dir) + " to " + account + "."
		if now, err := p.WhichAccount(dir); err == nil && now.Account != account {
			text += "\nA pin still wins there: " + now.Text
		}

		return tray.Report{Title: title, OK: true, Text: text}
	})
}

// RemoveRoute drops the route of dir and reports which account runs there now.
func (p *Panel) RemoveRoute(dir string) tray.Report {
	return p.freeFolder("Remove route", "Route removed", dir, func() (string, error) {
		paths, err := p.core.Paths()
		if err != nil {
			return "", err
		}

		return p.core.RemoveRoute(paths, dir)
	})
}

// Unpin removes the marker of dir and reports which account runs there now.
func (p *Panel) Unpin(dir string) tray.Report {
	return p.freeFolder("Unpin", "Unpinned", dir, func() (string, error) {
		paths, err := p.core.Paths()
		if err != nil {
			return "", err
		}

		un, err := p.core.Unpin(paths, dir)

		return un.Dir, err
	})
}

func (p *Panel) freeFolder(title, done, dir string, run func() (string, error)) tray.Report {
	return p.exclusive(tray.KeyFolders, title, func() tray.Report {
		target, err := run()

		go p.refresh()

		if err != nil {
			return tray.NewReport(title, dir, err)
		}

		if now, err := p.WhichAccount(target); err == nil {
			done += ". " + now.Text
		}

		return tray.Report{Title: title, OK: true, Text: done}
	})
}
