// Command klauds-app is the Klauds tray app (docs/plans/app.md): a tray icon filled by the plan usage, a panel
// with one card per account and a main window, read in process from internal/core.
package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/tray"
)

//go:embed all:frontend/dist
var assets embed.FS

const (
	panelWidth    = 380
	panelOffset   = 5 // gap between the panel and the tray
	snapshotEvent = "snapshot"
	viewEvent     = "view" // the main window goes to the view it names
)

func init() {
	// Typed events: the binding generator gives the frontend typed listeners.
	application.RegisterEvent[tray.Snapshot](snapshotEvent)
	application.RegisterEvent[string](viewEvent)
}

// newPanel reads the process: a GUI app's PATH lacks ~/.local/bin, where claude and klauds live, so it is set
// first, for the panel and every process it starts.
func newPanel() *Panel {
	home, err := os.UserHomeDir()
	if err != nil {
		home = "/"
	}

	binDir := tray.BinDir(runtime.GOOS, home, os.Getenv("LOCALAPPDATA"))
	env := tray.Environ(runtime.GOOS, binDir, os.Environ())

	for _, kv := range env {
		if path, ok := strings.CutPrefix(kv, "PATH="); ok {
			_ = os.Setenv("PATH", path)
		}
	}

	cli := tray.CLI(runtime.GOOS, binDir)

	configDir, err := os.UserConfigDir()
	if err != nil {
		configDir = home
	}

	exe, err := os.Executable()
	if err != nil {
		exe = ""
	}

	p := &Panel{
		core: core.Klauds{
			Getenv:  os.Getenv,
			Environ: func() []string { return env },
			Getwd:   func() (string, error) { return home, nil },
			// Skipped when looking for claude, as when the CLI runs: a router installed as claude is a link to it.
			Self: cli,
		},
		home: home, cli: cli, env: env, binDir: binDir,
		bundled:      tray.BundledCLI(runtime.GOOS, exe),
		managed:      tray.ManagedDir(runtime.GOOS, home, os.Getenv("LOCALAPPDATA"), os.Getenv("XDG_DATA_HOME")),
		settingsFile: tray.SettingsFile(configDir), reset: make(chan struct{}, 1),
		main:   mainWindow{file: tray.WindowFile(configDir)},
		alerts: notifier{file: tray.AlertsFile(configDir)},
	}
	p.loadSettings()

	return p
}

func main() {
	panel := newPanel()

	app := application.New(application.Options{
		Name:        "Klauds",
		Description: "Claude Code accounts in the menu bar",
		Services:    []application.Service{application.NewService(panel)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:         application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID:               "dev.klauds.app",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) { panel.show() },
		},
	})

	icon := app.SystemTray.New()

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "panel",
		Width:           panelWidth,
		Height:          200,
		Frameless:       true,
		AlwaysOnTop:     true,
		Hidden:          true,
		DisableResize:   true,
		HideOnFocusLost: true,
		BackgroundType:  application.BackgroundTypeTranslucent,
		Windows:         application.WindowsWindow{HiddenOnTaskbar: true},
		URL:             "/",
	})

	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		window.Hide()
		e.Cancel()
	})
	window.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) { go panel.refresh() })

	panel.app, panel.window, panel.icon = app, window, icon
	panel.setAppMenu()

	menu := app.NewMenu()
	menu.Add("Show Klauds").OnClick(func(*application.Context) { panel.show() })
	menu.Add("Overview").OnClick(func(*application.Context) { panel.OpenWindow(viewOverview) })
	menu.Add("Settings…").OnClick(func(*application.Context) { panel.OpenWindow(viewSettings) })
	menu.Add("Refresh").OnClick(func(*application.Context) { go panel.refresh() })
	menu.Add("Open Config Folder").OnClick(func(*application.Context) { _ = panel.OpenConfigFolder() })
	menu.AddSeparator()
	menu.Add("Quit Klauds").OnClick(func(*application.Context) { app.Quit() })

	icon.SetMenu(menu)
	icon.SetTooltip("Klauds")
	icon.AttachWindow(window).WindowOffset(panelOffset)

	if runtime.GOOS == windowsOS {
		icon.WindowDebounce(200 * time.Millisecond)
	}

	panel.setIcon()

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go func() {
			panel.refreshCLI()
			panel.loop()
		}()
		go panel.updateLoop()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
