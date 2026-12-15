package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestOlder(t *testing.T) {
	t.Parallel()

	cases := []struct {
		a, b string
		want bool
	}{
		{"0.2.1", "0.3.0", true},
		{"0.10.0", "0.9.9", false},
		{"0.3.0", "0.3.0", false},
		{"0.3", "0.3.0", true},
		{"dev", "0.3.0", true},
		{"0", "0.1", true},
		{"0.3.0-snapshot+abc", "0.3.0", true},
		{"0.3.1-snapshot+abc", "0.3.0", false},
		{"1.0.0-alpha.1", "1.0.0", true},
		{"1.0.0", "1.0.0-alpha.1", false},
		{"1.0.0-alpha.1", "1.0.0-alpha.2", true},
		{"1.0.0-alpha.2", "1.0.0-alpha.1", false},
		{"1.0.0-alpha.1", "1.0.0-alpha.1", false},
		{"0.2.2", "1.0.0-alpha.1", true},
		{"1.0.0-alpha.1", "0.2.2", false},
		{"1.0.0+abc", "1.0.0", false},
	}

	for _, c := range cases {
		if got := Older(c.a, c.b); got != c.want {
			t.Errorf("Older(%q, %q) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

type release struct {
	tag, script string
	sums        string // "" means the right checksum
	apiStatus   int
}

func (r release) serve(t *testing.T) *httptest.Server {
	t.Helper()

	sum := sha256.Sum256([]byte(r.script))
	sums := r.sums

	if sums == "" {
		sums = hex.EncodeToString(sum[:]) + "  klauds-install.sh\n" + hex.EncodeToString(sum[:]) + "  install.ps1\n"
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/repos/o/r/releases/latest", func(w http.ResponseWriter, _ *http.Request) {
		if r.apiStatus != 0 {
			w.WriteHeader(r.apiStatus)

			return
		}

		_, _ = w.Write([]byte(`{"tag_name": "` + r.tag + `"}`))
	})
	mux.HandleFunc("/dl/SHA256SUMS", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(sums)) })
	mux.HandleFunc("/dl/klauds-install.sh", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(r.script)) })
	mux.HandleFunc("/dl/install.ps1", func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(r.script)) })

	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	return srv
}

type run struct {
	opts           Options
	out, err       bytes.Buffer
	ranScript      string
	ranEnv         []string
	installerCalls int
}

func newRun(t *testing.T, srv *httptest.Server, current string) *run {
	t.Helper()

	home := t.TempDir()
	managed := filepath.Join(home, "managed")

	if err := os.MkdirAll(filepath.Join(managed, "bin"), 0o750); err != nil {
		t.Fatal(err)
	}

	r := &run{}
	r.opts = Options{
		Self: filepath.Join(managed, "bin", "klauds"), Managed: managed, Repo: "o/r",
		APIBase: srv.URL, BaseURL: srv.URL + "/dl", Current: current, UserHome: home, GOOS: "linux",
		Client: srv.Client(), Out: &r.out, Err: &r.err, Environ: []string{"PATH=/bin", "KLAUDS_APP=stale"},
		Run: func(_ context.Context, script string, env []string) (int, error) {
			b, err := os.ReadFile(script) // #nosec G304 -- test
			if err != nil {
				t.Fatal(err)
			}

			r.ranScript, r.ranEnv = string(b), env
			r.installerCalls++

			return 3, nil
		},
	}

	return r
}

func TestUpdateRunsTheCheckedInstaller(t *testing.T) {
	t.Parallel()

	srv := release{tag: "v0.3.0", script: "echo install\n"}.serve(t)
	r := newRun(t, srv, "0.2.1")

	code, err := Update(t.Context(), r.opts)
	if err != nil || code != 3 {
		t.Fatalf("code %d, err %v", code, err)
	}

	if r.out.String() != "klauds 0.2.1 -> 0.3.0\n" || r.ranScript != "echo install\n" {
		t.Errorf("out %q, script %q", r.out.String(), r.ranScript)
	}

	want := []string{"PATH=/bin", "KLAUDS_VERSION=v0.3.0", "KLAUDS_NO_SETUP=1", "KLAUDS_INSTALL_DIR=" + r.opts.Managed}
	if !slices.Equal(r.ranEnv, want) {
		t.Errorf("env %q, want %q", r.ranEnv, want)
	}
}

