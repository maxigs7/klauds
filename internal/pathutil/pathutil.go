// Package pathutil canonicalizes and compares paths the way routes and markers need, on every OS.
package pathutil

import (
	"os"
	"path/filepath"
	"strings"
)

// Expand replaces a leading "~" or "~/" (also "~\" on Windows) with home. Other paths are returned unchanged.
func Expand(p, home string) string {
	if p == "~" {
		return home
	}

	if strings.HasPrefix(p, "~/") || (filepath.Separator == '\\' && strings.HasPrefix(p, `~\`)) {
		return filepath.Join(home, p[2:])
	}

	return p
}

// Canon returns the absolute, symlink-free path of an existing directory (like `pwd -P`), or the expanded and
// cleaned path when it is not an existing directory.
func Canon(p, home string) string {
	p = Expand(p, home)

	if st, err := os.Stat(p); err == nil && st.IsDir() {
		if abs, err := filepath.Abs(p); err == nil {
			if resolved, err := filepath.EvalSymlinks(abs); err == nil {
				return resolved
			}

			return abs
		}
	}

	return filepath.Clean(p)
}

// Under reports whether dir is prefix or inside it. Both should be canonical. Comparison folds case and
// separators on Windows.
func Under(dir, prefix string) bool {
	dir, prefix = filepath.Clean(dir), filepath.Clean(prefix)
	if foldCase {
		dir, prefix = strings.ToLower(dir), strings.ToLower(prefix)
	}

	if dir == prefix {
		return true
	}

	if !strings.HasSuffix(prefix, string(filepath.Separator)) {
		prefix += string(filepath.Separator)
	}

	return strings.HasPrefix(dir, prefix)
}

// Parents returns dir and each of its parents up to the root of its volume, nearest first.
func Parents(dir string) []string {
	dir = filepath.Clean(dir)
	out := []string{dir}

	for {
		parent := filepath.Dir(dir)
		if parent == dir {
			return out
		}

		out = append(out, parent)
		dir = parent
	}
}
