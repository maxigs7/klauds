//go:build integration

package main

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// release builds a local copy of a release for this OS: the archive GoReleaser would make (a klauds built at
// version), both installers from scripts/ and SHA256SUMS. It returns the folder.
func release(t *testing.T, version string) string {
	t.Helper()

	dist, work := t.TempDir(), t.TempDir()
	exe := filepath.Join(work, exeName("klauds"))

	build := exec.CommandContext(t.Context(), "go", "build", "-ldflags", "-X github.com/maxigs7/klauds/internal/version.Version="+version, "-o", exe, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	files := map[string]string{exeName("klauds"): exe, "VERSION": "", "README.md": "", "LICENSE": ""}

	if err := os.WriteFile(filepath.Join(work, "VERSION"), []byte(version+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	files["VERSION"] = filepath.Join(work, "VERSION")
	files["README.md"] = filepath.Join("..", "..", "README.md")
	files["LICENSE"] = filepath.Join("..", "..", "LICENSE")

	arch := runtime.GOARCH
	if runtime.GOOS == "darwin" {
		arch = "all"
	}

	name := fmt.Sprintf("klauds_%s_%s", runtime.GOOS, arch)
	if runtime.GOOS == "windows" {
		writeZip(t, filepath.Join(dist, name+".zip"), files)
	} else {
		writeTarGz(t, filepath.Join(dist, name+".tar.gz"), files)
	}

	for _, s := range []string{"klauds-install.sh", "install.ps1"} {
		copyFile(t, filepath.Join("..", "..", "scripts", s), filepath.Join(dist, s))
	}

	var sums strings.Builder

	entries, _ := os.ReadDir(dist)
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(dist, e.Name())) // #nosec G304 -- test
		if err != nil {
			t.Fatal(err)
		}

		sum := sha256.Sum256(b)
		fmt.Fprintf(&sums, "%s  %s\n", hex.EncodeToString(sum[:]), e.Name())
	}

	if err := os.WriteFile(filepath.Join(dist, "SHA256SUMS"), []byte(sums.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	return dist
}

func writeTarGz(t *testing.T, path string, files map[string]string) {
	t.Helper()

	f, err := os.Create(path) // #nosec G304 -- test
	if err != nil {
		t.Fatal(err)
	}

	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)

	for name, src := range files {
		b, err := os.ReadFile(src) // #nosec G304 -- test
		if err != nil {
			t.Fatal(err)
		}

		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(b))}); err != nil {
			t.Fatal(err)
		}

		if _, err := tw.Write(b); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []io.Closer{tw, gz, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()

	f, err := os.Create(path) // #nosec G304 -- test
	if err != nil {
		t.Fatal(err)
	}

	zw := zip.NewWriter(f)

	for name, src := range files {
		b, err := os.ReadFile(src) // #nosec G304 -- test
		if err != nil {
			t.Fatal(err)
		}

		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}

		if _, err := w.Write(b); err != nil {
			t.Fatal(err)
		}
	}

	for _, c := range []io.Closer{zw, f} {
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
}

// fileURL is a file:// URL both installers and `klauds update` read.
func fileURL(dir string) string {
	if runtime.GOOS == "windows" {
		return "file:///" + filepath.ToSlash(dir)
	}

	return "file://" + dir
}

func runCmd(t *testing.T, env []string, name string, args ...string) string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), name, args...) // #nosec G204 -- test
	cmd.Env = env

	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %v: %v\n%s", name, args, err, out)
	}

	return string(out)
}

