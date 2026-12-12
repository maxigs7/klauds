package hubsync

import (
	"path/filepath"
	"slices"

	"github.com/maxigs7/klauds/internal/ojson"
	"github.com/maxigs7/klauds/internal/pyjson"
)

// InitShared seeds settings.shared.json and mcp.shared.json with what every existing account (and the hub)
// already agrees on. Existing files stay unless force.
func (s *Syncer) InitShared(accounts []Account, force bool) error {
	var dirs []string

	for _, a := range accounts {
		if isDir(a.Dir) {
			dirs = append(dirs, a.Dir)
		}
	}

	if !slices.ContainsFunc(dirs, s.isHub) && isDir(s.hub) {
		dirs = append(dirs, s.hub)
	}

	if err := s.initSettings(dirs, force); err != nil {
		return err
	}

	return s.initMCP(dirs, force)
}

func (s *Syncer) initSettings(dirs []string, force bool) error {
	out := filepath.Join(s.home, "settings.shared.json")

	var present []any

	for _, d := range dirs {
		v, ok, err := loadJSON(filepath.Join(d, "settings.json"))
		if err != nil {
			return err
		}

		if ok && v != nil {
			present = append(present, v)
		}
	}

	if exists(out) && !force {
		s.printf("keep %s (--force regenerates)", out)

		return nil
	}

	if len(present) == 0 {
		return nil
	}

	shared := ojson.NewObject()

	if c := Common(present); c != nil {
		o, err := asObject(c, "settings.json")
		if err != nil {
			return err
		}

		shared = o
	}

	s.printf("settings identical in %d accounts: %s", len(present), sortedKeys(shared))

	if s.act("write " + out) {
		return writeJSON(out, shared)
	}

	return nil
}

func (s *Syncer) initMCP(dirs []string, force bool) error {
	out := filepath.Join(s.home, "mcp.shared.json")

	servers := make([]*ojson.Object, 0, len(dirs))

	for _, d := range dirs {
		srv, err := s.userServers(d)
		if err != nil {
			return err
		}

		servers = append(servers, srv)
	}

	if exists(out) && !force {
		s.printf("keep %s (--force regenerates)", out)

		return nil
	}

	if len(servers) == 0 {
		return nil
	}

	same := ojson.NewObject()

	for _, k := range servers[0].Keys() {
		v, _ := servers[0].Get(k)
		if everyHas(servers[1:], k, normalizeMCP(v)) {
			same.Set(k, normalizeMCP(v))
		}
	}

	s.printf("MCP servers identical in %d accounts: %s", len(servers), sortedKeys(same))

	if !s.act("write " + out) {
		return nil
	}

	doc := ojson.NewObject()
	doc.Set("mcpServers", same)

	return writeJSON(out, doc)
}

func everyHas(servers []*ojson.Object, k string, want any) bool {
	for _, o := range servers {
		v, ok := o.Get(k)
		if !ok || !ojson.Equal(normalizeMCP(v), want) {
			return false
		}
	}

	return true
}

// sortedKeys is repr(sorted(d)).
func sortedKeys(o *ojson.Object) string {
	keys := o.Keys()
	slices.Sort(keys)

	return pyjson.Repr(anyList(keys))
}
