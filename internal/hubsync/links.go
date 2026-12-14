package hubsync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/fslink"
	"github.com/maxigs7/klauds/internal/ojson"
)

var (
	containers = []string{"skills", "agents", "commands", "output-styles"}
	skipNames  = map[string]bool{"synced": true, ".trash": true, ".DS_Store": true} // synced = per-account claude.ai skills
	historyDir = []string{"projects", "file-history"}
)

// realPath is os.path.realpath: links resolved as far as they go, also when the last one dangles.
func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}

	for range 40 {
		target, err := os.Readlink(p)
		if err != nil {
			break
		}

		if !filepath.IsAbs(target) {
			target = filepath.Join(filepath.Dir(p), target)
		}

		p = filepath.Clean(target)
	}

	if dir, err := filepath.EvalSymlinks(filepath.Dir(p)); err == nil {
		return filepath.Join(dir, filepath.Base(p))
	}

	return p
}

// samePlace is realpath(a) == realpath(b), by identity where both exist (Windows short names).
func samePlace(a, b string) bool {
	return fslink.Points(a, b) || realPath(a) == realPath(b)
}

// desiredLink is what an account entry should point at: where a linked hub entry leads, else the entry itself.
func desiredLink(hubEntry string) string {
	if fslink.IsLink(hubEntry) {
		return realPath(hubEntry)
	}

	return hubEntry
}

// makeLink links dst to target: a symlink, a junction for a directory on Windows, a copy where needed.
func makeLink(target, dst string) error {
	if isDir(target) {
		_, err := fslink.Linker{}.LinkDir(target, dst)

		return err
	}

	_, err := fslink.Linker{}.LinkFile(target, dst)

	return err
}

func readlink(p string) string {
	t, _ := os.Readlink(p)

	return t
}

// stringList reads a state list of names.
func stringList(state *ojson.Object, key string) []string {
	v, _ := state.Get(key)
	l, _ := v.([]any)

	out := make([]string, 0, len(l))

	for _, e := range l {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}

	return out
}

func anyList(names []string) []any {
	out := make([]any, len(names))
	for i, n := range names {
		out[i] = n
	}

	return out
}

// syncLinks mirrors the hub's skills, agents, commands and output styles into the account as links. Entries the
// account has of its own stay; links sync made for entries gone from the hub go.
func (s *Syncer) syncLinks(dir string, state *ojson.Object) error {
	managed := stringList(state, "links")
	now := map[string]bool{}

	for _, cont := range containers {
		hubC, accC := filepath.Join(s.hub, cont), filepath.Join(dir, cont)
		if !isDir(hubC) {
			continue
		}

		if fslink.IsLink(accC) {
			if !samePlace(accC, hubC) {
				s.printf("  skip %s/: is a symlink to %s", cont, readlink(accC))
			}

			continue // else the whole container already points at the hub
		}

		entries, err := os.ReadDir(hubC)
		if err != nil {
			return err
		}

		for _, e := range entries {
			if skipNames[e.Name()] || strings.HasPrefix(e.Name(), ".") {
				continue
			}

			rel := cont + "/" + e.Name()

			ok, err := s.linkEntry(rel, desiredLink(filepath.Join(hubC, e.Name())), filepath.Join(accC, e.Name()), slices.Contains(managed, rel))
			if err != nil {
				return err
			}

			if ok {
				now[rel] = true
			}
		}
	}

	if err := s.unlinkGone(dir, managed, now); err != nil {
		return err
	}

	names := make([]string, 0, len(now))
	for rel := range now {
		names = append(names, rel)
	}

	slices.Sort(names)
	state.Set("links", anyList(names))

	return nil
}

// linkEntry links one hub entry into the account and reports whether sync owns the result.
func (s *Syncer) linkEntry(rel, want, dst string, managed bool) (bool, error) {
	if fslink.IsLink(dst) {
		return s.relinkEntry(rel, want, dst, managed)
	}

	if exists(dst) {
		if fslink.CopiesFiles() && managed && isFile(dst) {
			return s.refreshCopy(rel, want, dst)
		}

		s.printf("  keep %s: account-specific copy (delete it to share the hub's)", rel)

		return false, nil
	}

	if s.act("link " + rel + " -> " + want) {
		if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
			return false, err
		}

		if err := makeLink(want, dst); err != nil {
			return false, err
		}
	}

	return true, nil
}

