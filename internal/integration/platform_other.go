//go:build !windows

package integration

import "path/filepath"

func platformHosts(Env) []Host { return nil }

// powershellHosts is PowerShell 7 on macOS / Linux: $PROFILE under $XDG_CONFIG_HOME (or ~/.config)/powershell.
func powershellHosts(env Env) []Host {
	base := env.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		base = filepath.Join(env.Home, ".config")
	}

	return []Host{pwshShell(env, "pwsh", "PowerShell", filepath.Join(base, "powershell", "Microsoft.PowerShell_profile.ps1"), "pwsh")}
}

// AddUserPath puts dir on the user's PATH; outside Windows the installers link klauds into ~/.local/bin instead.
func AddUserPath(string) error { return nil }
