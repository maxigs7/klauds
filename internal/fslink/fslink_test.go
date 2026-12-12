package fslink

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func setup(t *testing.T) (hub, acct string) {
	t.Helper()

	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}

	hub, acct = filepath.Join(root, "hub"), filepath.Join(root, "acct")
	for _, d := range []string{filepath.Join(hub, "skills", "demo"), acct} {
		if err := os.MkdirAll(d, 0o750); err != nil {
			t.Fatal(err)
		}
	}

	write(t, filepath.Join(hub, "skills", "demo", "SKILL.md"), "v1")
	write(t, filepath.Join(hub, "commands-x.md"), "cmd")

	return hub, acct
}

func write(t *testing.T, p, s string) {
	t.Helper()

	if err := os.WriteFile(p, []byte(s), 0o600); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, p string) string {
	t.Helper()

	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}

	return string(b)
}

func TestLinkDir(t *testing.T) {
	t.Parallel()

	hub, acct := setup(t)
	target := filepath.Join(hub, "skills", "demo")
	link := filepath.Join(acct, "demo")

	kind, err := Linker{}.LinkDir(target, link)
	if err != nil {
		t.Fatal(err)
	}

	want := Symlink
	if runtime.GOOS == "windows" {
		want = Junction
	}

	if kind != want {
		t.Errorf("kind = %v, want %v", kind, want)
	}

	if !IsLink(link) || !Points(link, target) {
		t.Fatalf("IsLink=%v Points=%v", IsLink(link), Points(link, target))
	}

	if got := read(t, filepath.Join(link, "SKILL.md")); got != "v1" {
		t.Errorf("read through link = %q", got)
	}

	write(t, filepath.Join(target, "SKILL.md"), "v2")

	if got := read(t, filepath.Join(link, "SKILL.md")); got != "v2" {
		t.Errorf("hub edit not visible through link: %q", got)
	}

	if err := Remove(link); err != nil {
		t.Fatal(err)
	}

	if _, err := os.Lstat(link); !os.IsNotExist(err) {
		t.Errorf("link still there: %v", err)
	}

	if got := read(t, filepath.Join(target, "SKILL.md")); got != "v2" {
		t.Errorf("target damaged by Remove: %q", got)
	}
}

func TestLinkDirRelativeTarget(t *testing.T) {
	t.Parallel()

	_, acct := setup(t)
	if _, err := (Linker{}).LinkDir("relative", filepath.Join(acct, "x")); err == nil {
		t.Error("relative target accepted")
	}
}

func TestLinkFile(t *testing.T) {
	t.Parallel()

	hub, acct := setup(t)
	target := filepath.Join(hub, "commands-x.md")
	link := filepath.Join(acct, "commands-x.md")

	kind, err := Linker{}.LinkFile(target, link)
	if err != nil {
		t.Fatal(err)
	}

	if kind != Symlink && kind != Copy {
		t.Fatalf("kind = %v", kind)
	}

	if got := read(t, link); got != "cmd" {
		t.Errorf("content = %q", got)
	}

	if kind == Symlink && !IsLink(link) {
		t.Error("symlink not detected")
	}
}

func TestLinkFileCopyFallback(t *testing.T) {
	t.Parallel()

	hub, acct := setup(t)
	target := filepath.Join(hub, "commands-x.md")
	link := filepath.Join(acct, "commands-x.md")
	denied := errors.New("a required privilege is not held by the client")

	kind, err := Linker{symlink: func(string, string) error { return denied }}.LinkFile(target, link)
	if runtime.GOOS != "windows" {
		if !errors.Is(err, denied) {
			t.Errorf("unix should not fall back to a copy: %v %v", kind, err)
		}

		return
	}

	if err != nil || kind != Copy {
		t.Fatalf("kind = %v, err = %v; want a copy", kind, err)
	}

	if IsLink(link) || read(t, link) != "cmd" {
		t.Errorf("copy wrong: link=%v content=%q", IsLink(link), read(t, link))
	}

	if err := Remove(link); !errors.Is(err, ErrNotLink) {
		t.Errorf("Remove(copy) = %v, want ErrNotLink", err)
	}
}

func TestRemoveRefusesRealDir(t *testing.T) {
	t.Parallel()

	hub, _ := setup(t)
	if err := Remove(filepath.Join(hub, "skills")); !errors.Is(err, ErrNotLink) {
		t.Errorf("Remove(real dir) = %v", err)
	}

	if _, err := os.Stat(filepath.Join(hub, "skills", "demo", "SKILL.md")); err != nil {
		t.Errorf("real dir damaged: %v", err)
	}
}

func TestCopyFileReplaces(t *testing.T) {
	t.Parallel()

	hub, acct := setup(t)
	dst := filepath.Join(acct, "c.md")
	write(t, dst, "old")

	if err := CopyFile(filepath.Join(hub, "commands-x.md"), dst); err != nil {
		t.Fatal(err)
	}

	if got := read(t, dst); got != "cmd" {
		t.Errorf("content = %q", got)
	}

	entries, _ := os.ReadDir(acct)
	if len(entries) != 1 {
		t.Errorf("temp files left: %v", entries)
	}
}

func TestKindString(t *testing.T) {
	t.Parallel()

	for k, want := range map[Kind]string{Symlink: "symlink", Junction: "junction", Copy: "copy", 0: "unknown"} {
		if k.String() != want {
			t.Errorf("%d.String() = %q", k, k.String())
		}
	}
}
