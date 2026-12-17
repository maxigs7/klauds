package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Pins is the record of the folders klauds pinned, one per line. The marker in the folder names the account.
func (p Paths) Pins() string { return filepath.Join(p.Home, "state", "pins") }

// LoadPins reads the record of pins; a folder in it may have lost its marker since.
func LoadPins(p Paths) ([]string, error) {
	b, err := os.ReadFile(p.Pins())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var dirs []string

	for line := range strings.Lines(string(b)) {
		if dir := strings.TrimRight(line, "\r\n"); dir != "" {
			dirs = append(dirs, dir)
		}
	}

	return dirs, nil
}

// RecordPin adds dir to the record of pins.
func RecordPin(p Paths, dir string) error {
	dirs, err := LoadPins(p)
	if err != nil || slices.Contains(dirs, dir) {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(p.Pins()), 0o700); err != nil {
		return err
	}

	return writePins(p, append(dirs, dir))
}

// ForgetPin drops dir from the record of pins and reports whether it was there.
func ForgetPin(p Paths, dir string) (bool, error) {
	dirs, err := LoadPins(p)
	if err != nil {
		return false, err
	}

	i := slices.Index(dirs, dir)
	if i < 0 {
		return false, nil
	}

	return true, writePins(p, slices.Delete(dirs, i, i+1))
}

func writePins(p Paths, dirs []string) error {
	var out strings.Builder
	for _, d := range dirs {
		out.WriteString(d + "\n")
	}

	return writeAtomic(p.Pins(), []byte(out.String()))
}
