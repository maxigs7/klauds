// Package selfupdate is `klauds update`: it compares this build with the latest GitHub release (and, on macOS,
// Klauds.app with it) and, when either is older, runs that release's installer (klauds-install.sh, or install.ps1
// on Windows) after checking it against the release's SHA256SUMS. Only a release install updates itself.
package selfupdate

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Options wire a run to the process (or to fixtures in tests).
type Options struct {
	Self    string // the running klauds, symlinks resolved
	Managed string // the release install folder (its bin/ holds klauds)
	Repo    string // owner/name
	APIBase string // https://api.github.com
	BaseURL string // the release's download folder; "" means github.com/<repo>/releases/download/v<latest>
	Current string // this build's version
	App     string // KLAUDS_APP: the Klauds.app (KlaudsBar) to update, "" to look in the usual places
	// Desktop is KLAUDS_DESKTOP: the Wails app to update (its .app or .exe), "" to look where its packages install
	// it (macOS, Windows; a deb / rpm is its package manager's).
	Desktop  string
	UserHome string
	GOOS     string
	Check    bool // only report
	Client   *http.Client
	Out, Err io.Writer
	Environ  []string
	// Run runs the installer script with env and returns its exit code.
	Run func(ctx context.Context, script string, env []string) (int, error)
}

// Update reports what is out of date and, unless Check, installs the latest release. It returns the exit code.
func Update(ctx context.Context, o Options) (int, error) {
	if err := checkManaged(o); err != nil {
		return 1, err
	}

	latest, err := latestVersion(ctx, o)
	if err != nil {
		return 1, fmt.Errorf("could not read the latest release of %s", o.Repo)
	}

	app, appVersion := findApp(o)
	desktop, desktopVersion := findDesktop(o)
	cliOld := Older(o.Current, latest)
	appOld := app != "" && Older(appVersion, latest)
	desktopOld := desktop != "" && Older(desktopVersion, latest)

	if cliOld {
		_, _ = fmt.Fprintf(o.Out, "klauds %s -> %s\n", o.Current, latest)
	} else {
		_, _ = fmt.Fprintf(o.Out, "klauds %s is up to date\n", o.Current)
	}

	appOld = reportApp(o, "Klauds.app", app, appVersion, latest, appOld, "Klauds.dmg")
	desktopOld = reportApp(o, "Klauds app", desktop, desktopVersion, latest, desktopOld, "the release")

	if o.Check || (!cliOld && !appOld && !desktopOld) {
		return 0, nil
	}

	if !appOld {
		app = ""
	}

	if !desktopOld {
		desktop = ""
	}

	return install(ctx, o, latest, app, desktop)
}

// reportApp prints an app's state and reports whether the installer may replace it (its folder is writable).
func reportApp(o Options, label, path, version, latest string, old bool, source string) bool {
	switch {
	case old:
		_, _ = fmt.Fprintf(o.Out, "%s %s -> %s\n", label, version, latest)
	case path != "":
		_, _ = fmt.Fprintf(o.Out, "%s %s is up to date\n", label, version)
	}

	if old && !writable(filepath.Dir(path)) {
		_, _ = fmt.Fprintf(o.Err, "note: %s is not writable: update %s from %s by hand\n", filepath.Dir(path), path, source)

		return false
	}

	return old
}

// DesktopID is the Wails app's bundle identifier (app/build/config.yml).
const DesktopID = "dev.klauds.app"

var bundleID = regexp.MustCompile(`<key>CFBundleIdentifier</key>\s*<string>([^<]*)</string>`)

// findDesktop is the Wails app updated with the CLI: KLAUDS_DESKTOP, else on macOS a bundle with DesktopID in
// ~/Applications or /Applications, on Windows the per-user install. Its version is the one of the klauds it carries
// ("0" when unreadable).
func findDesktop(o Options) (path, version string) {
	path = o.Desktop
	if path == "" {
		path = defaultDesktop(o)
	}

	if path == "" {
		return "", ""
	}

	if _, err := os.Stat(path); err != nil {
		return "", ""
	}

	tree := filepath.Join(filepath.Dir(path), "klauds")
	if o.GOOS == "darwin" {
		tree = filepath.Join(path, "Contents", "Resources", "klauds")
	}

	b, err := os.ReadFile(filepath.Join(tree, "VERSION")) // #nosec G304 -- the app's own CLI tree
	if v := strings.TrimSpace(string(b)); err == nil && v != "" {
		return path, v
	}

	return path, "0"
}

