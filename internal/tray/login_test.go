package tray

import (
	"errors"
	"testing"
	"time"
)

func TestNewLoginReport(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)

	for name, c := range map[string]struct {
		output string
		err    error
		want   Report
	}{
		"team": {
			output: "warning: x\n" + `{"loggedIn": true, "authMethod": "claude.ai", "email": "ana@acme.com", "orgName": "Acme",
				"subscriptionType": "team", "loginExpiresAt": "2027-01-07T05:57:04.781Z"}` + "\n",
			want: Report{OK: true, Text: "Signed in as ana@acme.com\nOrganization: Acme\nPlan: Team\nLogin valid until January 7, 2027"},
		},
		"personal, expired": {
			output: `{"loggedIn": true, "email": "ana@x.com", "orgName": "ana@x.com's Organization", "loginExpiresAt": "2026-12-01T00:00:00Z"}`,
			want:   Report{OK: true, Text: "Signed in as ana@x.com\nLogin expired on December 1, 2026"},
		},
		"no email": {
			output: `{"loggedIn": true, "authMethod": "api_key"}`,
			want:   Report{OK: true, Text: "Signed in with api_key"},
		},
		"signed out": {
			output: `{"loggedIn": false}`, err: errors.New("exit status 1"),
			want: Report{OK: true, Text: "Not signed in. Choose Sign In… in this account's menu."},
		},
		"not JSON": {
			output: "boom", err: errors.New("no claude"),
			want: Report{Title: " failed", Text: "boom\nno claude"},
		},
		"other JSON": {
			output: `{"a": 1}`,
			want:   Report{OK: true, Text: `{"a": 1}`},
		},
	} {
		if got := NewLoginReport("", c.output, c.err, now); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}
