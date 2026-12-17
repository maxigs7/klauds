package config

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func testPaths(t *testing.T) Paths {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	p := Paths{Home: filepath.Join(root, "cfg"), UserHome: filepath.Join(root, "u")}
	if err := os.MkdirAll(p.Home, 0o750); err != nil {
		t.Fatal(err)
	}

	return p
}

func TestSetRoute(t *testing.T) {
	t.Parallel()

	tests := []struct{ name, file, prefix, want string }{
		{"new file", "", "~/a", RoutesHeader + "~/a                      me\n"},
		{"append", "# c\n* work", "~/a", "# c\n* work\n~/a                      me\n"},
		{"replace", "~/a work\n* work\n", "~/a", "~/a                      me\n* work\n"},
		{"replace another spelling", "~/a/ work\n", "~/a", "~/a                      me\n"},
		{"parent is another route", "~/a work\n", "~/a/b", "~/a work\n~/a/b                    me\n"},
		{"spaces", "\"~/my dir\" work\n", "~/my dir", "\"~/my dir\"               me\n"},
		{"comment", "#~/a work\n", "~/a", "#~/a work\n~/a                      me\n"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			p := testPaths(t)
			if tt.file != "" {
				write(t, p.Routes(), tt.file)
			}

			if err := SetRoute(p, tt.prefix, "me"); err != nil {
				t.Fatal(err)
			}

			if b, _ := os.ReadFile(p.Routes()); string(b) != tt.want {
				t.Errorf("routes = %q, want %q", b, tt.want)
			}
		})
	}
}

func TestSetRouteRefusesQuotes(t *testing.T) {
	t.Parallel()

	p := testPaths(t)
	if err := SetRoute(p, `~/a"b`, "me"); err == nil {
		t.Error("a prefix with a quote was accepted")
	}
}

func TestRemoveRoute(t *testing.T) {
	t.Parallel()

	p := testPaths(t)

	if got, err := RemoveRoute(p, "~/a"); err != nil || got != nil {
		t.Errorf("without a file: %v, %v", got, err)
	}

	write(t, p.Routes(), "# c\n~/a work\n* me\n\"~/my dir\" work\n~/a/ me\n")

	if got, err := RemoveRoute(p, filepath.Join(p.UserHome, "a")); err != nil || !slices.Equal(got, []string{"work", "me"}) {
		t.Errorf("removed %v, %v", got, err)
	}

	if got, err := RemoveRoute(p, "~/my dir"); err != nil || !slices.Equal(got, []string{"work"}) {
		t.Errorf("removed %v, %v", got, err)
	}

	if b, _ := os.ReadFile(p.Routes()); string(b) != "# c\n* me\n" {
		t.Errorf("routes = %q", b)
	}
}

func TestPins(t *testing.T) {
	t.Parallel()

	p := testPaths(t)

	for _, d := range []string{"/x/a b", "/x/c", "/x/a b"} {
		if err := RecordPin(p, d); err != nil {
			t.Fatal(err)
		}
	}

	if got, err := LoadPins(p); err != nil || !slices.Equal(got, []string{"/x/a b", "/x/c"}) {
		t.Errorf("pins = %q, %v", got, err)
	}

	if ok, err := ForgetPin(p, "/x/a b"); err != nil || !ok {
		t.Errorf("forget = %v, %v", ok, err)
	}

	if ok, err := ForgetPin(p, "/x/a b"); err != nil || ok {
		t.Errorf("forget twice = %v, %v", ok, err)
	}

	if got, _ := LoadPins(p); !slices.Equal(got, []string{"/x/c"}) {
		t.Errorf("pins = %q", got)
	}
}
