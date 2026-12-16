package tray

import (
	"encoding/json"
	"strings"
	"time"
)

// NewLoginReport reports `claude auth status` in plain words: who is signed in, the plan and until when. Output it
// cannot read is shown as it is.
func NewLoginReport(title, output string, err error, now time.Time) Report {
	var s struct {
		LoggedIn   *bool     `json:"loggedIn"`
		AuthMethod string    `json:"authMethod"`
		Email      string    `json:"email"`
		Org        string    `json:"orgName"`
		Plan       string    `json:"subscriptionType"`
		Expires    time.Time `json:"loginExpiresAt"`
	}

	// claude may print warnings around the JSON.
	start, end := strings.Index(output, "{"), strings.LastIndex(output, "}")
	if start < 0 || end < start || json.Unmarshal([]byte(output[start:end+1]), &s) != nil || s.LoggedIn == nil {
		return NewReport(title, output, err)
	}

	if !*s.LoggedIn {
		return Report{Title: title, OK: true, Text: "Not signed in. Choose Sign In… in this account's menu."}
	}

	lines := []string{"Signed in"}
	if s.Email != "" {
		lines[0] += " as " + s.Email
	} else if s.AuthMethod != "" {
		lines[0] += " with " + s.AuthMethod
	}

	// Claude names a personal account's organization "<email>'s Organization".
	if s.Org != "" && !strings.HasSuffix(s.Org, "'s Organization") {
		lines = append(lines, "Organization: "+s.Org)
	}

	if s.Plan != "" {
		lines = append(lines, "Plan: "+strings.ToUpper(s.Plan[:1])+s.Plan[1:])
	}

	if !s.Expires.IsZero() {
		label := "Login valid until "
		if s.Expires.Before(now) {
			label = "Login expired on "
		}

		lines = append(lines, label+s.Expires.In(now.Location()).Format("January 2, 2006"))
	}

	return Report{Title: title, OK: true, Text: strings.Join(lines, "\n")}
}
