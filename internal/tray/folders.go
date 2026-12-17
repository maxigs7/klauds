package tray

import (
	"fmt"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/pathutil"
)

// Folders is the Folders view of the main window: the routes in file order, the "*" one apart, and the known pins.
type Folders struct {
	Routes []Folder `json:"routes"`
	Pins   []Folder `json:"pins"`
	// Default is the "*" route; nil without one.
	Default *Folder `json:"default"`
}

// Folder is a route or a pin.
type Folder struct {
	Dir     string `json:"dir"`
	Account string `json:"account"`
	// Known is false when Account is not registered (any more): claude does not start there.
	Known bool `json:"known"`
	// PinnedIn is the folder of the pin that sends a route's folder to another account, "" for none.
	PinnedIn string `json:"pinnedIn"`
}

// FromFolders converts the routes and pins core reads into the window's.
func FromFolders(f core.Folders, accounts []config.Account, userHome string) Folders {
	out := Folders{Routes: []Folder{}, Pins: make([]Folder, 0, len(f.Pins))}
	pins := make(map[string]string, len(f.Pins))

	for _, p := range f.Pins {
		pins[p.Dir] = p.Account
		out.Pins = append(out.Pins, Folder{Dir: p.Dir, Account: p.Account, Known: isAccount(accounts, p.Account)})
	}

	for _, r := range f.Routes {
		row := Folder{Dir: r.Prefix, Account: r.Account, Known: isAccount(accounts, r.Account)}

		if r.IsFallback() {
			out.Default = &row

			continue
		}

		for _, d := range pathutil.Parents(pathutil.Canon(r.Prefix, userHome)) {
			if account, ok := pins[d]; ok {
				if account != r.Account {
					row.PinnedIn = d
				}

				break
			}
		}

		out.Routes = append(out.Routes, row)
	}

	return out
}

// FolderAccount answers "Which account runs here?" for a folder.
type FolderAccount struct {
	Dir     string `json:"dir"` // "" when no folder was chosen
	Account string `json:"account"`
	Known   bool   `json:"known"`
	Text    string `json:"text"` // the answer, as a sentence
}

// FromRouted puts the account core found for a folder into words.
func FromRouted(r core.Routed, p config.Paths, accounts []config.Account) FolderAccount {
	out := FolderAccount{Dir: r.Dir, Account: r.Account, Known: isAccount(accounts, r.Account)}

	var why string

	if marker, ok := strings.CutPrefix(r.Source, "marker "); ok {
		why = "pinned in " + core.Tilde(p, strings.TrimRight(strings.TrimSuffix(marker, config.Marker), `/\`))
	} else if r.Source == "route" {
		why = "by a route"
	} else {
		why = "the default account"
	}

	switch {
	case r.Account == "":
		out.Text = "No account: no pin or route matches, and there is no default account. claude does not start here."
	case !out.Known:
		out.Text = fmt.Sprintf("%s (%s), which is not an account. claude does not start here.", r.Account, why)
	default:
		out.Text = fmt.Sprintf("Runs as %s (%s).", r.Account, why)
	}

	return out
}

func isAccount(accounts []config.Account, name string) bool {
	return slices.ContainsFunc(accounts, func(a config.Account) bool { return a.Name == name })
}
