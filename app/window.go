package main

import (
	"log"
	"net/url"
	"runtime"
	"sync"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"github.com/maxigs7/klauds/internal/tray"
)

// saveBoundsAfter is how long the window stays still before its place is saved.
const saveBoundsAfter = 500 * time.Millisecond

// The views of the main window the Go side opens, as the frontend names them.
const (
	viewOverview = "overview"
	viewSettings = "settings"
	viewAccount  = "account:" // and its name
)

// mainWindow is the app's regular window: built when first opened, then hidden and shown.
type mainWindow struct {
	mu     sync.Mutex // held while it opens or leaves the Dock, so a quick reopen ends with both in place
	window *application.WebviewWindow
	file   string // where its bounds are saved

	saveMu sync.Mutex
	save   *time.Timer
}

// OpenWindow shows the main window on view ("" for the one it had), with its Dock icon on macOS, and closes the panel.
func (p *Panel) OpenWindow(view string) {
	p.window.Hide()

	m := &p.main

	m.mu.Lock()
	defer m.mu.Unlock()

	// It waits for the main thread: never call OpenWindow from it.
	showDockIcon()

	if m.window == nil {
		m.window = p.newMainWindow(view)
	} else if view != "" {
		p.app.Event.Emit(viewEvent, view)
	}

	m.window.UnMinimise()
	m.window.Show()
	m.window.Focus()
}

func (p *Panel) newMainWindow(view string) *application.WebviewWindow {
	m := &p.main

	if view == "" {
		view = viewOverview
	}

	saved, err := tray.LoadWindow(m.file)
	if err != nil {
		log.Printf("window bounds %s: %v (using the defaults)", m.file, err)
	}

	screens := p.app.Screen.GetAll()
	areas := make([]tray.Bounds, 0, len(screens))

	for _, s := range screens {
		areas = append(areas, tray.Bounds(s.WorkArea))
	}

	bounds, placed := tray.PlaceWindow(saved, areas)

	// The page's --bg, so the window does not flash white before it loads.
	background := application.NewRGB(0xf6, 0xf6, 0xf8)
	if p.app.Env.IsDarkMode() {
		background = application.NewRGB(0x23, 0x22, 0x28)
	}

	w := p.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "main",
		Title:            "Klauds",
		Width:            bounds.Width,
		Height:           bounds.Height,
		MinWidth:         tray.MinWindowWidth,
		MinHeight:        tray.MinWindowHeight,
		Hidden:           true,
		BackgroundColour: background,
		// Hiding a full-screen window leaves its empty space behind.
		Mac: application.MacWindow{CollectionBehavior: application.MacWindowCollectionBehaviorFullScreenNone},
		URL: "/?view=" + url.QueryEscape(view),
	})

	if placed {
		w.SetBounds(application.Rect(bounds))
	}

	w.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		w.Hide()
		e.Cancel()

		go m.leaveDock()
	})
	w.OnWindowEvent(events.Common.WindowShow, func(*application.WindowEvent) { go p.refresh() })
	w.OnWindowEvent(events.Common.WindowDidMove, func(*application.WindowEvent) { m.saveBounds() })
	w.OnWindowEvent(events.Common.WindowDidResize, func(*application.WindowEvent) { m.saveBounds() })

	return w
}

// leaveDock removes the Dock icon unless the window was opened again meanwhile.
func (m *mainWindow) leaveDock() {
	m.mu.Lock()
	defer m.mu.Unlock()

	if !m.window.IsVisible() && !m.window.IsMinimised() {
		hideDockIcon()
	}
}

// saveBounds saves where the window is once it stops moving; a maximized or minimized one keeps its last place.
func (m *mainWindow) saveBounds() {
	m.saveMu.Lock()
	defer m.saveMu.Unlock()

	if m.save != nil {
		m.save.Stop()
	}

	m.save = time.AfterFunc(saveBoundsAfter, func() {
		m.mu.Lock()
		w := m.window
		m.mu.Unlock()

		if w == nil || !w.IsVisible() || w.IsMinimised() || w.IsMaximised() || w.IsFullscreen() {
			return
		}

		if err := tray.SaveWindow(m.file, tray.Bounds(w.Bounds())); err != nil {
			log.Printf("saving the window bounds: %v", err)
		}
	})
}

// reopen answers a click on the Dock icon, or opening the app again: Wails would show every hidden window, the
// panel included.
func (p *Panel) reopen() {
	p.main.mu.Lock()
	minimised := p.main.window != nil && p.main.window.IsMinimised()
	p.main.mu.Unlock()

	if minimised {
		p.OpenWindow("")
	} else {
		p.show()
	}
}

// appMenu is the macOS menu bar while the main window is open: without it Copy, Paste and Cmd+W do not work there.
func (p *Panel) appMenu() *application.Menu {
	menu := p.app.NewMenu()

	klauds := menu.AddSubmenu("Klauds")
	klauds.AddRole(application.About)
	klauds.AddSeparator()
	klauds.Add("Settings…").SetAccelerator("CmdOrCtrl+,").OnClick(func(*application.Context) { p.OpenWindow(viewSettings) })
	klauds.AddSeparator()
	klauds.AddRole(application.Hide)
	klauds.AddRole(application.HideOthers)
	klauds.AddRole(application.UnHide)
	klauds.AddSeparator()
	klauds.AddRole(application.Quit)

	menu.AddRole(application.FileMenu)
	menu.AddRole(application.EditMenu)
	menu.AddRole(application.WindowMenu)

	return menu
}

// setAppMenu installs the macOS menu bar and the Dock click; the other OSes have neither.
func (p *Panel) setAppMenu() {
	if runtime.GOOS != darwin {
		return
	}

	p.app.Menu.SetApplicationMenu(p.appMenu())
	p.app.Event.RegisterApplicationEventHook(events.Mac.ApplicationShouldHandleReopen, func(e *application.ApplicationEvent) {
		if !e.Context().HasVisibleWindows() {
			go p.reopen()
		}

		e.Cancel()
	})
}
