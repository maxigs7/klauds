package hubsync

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/ojson"
)

// Account is a registered account and the config dir Claude Code uses for it (the hub for a "default" one).
type Account struct {
	Name string
	Dir  string
}

// Options configure a run.
type Options struct {
	Home     string // klauds config home: settings.shared.json, state/, backups/
	UserHome string
	Hub      string // ~/.claude
	HubState string // ~/.claude.json, the hub's state file
	Out      io.Writer
	Dry      bool
	Now      time.Time // backup stamp
	Claude   string    // real claude binary for `claude mcp` / `claude auth logout`; "" fails only when needed
	Environ  []string  // environment for claude
	// Running lists the pids of the Claude sessions open on a config dir; nil means none can be seen.
	Running func(dir string) []int
	GOOS    string // the OS whose login hints to print (runtime.GOOS)
}

// Syncer runs sync and init-shared (Ctx in claude_sync.py).
type Syncer struct {
	home, userHome, hub, hubState string
	out                           io.Writer
	dry                           bool
	stamp                         string
	claude                        string
	environ                       []string
	running                       func(dir string) []int
	goos                          string
	changes                       int
}

// New starts a run.
func New(o Options) *Syncer {
	return &Syncer{
		home: o.Home, userHome: o.UserHome, hub: filepath.Clean(o.Hub), hubState: o.HubState, out: o.Out, dry: o.Dry,
		stamp: o.Now.Format("20060102-150405"), claude: o.Claude, environ: o.Environ, running: o.Running, goos: o.GOOS,
	}
}

func (s *Syncer) printf(format string, a ...any) { _, _ = fmt.Fprintf(s.out, format+"\n", a...) }

// act announces msg ("  would ..." on a dry run), counts it, and reports whether to go ahead.
func (s *Syncer) act(msg string) bool {
	if s.dry {
		s.printf("  would %s", msg)
	} else {
		s.printf("  %s", msg)
	}

	s.changes++

	return !s.dry
}

// tilde shows a path under the user's home as ~/...
func (s *Syncer) tilde(p string) string {
	if strings.HasPrefix(p, s.userHome+string(filepath.Separator)) {
		return "~" + p[len(s.userHome):]
	}

	return p
}

func (s *Syncer) isHub(dir string) bool { return filepath.Clean(dir) == s.hub }

func (s *Syncer) statePath(account string) string {
	return filepath.Join(s.home, "state", account+".json")
}

// importLine is the @import every account's CLAUDE.md gets: ~/.claude/CLAUDE.md, or the hub's absolute path.
func (s *Syncer) importLine() string {
	hub := s.hub
	if strings.HasPrefix(hub, s.userHome+string(filepath.Separator)) {
		hub = "~" + hub[len(s.userHome):]
	}

	return "@" + filepath.ToSlash(hub) + "/CLAUDE.md"
}

// Sync brings every account (or only the named one) and, on a full run, the hub in line with the shared files.
func (s *Syncer) Sync(ctx context.Context, accounts []Account, only string) error {
	for _, a := range accounts {
		if only != "" && a.Name != only {
			continue
		}

		s.printf("[%s] %s", a.Name, strings.ReplaceAll(a.Dir, s.userHome, "~"))

		if err := s.syncAccount(ctx, a.Name, a.Dir, !s.isHub(a.Dir)); err != nil {
			return err
		}
	}

	if only == "" && !slices.ContainsFunc(accounts, func(a Account) bool { return s.isHub(a.Dir) }) {
		s.printf("[hub] %s (Claude Desktop, VS Code panel)", strings.ReplaceAll(s.hub, s.userHome, "~"))

		if err := s.syncAccount(ctx, "_hub", s.hub, false); err != nil {
			return err
		}
	}

	if s.dry {
		s.printf("dry run: nothing written")
	} else {
		s.printf("done (%d changes)", s.changes)
	}

	return nil
}

// syncAccount runs every step for one config dir; shareHub adds the steps that point it at the hub.
func (s *Syncer) syncAccount(ctx context.Context, name, dir string, shareHub bool) error {
	if !s.dry {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return err
		}
	}

	state, err := loadObject(s.statePath(name))
	if err != nil {
		return err
	}

	steps := []func() error{
		func() error { return s.syncSettings(name, dir, state) },
		func() error { return s.syncMCP(ctx, dir, state) },
	}

	if shareHub {
		steps = append([]func() error{
			func() error { return s.syncLinks(dir, state) },
			func() error { return s.syncClaudeMD(name, dir) },
			func() error { return s.syncIDE(name, dir) },
			func() error { return s.syncHistory(dir) },
		}, steps...)
	}

	for _, step := range steps {
		if err := step(); err != nil {
			return err
		}
	}

	if s.dry {
		return nil
	}

	return writeJSON(s.statePath(name), state)
}

// syncSettings merges settings.shared.json (+ settings.<account>.json) into settings.json, first taking out
// what the shared files listed last time and no longer do.
func (s *Syncer) syncSettings(name, dir string, state *ojson.Object) error {
	desired, err := s.desiredSettings(name)
	if err != nil || desired == nil {
		return err
	}

	path := filepath.Join(dir, "settings.json")

	current, err := loadObject(path)
	if err != nil {
		return err
	}

	prev := ojson.NewObject()
	if p, ok := state.Get("settings"); ok {
		if prev, err = asObject(p, "state settings"); err != nil {
			return err
		}
	}

	result, _ := ojson.Clone(current).(*ojson.Object)
	RemoveFrom(result, Subtract(prev, desired))
	MergeInto(result, desired)

	if !ojson.Equal(result, current) && s.act("update settings.json: "+strings.Join(changedKeys(result, current), ", ")) {
		if err := s.writeBackedUp(name, path, "settings.json", result); err != nil {
			return err
		}
	}

	state.Set("settings", desired)

	return nil
}

// desiredSettings is settings.shared.json with settings.<account>.json merged in; nil (and a note) without the
// shared file.
func (s *Syncer) desiredSettings(name string) (*ojson.Object, error) {
	sharedPath := filepath.Join(s.home, "settings.shared.json")

	v, ok, err := loadJSON(sharedPath)
	if err != nil {
		return nil, err
	}

	if !ok || v == nil {
		s.printf("  skip settings: no settings.shared.json (run: klauds init-shared)")

		return nil, nil
	}

	shared, err := asObject(v, sharedPath)
	if err != nil {
		return nil, err
	}

	desired, _ := ojson.Clone(shared).(*ojson.Object)

	own, err := loadObject(filepath.Join(s.home, "settings."+name+".json"))
	if err != nil {
		return nil, err
	}

	MergeInto(desired, own)

	return desired, nil
}

// writeBackedUp backs path up (when it exists) and writes v there.
func (s *Syncer) writeBackedUp(account, path, rel string, v any) error {
	if exists(path) {
		if err := s.backup(account, path, rel); err != nil {
			return err
		}
	}

	return writeJSON(path, v)
}

// changedKeys are the top-level keys whose values differ (a missing key reads as null), sorted.
func changedKeys(a, b *ojson.Object) []string {
	var out []string

	for _, k := range append(a.Keys(), b.Keys()...) {
		av, _ := a.Get(k)
		bv, _ := b.Get(k)

		if !ojson.Equal(av, bv) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}

	slices.Sort(out)

	return out
}
