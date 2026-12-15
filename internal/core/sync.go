package core

import (
	"context"
	"io"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/hubsync"
	"github.com/maxigs7/klauds/internal/session"
)

// Hubsync is the syncer of the shared config and the accounts it works on, the hub ($KLAUDS_HUB, else
// ~/.claude) standing for the default account. Progress goes to out.
func (k Klauds) Hubsync(p config.Paths, accts []config.Account, out io.Writer, dry bool) (*hubsync.Syncer, []hubsync.Account, error) {
	wd, err := k.Getwd()
	if err != nil {
		return nil, nil, err
	}

	abs := func(d string) string {
		if !filepath.IsAbs(d) {
			d = filepath.Join(wd, d)
		}

		return filepath.Clean(d)
	}

	hub := p.Hub()
	if h := k.Getenv("KLAUDS_HUB"); h != "" {
		hub = abs(h)
	}

	accounts := make([]hubsync.Account, 0, len(accts))

	for _, acct := range accts {
		dir := hub
		if !acct.IsDefault() {
			dir = abs(acct.Dir)
		}

		accounts = append(accounts, hubsync.Account{Name: acct.Name, Dir: dir})
	}

	s := hubsync.New(hubsync.Options{
		Home: p.Home, UserHome: p.UserHome, Hub: hub, HubState: k.hubState(p), Out: out,
		Dry: dry, Now: k.now(), Claude: k.ClaudeBin(), Environ: k.Environ(), Running: openPIDs, GOOS: runtime.GOOS,
	})

	return s, accounts, nil
}

// Sync is `klauds sync [account]`: the shared config into one account, or every account when account is "".
func (k Klauds) Sync(ctx context.Context, out io.Writer, account string) error {
	p, accts, err := k.Accounts()
	if err != nil {
		return err
	}

	s, accounts, err := k.Hubsync(p, accts, out, false)
	if err != nil {
		return err
	}

	if account != "" && !slices.ContainsFunc(accounts, func(a hubsync.Account) bool { return a.Name == account }) {
		return hubsync.RefusalError("unknown account '" + account + "'")
	}

	return s.Sync(ctx, accounts, account)
}

func (k Klauds) hubState(p config.Paths) string {
	if s := k.Getenv("KLAUDS_HUB_STATE"); s != "" {
		return s
	}

	return filepath.Join(p.UserHome, ".claude.json")
}

// openPIDs are the Claude sessions open on a config dir, from its sessions/<pid>.json files.
func openPIDs(dir string) []int {
	open, err := session.NewLister().Open(dir)
	if err != nil {
		return nil
	}

	pids := make([]int, len(open))
	for i, s := range open {
		pids[i] = s.PID
	}

	return pids
}
