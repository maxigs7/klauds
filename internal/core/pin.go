package core

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/maxigs7/klauds/internal/config"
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

	marker := filepath.Join(target, config.Marker)
	if err := os.WriteFile(marker, []byte(acct.Name+"\n"), 0o644); err != nil { // #nosec G306 -- a project file, like any other in the repo
		return Pinned{}, err
	}

	return Pinned{Dir: target, Account: acct.Name, NotIgnored: inGitUnignored(ctx, target)}, nil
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
