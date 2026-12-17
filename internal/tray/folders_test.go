package tray

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/pathutil"
)

func TestFromFolders(t *testing.T) {
	t.Parallel()

	home := pathutil.Canon(t.TempDir(), "")
	at := func(parts ...string) string { return filepath.Join(append([]string{home}, parts...)...) }
	accounts := []config.Account{{Name: "work"}, {Name: "me"}}

	got := FromFolders(core.Folders{
		Routes: []config.Route{
			{Prefix: at("client", "api"), Account: "work"},
			{Prefix: "*", Account: "me"},
			{Prefix: at("same"), Account: "work"},
			{Prefix: at("free"), Account: "gone"},
		},
		Pins: []core.Pin{{Dir: at("client"), Account: "old"}, {Dir: at("same"), Account: "work"}},
	}, accounts, home)

	routes := []Folder{
		{Dir: at("client", "api"), Account: "work", Known: true, PinnedIn: at("client")},
		{Dir: at("same"), Account: "work", Known: true},
		{Dir: at("free"), Account: "gone"},
	}
	if !slices.Equal(got.Routes, routes) {
		t.Errorf("routes = %+v, want %+v", got.Routes, routes)
	}

	if pins := []Folder{{Dir: at("client"), Account: "old"}, {Dir: at("same"), Account: "work", Known: true}}; !slices.Equal(got.Pins, pins) {
		t.Errorf("pins = %+v, want %+v", got.Pins, pins)
	}

	if got.Default == nil || got.Default.Account != "me" || !got.Default.Known {
		t.Errorf("default = %+v", got.Default)
	}

	if empty := FromFolders(core.Folders{}, nil, home); empty.Routes == nil || empty.Pins == nil || empty.Default != nil {
		t.Errorf("empty = %+v, want empty lists and no default", empty)
	}
}

func TestFromRouted(t *testing.T) {
	t.Parallel()

	home := pathutil.Canon(t.TempDir(), "")
	p := config.Paths{UserHome: home}
	marker := "marker " + filepath.Join(home, "src", config.Marker)

	for _, tt := range []struct {
		account, source, want string
		known                 bool
	}{
		{"work", marker, "Runs as work (pinned in " + filepath.Join("~", "src") + ").", true},
		{"work", "route", "Runs as work (by a route).", true},
		{"work", "route *", "Runs as work (the default account).", true},
		{"gone", "route", "gone (by a route), which is not an account.", false},
		{"", "", "No account: ", false},
	} {
		got := FromRouted(core.Routed{Dir: home, Account: tt.account, Source: tt.source}, p, []config.Account{{Name: "work"}})
		if !strings.HasPrefix(got.Text, tt.want) || got.Known != tt.known || got.Dir != home {
			t.Errorf("%q by %q = %+v, want %q", tt.account, tt.source, got, tt.want)
		}
	}
}
