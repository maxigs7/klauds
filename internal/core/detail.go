package core

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/session"
	"github.com/maxigs7/klauds/internal/usage"
)

// AccountDetail is what one account is running and what it ran in the last 30 days.
type AccountDetail struct {
	Name   string
	Open   []session.Session // last started first
	Recent []RecentSession   // last active first, without the open ones
}

// RecentSession is a past session and what is missing to resume it.
type RecentSession struct {
	usage.RecentSession

	NoFolder     bool // its folder is gone
	NoTranscript bool // claude has nothing to resume
}

// AccountDetail reads the sessions of the account called name.
func (k Klauds) AccountDetail(name string) (AccountDetail, error) {
	p, accts, err := k.Accounts()
	if err != nil {
		return AccountDetail{}, err
	}

	acct, err := FindAccount(p, accts, name)
	if err != nil {
		return AccountDetail{}, err
	}

	open, err := k.openSessions(p.ConfigDir(acct))
	if err != nil {
		return AccountDetail{}, err
	}

	slices.SortStableFunc(open, func(a, b session.Session) int { return int(b.StartedAt - a.StartedAt) })

	transcripts := transcriptIDs(p.ConfigDir(acct))

	var recent []RecentSession

	for _, r := range k.Usage(p).Recent(accts, name) {
		if slices.ContainsFunc(open, func(s session.Session) bool { return s.SessionID == r.ID }) {
			continue
		}

		info, err := os.Stat(r.Cwd)
		recent = append(recent, RecentSession{
			RecentSession: r, NoFolder: err != nil || !info.IsDir(), NoTranscript: !transcripts[r.ID],
		})
	}

	return AccountDetail{Name: name, Open: open, Recent: recent}, nil
}

// transcriptIDs are the sessions claude can resume with configDir.
func transcriptIDs(configDir string) map[string]bool {
	files, _ := filepath.Glob(filepath.Join(configDir, "projects", "*", "*.jsonl"))
	ids := make(map[string]bool, len(files))

	for _, f := range files {
		ids[strings.TrimSuffix(filepath.Base(f), ".jsonl")] = true
	}

	return ids
}
