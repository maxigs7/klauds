package usage

import (
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

// RecentSession is one session of the last 30 days.
type RecentSession struct {
	ID           string
	Cwd          string
	Model        string // a display name from the status line, or a model id from a transcript
	UpdatedAt    time.Time
	InputTokens  int64
	OutputTokens int64
}

// Recent are the sessions account ran in the last 30 days, newest first. accounts are all of them: they decide who ran
// a session of the shared history.
func (b Builder) Recent(accounts []config.Account, account string) []RecentSession {
	byAccount, _ := b.records(accounts, epoch(b.Now()))
	out := make([]RecentSession, 0, len(byAccount[account]))

	for _, r := range newestFirst(byAccount[account]) {
		s := RecentSession{UpdatedAt: time.Unix(int64(r.updatedAt), 0)}
		s.ID, _ = r.fields["session_id"].(string)
		s.Cwd, _ = r.fields["cwd"].(string)
		s.Model, _ = r.fields["model"].(string)

		if n, ok := numOf(r.fields["input_tokens"]); ok {
			s.InputTokens = int64(n.F)
		}

		if n, ok := numOf(r.fields["output_tokens"]); ok {
			s.OutputTokens = int64(n.F)
		}

		out = append(out, s)
	}

	return out
}

// Folders are the distinct folders of the sessions of the last 30 days, of every account and past login.
func (b Builder) Folders(accounts []config.Account) []string {
	byAccount, _ := b.records(accounts, epoch(b.Now()))
	seen := map[string]bool{}

	var out []string

	for _, records := range byAccount {
		for _, r := range records {
			if cwd, ok := r.fields["cwd"].(string); ok && cwd != "" && !seen[cwd] {
				seen[cwd] = true

				out = append(out, cwd)
			}
		}
	}

	return out
}
