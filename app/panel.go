package main

import (
	"errors"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"

	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/tray"
)

// Panel is the service the frontend calls; its exported methods are the generated bindings.
type Panel struct {
	core   core.Klauds
	home   string   // working folder of terminals and claude runs
	cli    string   // the installed klauds CLI
	env    []string // environment of the terminals the panel opens
	app    *application.App
	window *application.WebviewWindow
	icon   *application.SystemTray

	building sync.Mutex // held while an overview is built; a refresh that finds it held is dropped

	mu   sync.Mutex
	last tray.Snapshot
}

// Snapshot is the last refresh's result, without building a new one.
func (p *Panel) Snapshot() tray.Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.last
}

// Refresh builds the overview now and returns it; it is also sent to the panel as the snapshot event.
func (p *Panel) Refresh() tray.Snapshot {
	p.refresh()

	return p.Snapshot()
}

// FitHeight sizes the panel to its content, which the frontend measures.
func (p *Panel) FitHeight(height int) {
	p.window.SetSize(panelWidth, max(height, 80))
}

// OpenConfigFolder opens klauds' config folder in the file manager.
func (p *Panel) OpenConfigFolder() error {
	paths, err := p.core.Paths()
	if err != nil {
		return err
	}

	return p.app.Env.OpenFileManager(paths.Home, false)
}

// OpenPath opens a file or folder of an account (its config dir, its settings override) with the OS default.
func (p *Panel) OpenPath(path string) error {
	return p.app.Env.OpenFileManager(path, false)
}

func (p *Panel) Quit() { p.app.Quit() }

func (p *Panel) show() {
	p.icon.ShowWindow()
}

// loop refreshes on a timer so the tray icon follows the usage with the panel closed.
func (p *Panel) loop() {
	p.refresh()

	for range time.Tick(refreshInterval) {
		p.refresh()
	}
}

func (p *Panel) refresh() {
	if !p.building.TryLock() {
		return
	}
	defer p.building.Unlock()

	var snap tray.Snapshot

	o, err := p.core.Overview()
	if err != nil {
		var missing *core.NoAccountsError

		snap = tray.Snapshot{Error: err.Error(), NeedsSetup: errors.As(err, &missing)}
	} else {
		view := tray.FromUsage(o, p.home)
		snap = tray.Snapshot{Overview: &view}
	}

	p.mu.Lock()
	p.last = snap
	p.mu.Unlock()

	var peak *float64
	if snap.Overview != nil {
		peak = snap.Overview.Peak
	}

	p.setIcon(peak)
	p.app.Event.Emit(snapshotEvent, snap)
}

func (p *Panel) setIcon(peak *float64) {
	if runtime.GOOS == "darwin" {
		p.icon.SetTemplateIcon(tray.Icon(peak, tray.MacTemplate))

		return
	}

	p.icon.SetIcon(tray.Icon(peak, tray.Light))
	p.icon.SetDarkModeIcon(tray.Icon(peak, tray.Dark))
}
