package pathutil

import (
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

func TestExpand(t *testing.T) {
	t.Parallel()

	home := filepath.Join(string(filepath.Separator)+"h", "me")
	tests := []struct{ in, want string }{
		{"~", home},
		{"~/DEV/x", filepath.Join(home, "DEV", "x")},
		{"~user/x", "~user/x"},
		{"/abs/~/x", "/abs/~/x"},
		{"", ""},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			if got := Expand(tt.in, home); got != tt.want {
				t.Errorf("Expand(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestCanon(t *testing.T) {
	t.Parallel()

	root := realTemp(t)
	target := filepath.Join(root, "real")
	mustMkdir(t, target)

	link := filepath.Join(root, "link")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}

	tests := []struct{ name, in, want string }{
		{"existing dir", target, target},
		{"trailing separator", target + string(filepath.Separator), target},
		{"symlink resolved", link, target},
		{"tilde", "~/real", target},
		{"missing kept", filepath.Join(root, "nope") + string(filepath.Separator), filepath.Join(root, "nope")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Canon(tt.in, root); got != tt.want {
				t.Errorf("Canon(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestUnder(t *testing.T) {
	t.Parallel()

	type tc struct {
		name, dir, prefix string
		want              bool
	}

	tests := []tc{
		{"same", "/a/b", "/a/b", true},
		{"child", "/a/b/c", "/a/b", true},
		{"sibling with same start", "/a/bc", "/a/b", false},
		{"parent", "/a", "/a/b", false},
		{"root prefix", "/a/b", "/", true},
		{"trailing separator", "/a/b/c", "/a/b/", true},
	}
	if runtime.GOOS == "windows" {
		tests = []tc{
			{"same", `C:\a\b`, `C:\a\b`, true},
			{"child", `C:\a\b\c`, `C:\a\b`, true},
			{"case folded", `c:\A\B\c`, `C:\a\b`, true},
			{"forward slashes", `C:/a/b/c`, `C:\a\b`, true},
			{"sibling", `C:\a\bc`, `C:\a\b`, false},
			{"drive root", `C:\a`, `C:\`, true},
			{"other drive", `D:\a\b`, `C:\a`, false},
			{"unc", `\\srv\share\x\y`, `\\srv\share\x`, true},
		}
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := Under(filepath.FromSlash(tt.dir), filepath.FromSlash(tt.prefix)); got != tt.want {
				t.Errorf("Under(%q, %q) = %v, want %v", tt.dir, tt.prefix, got, tt.want)
			}
		})
	}
}

func TestParents(t *testing.T) {
	t.Parallel()

	in, want := "/a/b/c", []string{"/a/b/c", "/a/b", "/a", "/"}
	if runtime.GOOS == "windows" {
		in, want = `C:\a\b`, []string{`C:\a\b`, `C:\a`, `C:\`}
	}

	if got := Parents(in); !slices.Equal(got, want) {
		t.Errorf("Parents(%q) = %q, want %q", in, got, want)
	}
}

func realTemp(t *testing.T) string {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	return dir
}

func mustMkdir(t *testing.T, dir string) {
	t.Helper()

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
}
