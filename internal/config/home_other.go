//go:build !windows

package config

import "path/filepath"

func userHomeFromEnv(getenv func(string) string) string { return getenv("HOME") }

func defaultHome(getenv func(string) string, userHome string) string {
	if x := getenv("XDG_CONFIG_HOME"); x != "" {
		return filepath.Join(x, "klauds")
	}

	return filepath.Join(userHome, ".config", "klauds")
}
