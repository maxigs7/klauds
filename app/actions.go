package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"time"

	"github.com/maxigs7/klauds/internal/tray"
)

// actionTimeout bounds a claude or sync run the panel waits for.
const actionTimeout = 2 * time.Minute

// OpenSession opens claude as account in dir in a terminal; dir "" is the account's first session folder, else
// the home folder.
func (p *Panel) OpenSession(account, dir string) error {
	if dir == "" {
		dir = p.home

		if snap := p.Snapshot(); snap.Overview != nil {
			for _, a := range snap.Overview.Accounts {
				if a.Name == account && len(a.SessionFolders) > 0 {
					dir = a.SessionFolders[0]
				}
			}
		}
	}

	return p.terminal(dir, "run", account)
}

// ResumeSession opens the past session id of account in a terminal, in its folder.
func (p *Panel) ResumeSession(account, id, dir string) error {
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("the folder %s no longer exists", dir)
	}

	return p.terminal(dir, "run", account, "--resume", id)
}

// OpenSessionInFolder asks for a folder and opens a session as account there; a cancelled picker does nothing.
func (p *Panel) OpenSessionInFolder(account string) error {
	dir, err := p.chooseFolder("New session as "+account, "Open a Claude session as "+account+" in:", "Open")
	if err != nil || dir == "" {
		return err
	}

	return p.OpenSession(account, dir)
}

// chooseFolder is the folder picker; "" when it is cancelled.
func (p *Panel) chooseFolder(title, message, button string) (string, error) {
	return p.app.Dialog.OpenFile().
		CanChooseDirectories(true).
		CanChooseFiles(false).
		CanCreateDirectories(true).
		SetTitle(title).
		SetMessage(message).
		SetButtonText(button).
		PromptForSingleSelection()
}

// SignIn runs `klauds login <account>` in a terminal: the browser sign-in needs one.
func (p *Panel) SignIn(account string) error { return p.terminal(p.home, "login", account) }

// RunSetup runs `klauds setup` in a terminal; it asks before each change.
func (p *Panel) RunSetup() error { return p.terminal(p.home, "setup") }

// LoginStatus says who is signed in under account and until when (`claude auth status`).
func (p *Panel) LoginStatus(account string) tray.Report {
	title := account + " login"

	return p.exclusive(account, title, func() tray.Report { return p.loginStatus(account, title) })
}

func (p *Panel) loginStatus(account, title string) tray.Report {
	out, err := p.runClaude(account, "auth", "status")

	return tray.NewLoginReport(title, out, err, time.Now())
}

// SignOut is `claude auth logout` under account; the panel asks first.
func (p *Panel) SignOut(account string) tray.Report {
	title := "Sign out " + account

	return p.exclusive(account, title, func() tray.Report { return p.signOut(account, title) })
}

func (p *Panel) signOut(account, title string) tray.Report {
	out, err := p.runClaude(account, "auth", "logout")
	go p.refresh()

	return tray.NewReport(title, out, err)
}

// Sync copies the shared config into account, or into every account when account is "".
func (p *Panel) Sync(account string) tray.Report {
	title := "Sync all accounts"
	if account != tray.KeyAllAccounts {
		title = "Sync " + account
	}

	return p.exclusive(account, title, func() tray.Report { return p.sync(account, title) })
}

func (p *Panel) sync(account, title string) tray.Report {
	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	defer cancel()

	var out bytes.Buffer

	err := p.core.Sync(ctx, &out, account)
	go p.refresh()

	return tray.NewReport(title, out.String(), err)
}

// PinFolder asks for a folder and pins it to account; a cancelled picker is an OK report with no text.
func (p *Panel) PinFolder(account string) tray.Report {
	title := "Pin a folder to " + account

	return p.exclusive(account, title, func() tray.Report { return p.pinFolder(account, title) })
}

func (p *Panel) pinFolder(account, title string) tray.Report {
	dir, err := p.chooseFolder(title, "Claude sessions in this folder will run as "+account+".", "Pin")
	if err != nil || dir == "" {
		return tray.Report{Title: title, OK: true}
	}

	paths, acct, err := p.core.Account(account)
	if err != nil {
		return tray.NewReport(title, "", err)
	}

	pinned, err := p.core.Pin(context.Background(), paths, acct, dir)
	if err != nil {
		return tray.NewReport(title, "", err)
	}

	text := fmt.Sprintf("Pinned %s to %s.", pinned.Dir, pinned.Account)
	if pinned.NotIgnored {
		text += "\nThe marker is not git-ignored here; add .klauds-account to your global gitignore."
	}

	go p.refresh()

	return tray.Report{Title: title, OK: true, Text: text}
}

// CopyText puts text (an email) on the clipboard.
func (p *Panel) CopyText(text string) bool { return p.app.Clipboard.SetText(text) }

// OpenFile opens a file (an account's settings override) with its default app.
func (p *Panel) OpenFile(path string) error { return p.app.Browser.OpenFile(path) }

// runClaude runs claude under account and returns its output.
func (p *Panel) runClaude(account string, args ...string) (string, error) {
	_, acct, err := p.core.Account(account)
	if err != nil {
		return "", err
	}

	c, err := p.core.Claude(acct, args...)
	if err != nil {
		return "", err
	}

	ctx, cancel := context.WithTimeout(context.Background(), actionTimeout)
	defer cancel()

	cmd := exec.CommandContext(ctx, c.Path, c.Args...) // #nosec G204 -- the real claude, args fixed by the caller
	cmd.Env, cmd.Dir = c.Env, p.home
	out, err := cmd.CombinedOutput()

	return string(out), err
}

// terminal opens a terminal running the klauds CLI with args in dir.
func (p *Panel) terminal(dir string, args ...string) error {
	cli := p.cli
	if _, err := os.Stat(cli); err != nil {
		found, err := exec.LookPath("klauds")
		if err != nil {
			return fmt.Errorf("klauds not found at %s (install it first)", cli)
		}

		cli = found
	}

	l, err := tray.Terminal(runtime.GOOS, p.Settings().Terminal, dir, append([]string{cli}, args...), exec.LookPath, os.Getenv)
	if err != nil {
		return err
	}

	argv := l.Args
	if l.Script != "" {
		script, err := writeScript(l.Script)
		if err != nil {
			return err
		}

		argv = append(argv, script)
	}

	cmd := exec.CommandContext(context.Background(), argv[0], argv[1:]...) // #nosec G204 -- a terminal from a fixed list
	cmd.Env, cmd.Dir = p.env, dir

	if err := cmd.Start(); err != nil {
		return err
	}

	go func() { _ = cmd.Wait() }()

	p.window.Hide()

	return nil
}

// writeScript writes a self-deleting .command file the macOS terminal runs.
func writeScript(script string) (string, error) {
	f, err := os.CreateTemp("", "klauds-*.command")
	if err != nil {
		return "", err
	}

	_, err = f.WriteString(script)
	if cerr := f.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Chmod(f.Name(), 0o700) // #nosec G302 -- the terminal runs it; only the user can read it
	}

	if err != nil {
		_ = os.Remove(f.Name())

		return "", err
	}

	return f.Name(), nil
}
