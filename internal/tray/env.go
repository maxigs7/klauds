package tray

import (
	"path/filepath"
	"slices"
	"strings"
)

// BinDir is where the installers put klauds: %LOCALAPPDATA%\Klauds\bin on Windows, ~/.local/bin elsewhere.
func BinDir(goos, home, localAppData string) string {
	if goos == windows {
		if localAppData == "" {
			localAppData = filepath.Join(home, "AppData", "Local")
		}

		return filepath.Join(localAppData, "Klauds", "bin")
	}

	return filepath.Join(home, ".local", "bin")
}

// CLI is the klauds executable in BinDir.
func CLI(goos, binDir string) string {
	if goos == windows {
		return filepath.Join(binDir, "klauds.exe")
	}

	return filepath.Join(binDir, "klauds")
}

// Environ is the environment the app works in, KlaudsBar's: a GUI app starts with a minimal PATH (launchd's on
// macOS), so binDir and the usual tool folders go first; variables of a parent Claude session are dropped so they
// never leak into an account.
func Environ(goos, binDir string, environ []string) []string {
	sep, preferred := ":", []string{binDir, "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin"}
	if goos == windows {
		sep, preferred = ";", []string{binDir}
	}

	out := make([]string, 0, len(environ)+1)
	path := ""

	for _, kv := range environ {
		key, value, _ := strings.Cut(kv, "=")

		switch {
		case strings.HasPrefix(key, "CLAUDE"), strings.HasPrefix(key, "KLAUDS_ACCOUNT"):
		case strings.EqualFold(key, "PATH"):
			path = value
		default:
			out = append(out, kv)
		}
	}

	dirs := slices.Clone(preferred)

	for d := range strings.SplitSeq(path, sep) {
		if d != "" && !slices.Contains(dirs, d) {
			dirs = append(dirs, d)
		}
	}

	return append(out, "PATH="+strings.Join(dirs, sep))
}
