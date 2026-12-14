package hubsync

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/maxigs7/klauds/internal/fslink"
)

// RefusalError is a reason a command does not run (sys.exit(msg) in claude_sync.py): printed as is, exit 1.
type RefusalError string

func (r RefusalError) Error() string { return string(r) }

// openPIDs lists the Claude sessions running on dir, as text.
func (s *Syncer) openPIDs(dir string) string {
	if s.running == nil {
		return ""
	}

	var pids []string
	for _, p := range s.running(dir) {
		pids = append(pids, strconv.Itoa(p))
	}

	return strings.Join(pids, " ")
}

// sessionGate refuses while the account has Claude sessions open; a dry run only notes them.
func (s *Syncer) sessionGate(name, dir string) error {
	pids := s.openPIDs(dir)
	if pids == "" {
		return nil
	}

	msg := "close Claude sessions of '" + name + "' first (pids: " + pids + ")"
	if !s.dry {
		return RefusalError(msg)
	}

	s.printf("  note: %s", msg)

	return nil
}

// merged counts what mergeTree did.
type merged struct {
	done, same int
	conflicts  []string
}

// mergeTree moves (or copies) every file of src into dst. Existing files are never overwritten: identical ones
// are counted, different ones reported as conflicts and left in src. Links in src are skipped.
func (s *Syncer) mergeTree(src, dst string, move bool) (merged, error) {
	var m merged

	if !isDir(src) {
		return m, nil
	}

	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if d.IsDir() || d.Type()&fs.ModeSymlink != 0 || fslink.IsLink(p) {
			return nil // links (to files or dirs) are neither moved nor walked
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		target := filepath.Join(dst, rel)

		switch {
		case !exists(target):
			m.done++

			if !s.dry {
				return transfer(p, target, move)
			}
		case sameContent(p, target):
			m.same++
		default:
			m.conflicts = append(m.conflicts, rel)
		}

		return nil
	})

	return m, err
}

// transfer moves or copies one file, making its parent dirs.
func transfer(src, dst string, move bool) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	st, err := os.Stat(src)
	if err != nil {
		return err
	}

	if !move {
		return copyFile(src, dst, st)
	}

	if err := os.Rename(src, dst); err == nil {
		return nil
	}

	if err := copyFile(src, dst, st); err != nil {
		return err
	}

	return os.Remove(src)
}

// moveAll is shutil.move of a file, link or tree: a rename, else a copy and a removal (another volume).
func moveAll(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	if err := os.Rename(src, dst); err == nil {
		return nil
	} else if errors.Is(err, fs.ErrNotExist) {
		return err
	}

	st, err := os.Lstat(src)
	if err != nil {
		return err
	}

	switch {
	case st.Mode()&fs.ModeSymlink != 0:
		err = copyLink(src, dst)
	case st.IsDir():
		err = copyTree(src, dst)
	default:
		err = copyFile(src, dst, st)
	}

	if err != nil {
		return err
	}

	return os.RemoveAll(src)
}

func (s *Syncer) report(label, verb, dst string, m merged) {
	s.printf("  %s: %s %d files into %s, %d identical, %d conflicts", label, verb, m.done, s.tilde(dst), m.same, len(m.conflicts))

	for _, c := range m.conflicts[:min(20, len(m.conflicts))] {
		s.printf("    conflict %s: hub copy kept", c)
	}

	if len(m.conflicts) > 20 {
		s.printf("    … %d more", len(m.conflicts)-20)
	}
}

// ShareHistory moves the account's projects/ and file-history/ into the hub's and links them there, so every
// account resumes every session. Files the hub already has differently stay in backups.
func (s *Syncer) ShareHistory(accounts []Account, name string) error {
	acct, ok := lastAccount(accounts, name)
	if !ok {
		return RefusalError("unknown account '" + name + "'")
	}

	if s.isHub(acct) {
		return RefusalError("'" + name + "' is the hub; its history is the shared store")
	}

	if err := s.sessionGate(name, acct); err != nil {
		return err
	}

	s.printf("[%s]", name)

	for _, d := range historyDir {
		if err := s.shareDir(name, acct, d); err != nil {
			return err
		}
	}

	return nil
}

func (s *Syncer) shareDir(name, acct, d string) error {
	hubD, src := filepath.Join(s.hub, d), filepath.Join(acct, d)

	if fslink.IsLink(src) && samePlace(src, hubD) {
		s.printf("  %s/ already shared", d)

		return nil
	}

	if !fslink.IsLink(src) {
		m, err := s.mergeTree(src, hubD, true)
		if err != nil {
			return err
		}

		s.report(d, "move", hubD, m)
	}

	if !s.act("replace " + s.tilde(src) + " with a symlink to " + s.tilde(hubD)) {
		return nil
	}

	if lexists(src) {
		keep := filepath.Join(s.home, "backups", s.stamp, name, d)
		if err := moveAll(src, keep); err != nil {
			return err
		}

		s.printf("  leftovers backed up to %s", s.tilde(keep))
	}

	if err := os.MkdirAll(hubD, 0o750); err != nil {
		return err
	}

	_, err := fslink.Linker{}.LinkDir(hubD, src)

	return err
}

// ImportHistory copies the history of an old config dir (no longer an account) into the hub; the source stays.
func (s *Syncer) ImportHistory(srcRoot string) error {
	if samePlace(srcRoot, s.hub) {
		return RefusalError("that is the hub itself")
	}

	if !isDir(srcRoot) {
		return RefusalError("not a directory: " + s.tilde(srcRoot))
	}

	if pids := s.openPIDs(srcRoot); pids != "" {
		s.printf("  note: Claude sessions still use %s (pids: %s); their newest lines may be missed", s.tilde(srcRoot), pids)
	}

	s.printf("[import] %s (copy; the source is left untouched)", s.tilde(srcRoot))

	verb := "copy"
	if s.dry {
		verb = "would copy"
	}

	for _, d := range historyDir {
		src := filepath.Join(srcRoot, d)
		if fslink.IsLink(src) {
			s.printf("  %s/ is a symlink to %s; skipped", d, readlink(src))

			continue
		}

		m, err := s.mergeTree(src, filepath.Join(s.hub, d), false)
		if err != nil {
			return err
		}

		s.report(d, verb, filepath.Join(s.hub, d), m)
	}

	if s.dry {
		s.printf("dry run: nothing written")
	}

	return nil
}

// lastAccount is dict(accounts)[name]: the last line of that name wins.
func lastAccount(accounts []Account, name string) (string, bool) {
	dir, ok := "", false

	for _, a := range accounts {
		if a.Name == name {
			dir, ok = a.Dir, true
		}
	}

	return dir, ok
}
