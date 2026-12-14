package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// SpikeService is what the panel calls: facts to report, the window height, launch at login.
type SpikeService struct {
	app    *application.App
	window *application.WebviewWindow
	tray   *application.SystemTray

	mu    sync.Mutex
	usage float64
}

// Info is what the panel shows so a manual run can be reported from a screenshot.
type Info struct {
	OS        string  `json:"os"`
	Arch      string  `json:"arch"`
	GoVersion string  `json:"goVersion"`
	Usage     float64 `json:"usage"`
}

func (s *SpikeService) Info() Info {
	s.mu.Lock()
	defer s.mu.Unlock()

	return Info{OS: runtime.GOOS, Arch: runtime.GOARCH, GoVersion: runtime.Version(), Usage: s.usage}
}

// FitHeight sizes the panel to its content: KlaudsBar needs WindowFitter because its window never shrinks.
func (s *SpikeService) FitHeight(height int) {
	if height < 80 {
		height = 80
	}

	s.window.SetSize(panelWidth, height)
}

func (s *SpikeService) Autostart() (application.AutostartStatus, error) {
	return s.app.Autostart.Status()
}

func (s *SpikeService) SetAutostart(enabled bool) (application.AutostartStatus, error) {
	var err error
	if enabled {
		err = s.app.Autostart.Enable()
	} else {
		err = s.app.Autostart.Disable()
	}

	if err != nil {
		return application.AutostartStatus{}, err
	}

	return s.app.Autostart.Status()
}

func (s *SpikeService) Quit() { s.app.Quit() }

func (s *SpikeService) setUsage(u float64) {
	s.mu.Lock()
	s.usage = u
	s.mu.Unlock()

	if runtime.GOOS == "darwin" {
		// Template icons are alpha only: macOS tints them for the light or dark menu bar.
		s.tray.SetTemplateIcon(usageIcon(u, color.Black, color.Black))
	} else {
		s.tray.SetIcon(usageIcon(u, color.RGBA{R: 217, G: 119, B: 87, A: 255}, color.RGBA{R: 160, G: 160, B: 160, A: 255}))
	}
}

// usageIcon draws a 32x32 outlined box filled from the bottom by u (0..1).
func usageIcon(u float64, fill, outline color.Color) []byte {
	const size, border = 32, 3

	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	level := int(float64(size-2*border) * u)

	for y := range size {
		for x := range size {
			inside := x >= border && x < size-border && y >= border && y < size-border

			switch {
			case !inside && (x >= 1 && x < size-1 && y >= 1 && y < size-1):
				img.Set(x, y, outline)
			case inside && y >= size-border-level:
				img.Set(x, y, fill)
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)

	return buf.Bytes()
}
