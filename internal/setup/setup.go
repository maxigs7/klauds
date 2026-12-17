package setup

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
	"github.com/maxigs7/klauds/internal/integration"
	"github.com/maxigs7/klauds/internal/ojson"
	"github.com/maxigs7/klauds/internal/usage"
)

// Options wire a run to the process (or to fixtures in tests).
type Options struct {
	Paths    config.Paths // Home is the klauds config home
	Cwd      string       // relative folders are taken from here
	In       io.Reader
	Out      io.Writer
	Auto     bool // --yes
	Color    bool
	Getenv   func(string) string
	HostEnv  integration.Env
	Hosts    []integration.Host
	Klauds   string                      // the klauds a status line command should run
	Run      func(args ...string) bool   // runs `klauds <args>` in the terminal, reports success
	Unknown  func() []usage.UnknownOwner // logins in the history without a name; nil: none
	Now      time.Time
	GOOS     string
	glob     func(string) ([]string, error)
	writeAll func(string, []byte) error
}

// Setup is one run.
type Setup struct {
	o         Options
	ui        *ui
	hub       string
	later     []string
	needsSync bool
	relogin   []string // moved accounts: their copied .claude.json names a login the new folder lacks
}

// Run runs every step in order.
func Run(o Options) error {
	if o.glob == nil {
		o.glob = filepath.Glob
	}

	if o.writeAll == nil {
		o.writeAll = config.WriteAtomic
	}

	s := &Setup{
		o:   o,
		ui:  &ui{in: bufio.NewReader(o.In), out: o.Out, auto: o.Auto, color: o.Color},
		hub: filepath.Join(o.Paths.UserHome, ".claude"),
	}

	if err := os.MkdirAll(o.Paths.Home, 0o700); err != nil {
		return err
	}

	s.ui.println(s.ui.style("1", "klauds setup") + s.ui.style("2", "  ·  config in "+s.tilde(o.Paths.Home)))

	for _, step := range []func() error{s.accounts, s.routes, s.hosts, s.shared, s.statusline, s.sync, s.signIn, s.owners, s.finish} {
		if err := step(); err != nil {
			return err
		}
	}

	return nil
}

func (s *Setup) accountsFile() string { return s.o.Paths.Accounts() }
func (s *Setup) routesFile() string   { return s.o.Paths.Routes() }
func (s *Setup) sharedFile() string   { return filepath.Join(s.o.Paths.Home, "settings.shared.json") }

// tilde shows a path under the user's home as ~/...
func (s *Setup) tilde(p string) string {
	home := s.o.Paths.UserHome
	if p == home {
		return "~"
	}

	if strings.HasPrefix(p, home+string(filepath.Separator)) || strings.HasPrefix(p, home+"/") {
		return "~" + p[len(home):]
	}

	return p
}

