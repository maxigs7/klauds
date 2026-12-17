package hubsync

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/fslink"
)

// pathFiles embed the config dir as an absolute path.
var pathFiles = []string{"settings.json", "plugins/installed_plugins.json", "plugins/known_marketplaces.json", ".claude.json"}

// keychainService is the macOS Keychain item Claude Code keeps a config dir's login in.
func keychainService(configDir string) string {
	sum := sha256.Sum256([]byte(configDir))

	return "Claude Code-credentials-" + hex.EncodeToString(sum[:])[:8]
}

// replacePath replaces old where it is a whole path or a path prefix: followed by /, ", \ or the end of the text
// (re.sub(re.escape(old) + r'(?=[/"\\]|$)', new) in Python, where $ also matches before a final newline).
func replacePath(text, old, newPath string) string {
	if old == "" {
		return text
	}

	var b strings.Builder

	i := 0

	for {
		j := strings.Index(text[i:], old)
		if j < 0 {
			break
		}

		j += i
		end := j + len(old)

		if end == len(text) || (end == len(text)-1 && text[end] == '\n') || strings.IndexByte(`/"\`, text[end]) >= 0 {
			b.WriteString(text[i:j])
			b.WriteString(newPath)

			i = end

			continue
		}

		b.WriteString(text[i : j+1])

		i = j + 1
	}

	b.WriteString(text[i:])

	return b.String()
}

// pathForms are the spellings of a path a config file may hold: as is and, for a Windows path, JSON-escaped
// (C:\\Users\\...) and with forward slashes (C:/Users/...).
func pathForms(p string) []string {
	if !strings.Contains(p, `\`) {
		return []string{p}
	}

	return []string{p, strings.ReplaceAll(p, `\`, `\\`), strings.ReplaceAll(p, `\`, "/")}
}

// rewritePaths replaces old with new in a file, in every spelling of pathForms, and reports whether it changed.
func rewritePaths(path, old, newPath string) (bool, error) {
	if !isFile(path) {
		return false, nil
	}

	b, err := os.ReadFile(path) // #nosec G304 -- a config file of the account being moved
	if err != nil {
		return false, err
	}

	text := string(b)

	out := text

	olds, news := pathForms(old), pathForms(newPath)
	for i := range olds {
		target := newPath
		if i < len(news) {
			target = news[i]
		}

		out = replacePath(out, olds[i], target)
	}

	if out == text {
		return false, nil
	}

	return true, os.WriteFile(path, []byte(out), 0o600) // #nosec G306 G703 -- the account's own file, its mode is kept
}

// mentions is `old in open(path).read()`: the dry-run check for a path rewrite.
func mentions(path, old string) bool {
	if !isFile(path) {
		return false
	}

	b, err := os.ReadFile(path) // #nosec G304 -- a config file of the account being moved
	if err != nil {
		return false
	}

	return slices.ContainsFunc(pathForms(old), func(p string) bool { return strings.Contains(string(b), p) })
}

// editLines rewrites a klauds config file line by line in place (its mode kept); edit returns the new line, or
// false to drop it.
func editLines(path string, edit func(line string, fields []string) (string, bool)) error {
	b, err := os.ReadFile(path) // #nosec G304 -- klauds' accounts / routes file
	if err != nil {
		return err
	}

	var out strings.Builder

	for _, line := range strings.SplitAfter(string(b), "\n") {
		if line == "" {
			continue
		}

		if l, keep := edit(line, config.Fields(line)); keep {
			out.WriteString(l)
		}
	}

	return os.WriteFile(path, []byte(out.String()), 0o600) // #nosec G306 -- existing file, its mode is kept
}

// Move relocates an account's config dir and points the accounts file at it. The default account (the hub)
// gets a dir of its own instead: its own parts are copied, shared content and history stay in the hub.
func (s *Syncer) Move(accounts []Account, name, target string) error {
	old, _ := lastAccount(accounts, name)

	newDir := filepath.Clean(target)
	if err := s.checkMoveTarget(name, old, newDir); err != nil {
		return err
	}

	s.printf("[%s] %s -> %s", name, s.tilde(old), s.tilde(newDir))

	var err error
	if s.isHub(old) {
		err = s.detachFromHub(newDir)
	} else {
		err = s.moveDir(name, old, newDir)
	}

	if err != nil {
		return err
	}

	if s.act("point '" + name + "' at " + s.tilde(newDir) + " in accounts") {
		err := editLines(filepath.Join(s.home, "accounts"), func(line string, f []string) (string, bool) {
			if len(f) > 0 && f[0] == name {
				return fmt.Sprintf("%-13s %s\n", name, s.tilde(newDir)), true
			}

			return line, true
		})
		if err != nil {
			return err
		}
	}

	s.moveHints(name, old, newDir)

	return nil
}

// checkMoveTarget refuses the account's own dir, a dir inside the hub and a non-empty one.
func (s *Syncer) checkMoveTarget(name, old, newDir string) error {
	if newDir == old {
		return RefusalError("'" + name + "' already lives in " + s.tilde(newDir))
	}

	if newDir == s.hub || strings.HasPrefix(newDir, s.hub+string(filepath.Separator)) {
		return RefusalError("the target can't be inside the hub")
	}

	if entries, err := os.ReadDir(newDir); (err == nil && len(entries) > 0) || (err != nil && exists(newDir)) {
		return RefusalError(s.tilde(newDir) + " exists and is not empty")
	}

	return nil
}

func (s *Syncer) moveDir(name, old, newDir string) error {
	if err := s.sessionGate(name, old); err != nil {
		return err
	}

	if s.act("move " + s.tilde(old) + " to " + s.tilde(newDir)) {
		if isDir(newDir) {
			if err := os.Remove(newDir); err != nil {
				return err
			}
		}

		if err := moveAll(old, newDir); err != nil {
			return err
		}
	}

	for _, rel := range pathFiles {
		if s.dry {
			if mentions(filepath.Join(old, filepath.FromSlash(rel)), old) {
				s.act("rewrite paths in " + rel)
			}

			continue
		}

		changed, err := rewritePaths(filepath.Join(newDir, filepath.FromSlash(rel)), old, newDir)
		if err != nil {
			return err
		}

		if changed {
			s.printf("  rewrote paths in %s", rel)
		}
	}

	return nil
}

// moveHints says what is left: on macOS a new dir is a new Keychain item; elsewhere the login file moves with
// the dir (Linux) or is not known to (Windows), so the hint is to check.
func (s *Syncer) moveHints(name, old, newDir string) {
	s.printf("\nnext:")

	switch {
	case s.goos == "darwin":
		s.printf("  klauds login %s     # new dir = new Keychain item (%s)", name, keychainService(newDir))
	case s.isHub(old):
		s.printf("  klauds login %s     # the new dir starts signed out", name)
	default:
		s.printf("  klauds status %s    # the login moves with the dir; if it shows signed out: klauds login %s", name, name)
	}

	s.printf("  klauds sync %s", name)

	if s.isHub(old) {
		s.printf("  ~/.claude keeps its own login for Claude Desktop and the VS Code panel")

		return
	}

	if s.goos == "darwin" {
		s.printf("  old login, now unused: security delete-generic-password -s '%s'", keychainService(old))
	}

	s.printf("  update anything that still names %s (shell aliases, scripts)", s.tilde(old))
}

// detachFromHub copies the account-specific parts of ~/.claude into a dir of its own. Shared content stays in
// the hub (sync links it back); history keeps living there.
func (s *Syncer) detachFromHub(newDir string) error {
	copies := [][2]string{
		{s.hubState, ".claude.json"},
		{filepath.Join(s.hub, "settings.json"), "settings.json"},
		{filepath.Join(s.hub, "history.jsonl"), "history.jsonl"},
		{filepath.Join(s.hub, "plugins"), "plugins"},
		{filepath.Join(s.hub, "skills", "synced"), "skills/synced"},
	}

	for _, c := range copies {
		src, rel := c[0], c[1]
		if !lexists(src) || !s.act("copy "+s.tilde(src)+" -> "+rel) {
			continue
		}

		if err := copyAny(src, filepath.Join(newDir, filepath.FromSlash(rel))); err != nil {
			return err
		}
	}

	pluginsOld := filepath.Join(s.hub, "plugins")

	for _, rel := range []string{"plugins/installed_plugins.json", "plugins/known_marketplaces.json"} {
		if !isFile(filepath.Join(s.hub, filepath.FromSlash(rel))) || !s.act("rewrite plugin paths in "+rel) {
			continue
		}

		if _, err := rewritePaths(filepath.Join(newDir, filepath.FromSlash(rel)), pluginsOld, filepath.Join(newDir, "plugins")); err != nil {
			return err
		}
	}

	hubProjects := filepath.Join(s.hub, "projects")
	if !s.act("link projects/ -> " + s.tilde(hubProjects) + " (history stays in the hub)") {
		return nil
	}

	if err := os.MkdirAll(newDir, 0o750); err != nil {
		return err
	}

	_, err := fslink.Linker{}.LinkDir(hubProjects, filepath.Join(newDir, "projects"))

	return err
}

// copyAny copies a file or link (as a link) or a tree, making the parent dirs.
func copyAny(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}

	st, err := os.Lstat(src)
	if err != nil {
		return err
	}

	switch {
	case st.Mode()&os.ModeSymlink != 0:
		return copyLink(src, dst)
	case st.IsDir():
		return copyTree(src, dst)
	default:
		return copyFile(src, dst, st)
	}
}