func TestUpdateUpToDateAndCheck(t *testing.T) {
	t.Parallel()

	srv := release{tag: "v0.3.0", script: "x"}.serve(t)

	for _, c := range []struct {
		current string
		check   bool
		out     string
	}{
		{"0.3.0", false, "klauds 0.3.0 is up to date\n"},
		{"0.2.1", true, "klauds 0.2.1 -> 0.3.0\n"},
	} {
		r := newRun(t, srv, c.current)
		r.opts.Check = c.check

		code, err := Update(t.Context(), r.opts)
		if err != nil || code != 0 || r.out.String() != c.out || r.installerCalls != 0 {
			t.Errorf("%+v: code %d, err %v, out %q, installer ran %d times", c, code, err, r.out.String(), r.installerCalls)
		}
	}
}

func TestUpdateRefusals(t *testing.T) {
	t.Parallel()

	good := release{tag: "v0.3.0", script: "x"}.serve(t)

	notManaged := newRun(t, good, "0.2.1")
	notManaged.opts.Self = filepath.Join(t.TempDir(), "checkout", "build", "klauds")

	noAPI := newRun(t, release{apiStatus: http.StatusForbidden}.serve(t), "0.2.1")

	tampered := newRun(t, release{tag: "v0.3.0", script: "x", sums: strings.Repeat("0", 64) + "  klauds-install.sh\n"}.serve(t), "0.2.1")

	cases := map[string]struct {
		r    *run
		want string
	}{
		"not managed": {notManaged, "not from a release install"},
		"no release":  {noAPI, "could not read the latest release of o/r"},
		"bad sum":     {tampered, "checksum mismatch for klauds-install.sh (expected 0000"},
	}

	for name, c := range cases {
		code, err := Update(t.Context(), c.r.opts)
		if err == nil || code != 1 || !strings.Contains(err.Error(), c.want) || c.r.installerCalls != 0 {
			t.Errorf("%s: code %d, err %v, installer ran %d times", name, code, err, c.r.installerCalls)
		}
	}
}

func writeApp(t *testing.T, dir, version string) string {
	t.Helper()

	app := filepath.Join(dir, "Klauds.app")
	if err := os.MkdirAll(filepath.Join(app, "Contents"), 0o750); err != nil {
		t.Fatal(err)
	}

	plist := "<dict>\n  <key>CFBundleShortVersionString</key><string>" + version + "</string>\n</dict>\n"
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatal(err)
	}

	return app
}

// TestUpdateApp: on macOS the app found in ~/Applications is updated with the CLI, even when the CLI is current.
func TestUpdateApp(t *testing.T) {
	t.Parallel()

	srv := release{tag: "v0.3.0", script: "x"}.serve(t)
	r := newRun(t, srv, "0.3.0")
	r.opts.GOOS = "darwin"
	app := writeApp(t, filepath.Join(r.opts.UserHome, "Applications"), "0.2.1")

	code, err := Update(t.Context(), r.opts)
	if err != nil || code != 3 {
		t.Fatalf("code %d, err %v", code, err)
	}

	if want := "klauds 0.3.0 is up to date\nKlauds app 0.2.1 -> 0.3.0\n"; r.out.String() != want {
		t.Errorf("out %q, want %q", r.out.String(), want)
	}

	if !slices.Contains(r.ranEnv, "KLAUDS_APP="+app) || slices.Contains(r.ranEnv, "KLAUDS_APP=stale") {
		t.Errorf("env %q", r.ranEnv)
	}
}

func TestUpdateAppNotWritable(t *testing.T) {
	t.Parallel()

	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("needs Unix permissions as a normal user")
	}

	srv := release{tag: "v0.3.0", script: "x"}.serve(t)
	r := newRun(t, srv, "0.3.0")
	r.opts.GOOS = "darwin"
	dir := filepath.Join(r.opts.UserHome, "ro")
	r.opts.App = writeApp(t, dir, "0.2.1")

	if err := os.Chmod(dir, 0o500); err != nil { // #nosec G302 -- test
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) }) // #nosec G302 -- test

	code, err := Update(t.Context(), r.opts)
	if err != nil || code != 0 || r.installerCalls != 0 || !strings.Contains(r.err.String(), "is not writable: update") {
		t.Errorf("code %d, err %v, stderr %q, installer ran %d times", code, err, r.err.String(), r.installerCalls)
	}
}

