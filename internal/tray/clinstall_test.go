package tray

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// bundle writes a CLI tree as the app packages it: bin/klauds, VERSION, .bundle-id (InstallCLI adds klauds-route).
func bundle(t *testing.T, dir, version, id string) string {
	t.Helper()

	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o750); err != nil {
		t.Fatal(err)
	}

	write(t, CLI(runtime.GOOS, bin), "klauds "+version)

	write(t, filepath.Join(dir, "VERSION"), version+"\n")
	write(t, filepath.Join(dir, ".bundle-id"), id+"\n")

	return dir
}

func write(t *testing.T, path, data string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(data), 0o700); err != nil {
		t.Fatal(err)
	}
}

func TestInstallCLI(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	app := bundle(t, filepath.Join(root, "app"), "1.1.0", "aaa")
	managed, links := filepath.Join(root, "managed"), filepath.Join(root, "links")
	cli := CLI(runtime.GOOS, filepath.Join(managed, "bin"))

	if runtime.GOOS != windows {
		cli = filepath.Join(links, "klauds")
	}

	if got := CLIState(app, managed, cli); got != CLIMissing {
		t.Fatalf("before install = %q", got)
	}

	if err := InstallCLI(runtime.GOOS, app, managed, links); err != nil {
		t.Fatal(err)
	}

	if b, err := os.ReadFile(cli); err != nil || string(b) != "klauds 1.1.0" {
		t.Fatalf("installed klauds = %q, %v", b, err)
	}

	route := filepath.Join(managed, "bin", "klauds-route")
	if runtime.GOOS == windows {
		route += ".exe"
	} else {
		route = filepath.Join(links, "klauds-route")
	}

	if b, err := os.ReadFile(route); err != nil || string(b) != "klauds 1.1.0" {
		t.Errorf("klauds-route = %q, %v", b, err)
	}

	if got := CLIState(app, managed, cli); got != CLIReady {
		t.Errorf("after install = %q", got)
	}

	newer := bundle(t, filepath.Join(root, "newer"), "1.2.0", "bbb")
	if got := CLIState(newer, managed, cli); got != CLIOutdated {
		t.Errorf("app newer than the CLI = %q", got)
	}

	if err := InstallCLI(runtime.GOOS, newer, managed, links); err != nil {
		t.Fatal(err)
	}

	if b, _ := os.ReadFile(cli); string(b) != "klauds 1.2.0" {
		t.Errorf("reinstalled klauds = %q", b)
	}

	if got := CLIState(app, managed, cli); got != CLIReady {
		t.Errorf("CLI newer than the app = %q, want ready (never downgrade)", got)
	}

	rebuilt := bundle(t, filepath.Join(root, "rebuilt"), "1.2.0", "ccc")
	if got := CLIState(rebuilt, managed, cli); got != CLIOutdated {
		t.Errorf("same version, other build = %q", got)
	}

	own := filepath.Join(root, "klauds")
	write(t, own, "mine")

	if got := CLIState(rebuilt, managed, own); got != CLIReady {
		t.Errorf("a klauds outside the managed folder = %q, want ready", got)
	}

	if got := CLIState("", managed, filepath.Join(root, "none")); got != CLIReady {
		t.Errorf("no bundle = %q", got)
	}
}

func TestBundledCLI(t *testing.T) {
	t.Parallel()

	root := t.TempDir()

	// The fixture's executable has this OS's name: on Windows only the Windows layout applies.
	if runtime.GOOS == windows {
		dir := filepath.Join(root, "Klauds")
		bundle(t, filepath.Join(dir, "klauds"), "1.0.0", "x")

		if got := BundledCLI(windows, filepath.Join(dir, "klauds-app.exe")); got != filepath.Join(dir, "klauds") {
			t.Errorf("windows = %q", got)
		}

		return
	}

	mac := filepath.Join(root, "Klauds.app", "Contents")
	bundle(t, filepath.Join(mac, "Resources", "klauds"), "1.0.0", "x")

	if got := BundledCLI(darwin, filepath.Join(mac, "MacOS", "klauds-app")); got != filepath.Join(mac, "Resources", "klauds") {
		t.Errorf("darwin = %q", got)
	}

	usr := filepath.Join(root, "usr")
	bundle(t, filepath.Join(usr, "lib", "klauds-app", "klauds"), "1.0.0", "x")

	if got := BundledCLI("linux", filepath.Join(usr, "bin", "klauds-app")); got != filepath.Join(usr, "lib", "klauds-app", "klauds") {
		t.Errorf("deb = %q", got)
	}

	if got := BundledCLI("linux", filepath.Join(root, "elsewhere", "klauds-app")); got != "" {
		t.Errorf("no bundle = %q", got)
	}
}

func TestManagedDir(t *testing.T) {
	t.Parallel()

	cases := []struct{ goos, xdg, want string }{
		{darwin, "", filepath.Join("/h", "Library", "Application Support", "Klauds", "klauds")},
		{windows, "", filepath.Join("/l", "Klauds")},
		{"linux", "", filepath.Join("/h", ".local", "share", "klauds")},
		{"linux", "/x", filepath.Join("/x", "klauds")},
	}

	for _, c := range cases {
		if got := ManagedDir(c.goos, "/h", "/l", c.xdg); got != c.want {
			t.Errorf("ManagedDir(%s, %q) = %q, want %q", c.goos, c.xdg, got, c.want)
		}
	}
}
