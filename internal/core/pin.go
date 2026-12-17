package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/pathutil"
)

// Pinned is a folder pinned to an account.
type Pinned struct {
	Dir     string
	Account string
	// NotIgnored is set when Dir is in a git work tree that does not ignore the marker.
	NotIgnored bool
}

// Pin writes the marker that routes dir (relative to the working directory) to acct.
func (k Klauds) Pin(ctx context.Context, p config.Paths, acct config.Account, dir string) (Pinned, error) {
	target, err := k.Canon(p, dir)
	if err != nil {
		return Pinned{}, err
	}

	if st, err := os.Stat(target); err != nil || !st.IsDir() {
		return Pinned{}, fmt.Errorf("not a directory: %s", target)
	}

	// First, so that a pin klauds wrote is never missing from the record; a folder without a marker is not listed.
	if err := config.RecordPin(p, target); err != nil {
		return Pinned{}, err
	}

	marker := filepath.Join(target, config.Marker)
	if err := os.WriteFile(marker, []byte(acct.Name+"\n"), 0o644); err != nil { // #nosec G306 -- a project file, like any other in the repo
		return Pinned{}, err
	}

	return Pinned{Dir: target, Account: acct.Name, NotIgnored: inGitUnignored(ctx, target)}, nil
}

// Unpinned is a folder whose marker was removed.
type Unpinned struct {
	Dir     string
	Account string // what the marker named, "" when it was empty or already gone
}

// Unpin removes the marker of dir (relative to the working directory). A folder that is recorded but has no marker
// any more is only forgotten.
func (k Klauds) Unpin(p config.Paths, dir string) (Unpinned, error) {
	target, err := k.Canon(p, dir)
	if err != nil {
		return Unpinned{}, err
	}

	marker := filepath.Join(target, config.Marker)
	st, err := os.Stat(marker)
	found := err == nil && st.Mode().IsRegular()
	account := ""

	if found {
		account, _ = config.ReadMarker(marker)

		if err := os.Remove(marker); err != nil {
			return Unpinned{}, err
		}
	}

	recorded, err := config.ForgetPin(p, target)
	if err != nil {
		return Unpinned{}, err
	}

	if !found && !recorded {
		return Unpinned{}, notPinned(target)
	}

	return Unpinned{Dir: target, Account: account}, nil
}

// notPinned says which parent has the pin that applies to dir, if any.
func notPinned(dir string) error {
	for _, d := range pathutil.Parents(dir)[1:] {
		if _, ok := pinOf(d); ok {
			return fmt.Errorf("not pinned: %s (the pin is in %s)", dir, d)
		}
	}

	return fmt.Errorf("not pinned: %s", dir)
}

// pinOf is the account the marker in dir names.
func pinOf(dir string) (string, bool) {
	path := filepath.Join(dir, config.Marker)

	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return "", false
	}

	name, err := config.ReadMarker(path)

	return name, err == nil && name != ""
}

// inGitUnignored reports whether target is in a git work tree that does not ignore the marker.
func inGitUnignored(ctx context.Context, target string) bool {
	git, err := exec.LookPath("git")
	if err != nil {
		return false
	}

	if exec.CommandContext(ctx, git, "-C", target, "rev-parse", "--is-inside-work-tree").Run() != nil { // #nosec G204 -- fixed argv
		return false
	}

	return exec.CommandContext(ctx, git, "-C", target, "check-ignore", "-q", config.Marker).Run() != nil // #nosec G204 -- fixed argv
}