func TestFileURL(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	u := "file://" + filepath.ToSlash(dir) + "/SHA256SUMS"
	if runtime.GOOS == "windows" {
		u = "file:///" + filepath.ToSlash(dir) + "/SHA256SUMS"
	}

	b, err := get(t.Context(), nil, u)
	if err != nil || string(b) != "x" {
		t.Errorf("get(%s) = %q, %v", u, b, err)
	}
}

func TestLatest(t *testing.T) {
	t.Parallel()

	srv := release{tag: "v1.2.3"}.serve(t)
	o := Options{Repo: "o/r", APIBase: srv.URL, Client: srv.Client()}

	if got, err := Latest(t.Context(), o); err != nil || got != "1.2.3" {
		t.Errorf("Latest = %q, %v; want 1.2.3", got, err)
	}

	srv = release{apiStatus: http.StatusNotFound}.serve(t)
	o = Options{Repo: "o/r", APIBase: srv.URL, Client: srv.Client()}

	if _, err := Latest(t.Context(), o); err == nil {
		t.Error("Latest without a release should fail")
	}
}

// writeAlpha is the app as the 1.0.0 alphas install it: under another name, its version in the CLI it carries.
func writeAlpha(t *testing.T, dir, version string) string {
	t.Helper()

	app := filepath.Join(dir, "Klauds (new).app")
	tree := filepath.Join(app, "Contents", "Resources", "klauds")

	if err := os.MkdirAll(tree, 0o750); err != nil {
		t.Fatal(err)
	}

	plist := "<dict>\n  <key>CFBundleIdentifier</key>\n  <string>" + AppID + "</string>\n</dict>\n"
	if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(tree, "VERSION"), []byte(version+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	return app
}

// TestUpdateAlphaApp: an alpha's "Klauds (new).app" is an app to update; a Klauds.app comes first.
func TestUpdateAlphaApp(t *testing.T) {
	t.Parallel()

	srv := release{tag: "v0.3.0", script: "x"}.serve(t)
	r := newRun(t, srv, "0.3.0")
	r.opts.GOOS = "darwin"
	apps := filepath.Join(r.opts.UserHome, "Applications")
	alpha := writeAlpha(t, apps, "0.2.1")

	if got := defaultApps(r.opts); !slices.Contains(got, alpha) {
		t.Errorf("defaultApps = %q, want %q in it", got, alpha)
	}

	r.opts.App = alpha

	code, err := Update(t.Context(), r.opts)
	if err != nil || code != 3 || !slices.Contains(r.ranEnv, "KLAUDS_APP="+alpha) {
		t.Fatalf("code %d, err %v, env %q", code, err, r.ranEnv)
	}

	if want := "klauds 0.3.0 is up to date\nKlauds app 0.2.1 -> 0.3.0\n"; r.out.String() != want {
		t.Errorf("out %q, want %q", r.out.String(), want)
	}

	r.opts.App = ""
	app := writeApp(t, apps, "0.2.2")

	if got, version := findApp(r.opts); got != app || version != "0.2.2" {
		t.Errorf("findApp with both = %q %q, want %q 0.2.2", got, version, app)
	}

	current := newRun(t, srv, "0.3.0")
	current.opts.GOOS = "darwin"
	current.opts.App = writeAlpha(t, t.TempDir(), "0.3.0")

	if code, err := Update(t.Context(), current.opts); err != nil || code != 0 || current.installerCalls != 0 {
		t.Errorf("current app: code %d, err %v, installer ran %d times", code, err, current.installerCalls)
	}
}

func TestUpdateWindowsApp(t *testing.T) {
	t.Parallel()

	srv := release{tag: "v0.3.0", script: "x"}.serve(t)
	r := newRun(t, srv, "0.3.0")
	r.opts.GOOS = "windows"

	if path, _ := findApp(r.opts); path != "" {
		t.Errorf("findApp without an install = %q", path)
	}

	dir := filepath.Join(r.opts.UserHome, "Programs", "Klauds")
	if err := os.MkdirAll(filepath.Join(dir, "klauds"), 0o750); err != nil {
		t.Fatal(err)
	}

	exe := filepath.Join(dir, "klauds-app.exe")
	for path, body := range map[string]string{exe: "x", filepath.Join(dir, "klauds", "VERSION"): "0.2.1\n"} {
		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	code, err := Update(t.Context(), r.opts)
	if err != nil || code != 3 || !slices.Contains(r.ranEnv, "KLAUDS_APP="+exe) {
		t.Errorf("code %d, err %v, env %q", code, err, r.ranEnv)
	}
}