// relinkEntry handles an account entry that is already a link: right, ours to repoint, or the account's own.
func (s *Syncer) relinkEntry(rel, want, dst string, managed bool) (bool, error) {
	if samePlace(dst, want) {
		return true, nil
	}

	if !managed && exists(dst) {
		s.printf("  keep %s: account-specific link -> %s", rel, readlink(dst))

		return false, nil
	}

	if s.act("relink " + rel + " -> " + want) {
		if err := fslink.Remove(dst); err != nil {
			return false, err
		}

		if err := makeLink(want, dst); err != nil {
			return false, err
		}
	}

	return true, nil
}

// refreshCopy keeps a file sync copied (Windows without symlinks) equal to the hub's.
func (s *Syncer) refreshCopy(rel, want, dst string) (bool, error) {
	if sameContent(dst, want) {
		return true, nil
	}

	if s.act("relink " + rel + " -> " + want) {
		if err := fslink.CopyFile(want, dst); err != nil {
			return false, err
		}
	}

	return true, nil
}

// unlinkGone removes the links sync made for entries no longer in the hub.
func (s *Syncer) unlinkGone(dir string, managed []string, now map[string]bool) error {
	gone := slices.Clone(managed)
	slices.Sort(gone)
	gone = slices.Compact(gone)

	for _, rel := range gone {
		if now[rel] {
			continue
		}

		dst := filepath.Join(dir, filepath.FromSlash(rel))

		ours := fslink.IsLink(dst) || (fslink.CopiesFiles() && isFile(dst))
		if !ours || !s.act("unlink "+rel+" (gone from hub)") {
			continue
		}

		if err := os.Remove(dst); err != nil {
			return err
		}
	}

	return nil
}

// syncIDE points the account's ide/ at the hub's, where VS Code announces each window (ide/*.lock), so a routed
// CLI finds the editor (/ide). Lock files already there move to the hub.
func (s *Syncer) syncIDE(name, dir string) error {
	hubIDE, dst := filepath.Join(s.hub, "ide"), filepath.Join(dir, "ide")

	if fslink.IsLink(dst) {
		if !samePlace(dst, hubIDE) {
			s.printf("  keep ide/: links to %s", readlink(dst))
		}

		return nil
	}

	if !s.act("link ide/ -> " + hubIDE) {
		return nil
	}

	if err := os.MkdirAll(hubIDE, 0o700); err != nil {
		return err
	}

	if isDir(dst) {
		if err := s.moveIDE(name, dst, hubIDE); err != nil {
			return err
		}
	}

	return makeLink(hubIDE, dst)
}

func (s *Syncer) moveIDE(name, dst, hubIDE string) error {
	entries, err := os.ReadDir(dst)
	if err != nil {
		return err
	}

	for _, e := range entries {
		if !exists(filepath.Join(hubIDE, e.Name())) {
			if err := os.Rename(filepath.Join(dst, e.Name()), filepath.Join(hubIDE, e.Name())); err != nil {
				return err
			}
		}
	}

	rest, err := os.ReadDir(dst)
	if err != nil {
		return err
	}

	if len(rest) == 0 {
		return os.Remove(dst)
	}

	if err := s.backup(name, dst, "ide"); err != nil {
		return err
	}

	return os.RemoveAll(dst)
}

// syncHistory keeps a fresh account's history (no projects/ or file-history/ yet) in the hub's; an account with
// history of its own opts in with share-history.
func (s *Syncer) syncHistory(dir string) error {
	for _, d := range historyDir {
		dst := filepath.Join(dir, d)
		if lexists(dst) {
			continue
		}

		hubD := filepath.Join(s.hub, d)
		if !s.act("link " + d + "/ -> " + s.tilde(hubD) + " (history kept in the hub)") {
			continue
		}

		if err := os.MkdirAll(hubD, 0o750); err != nil {
			return err
		}

		if err := makeLink(hubD, dst); err != nil {
			return err
		}
	}

	return nil
}
