// Package credential tells where Claude Code keeps an account's login and whether one is there. Read-only: it
// never reads a secret, never refreshes or deletes a token (`claude auth logout` does that).
package credential

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Store kinds, named as Claude Code names its backends.
const (
	StoreKeychain = "keychain"        // macOS
	StoreCredMan  = "windows-credman" // Windows Credential Manager (target name not known yet, phase 0 residual)
	StoreFile     = "plaintext"       // <config dir>/.credentials.json: Linux, and the fallback everywhere
)

// State of a lookup.
type State int

// Possible results.
const (
	Unknown State = iota // the primary store cannot be checked (Windows Credential Manager)
	Absent
	Present
)

func (s State) String() string {
	return [...]string{"unknown", "absent", "present"}[s]
}

// Location is one place a login can live.
type Location struct {
	Store string
	Name  string // Keychain service, file path; "" when not known
}

// Result is where the login was found, or the primary place it was looked for.
type Result struct {
	State State
	In    Location
}

// keychainProbe reports whether a generic-password item with this service exists.
type keychainProbe func(service string) (bool, error)

// Checker looks logins up. The zero value is not usable; use New.
type Checker struct {
	keychain keychainProbe
}

// New returns a Checker for this OS.
func New() Checker { return Checker{keychain: osKeychain} }

// KeychainService is the macOS Keychain item of a config dir: "Claude Code-credentials" for Claude Code's default
// dir (CLAUDE_CONFIG_DIR unset), else suffixed with the first 8 hex digits of sha256(dir).
func KeychainService(configDir string, isDefault bool) string {
	const base = "Claude Code-credentials"
	if isDefault {
		return base
	}

	sum := sha256.Sum256([]byte(configDir))

	return base + "-" + hex.EncodeToString(sum[:])[:8]
}

// Locations lists where a login for configDir may live on this OS, primary first.
func Locations(configDir string, isDefault bool) []Location {
	file := Location{Store: StoreFile, Name: filepath.Join(configDir, ".credentials.json")}

	switch primaryStore {
	case StoreKeychain:
		return []Location{{Store: StoreKeychain, Name: KeychainService(configDir, isDefault)}, file}
	case StoreCredMan:
		return []Location{{Store: StoreCredMan}, file}
	default:
		return []Location{file}
	}
}

// Lookup checks each location in order and returns the first with a login. When none has one, the result is
// Absent, or Unknown if a store could not be checked.
func (c Checker) Lookup(configDir string, isDefault bool) (Result, error) {
	locs := Locations(configDir, isDefault)
	unknown := false

	for _, loc := range locs {
		st, err := c.check(loc)
		if err != nil {
			return Result{}, err
		}

		switch st {
		case Present:
			return Result{State: Present, In: loc}, nil
		case Unknown:
			unknown = true
		case Absent:
		}
	}

	if unknown {
		return Result{State: Unknown, In: locs[0]}, nil
	}

	return Result{State: Absent, In: locs[0]}, nil
}

func (c Checker) check(loc Location) (State, error) {
	switch loc.Store {
	case StoreKeychain:
		found, err := c.keychain(loc.Name)
		if err != nil {
			return Unknown, err
		}

		if found {
			return Present, nil
		}

		return Absent, nil
	case StoreFile:
		_, err := os.Stat(loc.Name)
		if errors.Is(err, fs.ErrNotExist) {
			return Absent, nil
		}

		if err != nil {
			return Unknown, err
		}

		return Present, nil
	default:
		return Unknown, nil
	}
}
