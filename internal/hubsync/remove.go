package hubsync

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/fslink"
	"github.com/maxigs7/klauds/internal/ojson"
)

// RemoveOptions are remove's flags.
type RemoveOptions struct {
	RouteTo    string
	HasRouteTo bool // --route-to given (an empty value is refused)
	KeepDir    bool
}

// routeHits are the routes of an account (prefix first), from the routes file lines.
func routeHits(lines []string, name string) [][]string {
	var hits [][]string

	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) >= 2 && !strings.HasPrefix(l, "#") && f[1] == name {
			hits = append(hits, f)
		}
	}

	return hits
}

// Remove unregisters an account: its routes, its login, its dir (into backups/) and its klauds state. History it
// still keeps on its own goes into the hub first, so no transcript is lost.
func (s *Syncer) Remove(ctx context.Context, accounts []Account, name string, o RemoveOptions) error {
	acct, _ := lastAccount(accounts, name)
	routesPath := filepath.Join(s.home, "routes")

	hits, err := checkRemove(accounts, name, routesPath, o)
	if err != nil {
		return err
	}

	hub := s.isHub(acct)
	if !hub {
		if err := s.sessionGate(name, acct); err != nil {
			return err
		}
	}

	s.printf("[%s] %s", name, s.tilde(acct))

	if err := s.keepOwner(name, acct); err != nil {
		return err
	}

	if err := s.reroute(name, routesPath, hits, o); err != nil {
		return err
	}

	if hub {
		s.printf("  ~/.claude stays as it is: it is the hub, and Claude Desktop and the VS Code panel use its login")
	} else if err := s.retireDir(ctx, name, acct, o.KeepDir); err != nil {
		return err
	}

	if err := s.retireState(name); err != nil {
		return err
	}

	if s.dry {
		return nil
	}

	s.printf("\nbackups: %s", s.tilde(filepath.Join(s.home, "backups", s.stamp, name)))

	if !hub && s.goos == "darwin" {
		s.printf("if the login is still in the Keychain: security delete-generic-password -s '%s'", keychainService(acct))
	}

	s.printf("folders pinned to '%s' with .klauds-account no longer route: re-pin them (klauds pin)", name)

	return nil
}

// keepOwner names the account's login in the owners file, so its sessions in the shared history keep their name.
func (s *Syncer) keepOwner(name, acct string) error {
	o, err := loadObject(s.stateFileFor(acct))
	if err != nil {
		return err
	}

	v, _ := o.Get("oauthAccount")

	login, ok := v.(*ojson.Object)
	if !ok {
		return nil
	}

	id, _ := login.Get("accountUuid")

	uuid, ok := id.(string)
	if !ok || uuid == "" || !s.act("keep its past sessions under '"+name+"' (owners)") {
		return nil
	}

	return config.SetOwner(config.Paths{Home: s.home, UserHome: s.userHome}, uuid, name)
}

// checkRemove refuses removing the only account, a --route-to that is not another account, and the * account
// without --route-to; it returns the account's routes.
func checkRemove(accounts []Account, name, routesPath string, o RemoveOptions) ([][]string, error) {
	if len(accounts) == 1 {
		return nil, RefusalError("'" + name + "' is the only account")
	}

	if _, ok := lastAccount(accounts, o.RouteTo); o.HasRouteTo && (o.RouteTo == name || !ok) {
		var others []string

		for _, a := range accounts {
			if a.Name != name {
				others = append(others, a.Name)
			}
		}

		return nil, RefusalError("--route-to must name another account (" + strings.Join(others, ", ") + ")")
	}

	routes, err := readOptional(routesPath)
	if err != nil {
		return nil, err
	}

	hits := routeHits(strings.SplitAfter(routes, "\n"), name)
	if !o.HasRouteTo && slices.ContainsFunc(hits, func(f []string) bool { return f[0] == "*" }) {
		return nil, RefusalError("'" + name + "' is the account for every other folder (*): pass --route-to <account> or run klauds default <account> first")
	}

	return hits, nil
}

// reroute drops the account's routes or points them at --route-to.
func (s *Syncer) reroute(name, routesPath string, hits [][]string, o RemoveOptions) error {
	for _, h := range hits {
		if o.HasRouteTo {
			s.act("route " + h[0] + " to '" + o.RouteTo + "'")
		} else {
			s.act("drop route " + h[0] + " (falls back to *)")
		}
	}

	if len(hits) == 0 || s.dry {
		return nil
	}

	if err := s.backup(name, routesPath, "routes"); err != nil {
		return err
	}

	return editLines(routesPath, func(line string, f []string) (string, bool) {
		if len(f) < 2 || strings.HasPrefix(line, "#") || f[1] != name {
			return line, true
		}

		if !o.HasRouteTo {
			return "", false
		}

		return fmt.Sprintf("%-24s %s\n", f[0], o.RouteTo), true
	})
}

// retireDir moves the account's own history into the hub, signs it out and moves its dir to backups.
func (s *Syncer) retireDir(ctx context.Context, name, acct string, keepDir bool) error {
	verb := "moved"
	if s.dry {
		verb = "would move"
	}

	for _, d := range historyDir {
		src := filepath.Join(acct, d)
		if !isDir(src) || fslink.IsLink(src) {
			continue
		}

		m, err := s.mergeTree(src, filepath.Join(s.hub, d), true)
		if err != nil {
			return err
		}

		s.report(d, verb, filepath.Join(s.hub, d), m)
	}

	signedIn, err := s.signedIn(acct)
	if err != nil {
		return err
	}

	if signedIn && s.act("sign out (claude auth logout)") {
		if err := s.runClaude(ctx, acct, "auth", "logout"); err != nil {
			return err
		}
	}

	if keepDir || !isDir(acct) {
		return nil
	}

	keep := filepath.Join(s.home, "backups", s.stamp, name, "dir")
	if !s.act("move " + s.tilde(acct) + " to " + s.tilde(keep)) {
		return nil
	}

	return moveAll(acct, keep)
}

// signedIn reports whether the account's .claude.json names a signed-in account (oauthAccount).
func (s *Syncer) signedIn(acct string) (bool, error) {
	o, err := loadObject(s.stateFileFor(acct))
	if err != nil {
		return false, err
	}

	v, _ := o.Get("oauthAccount")

	return truthy(v), nil
}

// retireState moves the account's klauds state and its own settings to backups and drops it from accounts.
func (s *Syncer) retireState(name string) error {
	leftovers := []string{
		filepath.Join(s.home, "state", name+".json"),
		filepath.Join(s.home, "state", "usage", name),
		filepath.Join(s.home, "settings."+name+".json"),
	}

	for _, p := range leftovers {
		if !lexists(p) || !s.act("move "+s.tilde(p)+" to backups") {
			continue
		}

		rel, err := filepath.Rel(s.home, p)
		if err != nil {
			return err
		}

		if err := moveAll(p, filepath.Join(s.home, "backups", s.stamp, name, rel)); err != nil {
			return err
		}
	}

	if !s.act("remove '" + name + "' from accounts") {
		return nil
	}

	path := filepath.Join(s.home, "accounts")
	if err := s.backup(name, path, "accounts"); err != nil {
		return err
	}

	return editLines(path, func(line string, f []string) (string, bool) {
		return line, len(f) == 0 || f[0] != name
	})
}
