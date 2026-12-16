package tray

import (
	"encoding/xml"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/maxigs7/klauds/internal/selfupdate"
)

// launchAgent starts the app at login.
const launchAgent = `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>Label</key>
	<string>{id}</string>
	<key>ProgramArguments</key>
	<array>
		<string>{exe}</string>
	</array>
	<key>RunAtLoad</key>
	<true/>
</dict>
</plist>
`

func launchAgentFile(home string) string {
	return filepath.Join(home, "Library", "LaunchAgents", selfupdate.AppID+".plist")
}

// AddLaunchAgent makes macOS start exe at the next login. It is for when the app cannot register as a login item:
// macOS ties that to the signature, which differs in every build without a Developer ID.
func AddLaunchAgent(home, exe string) error {
	var escaped strings.Builder
	if err := xml.EscapeText(&escaped, []byte(exe)); err != nil {
		return err
	}

	path := launchAgentFile(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	body := strings.NewReplacer("{id}", selfupdate.AppID, "{exe}", escaped.String()).Replace(launchAgent)

	return os.WriteFile(path, []byte(body), 0o600)
}

// RemoveLaunchAgent undoes AddLaunchAgent. It leaves the loaded job alone: unloading it would quit an app that it
// started.
func RemoveLaunchAgent(home string) error {
	if err := os.Remove(launchAgentFile(home)); !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	return nil
}
