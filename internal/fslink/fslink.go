// Package fslink links the hub's shared entries into account dirs on every OS: symlinks on Unix; on Windows
// junctions for directories (no privilege needed) and, for files, a symlink when allowed (Developer Mode or admin)
// else a copy the caller records and refreshes (hardlinks break on atomic saves, phase 0 S4).
package fslink

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Kind is how a link was made.
type Kind int

// Kinds of link.
const (
	Symlink Kind = iota + 1
	Junction
	Copy
)

func (k Kind) String() string {
	switch k {
	case Symlink:
		return "symlink"
	case Junction:
		return "junction"
	case Copy:
		return "copy"
	default:
		return "unknown"
	}
}

// ErrNotLink is returned by Remove for a path that is not a symlink or junction.
var ErrNotLink = errors.New("not a link")

// Linker creates links. The zero value uses the OS; tests may replace symlink to force the copy fallback.
type Linker struct {
	symlink func(oldname, newname string) error
}

func (l Linker) mkSymlink(oldname, newname string) error {
	if l.symlink != nil {
		return l.symlink(oldname, newname)
	}

	return os.Symlink(oldname, newname)
}

// LinkDir makes link point at the directory target (absolute). The parent of link must exist.
func (l Linker) LinkDir(target, link string) (Kind, error) {
	if !filepath.IsAbs(target) {
		return 0, fmt.Errorf("link target must be absolute: %s", target)
	}

	return l.linkDir(target, link)
}

// LinkFile makes link show the file target (absolute): a symlink, or a copy where symlinks are not allowed.
func (l Linker) LinkFile(target, link string) (Kind, error) {
	if !filepath.IsAbs(target) {
		return 0, fmt.Errorf("link target must be absolute: %s", target)
	}

	err := l.mkSymlink(target, link)
	if err == nil {
		return Symlink, nil
	}

	if !copyFallback {
		return 0, err
	}

	if err := CopyFile(target, link); err != nil {
		return 0, err
	}

	return Copy, nil
}

// CopiesFiles reports whether LinkFile may fall back to a copy on this OS (Windows without symlink rights).
func CopiesFiles() bool { return copyFallback }

// IsLink reports whether path is a symlink or a junction (not what it points at).
func IsLink(path string) bool {
	st, err := os.Lstat(path)
	if err != nil {
		return false
	}

	return st.Mode()&fs.ModeSymlink != 0 || isJunction(path, st)
}

// Points reports whether link resolves to the same file or directory as target. It compares identity
// (os.SameFile), not path strings: on Windows the same place can be spelled with short (8.3) or long names.
func Points(link, target string) bool {
	a, err := os.Stat(link)
	if err != nil {
		return false
	}

	b, err := os.Stat(target)

	return err == nil && os.SameFile(a, b)
}

// Remove deletes the link itself, never what it points at. It refuses anything that is not a link.
func Remove(link string) error {
	if !IsLink(link) {
		return fmt.Errorf("%s: %w", link, ErrNotLink)
	}

	return os.Remove(link)
}

// CopyFile copies target's content and permission bits to dst, replacing dst atomically.
func CopyFile(target, dst string) (err error) {
	src, err := os.Open(target) // #nosec G304 -- hub entries klauds manages
	if err != nil {
		return err
	}
	defer func() { _ = src.Close() }()

	st, err := src.Stat()
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(dst), "."+filepath.Base(dst)+".tmp*")
	if err != nil {
		return err
	}

	defer func() {
		if err != nil {
			_ = os.Remove(tmp.Name())
		}
	}()

	if _, err = io.Copy(tmp, src); err != nil {
		_ = tmp.Close()

		return err
	}

	if err = tmp.Close(); err != nil {
		return err
	}

	if err = os.Chmod(tmp.Name(), st.Mode().Perm()); err != nil {
		return err
	}

	return os.Rename(tmp.Name(), dst)
}
