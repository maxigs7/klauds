package credential

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestKeychainService(t *testing.T) {
	t.Parallel()

	// Suffix = first 8 hex digits of sha256(dir), checked against real Keychain items during phase 3.
	tests := []struct {
		dir       string
		isDefault bool
		want      string
	}{
		{"/Users/ana/.klauds/work", false, "Claude Code-credentials-ab814016"},
		{"/home/ana/.klauds/client", false, "Claude Code-credentials-68d18ac5"},
		{"/Users/ana/.claude", true, "Claude Code-credentials"},
	}

	for _, tt := range tests {
		if got := KeychainService(tt.dir, tt.isDefault); got != tt.want {
			t.Errorf("KeychainService(%q) = %q, want %q", tt.dir, got, tt.want)
		}
	}
}

func TestLookup(t *testing.T) {
	t.Parallel()

	withFile := t.TempDir()
	if err := os.WriteFile(filepath.Join(withFile, ".credentials.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}

	empty := t.TempDir()

	keychainHas := func(want string) keychainProbe {
		return func(service string) (bool, error) { return service == want, nil }
	}

	type tc struct {
		name      string
		dir       string
		keychain  keychainProbe
		wantState State
		wantStore string
	}

	var tests []tc

	switch runtime.GOOS {
	case "darwin":
		tests = []tc{
			{"keychain item", empty, keychainHas(KeychainService(empty, false)), Present, StoreKeychain},
			{"file fallback", withFile, keychainHas(""), Present, StoreFile},
			{"nothing", empty, keychainHas(""), Absent, StoreKeychain},
		}
	case "windows":
		tests = []tc{
			{"file", withFile, nil, Present, StoreFile},
			{"credential manager unchecked", empty, nil, Unknown, StoreCredMan},
		}
	default:
		tests = []tc{
			{"file", withFile, nil, Present, StoreFile},
			{"nothing", empty, nil, Absent, StoreFile},
		}
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, err := Checker{keychain: tt.keychain}.Lookup(tt.dir, false)
			if err != nil {
				t.Fatal(err)
			}

			if got.State != tt.wantState || got.In.Store != tt.wantStore {
				t.Errorf("Lookup = %v in %+v, want %v in %s", got.State, got.In, tt.wantState, tt.wantStore)
			}
		})
	}
}

func TestLookupKeychainError(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "darwin" {
		t.Skip("keychain only on macOS")
	}

	boom := errors.New("boom")

	_, err := Checker{keychain: func(string) (bool, error) { return false, boom }}.Lookup(t.TempDir(), false)
	if !errors.Is(err, boom) {
		t.Errorf("err = %v, want boom", err)
	}
}

// TestOSKeychainMissing asks the real Keychain for an item that cannot exist.
func TestOSKeychainMissing(t *testing.T) {
	t.Parallel()

	if runtime.GOOS != "darwin" {
		t.Skip("keychain only on macOS")
	}

	found, err := osKeychain("klauds-test-no-such-item-7f3a")
	if err != nil || found {
		t.Errorf("osKeychain(missing) = %v, %v", found, err)
	}
}
