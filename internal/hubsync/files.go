package hubsync

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/maxigs7/klauds/internal/ojson"
)

// loadJSON is load_json: the decoded file, or ok=false when it does not exist.
func loadJSON(path string) (v any, ok bool, err error) {
	b, err := os.ReadFile(path) // #nosec G304 -- klauds and Claude Code config files
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}

	if err != nil {
		return nil, false, err
	}

	v, err = ojson.Decode(b)
	if err != nil {
		return nil, false, fmt.Errorf("%s: %w", path, err)
	}

	return v, true, nil
}

// loadObject reads a JSON object file; a missing file is an empty object.
func loadObject(path string) (*ojson.Object, error) {
	v, ok, err := loadJSON(path)
	if err != nil || !ok {
		return ojson.NewObject(), err
	}

	return asObject(v, path)
}

func asObject(v any, what string) (*ojson.Object, error) {
	o, ok := v.(*ojson.Object)
	if !ok {
		return nil, fmt.Errorf("%s: not a JSON object", what)
	}

	return o, nil
}

// writeJSON is write_json: indent=2, non-ASCII kept, a trailing newline, replaced atomically. An existing file
// keeps its mode; a new one is private to the user.
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	mode := fs.FileMode(0o600)
	if st, err := os.Stat(path); err == nil {
		mode = st.Mode().Perm()
	}

	tmp := path + ".klauds.tmp"
	if err := os.WriteFile(tmp, ojson.Indent(v), mode); err != nil { // #nosec G306 -- keeps the file's own mode
		return err
	}

	if err := os.Chmod(tmp, mode); err != nil {
		_ = os.Remove(tmp)

		return err
	}

	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)

		return err
	}

	return nil
}

// backup copies path (a link as a link, a dir as a tree) to <config home>/backups/<stamp>/<account>/<rel>.
func (s *Syncer) backup(account, path, rel string) error {
	dst := filepath.Join(s.home, "backups", s.stamp, account, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	st, err := os.Lstat(path)
	if err != nil {
		return err
	}

	switch {
	case st.Mode()&fs.ModeSymlink != 0:
		return copyLink(path, dst)
	case st.IsDir():
		return copyTree(path, dst)
	default:
		return copyFile(path, dst, st)
	}
}

// copyFile is shutil.copy2: content, mode and modification time.
func copyFile(src, dst string, st fs.FileInfo) error {
	b, err := os.ReadFile(src) // #nosec G304 -- a config file being backed up
	if err != nil {
		return err
	}

	if err := os.WriteFile(dst, b, st.Mode().Perm()); err != nil { // #nosec G306 G703 -- a backup keeps the file's mode
		return err
	}

	return os.Chtimes(dst, st.ModTime(), st.ModTime())
}

// copyLink recreates a symlink; where links cannot be made (Windows without the right) it copies what it shows.
func copyLink(src, dst string) error {
	target, err := os.Readlink(src)
	if err != nil {
		return err
	}

	_ = os.Remove(dst)

	if err := os.Symlink(target, dst); err == nil {
		return nil
	}

	st, err := os.Stat(src)
	if err != nil {
		return err
	}

	if st.IsDir() {
		return copyTree(src, dst)
	}

	return copyFile(src, dst, st)
}

// copyTree is shutil.copytree(symlinks=True).
func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}

		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}

		out := filepath.Join(dst, rel)

		st, err := d.Info()
		if err != nil {
			return err
		}

		switch {
		case d.Type()&fs.ModeSymlink != 0:
			return copyLink(p, out)
		case d.IsDir():
			return os.MkdirAll(out, st.Mode().Perm()|0o700)
		default:
			return copyFile(p, out, st)
		}
	})
}

// sameContent is filecmp.cmp(shallow=False) for two regular files.
func sameContent(a, b string) bool {
	sa, errA := os.Stat(a)
	sb, errB := os.Stat(b)

	if errA != nil || errB != nil || !sa.Mode().IsRegular() || !sb.Mode().IsRegular() || sa.Size() != sb.Size() {
		return false
	}

	ca, errA := os.ReadFile(a) // #nosec G304 -- hub and account files
	cb, errB := os.ReadFile(b) // #nosec G304 -- hub and account files

	return errA == nil && errB == nil && bytes.Equal(ca, cb)
}

func isDir(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.IsDir()
}

func isFile(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.Mode().IsRegular()
}

func exists(p string) bool {
	_, err := os.Stat(p)

	return err == nil
}

func lexists(p string) bool {
	_, err := os.Lstat(p)

	return err == nil
}

// splitLines is str.splitlines().
func splitLines(s string) []string {
	var out []string

	start := 0

	for i := 0; i < len(s); {
		r, n := utf8.DecodeRuneInString(s[i:])

		brk := 0

		switch r {
		case '\r':
			brk = 1
			if i+1 < len(s) && s[i+1] == '\n' {
				brk = 2
			}
		case '\n', '\v', '\f', 0x1c, 0x1d, 0x1e, 0x85, 0x2028, 0x2029:
			brk = n
		}

		if brk == 0 {
			i += n

			continue
		}

		out = append(out, s[start:i])
		i += brk
		start = i
	}

	if start < len(s) {
		out = append(out, s[start:])
	}

	return out
}

// pyStrip is str.strip().
func pyStrip(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return unicode.IsSpace(r) || (r >= 0x1c && r <= 0x1f) })
}