// expand is "~" expansion, else an absolute path from the working directory.
func (s *Setup) expand(p string) string {
	home := s.o.Paths.UserHome

	switch {
	case p == "~":
		return home
	case strings.HasPrefix(p, "~/") || strings.HasPrefix(p, `~\`):
		return filepath.Join(home, p[2:])
	case filepath.IsAbs(p):
		return filepath.Clean(p)
	default:
		return filepath.Join(s.o.Cwd, p)
	}
}

// accountDir is where an accounts-file dir lives: the hub for "default".
func (s *Setup) accountDir(raw string) string {
	if raw == config.DefaultDir {
		return s.hub
	}

	return s.expand(raw)
}

// stateFile is the .claude.json of an accounts-file dir.
func (s *Setup) stateFile(raw string) string {
	if raw == config.DefaultDir {
		return filepath.Join(s.o.Paths.UserHome, ".claude.json")
	}

	return filepath.Join(s.expand(raw), ".claude.json")
}

func (s *Setup) who(raw string) string { return who(identity(s.stateFile(raw))) }

func (s *Setup) names() []string {
	var out []string
	for _, r := range rows(s.accountsFile()) {
		out = append(out, r.first)
	}

	return out
}

func (s *Setup) addAccount(name, raw string) error {
	if err := config.AppendLine(s.accountsFile(), fmt.Sprintf("%-12s %s", name, raw), config.AccountsHeader); err != nil {
		return err
	}

	if raw != config.DefaultDir {
		if err := os.MkdirAll(s.expand(raw), 0o750); err != nil {
			return err
		}
	}

	s.needsSync = true
	s.ui.ok("added " + name + " -> " + raw)

	return nil
}

// askName asks for a new account name; "" means none.
func (s *Setup) askName(def string) (string, error) {
	for {
		name, err := s.ui.ask("Account name", def)
		if err != nil || name == "" {
			return "", err
		}

		switch {
		case !nameRe.MatchString(name):
			s.ui.info("use lowercase letters, digits, - or _")
		case slices.Contains(s.names(), name):
			s.ui.info("'" + name + "' already exists")
		default:
			return name, nil
		}

		if s.ui.auto {
			return "", nil // the default does not fit: asking again would loop
		}
	}
}

// 1 ----------------------------------------------------------------

func (s *Setup) accounts() error {
	s.ui.step(1, "Accounts", "One per Claude login. Each lives in its own config folder, so they run side by side.")

	registered := rows(s.accountsFile())
	for _, r := range registered {
		s.ui.ok(fmt.Sprintf("%-12s %-24s %s", r.first, r.second, s.who(r.second)))
	}

	if err := s.adopt(registered); err != nil {
		return err
	}

	if !s.ui.auto {
		if err := s.addNew(); err != nil {
			return err
		}
	}

	if len(s.names()) == 0 {
		s.ui.info("no accounts yet: the next steps need at least one (run `klauds setup` again)")
	}

	return nil
}

func (s *Setup) addNew() error {
	for {
		def := ""
		if len(s.names()) == 0 {
			def = "work"
		}

		name, err := s.ui.ask("Add a new account? name (empty to go on)", def)
		if err != nil || name == "" {
			return err
		}

		if !nameRe.MatchString(name) || slices.Contains(s.names(), name) {
			s.ui.info("use a new name of lowercase letters, digits, - or _")

			continue
		}

		folder, err := s.ui.ask("Config folder", "~/.klauds/"+name)
		if err != nil {
			return err
		}

		if folder != config.DefaultDir {
			folder = s.tilde(s.expand(folder))
		}

		if err := s.addAccount(name, folder); err != nil {
			return err
		}
	}
}

// found is a Claude Code login no account covers yet.
type found struct{ raw, email, org string }

// adopt offers Claude Code logins found on this machine that no account covers yet.
func (s *Setup) adopt(registered []row) error {
	var dirs, emails []string

	for _, r := range registered {
		dirs = append(dirs, realPath(s.accountDir(r.second)))

		if email, _, ok := identity(s.stateFile(r.second)); ok {
			emails = append(emails, email)
		}
	}

	for _, f := range s.logins(dirs, emails) {
		if err := s.adoptOne(f); err != nil {
			return err
		}
	}

	return nil
}

// logins are the signed-in ~/.claude and ~/.claude-* folders whose dir and email no account has.
func (s *Setup) logins(dirs, emails []string) []found {
	var out []found

	if email, org, ok := identity(s.stateFile(config.DefaultDir)); ok && !slices.Contains(dirs, realPath(s.hub)) && !slices.Contains(emails, email) {
		out = append(out, found{config.DefaultDir, email, org})
	}

	matches, _ := s.o.glob(filepath.Join(s.o.Paths.UserHome, ".claude-*"))
	slices.Sort(matches)

	for _, d := range matches {
		email, org, ok := identity(filepath.Join(d, ".claude.json"))
		if st, err := os.Lstat(d); err == nil && st.IsDir() && ok && !slices.Contains(dirs, realPath(d)) && !slices.Contains(emails, email) {
			out = append(out, found{s.tilde(d), email, org})
		}
	}

	return out
}

func (s *Setup) adoptOne(f found) error {
	where := f.raw
	if f.raw == config.DefaultDir {
		where = "~/.claude (Claude Code's default folder)"
	}

	s.ui.info("found a Claude Code login in " + where + ": " + who(f.email, f.org, true))

	add, err := s.ui.yes("Add it as a klauds account?", true)
	if err != nil || !add {
		return err
	}

	name, err := s.askName(suggestName(f.org, f.email, s.names()))
	if err != nil || name == "" {
		return err
	}

	if f.raw != config.DefaultDir {
		s.later = append(s.later, name+": its history stays in "+f.raw+"; `klauds share-history "+name+"` merges it into the shared one")

		return s.addAccount(name, f.raw) // same folder = same login: stays signed in
	}

	s.ui.info("Keep: it stays in ~/.claude, still signed in, shared with Claude Desktop and the VS Code panel.")
	s.ui.info("Move: its own folder ~/.klauds/" + name + ", so ~/.claude can hold another login; sign in again.")

	choice, err := s.ui.choose("Keep it or move it?", []string{"keep", "move"}, "keep")
	if err != nil {
		return err
	}

	if err := s.addAccount(name, config.DefaultDir); err != nil {
		return err
	}

	if choice == "move" && s.o.Run("move", name, "~/.klauds/"+name) {
		s.relogin = append(s.relogin, name)
	}

	return nil
}

func realPath(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}

	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}

	return p
}

// 2 ----------------------------------------------------------------

func (s *Setup) routes() error {
	names := s.names()

	s.ui.step(2, "Routes", "Which account `claude` uses in each folder: the longest matching folder wins.")

	if len(names) == 0 {
		s.ui.info("skipped (no accounts)")

		return nil
	}

	def := ""

	for _, r := range rows(s.routesFile()) {
		if r.first != "*" {
			s.ui.ok(fmt.Sprintf("%-28s -> %s", r.first, r.second))
		} else if def == "" {
			def = r.second
		}
	}

	if !slices.Contains(names, def) {
		def = ""
	}

	chosen := names[0]

	if len(names) > 1 {
		var err error

		pick := def
		if pick == "" {
			pick = names[0]
		}

		if chosen, err = s.ui.choose("Account for every other folder", names, pick); err != nil {
			return err
		}
	}

	if chosen != def {
		if err := config.SetDefaultRoute(s.o.Paths, chosen); err != nil {
			return err
		}

		s.ui.ok(fmt.Sprintf("%-28s -> %s", "*", chosen))
	} else {
		s.ui.ok(fmt.Sprintf("%-28s -> %s", "* (every other folder)", def))
	}

	if len(names) == 1 || s.ui.auto {
		return nil
	}

	return s.addRoutes(names)
}

func (s *Setup) addRoutes(names []string) error {
	for {
		folder, err := s.ui.ask("Route a folder to another account? folder (empty to go on)", "")
		if err != nil || folder == "" {
			return err
		}

		path := s.expand(folder)

		if st, err := os.Stat(path); err != nil || !st.IsDir() {
			add, err := s.ui.yes(s.tilde(path)+" doesn't exist yet. Add it anyway?", false)
			if err != nil {
				return err
			}

			if !add {
				continue
			}
		}

		acct, err := s.ui.choose("Account", names, names[0])
		if err != nil {
			return err
		}

		if err := config.AppendLine(s.routesFile(), fmt.Sprintf("%-24s %s", s.tilde(path), acct), config.RoutesHeader); err != nil {
			return err
		}

		s.ui.ok(fmt.Sprintf("%-28s -> %s", s.tilde(path), acct))
	}
}

// 3 ----------------------------------------------------------------

func (s *Setup) hosts() error {
	s.ui.step(3, "Hosts", "Apps that start `claude` (shells, editors) go through klauds-route to pick the account.")

	for _, h := range s.o.Hosts {
		c := h.Check()

		switch c.Status {
		case integration.Configured:
			s.ui.ok(h.Title() + " (" + c.Where + ")")
		case integration.Available, integration.Drift:
			if err := s.wire(h, c); err != nil {
				return err
			}
		case integration.Error:
			s.ui.info(h.Title() + ": " + c.Detail)
		}
	}

	return nil
}

// wire offers a host; a detail is a caveat (the editor lacks the Claude Code extension), so it defaults to no.
func (s *Setup) wire(h integration.Host, c integration.Check) error {
	detail := ""
	if c.Detail != "" {
		detail = " - " + c.Detail
	}

	ok, err := s.ui.yes("Wire "+h.Title()+" ("+c.Where+")"+detail+"?", c.Detail == "")
	if err != nil || !ok {
		return err
	}

	if err := h.Apply(integration.NewCtx(s.o.HostEnv, s.o.Out, false, s.o.Now)); err != nil {
		return err
	}

	for _, n := range h.Notes() {
		s.later = append(s.later, h.Title()+": "+n)
	}

	return nil
}

// 4 ----------------------------------------------------------------

func (s *Setup) shared() error {
	s.ui.step(4, "Shared settings", "settings.shared.json and mcp.shared.json reach every account on `klauds sync`.")

	switch {
	case len(s.names()) == 0:
		s.ui.info("skipped (no accounts)")
	case isFile(s.sharedFile()):
		s.ui.ok(s.tilde(s.sharedFile()))
	default:
		ok, err := s.ui.yes("Create them from what ~/.claude and your accounts already have in common?", true)
		if err != nil || !ok {
			return err
		}

		s.o.Run("init-shared")
		s.needsSync = true
	}

	return nil
}

func isFile(p string) bool {
	st, err := os.Stat(p)

	return err == nil && st.Mode().IsRegular()
}

// 5 ----------------------------------------------------------------

func (s *Setup) statusline() error {
	s.ui.step(5, "Usage tracking", "The status line records plan limits and activity for `klauds usage` and the menu bar app.")

	if len(s.names()) == 0 {
		s.ui.info("skipped (no accounts)")

		return nil
	}

	shared := loadObject(s.sharedFile())
	command, source := statusCommand(shared), "settings.shared.json"

	if command == "" {
		dirs := []string{s.hub}
		for _, r := range rows(s.accountsFile()) {
			dirs = append(dirs, s.accountDir(r.second))
		}

		for _, d := range dirs {
			if command = statusCommand(loadObject(filepath.Join(d, "settings.json"))); command != "" {
				source = s.tilde(filepath.Join(d, "settings.json"))

				break
			}
		}
	}

	klauds := s.tilde(s.o.Klauds)

	var wanted, question string

	switch {
	case command != "" && s.tracksUsage(command):
		if source == "settings.shared.json" {
			s.ui.ok("status line records usage (" + command + ")")

			return nil
		}

		wanted, question = command, "Share the status line from "+source+" with every account?"
	case command != "":
		s.ui.info("your status line (" + source + "): " + command)
		wanted, question = klauds+" statusline -- "+command, "Wrap it so it also records usage (it keeps showing the same line)?"
	default:
		wanted, question = klauds+" statusline", "Add a status line that records usage (folder · model · 5h % · 7d %)?"
	}

	ok, err := s.ui.yes(question, true)
	if err != nil || !ok {
		return err
	}

	sl := ojson.NewObject()
	sl.Set("type", "command")
	sl.Set("command", wanted)
	shared.Set("statusLine", sl)

	if err := writeJSON(s.o.writeAll, s.sharedFile(), shared); err != nil {
		return err
	}

	s.ui.ok("statusLine in settings.shared.json: " + wanted)
	s.needsSync = true

	return nil
}

// tracksUsage: the command is klauds' own status line, or runs a script that calls record-usage.
func (s *Setup) tracksUsage(command string) bool {
	if strings.Contains(command, "klauds") && (strings.Contains(command, "statusline") || strings.Contains(command, "record-usage")) {
		return true
	}

	tokens, err := shlexSplit(command)
	if err != nil {
		tokens = strings.Fields(command)
	}

	for _, t := range tokens {
		path := t
		if strings.HasPrefix(t, "~") {
			path = s.expand(t)
		}

		st, err := os.Stat(path)
		if err != nil || !st.Mode().IsRegular() || st.Size() >= 1_000_000 {
			continue
		}

		if b, err := os.ReadFile(path); err == nil && strings.Contains(string(b), "record-usage") { // #nosec G304 -- a status line script the user configured
			return true
		}
	}

	return false
}

// 6 ----------------------------------------------------------------

func (s *Setup) sync() error {
	s.ui.step(6, "Sync", "Links shared skills/agents/CLAUDE.md and merges the shared settings into every account.")

	if len(s.names()) == 0 {
		s.ui.info("skipped (no accounts)")

		return nil
	}

	ok, err := s.ui.yes("Run `klauds sync` now?", s.needsSync)
	if err == nil && ok {
		s.o.Run("sync")
	}

	return err
}

// 7 ----------------------------------------------------------------

func (s *Setup) signIn() error {
	s.ui.step(7, "Sign in", "Each account signs in once; the login is kept per config folder.")

	for _, r := range rows(s.accountsFile()) {
		email, org, ok := identity(s.stateFile(r.second))
		if ok && !slices.Contains(s.relogin, r.first) {
			s.ui.ok(r.first + ": " + who(email, org, true))

			continue
		}

		later := "sign in " + r.first + ": klauds login " + r.first
		if s.ui.auto {
			s.later = append(s.later, later)

			continue
		}

		now, err := s.ui.yes("Sign in "+r.first+" now? (opens the browser)", true)
		if err != nil {
			return err
		}

		if now {
			s.o.Run("login", r.first)
		} else {
			s.later = append(s.later, later)
		}
	}

	return nil
}

// 8 ----------------------------------------------------------------

// owners names the logins that ran sessions in the history but belong to no account. It comes after signing in: until
// then an account's own sessions can look unknown.
func (s *Setup) owners() error {
	s.ui.step(8, "Past logins", "Sessions in the history run by a login no account has. A name shows them in `klauds usage`.")

	var unknown []usage.UnknownOwner
	if s.o.Unknown != nil && len(s.names()) > 0 {
		unknown = s.o.Unknown()
	}

	if len(unknown) == 0 {
		s.ui.ok("none left to name")

		return nil
	}

	for _, u := range unknown {
		s.ui.info(u.Describe(s.o.Paths.UserHome, s.o.Now.Location()))

		if s.ui.auto {
			s.later = append(s.later, "name the past logins in your history: klauds owners")

			continue
		}

		if err := s.nameOwner(u); err != nil {
			return err
		}
	}

	return nil
}

func (s *Setup) nameOwner(u usage.UnknownOwner) error {
	for {
		name, err := s.ui.ask("Whose sessions are these? a past account's name, or one of yours (empty to skip)", "")
		if err != nil || name == "" {
			return err
		}

		if err := config.ValidateName(name); err != nil {
			s.ui.info(err.Error())

			continue
		}

		if err := config.SetOwner(s.o.Paths, u.UUID, name); err != nil {
			return err
		}

		s.ui.ok("its sessions go to " + name)

		return nil
	}
}

// 9 ----------------------------------------------------------------

func (s *Setup) finish() error {
	s.ui.step(9, "Check", "klauds doctor")
	s.o.Run("doctor")

	if s.o.GOOS != "windows" {
		binDir := filepath.Join(s.o.Paths.UserHome, ".local", "bin")
		if !slices.Contains(strings.Split(s.o.Getenv("PATH"), ":"), binDir) {
			s.later = append(s.later, s.tilde(binDir)+` is not on your PATH: add  export PATH="$HOME/.local/bin:$PATH"  to ~/.zshrc`)
		}
	}

	s.ui.println("\n" + s.ui.style("1", "Done.") + " Re-run `klauds setup` any time; it only offers what is missing.")

	var seen []string

	for _, n := range s.later {
		if !slices.Contains(seen, n) {
			seen = append(seen, n)
			s.ui.println("   - " + n)
		}
	}

	return nil
}
