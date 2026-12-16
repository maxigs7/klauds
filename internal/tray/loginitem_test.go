package tray

import (
	"os"
	"strings"
	"testing"
)

func TestLaunchAgent(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	if err := RemoveLaunchAgent(home); err != nil {
		t.Errorf("removing a missing agent: %v", err)
	}

	if err := AddLaunchAgent(home, "/Apps/A & B.app/Contents/MacOS/klauds-app"); err != nil {
		t.Fatal(err)
	}

	b, err := os.ReadFile(launchAgentFile(home))
	if err != nil {
		t.Fatal(err)
	}

	for _, want := range []string{
		"<key>Label</key>\n\t<string>dev.klauds.app</string>",
		"<array>\n\t\t<string>/Apps/A &amp; B.app/Contents/MacOS/klauds-app</string>",
		"<key>RunAtLoad</key>\n\t<true/>",
	} {
		if !strings.Contains(string(b), want) {
			t.Errorf("agent has no %q:\n%s", want, b)
		}
	}

	if err := RemoveLaunchAgent(home); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Stat(launchAgentFile(home)); !os.IsNotExist(err) {
		t.Errorf("agent still there: %v", err)
	}
}
