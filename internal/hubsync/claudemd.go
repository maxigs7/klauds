package hubsync

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// importMark heads the @import sync adds to an account's CLAUDE.md.
const importMark = "<!-- klauds: shared global instructions -->"

// syncClaudeMD makes the account's CLAUDE.md import the hub's, and drops relative imports the hub's CLAUDE.md
// already makes of a file identical to the hub's (they would load twice).
func (s *Syncer) syncClaudeMD(name, dir string) error {
	path := filepath.Join(dir, "CLAUDE.md")

	text, err := readOptional(path)
	if err != nil {
		return err
	}

	lines := splitLines(text)
	imports := s.importLine()
	hasImport, dupes := s.claudeMDPlan(dir, lines, imports)

	if hasImport && len(dupes) == 0 {
		return nil
	}

	if !hasImport {
		s.act("add '" + imports + "' to CLAUDE.md")
	}

	for _, d := range dupes {
		s.act("drop '" + d + "' from CLAUDE.md (the hub CLAUDE.md imports it)")
	}

	if s.dry {
		return nil
	}

	if exists(path) {
		if err := s.backup(name, path, "CLAUDE.md"); err != nil {
			return err
		}
	}

	head := ""
	if !hasImport {
		head = importMark + "\n" + imports + "\n"
	}

	if body := strings.Trim(strings.Join(dropLines(lines, dupes), "\n"), "\n"); body != "" {
		head += "\n" + body + "\n"
	}

	return os.WriteFile(path, []byte(head), 0o644) // #nosec G306 -- CLAUDE.md is not secret; open(path, "w") mode
}

// claudeMDPlan reports whether the hub import is there and which lines the hub's CLAUDE.md already provides.
func (s *Syncer) claudeMDPlan(dir string, lines []string, imports string) (hasImport bool, dupes []string) {
	hubLines := s.hubImports()

	for _, l := range lines {
		l = pyStrip(l)
		if l == imports {
			hasImport = true
		}

		if hubProvides(s.hub, dir, l, hubLines) {
			dupes = append(dupes, l)
		}
	}

	return hasImport, dupes
}

// dropLines drops the lines whose stripped text is in drop.
func dropLines(lines, drop []string) []string {
	kept := make([]string, 0, len(lines))

	for _, l := range lines {
		if !slices.Contains(drop, pyStrip(l)) {
			kept = append(kept, l)
		}
	}

	return kept
}

// readOptional reads a text file; a missing one is empty.
func readOptional(path string) (string, error) {
	if !exists(path) {
		return "", nil
	}

	b, err := os.ReadFile(path) // #nosec G304 -- the account's CLAUDE.md
	if err != nil {
		return "", err
	}

	return string(b), nil
}

// hubImports are the stripped lines of the hub's CLAUDE.md, nil when it has none.
func (s *Syncer) hubImports() []string {
	path := filepath.Join(s.hub, "CLAUDE.md")
	if !isFile(path) {
		return nil
	}

	b, err := os.ReadFile(path) // #nosec G304 -- the hub's CLAUDE.md
	if err != nil {
		return nil
	}

	lines := splitLines(string(b))
	for i, l := range lines {
		lines[i] = pyStrip(l)
	}

	return lines
}

// hubProvides: a relative @import the hub CLAUDE.md also makes, of a file identical to the hub's.
func hubProvides(hub, dir, line string, hubLines []string) bool {
	if !strings.HasPrefix(line, "@") || hubLines == nil {
		return false
	}

	target := pyStrip(line[1:])
	if strings.HasPrefix(target, "/") || strings.HasPrefix(target, "~") || filepath.IsAbs(target) {
		return false
	}

	if !slices.Contains(hubLines, line) {
		return false
	}

	mine, theirs := filepath.Join(dir, target), filepath.Join(hub, target)

	return isFile(theirs) && (!exists(mine) || sameContent(mine, theirs))
}