func defaultDesktop(o Options) string {
	switch o.GOOS {
	case "darwin":
		for _, dir := range []string{filepath.Join(o.UserHome, "Applications"), "/Applications"} {
			apps, _ := filepath.Glob(filepath.Join(dir, "*.app"))
			for _, a := range apps {
				b, _ := os.ReadFile(filepath.Join(a, "Contents", "Info.plist")) // #nosec G304 -- an app's Info.plist
				if m := bundleID.FindSubmatch(b); m != nil && string(m[1]) == DesktopID {
					return a
				}
			}
		}
	case "windows":
		// Managed is %LOCALAPPDATA%\Klauds; the per-user NSIS install is %LOCALAPPDATA%\Programs\Klauds.
		return filepath.Join(filepath.Dir(o.Managed), "Programs", "Klauds", "klauds-app.exe")
	}

	return ""
}

// checkManaged refuses a klauds that does not run from the release install (a git checkout updates itself).
func checkManaged(o Options) error {
	root := filepath.Dir(filepath.Dir(o.Self))
	if samePath(canon(root), canon(o.Managed), o.GOOS) {
		return nil
	}

	return fmt.Errorf("this klauds runs from %s, not from a release install: update it there (e.g. git pull)", root)
}

func canon(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}

	return filepath.Clean(p)
}

func samePath(a, b, goos string) bool {
	if goos == "windows" {
		return strings.EqualFold(a, b)
	}

	return a == b
}

// Latest is the version of o.Repo's latest release, without the "v" (pre-releases are not "latest").
func Latest(ctx context.Context, o Options) (string, error) { return latestVersion(ctx, o) }

func latestVersion(ctx context.Context, o Options) (string, error) {
	b, err := get(ctx, o.Client, strings.TrimSuffix(o.APIBase, "/")+"/repos/"+o.Repo+"/releases/latest")
	if err != nil {
		return "", err
	}

	var rel struct {
		Tag string `json:"tag_name"`
	}

	if err := json.Unmarshal(b, &rel); err != nil || rel.Tag == "" {
		return "", errors.New("no tag_name")
	}

	return strings.TrimPrefix(rel.Tag, "v"), nil
}

var digits = regexp.MustCompile(`\d+`)

// Older compares versions by their numbers ("0.10.2" -> 0, 10, 2), as the app does. A pre-release
// ("1.0.0-alpha.1") is older than its release, and its own numbers only order pre-releases of the same
// version; build metadata ("+abc") is ignored.
func Older(a, b string) bool {
	coreA, preA, isPreA := splitVersion(a)
	coreB, preB, isPreB := splitVersion(b)

	if c := slices.Compare(coreA, coreB); c != 0 {
		return c < 0
	}

	if isPreA != isPreB {
		return isPreA
	}

	return slices.Compare(preA, preB) < 0
}

func splitVersion(s string) (core, pre []int, isPre bool) {
	s, _, _ = strings.Cut(s, "+")
	c, p, isPre := strings.Cut(s, "-")

	return numbers(c), numbers(p), isPre
}

func numbers(s string) []int {
	var out []int

	for _, d := range digits.FindAllString(s, -1) {
		n, _ := strconv.Atoi(d)
		out = append(out, n)
	}

	return out
}

var shortVersion = regexp.MustCompile(`<key>CFBundleShortVersionString</key>\s*<string>([^<]*)</string>`)

