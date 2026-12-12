package config

import "path/filepath"

func userHomeFromEnv(getenv func(string) string) string { return getenv("USERPROFILE") }

func defaultHome(getenv func(string) string, userHome string) string {
	if a := getenv("APPDATA"); a != "" {
		return filepath.Join(a, "klauds")
	}

	return filepath.Join(userHome, "AppData", "Roaming", "klauds")
}
