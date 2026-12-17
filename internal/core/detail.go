package core

import (
	"slices"

	"github.com/maxigs7/klauds/internal/session"
	"github.com/maxigs7/klauds/internal/usage"
)

// AccountDetail is what one account is running and what it ran in the last 30 days.
type AccountDetail struct {
	Name   string
	Open   []session.Session     // last started first
	Recent []usage.RecentSession // last active first, without the open ones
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

	recent := slices.DeleteFunc(k.Usage(p).Recent(accts, name), func(r usage.RecentSession) bool {
		return slices.ContainsFunc(open, func(s session.Session) bool { return s.SessionID == r.ID })
	})

	return AccountDetail{Name: name, Open: open, Recent: recent}, nil
}
