package account

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
)

func TestDisplay(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, content, want string
	}{
		{"missing", "", "(not signed in)"},
		{"full", `{"oauthAccount":{"emailAddress":"a@x.test","organizationName":"Org"}}`, "a@x.test  [Org]"},
		{"no org", `{"oauthAccount":{"emailAddress":"a@x.test","organizationName":null}}`, "a@x.test  [-]"},
		{"no email", `{"oauthAccount":{"organizationName":"Org"}}`, "(not signed in)  [Org]"},
		{"empty account", `{"oauthAccount":{}}`, "(not signed in)"},
		{"no account", `{"numStartups":3}`, "(not signed in)"},
		{"broken", `{`, "?"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			home := t.TempDir()
			p := config.Paths{UserHome: home}
			named := config.Account{Name: "work", Dir: filepath.Join(home, "work")}
			hub := config.Account{Name: "me", Dir: config.DefaultDir}

			if tt.content != "" {
				for _, a := range []config.Account{named, hub} {
					f := StateFile(p, a)
					if err := os.MkdirAll(filepath.Dir(f), 0o750); err != nil {
						t.Fatal(err)
					}

					if err := os.WriteFile(f, []byte(tt.content), 0o600); err != nil {
						t.Fatal(err)
					}
				}
			}

			for _, a := range []config.Account{named, hub} {
				if got := Display(p, a); got != tt.want {
					t.Errorf("%s: got %q, want %q", a.Name, got, tt.want)
				}
			}
		})
	}
}

func TestStateFile(t *testing.T) {
	t.Parallel()

	p := config.Paths{UserHome: filepath.FromSlash("/h")}

	if got := StateFile(p, config.Account{Name: "me", Dir: config.DefaultDir}); got != filepath.Join("/h", ".claude.json") {
		t.Errorf("default: %s", got)
	}

	if got := StateFile(p, config.Account{Name: "w", Dir: filepath.FromSlash("/d/w")}); got != filepath.Join("/d/w", ".claude.json") {
		t.Errorf("named: %s", got)
	}
}
