// Package route picks the account for a directory and runs Claude Code under it (the klauds-route router).
// It must not depend on cobra: the router passes argv through to claude untouched.
package route

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/pathutil"
)

// ErrNoRoute means no env override, marker or route matched and there is no "*" route.
var ErrNoRoute = errors.New("no account")

// Resolution is the chosen account and why, in the same words as the bash router's route.log.
type Resolution struct {
	Account string
	Source  string
}

// Resolver applies klauds' precedence: KLAUDS_ACCOUNT > nearest marker > longest route prefix > "*".
type Resolver struct {
	Routes   []config.Route
	UserHome string
}

// Resolve picks the account for dir, which should be canonical (pathutil.Canon). envAccount is KLAUDS_ACCOUNT.
func (r Resolver) Resolve(dir, envAccount string) (Resolution, error) {
	if envAccount != "" {
		return Resolution{Account: envAccount, Source: "env KLAUDS_ACCOUNT"}, nil
	}

	if res, found := nearestMarker(dir); found {
		return res, nil
	}

	best, bestLen, fallback := "", -1, ""

	for _, rt := range r.Routes {
		if rt.IsFallback() {
			fallback = rt.Account

			continue
		}

		prefix := pathutil.Canon(rt.Prefix, r.UserHome)
		if pathutil.Under(dir, prefix) && len(prefix) > bestLen {
			best, bestLen = rt.Account, len(prefix)
		}
	}

	switch {
	case best != "":
		return Resolution{Account: best, Source: "route"}, nil
	case fallback != "":
		return Resolution{Account: fallback, Source: "route *"}, nil
	default:
		return Resolution{}, ErrNoRoute
	}
}

func nearestMarker(dir string) (Resolution, bool) {
	for _, d := range pathutil.Parents(dir) {
		path := filepath.Join(d, config.Marker)

		st, err := os.Stat(path)
		if err != nil || !st.Mode().IsRegular() {
			continue
		}

		// Like bash `read ... || true`: an unreadable marker is skipped, not fatal.
		if name, err := config.ReadMarker(path); err == nil && name != "" {
			return Resolution{Account: name, Source: "marker " + path}, true
		}
	}

	return Resolution{}, false
}
