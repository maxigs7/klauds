package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/pathutil"
	"github.com/maxigs7/klauds/internal/route"
)

// Folders are the routes, as in the file, and the pins klauds knows about, by path.
type Folders struct {
	Routes []config.Route
	Pins   []Pin
}

// Pin is a folder with a marker.
type Pin struct {
	Dir     string
	Account string
}

// Folders reads the routes and the pins: those klauds wrote, and those in or above the folders of the sessions of the
// last 30 days. Other pins are not searched for.
func (k Klauds) Folders() (Folders, error) {
	p, accts, err := k.Accounts()
	if err != nil {
		return Folders{}, err
	}

	routes, err := config.LoadRoutes(p)
	if err != nil {
		return Folders{}, err
	}

	dirs, err := config.LoadPins(p)
	if err != nil {
		return Folders{}, err
	}

	for _, d := range k.Usage(p).Folders(accts) {
		dirs = append(dirs, pathutil.Parents(pathutil.Canon(d, p.UserHome))...)
	}

	out := Folders{Routes: routes}
	seen := map[string]bool{}

	for _, d := range dirs {
		if seen[d] {
			continue
		}

		seen[d] = true

		if name, ok := pinOf(d); ok {
			out.Pins = append(out.Pins, Pin{Dir: d, Account: name})
		}
	}

	slices.SortFunc(out.Pins, func(a, b Pin) int { return strings.Compare(a.Dir, b.Dir) })

	return out, nil
}

// Routed is the account of a folder and why (route.Resolution); Account is "" when nothing matches.
type Routed struct {
	Dir     string
	Account string
	Source  string
}

// Which is the account claude runs as in dir (relative to the working directory), KLAUDS_ACCOUNT aside.
func (k Klauds) Which(p config.Paths, dir string) (Routed, error) {
	target, err := k.Canon(p, dir)
	if err != nil {
		return Routed{}, err
	}

	routes, err := config.LoadRoutes(p)
	if err != nil {
		return Routed{}, err
	}

	res, err := route.Resolver{Routes: routes, UserHome: p.UserHome}.Resolve(target, "")
	if err != nil && !errors.Is(err, route.ErrNoRoute) {
		return Routed{}, err
	}

	return Routed{Dir: target, Account: res.Account, Source: res.Source}, nil
}

// AddRoute sends dir (relative to the working directory, it may not exist yet) and everything below it to acct,
// replacing the route dir had. It returns the folder.
func (k Klauds) AddRoute(p config.Paths, acct config.Account, dir string) (string, error) {
	target, err := k.routeDir(p, dir)
	if err != nil {
		return "", err
	}

	return target, config.SetRoute(p, Tilde(p, target), acct.Name)
}

// RemoveRoute drops the route of dir. It returns the folder.
func (k Klauds) RemoveRoute(p config.Paths, dir string) (string, error) {
	target, err := k.routeDir(p, dir)
	if err != nil {
		return "", err
	}

	accounts, err := config.RemoveRoute(p, target)
	if err != nil {
		return "", err
	}

	if len(accounts) == 0 {
		return "", fmt.Errorf("no route for %s", target)
	}

	return target, nil
}

func (k Klauds) routeDir(p config.Paths, dir string) (string, error) {
	if dir == "*" {
		return "", errors.New("the * route is the default account: klauds default <account>")
	}

	target, err := k.Canon(p, dir)
	if err != nil {
		return "", err
	}

	if st, err := os.Stat(target); err == nil && !st.IsDir() {
		return "", fmt.Errorf("not a directory: %s", target)
	}

	return target, nil
}

// Tilde writes a canonical path from "~" when it is in the user's home.
func Tilde(p config.Paths, path string) string {
	for _, home := range []string{p.UserHome, pathutil.Canon(p.UserHome, "")} {
		if !pathutil.Under(path, home) {
			continue
		}

		if rel, err := filepath.Rel(home, path); err == nil {
			return filepath.Join("~", rel)
		}
	}

	return path
}
