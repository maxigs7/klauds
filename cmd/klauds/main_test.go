package main

import (
	"runtime"
	"testing"
)

func TestIsRouter(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"klauds":                       false,
		"/usr/local/bin/klauds":        false,
		"klauds.exe":                   false,
		"klauds-route":                 true,
		"/x/bin/klauds-route":          true,
		"claude":                       true,
		"CLAUDE.EXE":                   true,
		"claude-code":                  false,
		"klauds-route-old":             false,
		"/Users/ana/.local/bin/claude": true,
	}

	if runtime.GOOS == "windows" {
		tests[`C:\Klauds\shims\claude.exe`] = true
	}

	for argv0, want := range tests {
		t.Run(argv0, func(t *testing.T) {
			t.Parallel()

			if got := isRouter(argv0); got != want {
				t.Errorf("isRouter(%q) = %v, want %v", argv0, got, want)
			}
		})
	}
}
