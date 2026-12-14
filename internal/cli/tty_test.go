package cli

import (
	"os"
	"testing"
)

// A null device is a character device but not a terminal: setup must refuse it, as Python's isatty does.
func TestIsTTYRejectsNullAndPipes(t *testing.T) {
	t.Parallel()

	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = null.Close() }()

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _, _ = r.Close(), w.Close() }()

	for name, f := range map[string]*os.File{"null": null, "pipe": r} {
		if isTTY(f) {
			t.Errorf("%s: isTTY = true", name)
		}
	}
}