// TestInstallIntegration installs a local release with this OS's installer, installs it again over itself, then
// has the installed klauds update itself from a fake GitHub API: `klauds update` downloads the installer, checks it
// and runs it (on Windows while klauds.exe runs, so the installer renames it aside).
func TestInstallIntegration(t *testing.T) {
	t.Parallel()

	dist := release(t, "9.9.9")

	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	dest := filepath.Join(home, "Klauds")
	// os/exec keeps the last value of a repeated variable, so these override the test's own environment.
	env := append(slicesWithout(os.Environ(), "KLAUDS_"),
		"KLAUDS_BASE_URL="+fileURL(dist), "KLAUDS_INSTALL_DIR="+dest, "KLAUDS_NO_SETUP=1", "KLAUDS_NO_PATH=1")

	var installer []string

	if runtime.GOOS == "windows" {
		env = append(env, "LOCALAPPDATA="+home, "USERPROFILE="+home, "KLAUDS_FORCE=1")
		installer = []string{"powershell.exe", "-NoProfile", "-ExecutionPolicy", "Bypass", "-File", filepath.Join(dist, "install.ps1")}
		// A claude.exe shim made by `klauds integrate shim` is relinked to the new router.
		if err := os.MkdirAll(filepath.Join(home, "Klauds", "shims"), 0o750); err != nil {
			t.Fatal(err)
		}

		copyFile(t, filepath.Join(dist, "SHA256SUMS"), filepath.Join(home, "Klauds", "shims", "claude.exe"))
	} else {
		env = append(env, "HOME="+home, "XDG_DATA_HOME=", "PATH=/usr/bin:/bin:/usr/sbin:/sbin")
		installer = []string{"/bin/bash", filepath.Join(dist, "klauds-install.sh")}
	}

	klauds := filepath.Join(dest, "bin", exeName("klauds"))
	route := filepath.Join(dest, "bin", exeName("klauds-route"))

	for range 2 {
		out := runCmd(t, env, installer[0], installer[1:]...)
		if !strings.Contains(out, "installed klauds 9.9.9 in "+dest) {
			t.Fatalf("installer output:\n%s", out)
		}
	}

	checkInstalled(t, home, klauds, route)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/maxigs7/klauds/releases/latest" {
			http.NotFound(w, r)

			return
		}

		_, _ = w.Write([]byte(`{"tag_name": "v9.9.10"}`))
	}))
	defer api.Close()

	// KLAUDS_APP names no app, so a Klauds.app in /Applications is left alone.
	upd := append(slicesWithout(env, "KLAUDS_NO_SETUP="), "KLAUDS_API_URL="+api.URL, "KLAUDS_APP="+filepath.Join(home, "no-app"))

	check := runCmd(t, upd, klauds, "update", "--check")
	if check != "klauds 9.9.9 -> 9.9.10\n" {
		t.Errorf("update --check: %q", check)
	}

	out := runCmd(t, upd, klauds, "update")
	if !strings.Contains(out, "klauds 9.9.9 -> 9.9.10\n") || !strings.Contains(out, "installed klauds 9.9.9 in "+dest) {
		t.Errorf("update output:\n%s", out)
	}

	checkInstalled(t, home, klauds, route)
}

func checkInstalled(t *testing.T, home, klauds, route string) {
	t.Helper()

	k, err := os.Stat(klauds)
	if err != nil {
		t.Fatal(err)
	}

	r, err := os.Stat(route)
	if err != nil || !os.SameFile(k, r) {
		t.Errorf("klauds-route is not klauds: %v", err)
	}

	if runtime.GOOS == "windows" {
		if s, err := os.Stat(filepath.Join(home, "Klauds", "shims", "claude.exe")); err != nil || !os.SameFile(k, s) {
			t.Errorf("the claude.exe shim was not relinked: %v", err)
		}

		return
	}

	for _, n := range []string{"klauds", "klauds-route"} {
		l, err := os.Stat(filepath.Join(home, ".local", "bin", n))
		if err != nil || !os.SameFile(k, l) {
			t.Errorf("~/.local/bin/%s does not run the installed klauds: %v", n, err)
		}
	}
}

func slicesWithout(env []string, prefix string) []string {
	var out []string

	for _, kv := range env {
		if !strings.HasPrefix(kv, prefix) {
			out = append(out, kv)
		}
	}

	return out
}
