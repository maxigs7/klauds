package tray

import (
	"regexp"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/core"
)

// AccountDetail is the account view of the main window, loaded when it shows. Times are RFC 3339 strings.
type AccountDetail struct {
	Name   string          `json:"name"`
	Open   []OpenSession   `json:"open"`
	Recent []RecentSession `json:"recent"`
}

// OpenSession is a running Claude Code process.
type OpenSession struct {
	PID    int    `json:"pid"`
	Dir    string `json:"dir"`
	Status string `json:"status"` // idle, busy, waiting; "" when Claude Code does not say
	// App is what runs it when it is not a terminal ("Claude Desktop"), else "".
	App       string  `json:"app"`
	StartedAt *string `json:"startedAt"`
}

// RecentSession is a session of the last 30 days that is not open.
type RecentSession struct {
	ID     string `json:"id"`
	Dir    string `json:"dir"`
	Model  string `json:"model"`
	At     string `json:"at"`
	Tokens int64  `json:"tokens"`
	// NoResume is why it cannot be resumed, "" when it can.
	NoResume string `json:"noResume"`
}

// FromDetail converts the detail core reads into the window's.
func FromDetail(d core.AccountDetail) AccountDetail {
	out := AccountDetail{Name: d.Name, Open: make([]OpenSession, 0, len(d.Open)), Recent: make([]RecentSession, 0, len(d.Recent))}

	for _, s := range d.Open {
		o := OpenSession{PID: s.PID, Dir: s.Cwd, Status: s.Status, App: appLabel(s.Entrypoint)}

		if s.StartedAt > 0 {
			at := time.UnixMilli(s.StartedAt).Format(time.RFC3339)
			o.StartedAt = &at
		}

		out.Open = append(out.Open, o)
	}

	for _, r := range d.Recent {
		out.Recent = append(out.Recent, RecentSession{
			ID: r.ID, Dir: r.Cwd, Model: modelLabel(r.Model), At: r.UpdatedAt.Format(time.RFC3339),
			Tokens: r.InputTokens + r.OutputTokens, NoResume: noResume(r),
		})
	}

	return out
}

func noResume(r core.RecentSession) string {
	switch {
	case r.NoTranscript:
		return "Conversation no longer saved"
	case r.NoFolder:
		return "Folder no longer exists"
	default:
		return ""
	}
}

func appLabel(entrypoint string) string {
	switch {
	case entrypoint == "cli":
		return ""
	case entrypoint == "claude-desktop":
		return "Claude Desktop"
	case entrypoint == "claude-vscode":
		return "VS Code"
	case strings.HasPrefix(entrypoint, "sdk-"):
		return "Agent SDK"
	default:
		return entrypoint
	}
}

var modelID = regexp.MustCompile(`^claude-([a-z]+)-(\d{1,2}(?:-\d{1,2})?)(?:-\d{8})?(?:\[1m\])?$`)

// modelLabel names a model id as the status line does: "claude-opus-5-5" is "Opus 5.5". Anything else stays as it is.
func modelLabel(model string) string {
	m := modelID.FindStringSubmatch(model)
	if m == nil {
		return model
	}

	return strings.ToUpper(m[1][:1]) + m[1][1:] + " " + strings.ReplaceAll(m[2], "-", ".")
}
