package tray

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// The main window's size, when nothing better is saved, and its minimum.
const (
	WindowWidth     = 900
	WindowHeight    = 620
	MinWindowWidth  = 720
	MinWindowHeight = 480
)

// Bounds is a rectangle on the desktop: a window's, or a screen's work area.
type Bounds struct {
	X      int `json:"x"`
	Y      int `json:"y"`
	Width  int `json:"width"`
	Height int `json:"height"`
}

// WindowFile is where the main window's bounds are kept, next to the settings file.
func WindowFile(configDir string) string {
	return filepath.Join(configDir, "Klauds", "window.json")
}

// LoadWindow reads the saved bounds; nil when there are none.
func LoadWindow(path string) (*Bounds, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the app's own window file
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var saved Bounds
	if err := json.Unmarshal(b, &saved); err != nil {
		return nil, err
	}

	return &saved, nil
}

// SaveWindow writes the bounds to path.
func SaveWindow(path string, b Bounds) error { return writeJSON(path, b) }

// PlaceWindow fits saved bounds to the screens there are now: inside the work area they overlap most, and no smaller
// than the minimum. It reports false when there is nothing saved or that screen is gone: the window is then centered.
func PlaceWindow(saved *Bounds, workAreas []Bounds) (Bounds, bool) {
	fallback := Bounds{Width: WindowWidth, Height: WindowHeight}
	if saved == nil {
		return fallback, false
	}

	var area Bounds

	most := 0

	for _, w := range workAreas {
		if o := overlap(*saved, w); o > most {
			area, most = w, o
		}
	}

	if most == 0 {
		return fallback, false
	}

	width := max(min(saved.Width, area.Width), MinWindowWidth)
	height := max(min(saved.Height, area.Height), MinWindowHeight)

	// The top-left corner wins on a screen smaller than the minimum: the title bar stays in reach.
	return Bounds{
		X:     max(min(saved.X, area.X+area.Width-width), area.X),
		Y:     max(min(saved.Y, area.Y+area.Height-height), area.Y),
		Width: width, Height: height,
	}, true
}

// overlap is the area a and b share.
func overlap(a, b Bounds) int {
	width := min(a.X+a.Width, b.X+b.Width) - max(a.X, b.X)
	height := min(a.Y+a.Height, b.Y+b.Height) - max(a.Y, b.Y)

	return max(width, 0) * max(height, 0)
}
