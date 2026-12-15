// Command klauds-app is the Klauds tray app (docs/plans/app.md): a tray icon filled by the plan usage and a panel
// with one card per account, read in process from internal/core.
package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/tray"
)

//go:embed all:frontend/dist
var assets embed.FS

const (
	panelWidth      = 380
	refreshInterval = 60 * time.Second
	snapshotEvent   = "snapshot"
)

func init() {
	// Typed event: the binding generator gives the frontend a typed listener.
	application.RegisterEvent[tray.Snapshot](snapshotEvent)
}

func main() {
	panel := &Panel{core: core.Klauds{Getenv: os.Getenv}}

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
		HideOnEscape:    true,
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

	menu := app.NewMenu()
	menu.Add("Show Klauds").OnClick(func(*application.Context) { panel.show() })
	menu.Add("Refresh").OnClick(func(*application.Context) { go panel.refresh() })
	menu.Add("Open Config Folder").OnClick(func(*application.Context) { _ = panel.OpenConfigFolder() })
	menu.AddSeparator()
	menu.Add("Quit Klauds").OnClick(func(*application.Context) { app.Quit() })

	icon.SetMenu(menu)
	icon.SetTooltip("Klauds")
	icon.AttachWindow(window).WindowOffset(5)

	if runtime.GOOS == "windows" {
		icon.WindowDebounce(200 * time.Millisecond)
	}

	panel.setIcon(nil)

	app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go panel.loop()
	})

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
