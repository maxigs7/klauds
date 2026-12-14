package credential

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

const primaryStore = StoreKeychain

// errItemNotFound is security(1)'s exit status for a missing item.
const errItemNotFound = 44

// osKeychain asks security(1) for the item's attributes only (no -w: the secret is never printed).
func osKeychain(service string) (bool, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	err := exec.CommandContext(ctx, "/usr/bin/security", "find-generic-password", "-s", service).Run() // #nosec G204 -- fixed binary, service is an argv entry

	var exitErr *exec.ExitError

	switch {
	case err == nil:
		return true, nil
	case errors.As(err, &exitErr) && exitErr.ExitCode() == errItemNotFound:
		return false, nil
	default:
		return false, err
	}
}
