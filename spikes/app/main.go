// Phase A0 spike (docs/plans/app.md): a tray icon with a panel attached to it, the pieces the Klauds app needs.
// Throwaway: nothing here is production code.
package main

import (
	"embed"
	"log"
	"os"
	"runtime"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

//go:embed all:frontend/dist
var assets embed.FS

const panelWidth = 360

func main() {
	spike := &SpikeService{}

	app := application.New(application.Options{
		Name:        "Klauds Spike",
		Description: "Phase A0 spike of the Klauds tray app",
		Services:    []application.Service{application.NewService(spike)},
		Assets:      application.AssetOptions{Handler: application.AssetFileServerFS(assets)},
		Mac:         application.MacOptions{ActivationPolicy: application.ActivationPolicyAccessory},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: "dev.klauds.spike",
			OnSecondInstanceLaunch: func(application.SecondInstanceData) {
				log.Println("second instance launched; this one keeps running")
			},
		},
	})

	tray := app.SystemTray.New()

	window := app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:            "panel",
		Width:           panelWidth,
		Height:          300,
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

	spike.app, spike.window, spike.tray = app, window, tray

	menu := app.NewMenu()
	menu.Add("Show panel").OnClick(func(*application.Context) { tray.ShowWindow() })
	menu.AddSeparator()
	menu.Add("Quit Klauds Spike").OnClick(func(*application.Context) { app.Quit() })
	tray.SetMenu(menu)
	tray.SetTooltip("Klauds Spike")
	tray.AttachWindow(window).WindowOffset(5)

	if runtime.GOOS == "windows" {
		tray.WindowDebounce(200 * time.Millisecond)
	}

	// SPIKE_SHOW=1 opens the panel at start, for checks that cannot click the tray icon.
	if os.Getenv("SPIKE_SHOW") == "1" {
		app.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
			tray.ShowWindow()
		})
	}

	// The icon is redrawn at runtime, as the real app will do with the peak usage.
	spike.setUsage(0.35)

	go func() {
		for i := 0; ; i++ {
			time.Sleep(3 * time.Second)
			spike.setUsage(float64(i%11) / 10)
		}
	}()

	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}
