package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/integration"
	"github.com/maxigs7/klauds/internal/selfupdate"
	"github.com/maxigs7/klauds/internal/tray"
	"github.com/maxigs7/klauds/internal/version"
)

const (
	darwin        = "darwin"
	windowsOS     = "windows"
	repo          = "maxigs7/klauds"
	updateEvery   = 12 * time.Hour
	updateTimeout = 15 * time.Second
)

// Settings are the app's preferences.
func (p *Panel) Settings() tray.Settings {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.settings
}

// SetSettings saves s and applies it: the refresh timer, the tray icon and label, the release check.
func (p *Panel) SetSettings(s tray.Settings) (tray.Settings, error) {
	s = s.Normalized()
	if err := tray.SaveSettings(p.settingsFile, s); err != nil {
		return p.Settings(), err
	}

	p.mu.Lock()
	checkNow := s.CheckUpdates && !p.settings.CheckUpdates
	alertNow := s.AlertLimits && !p.settings.AlertLimits
	overview := p.last.Overview
	p.settings = s
	p.mu.Unlock()

	select {
	case p.reset <- struct{}{}:
	default: // the loop has not started, or a reset is pending
	}

	p.setIcon()

	if checkNow {
		go p.checkUpdate()
	}

	if alertNow && overview != nil {
		go p.alert(*overview)
	}

	return s, nil
}

// Terminals are the terminals the settings offer on this machine.
func (p *Panel) Terminals() []tray.TerminalOption {
	return tray.TerminalOptions(runtime.GOOS, p.hasMacApp, exec.LookPath)
}

func (p *Panel) hasMacApp(name string) bool {
	for _, dir := range []string{"/Applications", filepath.Join(p.home, "Applications"), "/System/Applications/Utilities"} {
		if _, err := os.Stat(filepath.Join(dir, name+".app")); err == nil {
			return true
		}
	}

	return false
}

// LaunchAtLogin reports whether the app starts at login.
func (p *Panel) LaunchAtLogin() (bool, error) { return p.app.Autostart.IsEnabled() }

// SetLaunchAtLogin registers or removes the app's start at login (a login item, a Run key, an XDG autostart
// entry). When macOS refuses the login item, a LaunchAgent does the same; Autostart.IsEnabled sees both.
func (p *Panel) SetLaunchAtLogin(on bool) error {
	if runtime.GOOS == darwin {
		// Before Disable, which would unload the agent and quit the app if the agent started it.
		if err := tray.RemoveLaunchAgent(p.home); err != nil {
			return err
		}
	}

	if !on {
		return p.app.Autostart.Disable()
	}

	err := p.app.Autostart.Enable()
	if err == nil || runtime.GOOS != darwin || p.bundled == "" {
		return err
	}

	log.Printf("login item: %v (using a LaunchAgent)", err)

	exe, err := os.Executable()
	if err != nil {
		return err
	}

	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}

	return tray.AddLaunchAgent(p.home, exe)
}

// Version is this build's version ("dev" for a dev build).
func (p *Panel) Version() string { return version.Version }

// CheckForUpdate looks for a newer release now, whatever the settings say.
func (p *Panel) CheckForUpdate() tray.UpdateInfo {
	p.checkUpdate()

	p.mu.Lock()
	defer p.mu.Unlock()

	return *p.update
}

// Update runs `klauds update`. The release installer replaces the CLI and, when this is a
// packaged app it can replace (a macOS bundle, the Windows install), this app too: then it
// quits the app and starts the new one, so the installer runs detached and logs to a file. A deb / rpm install is
// updated by its package manager.
func (p *Panel) Update() tray.Report {
	const title = "Update klauds"

	return p.exclusive(tray.KeyUpdate, title, func() tray.Report { return p.runUpdate(title) })
}

