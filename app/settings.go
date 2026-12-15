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
	"time"

	"github.com/maxigs7/klauds/internal/selfupdate"
	"github.com/maxigs7/klauds/internal/tray"
	"github.com/maxigs7/klauds/internal/version"
)

const (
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

// SetSettings saves s and applies it: the refresh timer, the tray label, the release check.
func (p *Panel) SetSettings(s tray.Settings) (tray.Settings, error) {
	s = s.Normalized()
	if err := tray.SaveSettings(p.settingsFile, s); err != nil {
		return p.Settings(), err
	}

	p.mu.Lock()
	checkNow := s.CheckUpdates && !p.settings.CheckUpdates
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
// entry).
func (p *Panel) SetLaunchAtLogin(on bool) error {
	if on {
		return p.app.Autostart.Enable()
	}

	return p.app.Autostart.Disable()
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

// UpdateCLI runs `klauds update`: the release installer replaces the CLI (and KlaudsBar if it is installed). This
// app is not updated yet; its packages come with the releases (docs/plans/app.md, A5).
func (p *Panel) UpdateCLI() tray.Report {
	const title = "Update klauds"

	if _, err := os.Stat(p.cli); err != nil {
		return tray.NewReport(title, "", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()

	cmd := exec.CommandContext(ctx, p.cli, "update") // #nosec G204 -- the installed klauds, fixed argv
	cmd.Env, cmd.Dir = slices.Concat(p.env, []string{"KLAUDS_APP_RELAUNCH=0"}), p.home
	out, err := cmd.CombinedOutput()

	go p.checkUpdate()

	return tray.NewReport(title, string(out), err)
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
