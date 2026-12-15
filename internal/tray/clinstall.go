package tray

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxigs7/klauds/internal/selfupdate"
)

// CLI install states: the klauds the app carries against the one installed.
const (
	CLIReady    = "ready"    // installed and current, or not the app's to manage
	CLIMissing  = "missing"  // no klauds where the installers put it
	CLIOutdated = "outdated" // the installed copy is older than the app's
)

// ManagedDir is the folder the installers own (the CLI tree, as the release archive lays it out):
// ~/Library/Application Support/Klauds/klauds, %LOCALAPPDATA%\Klauds, $XDG_DATA_HOME/klauds.
func ManagedDir(goos, home, localAppData, xdgData string) string {
	switch goos {
	case darwin:
		return filepath.Join(home, "Library", "Application Support", "Klauds", "klauds")
	case windows:
		return filepath.Dir(BinDir(goos, home, localAppData))
	default:
		if xdgData == "" {
			xdgData = filepath.Join(home, ".local", "share")
		}

		return filepath.Join(xdgData, "klauds")
	}
}

// BundledCLI is the CLI tree packaged with the app at exe, "" when this build carries none: Contents/Resources/klauds
// in a macOS bundle, klauds next to the exe on Windows, ../lib/klauds-app/klauds for deb / rpm.
func BundledCLI(goos, exe string) string {
	dir := filepath.Dir(exe)

	candidates := []string{filepath.Join(dir, "klauds"), filepath.Join(dir, "..", "lib", "klauds-app", "klauds")}
	if goos == darwin {
		candidates = []string{filepath.Join(dir, "..", "Resources", "klauds")}
	}

	for _, c := range candidates {
		if st, err := os.Stat(CLI(goos, filepath.Join(c, "bin"))); err == nil && st.Mode().IsRegular() {
			return filepath.Clean(c)
		}
	}

	return ""
}

// CLIState compares the bundled tree with the installed CLI (cli, which the installers link to managed). A klauds
// that resolves outside managed (a git checkout, a package manager's) is the user's and always ready, and so is one
// newer than the app's: `klauds update` may have installed a later release.
func CLIState(bundled, managed, cli string) string {
	if bundled == "" {
		return CLIReady
	}

	if _, err := os.Stat(cli); err != nil {
		return CLIMissing
	}

	if !inside(cli, managed) {
		return CLIReady
	}

	mine, theirs := readTrim(bundled, "VERSION"), readTrim(managed, "VERSION")

	switch {
	case selfupdate.Older(mine, theirs):
		return CLIReady
	case selfupdate.Older(theirs, mine):
		return CLIOutdated
	}

	a, b := readTrim(bundled, ".bundle-id"), readTrim(managed, ".bundle-id")
	if a != "" && b != "" && a != b {
		return CLIOutdated
	}

	return CLIReady
}

// InstallCLI copies the bundled tree into managed, file by file (a running klauds.exe is renamed aside, not
// overwritten), then links it as the installers do: klauds and klauds-route in linkDir (macOS / Linux), or the
// klauds-route.exe hard link and the claude.exe shim if there is one (Windows).
func InstallCLI(goos, bundled, managed, linkDir string) error {
	if bundled == "" {
		return errors.New("this build carries no klauds")
	}

	err := filepath.WalkDir(bundled, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		rel, err := filepath.Rel(bundled, path)
		if err != nil {
			return err
		}

		dst := filepath.Join(managed, rel)

		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}

			return replaceLink(target, dst)
		}

		return replaceFile(path, dst)
	})
	if err != nil {
		return err
	}

	return linkCLI(goos, filepath.Join(managed, "bin"), linkDir)
}

// linkCLI makes the router and the links the installers make, next to managed's bin/klauds.
func linkCLI(goos, bin, linkDir string) error {
	if goos == windows {
		route := filepath.Join(bin, "klauds-route.exe")
		if err := replaceHardlink(filepath.Join(bin, "klauds.exe"), route); err != nil {
			return err
		}

		shim := filepath.Join(filepath.Dir(bin), "shims", "claude.exe")
		if _, err := os.Stat(shim); err == nil {
			return replaceHardlink(route, shim)
		}

		return nil
	}

	if err := replaceLink("klauds", filepath.Join(bin, "klauds-route")); err != nil {
		return err
	}

	for _, name := range []string{"klauds", "klauds-route"} {
		if err := replaceLink(filepath.Join(bin, name), filepath.Join(linkDir, name)); err != nil {
			return err
		}
	}

	return nil
}

// replaceFile puts a copy of src at dst: written next to it, the old file renamed aside, the new one moved in.
func replaceFile(src, dst string) error {
	in, err := os.Open(src) // #nosec G304 -- a file of the app's own bundle
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	st, err := in.Stat()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	tmp := dst + ".new"

	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, st.Mode().Perm()) // #nosec G304 -- next to dst
	if err != nil {
		return err
	}

	_, err = io.Copy(out, in)
	if cerr := out.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = swap(tmp, dst)
	}

	if err != nil {
		_ = os.Remove(tmp)
	}

	return err
}

func replaceLink(target, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	tmp := dst + ".new"
	_ = os.Remove(tmp)

	if err := os.Symlink(target, tmp); err != nil {
		return err
	}

	return swap(tmp, dst)
}

// replaceHardlink links dst to src, or copies it where a hard link cannot be made (another volume).
func replaceHardlink(src, dst string) error {
	tmp := dst + ".new"
	_ = os.Remove(tmp)

	if err := os.Link(src, tmp); err != nil {
		return replaceFile(src, dst)
	}

	return swap(tmp, dst)
}

// swap moves tmp to dst; an existing dst is renamed to dst.old first, as Windows will not replace a running exe.
// The .old copy is removed when it can be (on Windows, the next install removes it).
func swap(tmp, dst string) error {
	old := dst + ".old"
	_ = os.Remove(old)

	if _, err := os.Lstat(dst); err == nil {
		if err := os.Rename(dst, old); err != nil {
			return err
		}
	}

	if err := os.Rename(tmp, dst); err != nil {
		_ = os.Rename(old, dst)

		return err
	}

	_ = os.Remove(old)

	return nil
}

func inside(path, dir string) bool {
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}

	d, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return false
	}

	rel, err := filepath.Rel(d, p)

	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func readTrim(dir, name string) string {
	b, err := os.ReadFile(filepath.Join(dir, name)) // #nosec G304 -- the CLI tree's own files
	if err != nil {
		return ""
	}

	return strings.TrimSpace(string(b))
}