func (p *Panel) runUpdate(title string) tray.Report {
	if _, err := os.Stat(p.cli); err != nil {
		return tray.NewReport(title, "", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()

	env := []string{"KLAUDS_APP_RELAUNCH=0"}
	if self := p.selfPath(); self != "" {
		env = []string{"KLAUDS_APP_RELAUNCH=1", "KLAUDS_APP=" + self}
	}

	logFile, err := os.CreateTemp("", "klauds-update-*.log")
	if err != nil {
		return tray.NewReport(title, "", err)
	}
	defer func() { _ = os.Remove(logFile.Name()) }()

	cmd := exec.CommandContext(ctx, p.cli, "update") // #nosec G204 -- the installed klauds, fixed argv
	cmd.Env, cmd.Dir, cmd.Stdout, cmd.Stderr = slices.Concat(p.env, env), p.home, logFile, logFile
	detach(cmd) // the installer quits this app: it must outlive it

	err = cmd.Run()
	_ = logFile.Close()

	go p.checkUpdate()

	return tray.NewReport(title, readFile(logFile.Name()), err)
}

// selfPath is what the installers replace to update this app, "" when they cannot (a dev build, a deb / rpm).
func (p *Panel) selfPath() string {
	if p.bundled == "" {
		return ""
	}

	exe, err := os.Executable()
	if err != nil {
		return ""
	}

	switch runtime.GOOS {
	case darwin:
		return filepath.Dir(filepath.Dir(filepath.Dir(exe))) // <bundle>.app/Contents/MacOS/klauds-app
	case windowsOS:
		return exe
	default:
		return ""
	}
}

// SelfUpdates reports whether Update also updates this app.
func (p *Panel) SelfUpdates() bool { return p.selfPath() != "" }

// InstallCLI installs the klauds this app carries where the installers put it (and, on Windows, puts its folder on
// the user PATH, as install.ps1 does).
func (p *Panel) InstallCLI() tray.Report {
	const title = "Install klauds"

	return p.exclusive(tray.KeyInstallCLI, title, func() tray.Report { return p.installCLI(title) })
}

func (p *Panel) installCLI(title string) tray.Report {
	err := tray.InstallCLI(runtime.GOOS, p.bundled, p.managed, p.binDir)
	if err == nil {
		err = integration.AddUserPath(p.binDir)
	}

	text := ""
	if err == nil {
		text = "Installed klauds " + strings.TrimSpace(readFile(filepath.Join(p.managed, "VERSION"))) + " in " + p.managed
		if runtime.GOOS != windowsOS {
			text += ", linked into " + p.binDir
		}
	}

	go p.refresh()

	return tray.NewReport(title, text, err)
}

// refreshCLI brings an installed klauds older than the app's up to date at start; a missing one
// is the user's to install from the panel.
func (p *Panel) refreshCLI() {
	if tray.CLIState(p.bundled, p.managed, p.cli) != tray.CLIOutdated {
		return
	}

	if r := p.InstallCLI(); !r.OK {
		log.Printf("updating the installed klauds: %s", r.Text)
	}
}

func readFile(path string) string {
	b, _ := os.ReadFile(path) // #nosec G304 -- the installed CLI's VERSION

	return string(b)
}

// updateLoop checks for a release at start and every updateEvery while the settings allow it.
func (p *Panel) updateLoop() {
	for {
		if p.Settings().CheckUpdates {
			p.checkUpdate()
		}

		time.Sleep(updateEvery)
	}
}

// checkUpdate compares this build with the latest release; a dev build is never out of date.
func (p *Panel) checkUpdate() {
	ctx, cancel := context.WithTimeout(context.Background(), updateTimeout)
	defer cancel()

	info := tray.UpdateInfo{Current: version.Version}

	latest, err := selfupdate.Latest(ctx, selfupdate.Options{Repo: repo, APIBase: "https://api.github.com", Client: http.DefaultClient})
	if err != nil {
		info.Error = "could not read the latest release"

		log.Printf("update check: %v", err)
	} else {
		info.Latest = latest
		info.Newer = version.Version != "dev" && selfupdate.Older(version.Version, latest)
	}

	p.mu.Lock()
	p.update = &info
	p.mu.Unlock()

	p.publish()
}

// loadSettings reads the settings file; a broken one is reported and replaced by the defaults.
func (p *Panel) loadSettings() {
	s, err := tray.LoadSettings(p.settingsFile)
	if err != nil {
		log.Printf("settings %s: %v (using the defaults)", p.settingsFile, err)
	}

	p.mu.Lock()
	p.settings = s
	p.mu.Unlock()
}
