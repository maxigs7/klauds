package tray

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestPlaceWindow(t *testing.T) {
	t.Parallel()

	laptop := Bounds{X: 0, Y: 25, Width: 1440, Height: 800}
	external := Bounds{X: 1440, Y: 0, Width: 1920, Height: 1080}
	small := Bounds{X: 0, Y: 0, Width: 640, Height: 400}
	centered := Bounds{Width: WindowWidth, Height: WindowHeight}

	tests := []struct {
		name   string
		saved  *Bounds
		areas  []Bounds
		want   Bounds
		placed bool
	}{
		{"nothing saved", nil, []Bounds{laptop}, centered, false},
		{"still fits", &Bounds{100, 100, 900, 620}, []Bounds{laptop}, Bounds{100, 100, 900, 620}, true},
		{"its screen is gone", &Bounds{1600, 100, 900, 620}, []Bounds{laptop}, centered, false},
		{"screens unknown", &Bounds{100, 100, 900, 620}, nil, centered, false},
		{"half off the edge", &Bounds{1000, 700, 900, 620}, []Bounds{laptop}, Bounds{540, 205, 900, 620}, true},
		{"the screen it overlaps most", &Bounds{1300, 100, 900, 620}, []Bounds{laptop, external}, Bounds{1440, 100, 900, 620}, true},
		{"larger than the screen", &Bounds{0, 25, 1900, 1000}, []Bounds{laptop}, laptop, true},
		{"below the minimum", &Bounds{100, 100, 10, 10}, []Bounds{laptop}, Bounds{100, 100, MinWindowWidth, MinWindowHeight}, true},
		{"screen below the minimum", &Bounds{50, 50, 900, 620}, []Bounds{small}, Bounds{0, 0, MinWindowWidth, MinWindowHeight}, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got, placed := PlaceWindow(tt.saved, tt.areas); got != tt.want || placed != tt.placed {
				t.Errorf("PlaceWindow = %+v, %t; want %+v, %t", got, placed, tt.want, tt.placed)
			}
		})
	}
}

func TestWindowFile(t *testing.T) {
	t.Parallel()

	path := WindowFile(t.TempDir())

	if b, err := LoadWindow(path); b != nil || err != nil {
		t.Fatalf("missing file = %v, %v; want nil", b, err)
	}

	want := Bounds{X: -300, Y: 40, Width: 900, Height: 620}
	if err := SaveWindow(path, want); err != nil {
		t.Fatal(err)
	}

	if b, err := LoadWindow(path); err != nil || b == nil || *b != want {
		t.Errorf("round trip = %v, %v; want %v", b, err, want)
	}

	if err := os.WriteFile(path, []byte(`{`), 0o600); err != nil {
		t.Fatal(err)
	}

	if b, err := LoadWindow(path); b != nil || err == nil {
		t.Errorf("broken file = %v, %v; want an error", b, err)
	}

	if filepath.Base(path) != "window.json" {
		t.Errorf("window file = %s", path)
	}
}

func TestRunning(t *testing.T) {
	t.Parallel()

	var r Running

	if keys := r.Keys(); keys == nil || len(keys) != 0 {
		t.Errorf("idle keys = %#v, want an empty list", keys)
	}

	if !r.Start("work") || !r.Start(KeyUpdate) {
		t.Fatal("free keys did not start")
	}

	if r.Start("work") {
		t.Error("work started twice")
	}

	if keys := r.Keys(); !slices.Equal(keys, []string{KeyUpdate, "work"}) {
		t.Errorf("keys = %v", keys)
	}

	r.Finish("work")

	if !r.Start("work") {
		t.Error("work did not start again")
	}
}