// findApp is the menu bar app updated with the CLI (macOS only): KLAUDS_APP, else the first Klauds.app in
// ~/Applications or /Applications; its version is "0" when unreadable.
func findApp(o Options) (path, version string) {
	if o.GOOS != "darwin" {
		return "", ""
	}

	candidates := []string{o.App}
	if o.App == "" {
		candidates = []string{filepath.Join(o.UserHome, "Applications", "Klauds.app"), "/Applications/Klauds.app"}
	}

	for _, c := range candidates {
		if st, err := os.Stat(c); err != nil || !st.IsDir() {
			continue
		}

		b, _ := os.ReadFile(filepath.Join(c, "Contents", "Info.plist")) // #nosec G304 -- the app's own Info.plist
		if m := shortVersion.FindSubmatch(b); m != nil {
			return c, string(m[1])
		}

		return c, "0"
	}

	return "", ""
}

// writable probes dir by creating a file in it.
func writable(dir string) bool {
	f, err := os.CreateTemp(dir, ".klauds-write-test-*")
	if err != nil {
		return false
	}

	_ = f.Close()
	_ = os.Remove(f.Name())

	return true
}

// install fetches the release's installer, checks it and runs it for the install folder (and the app).
func install(ctx context.Context, o Options, latest, app, desktop string) (int, error) {
	base := o.BaseURL
	if base == "" {
		base = "https://github.com/" + o.Repo + "/releases/download/v" + latest
	}

	name := "klauds-install.sh"
	if o.GOOS == "windows" {
		name = "install.ps1"
	}

	sums, err := get(ctx, o.Client, base+"/SHA256SUMS")
	if err != nil {
		return 1, fmt.Errorf("could not download %s/SHA256SUMS: %w", base, err)
	}

	script, err := get(ctx, o.Client, base+"/"+name)
	if err != nil {
		return 1, fmt.Errorf("could not download %s/%s: %w", base, name, err)
	}

	if err := verify(sums, name, script); err != nil {
		return 1, err
	}

	dir, err := os.MkdirTemp("", "klauds-update-")
	if err != nil {
		return 1, err
	}
	defer func() { _ = os.RemoveAll(dir) }()

	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, script, 0o600); err != nil {
		return 1, err
	}

	env := slices.DeleteFunc(slices.Clone(o.Environ), func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")

		return slices.Contains([]string{"KLAUDS_APP", "KLAUDS_DESKTOP", "KLAUDS_VERSION", "KLAUDS_NO_SETUP", "KLAUDS_INSTALL_DIR"}, k)
	})
	env = append(env, "KLAUDS_VERSION=v"+latest, "KLAUDS_NO_SETUP=1", "KLAUDS_INSTALL_DIR="+o.Managed)

	if app != "" {
		env = append(env, "KLAUDS_APP="+app)
	}

	if desktop != "" {
		env = append(env, "KLAUDS_DESKTOP="+desktop)
	}

	return o.Run(ctx, path, env)
}

// verify checks data against its line in a SHA256SUMS file ("<hex>  <name>" or "<hex> *<name>").
func verify(sums []byte, name string, data []byte) error {
	var want string

	for line := range strings.Lines(string(sums)) {
		if f := strings.Fields(line); len(f) == 2 && (f[1] == name || f[1] == "*"+name) {
			want = strings.ToLower(f[0])
		}
	}

	sum := sha256.Sum256(data)
	if got := hex.EncodeToString(sum[:]); want == "" || got != want {
		return fmt.Errorf("checksum mismatch for %s (expected %s, got %s)", name, orNone(want), got)
	}

	return nil
}

func orNone(s string) string {
	if s == "" {
		return "none"
	}

	return s
}

// get reads an http(s) or file:// URL (file:// is for testing a local build of the release).
func get(ctx context.Context, client *http.Client, raw string) ([]byte, error) {
	if strings.HasPrefix(raw, "file://") {
		u, err := url.Parse(raw)
		if err != nil {
			return nil, err
		}

		p := u.Path
		if len(p) >= 3 && p[0] == '/' && p[2] == ':' { // file:///C:/dist
			p = p[1:]
		}

		return os.ReadFile(filepath.FromSlash(p)) // #nosec G304 -- a release folder the user named
	}

	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}

	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "klauds")

	resp, err := client.Do(req) // #nosec G107 -- GitHub or the release folder the user named
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s: %s", raw, resp.Status)
	}

	var buf bytes.Buffer
	if _, err := io.Copy(&buf, io.LimitReader(resp.Body, 64<<20)); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}
