package main

import (
	"errors"
	"fmt"
	"math"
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
	binDir string   // where the installers link klauds (on Windows, the managed bin folder itself)

	bundled string // the CLI tree this build carries, "" for none (a dev build)
	managed string // the installers' folder, where the bundled CLI is installed
	app     *application.App
	window  *application.WebviewWindow
	main    mainWindow
	icon    *application.SystemTray

	alerts     notifier
	running    tray.Running
	publishing sync.Mutex // keeps the snapshot events in order

	settingsFile string
	reset        chan struct{} // restarts the refresh timer after a settings change

	building sync.Mutex // held while an overview is built; a refresh that finds it held is dropped

	mu       sync.Mutex
	last     tray.Snapshot
	update   *tray.UpdateInfo
	settings tray.Settings
}

// Snapshot is the last refresh's result, without building a new one.
func (p *Panel) Snapshot() tray.Snapshot {
	p.mu.Lock()
	defer p.mu.Unlock()

	snap := p.last
	snap.Update = p.update
	snap.CLI = tray.CLIState(p.bundled, p.managed, p.cli)
	snap.Busy = p.running.Keys()

	return snap
}

// Refresh builds the overview now and returns it; it is also sent to the windows as the snapshot event.
func (p *Panel) Refresh() tray.Snapshot {
	p.refresh()

	return p.Snapshot()
}

// AccountDetail reads the open and recent sessions of an account, for its view in the main window.
func (p *Panel) AccountDetail(account string) (tray.AccountDetail, error) {
	d, err := p.core.AccountDetail(account)
	if err != nil {
		return tray.AccountDetail{}, err
	}

	return tray.FromDetail(d), nil
}

// FitHeight sizes the panel to its content, which the frontend measures, within the screen it is on. It returns the
// tallest the panel can be there (0 when unknown): taller content scrolls.
func (p *Panel) FitHeight(height int) int {
	limit := 0
	if screen, err := p.window.GetScreen(); err == nil && screen != nil {
		limit = tray.MaxPanelHeight(screen.WorkArea.Height)
	}

	p.window.SetSize(panelWidth, tray.PanelHeight(height, limit))

	// Windows keeps the top-left corner, so a panel above the taskbar would grow behind it.
	if runtime.GOOS == windowsOS && p.window.IsVisible() {
		_ = p.icon.PositionWindow(p.window, panelOffset)
	}

	return limit
}

// Hide closes the panel: the frontend handles Escape, which first closes what is open in the panel.
func (p *Panel) Hide() { p.window.Hide() }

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

// loop refreshes on a timer so the tray icon follows the usage with the panel closed; a settings change
// restarts the timer with the new interval.
func (p *Panel) loop() {
	p.refresh()

	for {
		timer := time.NewTimer(time.Duration(p.Settings().RefreshSeconds) * time.Second)

		select {
		case <-timer.C:
			p.refresh()
		case <-p.reset:
			timer.Stop()
		}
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

		p.mu.Lock()
		last := p.last
		p.mu.Unlock()

		snap = tray.FailedSnapshot(last, err.Error(), errors.As(err, &missing))
	} else {
		view := tray.FromUsage(o, p.home)
		snap = tray.Snapshot{Overview: &view}

		go p.alert(view)
	}

	p.mu.Lock()
	p.last = snap
	p.mu.Unlock()

	p.setIcon()
	p.publish()
}

// publish sends the last snapshot, with the last release check and the running actions, to the windows.
func (p *Panel) publish() {
	p.publishing.Lock()
	defer p.publishing.Unlock()

	p.app.Event.Emit(snapshotEvent, p.Snapshot())
}

// exclusive runs an action under key, shown as busy in every window, unless one is already running.
func (p *Panel) exclusive(key, title string, run func() tray.Report) tray.Report {
	if !p.running.Start(key) {
		return tray.Report{Title: title, Text: "Another action is still running here. Try again when it finishes."}
	}

	p.publish()

	defer func() {
		p.running.Finish(key)
		p.publish()
	}()

	return run()
}

func (p *Panel) setIcon() {
	p.mu.Lock()
	overview, settings := p.last.Overview, p.settings
	p.mu.Unlock()

	var peak *float64
	if overview != nil {
		peak = overview.Peak(settings.UsageLimit)
	}

	if runtime.GOOS != darwin {
		p.icon.SetIcon(tray.Icon(peak, tray.Light))
		p.icon.SetDarkModeIcon(tray.Icon(peak, tray.Dark))

		return
	}

	p.icon.SetTemplateIcon(tray.Icon(peak, tray.MacTemplate))

	label := ""
	if settings.ShowPercentage && peak != nil {
		label = fmt.Sprintf("%d%%", int(math.Round(*peak)))
	}

	p.icon.SetLabel(label)
}
