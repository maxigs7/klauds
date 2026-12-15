// Command bundlecli builds the klauds CLI tree the app packages carry and installs on first run (internal/tray
// InstallCLI): bin/klauds (universal on macOS), README.md, LICENSE, VERSION and .bundle-id, which tells a rebuild of
// the same version apart. Run from the module: go run ./app/build/bundlecli -out DIR -goos GOOS -arch ARCH|all.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

const pkg = "github.com/maxigs7/klauds/internal/version"

func main() {
	out := flag.String("out", "", "the tree to write (replaced)")
	goos := flag.String("goos", runtime.GOOS, "target OS")
	arch := flag.String("arch", runtime.GOARCH, "target architecture; all: a macOS universal binary")

	flag.Parse()

	if *out == "" {
		log.Fatal("bundlecli: -out is required")
	}

	if err := run(*out, *goos, *arch); err != nil {
		log.Fatalf("bundlecli: %v", err)
	}
}

func run(out, goos, arch string) error {
	out, err := filepath.Abs(out) // go build runs in the module root
	if err != nil {
		return err
	}

	root, err := moduleRoot()
	if err != nil {
		return err
	}

	b, err := os.ReadFile(filepath.Join(root, "VERSION")) // #nosec G304 -- the repository's VERSION
	if err != nil {
		return err
	}

	version := strings.TrimSpace(string(b))
	commit := "none"

	if c, err := command(root, "git", "rev-parse", "--short", "HEAD").Output(); err == nil {
		commit = strings.TrimSpace(string(c))
	}

	ldflags := fmt.Sprintf("-s -w -X %s.Version=%s -X %s.Commit=%s -X %s.Date=%s",
		pkg, version, pkg, commit, pkg, time.Now().UTC().Format(time.RFC3339))

	if err := os.RemoveAll(out); err != nil {
		return err
	}

	bin := filepath.Join(out, "bin")
	// Readable by all: a deb / rpm installs the tree as root for every user.
	if err := os.MkdirAll(bin, 0o755); err != nil { // #nosec G301 -- see above
		return err
	}

	if err := build(root, out, bin, goos, arch, ldflags); err != nil {
		return err
	}

	for _, f := range []string{"README.md", "LICENSE", "VERSION"} {
		data, err := os.ReadFile(filepath.Join(root, f)) // #nosec G304 -- repository files
		if err != nil {
			return err
		}

		if err := os.WriteFile(filepath.Join(out, f), data, 0o644); err != nil { // #nosec G306 G703 -- see run
			return err
		}
	}

	id, err := treeID(out)
	if err != nil {
		return err
	}

	fmt.Printf("bundlecli: klauds %s (%s) for %s/%s in %s\n", version, id, goos, arch, out)

	return os.WriteFile(filepath.Join(out, ".bundle-id"), []byte(id+"\n"), 0o644) // #nosec G306 -- see run
}

func build(root, out, bin, goos, arch, ldflags string) error {
	exe := "klauds"
	if goos == "windows" {
		exe += ".exe"
	}

	if arch != "all" {
		return goBuild(root, goos, arch, ldflags, filepath.Join(bin, exe))
	}

	if goos != "darwin" {
		return errors.New("-arch all is macOS only")
	}

	var slices []string

	for _, a := range []string{"arm64", "amd64"} {
		s := filepath.Join(out, "klauds-"+a)
		if err := goBuild(root, goos, a, ldflags, s); err != nil {
			return err
		}

		slices = append(slices, s)
	}

	args := append([]string{"-create", "-output", filepath.Join(bin, exe)}, slices...)
	if err := command("", "lipo", args...).Run(); err != nil {
		return fmt.Errorf("lipo: %w", err)
	}

	for _, s := range slices {
		_ = os.Remove(s)
	}

	// The app's signature covers its resources; the CLI is signed on its own (release builds sign it again with
	// the Developer ID, for notarization).
	return command("", "codesign", "--force", "--sign", "-", filepath.Join(bin, exe)).Run()
}

func goBuild(root, goos, arch, ldflags, dst string) error {
	cmd := command(root, "go", "build", "-trimpath", "-ldflags", ldflags, "-o", dst, "./cmd/klauds")

	cmd.Stdout, cmd.Env = os.Stderr, append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+arch)

	return cmd.Run()
}

func command(dir, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(context.Background(), name, args...) // #nosec G204 -- build tools, our arguments
	cmd.Dir, cmd.Stderr = dir, os.Stderr

	return cmd
}

// treeID hashes every file's path and content, in path order.
func treeID(dir string) (string, error) {
	var files []string

	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			files = append(files, path)
		}

		return err
	})
	if err != nil {
		return "", err
	}

	slices.Sort(files)

	h := sha256.New()

	for _, f := range files {
		data, err := os.ReadFile(f) // #nosec G304 -- the tree just built
		if err != nil {
			return "", err
		}

		rel, _ := filepath.Rel(dir, f)
		sum := sha256.Sum256(data)
		_, _ = fmt.Fprintf(h, "%s  %s\n", hex.EncodeToString(sum[:]), filepath.ToSlash(rel))
	}

	return hex.EncodeToString(h.Sum(nil))[:16], nil
}

func moduleRoot() (string, error) {
	out, err := command("", "go", "env", "GOMOD").Output()
	if err != nil {
		return "", err
	}

	mod := strings.TrimSpace(string(out))
	if mod == "" || mod == os.DevNull {
		return "", errors.New("not inside the klauds module")
	}

	return filepath.Dir(mod), nil
}
