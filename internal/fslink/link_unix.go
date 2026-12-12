//go:build !windows

package fslink

import "io/fs"

const (
	foldCase     = false
	copyFallback = false // symlinks always work for the owner on Unix
)

func (l Linker) linkDir(target, link string) (Kind, error) {
	if err := l.mkSymlink(target, link); err != nil {
		return 0, err
	}

	return Symlink, nil
}

func isJunction(string, fs.FileInfo) bool { return false }
