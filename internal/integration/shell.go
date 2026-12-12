package integration

import (
	"fmt"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
)

// Markers of the block klauds owns in a shell profile; a definition written by hand is reported, never edited.
const (
	blockBegin = "# >>> klauds >>>"
	blockEnd   = "# <<< klauds <<<"
)

var (
	posixDefines = regexp.MustCompile(`^\s*(?:function\s+claude\b|claude\s*\(\s*\)|alias\s+claude=)`)
	pwshDefines  = regexp.MustCompile(`(?i)^\s*(?:function\s+(?:global:)?claude\b|(?:set|new)-alias\s+(?:-name\s+)?claude\b)`)
)

// shellRc is a `claude` function in a shell profile that calls klauds-route.
type shellRc struct {
	env                     Env
	name, title, rc, reload string
	defines                 *regexp.Regexp
	inUse                   func() bool
	function                func(cmd string) string // the block's definition line
}

func (s *shellRc) Name() string  { return s.name }
func (s *shellRc) Title() string { return s.title }
func (s *shellRc) Notes() []string {
	return []string{fmt.Sprintf("Open a new terminal or run `%s`.", s.reload)}
}

// lines is the profile split like Python's splitlines(); crlf says the file used CRLF endings.
func (s *shellRc) lines() (lines []string, crlf bool) {
	text, err := readText(s.rc, "")
	if err != nil || text == "" {
		return nil, false
	}

	crlf = strings.Contains(text, "\r\n")
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	text = strings.TrimSuffix(text, "\n")

	return strings.Split(text, "\n"), crlf
}

func join(lines []string, crlf bool) string {
	nl := "\n"
	if crlf {
		nl = "\r\n"
	}

	return strings.Join(lines, nl) + nl
}

// lastDefinition is the 1-based line of the definition the shell ends up with, and whether it calls the router.
func (s *shellRc) lastDefinition(lines []string) (line int, routed, found bool) {
	for i, l := range lines {
		if s.defines.MatchString(l) {
			body := strings.Join(lines[i:min(i+3, len(lines))], " ")
			line, routed, found = i+1, strings.Contains(body, "klauds-route"), true
		}
	}

	return line, routed, found
}

func block(lines []string) (begin, end int, ok bool) {
	b := slices.Index(lines, blockBegin)
	if b < 0 {
		return 0, 0, false
	}

	e := slices.Index(lines[b:], blockEnd)
	if e < 0 {
		return 0, 0, false
	}

	return b, b + e, true
}

func (s *shellRc) Check() Check {
	rc := s.env.Tilde(s.rc)
	if !s.inUse() {
		return Check{Status: NotInstalled}
	}

	lines, _ := s.lines()

	line, routed, found := s.lastDefinition(lines)
	switch {
	case !found:
		return Check{Status: Available, Where: rc}
	case routed:
		return Check{Status: Configured, Where: fmt.Sprintf("%s:%d", rc, line)}
	default:
		return Check{Status: Drift, Where: fmt.Sprintf("%s:%d", rc, line), Detail: "claude is defined there without klauds-route"}
	}
}

func (s *shellRc) Apply(ctx *Ctx) error {
	state := s.Check()

	switch state.Status {
	case Configured:
		ctx.Printf("  already configured (%s)", state.Where)

		return nil
	case Drift:
		ctx.Printf("  note: the definition at %s will be shadowed by the klauds block", state.Where)
	}

	cmd := "klauds-route"
	if !s.env.RouterOnPath {
		cmd = s.env.Router
	}

	blk := []string{blockBegin, "# Claude account picked by folder (see `klauds which`)", s.function(cmd), blockEnd}

	lines, crlf := s.lines()
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
		blk = append([]string{""}, blk...)
	}

	if ctx.Act("append the klauds block to " + s.env.Tilde(s.rc)) {
		return ctx.WriteText(s.name, s.rc, join(append(lines, blk...), crlf))
	}

	return nil
}

func (s *shellRc) Remove(ctx *Ctx) error {
	lines, crlf := s.lines()

	b, e, ok := block(lines)
	if !ok {
		if state := s.Check(); state.Status == Configured || state.Status == Drift {
			ctx.Printf("  claude is defined by hand at %s; edit it there", state.Where)
		} else {
			ctx.Printf("  nothing to remove")
		}

		return nil
	}

	if b > 0 && strings.TrimSpace(lines[b-1]) == "" {
		b--
	}

	if ctx.Act("remove the klauds block from " + s.env.Tilde(s.rc)) {
		return ctx.WriteText(s.name, s.rc, join(append(slices.Clone(lines[:b]), lines[e+1:]...), crlf))
	}

	return nil
}

// posixWord quotes a command for sh when it needs it. Git Bash gets forward slashes: a backslash is an escape.
func posixWord(cmd string) string {
	if runtime.GOOS == goosWindows {
		cmd = filepath.ToSlash(cmd)
	}

	if cmd != "" && !strings.ContainsAny(cmd, " \t\n'\"\\$`!*?[]{}()<>|&;#~") {
		return cmd
	}

	return "'" + strings.ReplaceAll(cmd, "'", `'\''`) + "'"
}

func posixFunction(cmd string) string { return fmt.Sprintf(`claude() { %s "$@"; }`, posixWord(cmd)) }

func pwshFunction(cmd string) string {
	if cmd == "klauds-route" {
		return "function claude { klauds-route @args }"
	}

	return fmt.Sprintf("function claude { & '%s' @args }", strings.ReplaceAll(cmd, "'", "''"))
}

// posixShell is zsh or bash: in use when its profile exists or it is the login shell.
func posixShell(env Env, name, rc, reload string) *shellRc {
	s := &shellRc{env: env, name: name, title: name, rc: rc, reload: reload, defines: posixDefines, function: posixFunction}
	s.inUse = func() bool {
		if isFile(s.rc) {
			return true
		}

		if filepath.Base(env.Getenv("SHELL")) != name {
			return false
		}

		_, err := env.LookPath(name)

		return err == nil
	}

	return s
}

// pwshShell is PowerShell (7 as "pwsh", Windows PowerShell 5.1 as "powershell"): in use when its profile exists
// or the program is installed.
func pwshShell(env Env, name, title, profile, program string) *shellRc {
	s := &shellRc{
		env: env, name: name, title: title, rc: profile, reload: ". $PROFILE",
		defines: pwshDefines, function: pwshFunction,
	}
	s.inUse = func() bool {
		if isFile(s.rc) {
			return true
		}

		_, err := env.LookPath(program)

		return err == nil
	}

	return s
}

func shellHosts(env Env) []Host {
	var hosts []Host

	if runtime.GOOS != goosWindows {
		zdot := env.Getenv("ZDOTDIR")
		if zdot == "" {
			zdot = env.Home
		}

		hosts = append(hosts, posixShell(env, "zsh", filepath.Join(zdot, ".zshrc"), "source ~/.zshrc"))
	}

	hosts = append(hosts, posixShell(env, "bash", filepath.Join(env.Home, ".bashrc"), "source ~/.bashrc"))

	return append(hosts, powershellHosts(env)...)
}
