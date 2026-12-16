package integration

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/jsonc"
	"github.com/maxigs7/klauds/internal/pyjson"
)

// VS Code and its forks: the Claude Code extension's claudeCode.claudeProcessWrapper setting. The extension runs
// the wrapper with its bundled claude as $1 and cwd = workspace folder (klauds-route's wrapper mode). The setting
// goes in the default profile's settings.json and reaches every profile through applyToAllProfiles.
const (
	wrapperKey      = "claudeCode.claudeProcessWrapper"
	profilesKey     = "workbench.settings.applyToAllProfiles"
	extensionPrefix = "anthropic.claude-code-"
)

type variant struct {
	name, title string
	supportDir  string // under Application Support / ~/.config / %APPDATA%
	macApp      string // under /Applications
	winDir      string // under %LOCALAPPDATA%\Programs
	cli         string // launcher on PATH (Linux, Windows)
	extDir      string // under the user's home
	verified    bool
}

var variants = []variant{
	{"vscode", "VS Code", "Code", "Visual Studio Code.app", "Microsoft VS Code", "code", ".vscode", true},
	{"vscode-insiders", "VS Code Insiders", "Code - Insiders", "Visual Studio Code - Insiders.app", "Microsoft VS Code Insiders", "code-insiders", ".vscode-insiders", true},
	{"cursor", "Cursor", "Cursor", "Cursor.app", "cursor", "cursor", ".cursor", false},
	{"windsurf", "Windsurf", "Windsurf", "Windsurf.app", "Windsurf", "windsurf", ".windsurf", false},
	{"vscodium", "VSCodium", "VSCodium", "VSCodium.app", "VSCodium", "codium", ".vscode-oss", false},
}

type vscode struct {
	env      Env
	v        variant
	support  string
	settings string
	extDir   string
	notes    []string
}

func (h *vscode) Name() string    { return h.v.name }
func (h *vscode) Title() string   { return h.v.title }
func (h *vscode) Notes() []string { return h.notes }

// installed is the per-OS "is this editor here" test: its user data dir, or its app / launcher.
func (h *vscode) installed() bool {
	if isDir(h.support) {
		return true
	}

	switch runtime.GOOS {
	case goosDarwin:
		return isDir(filepath.Join("/Applications", h.v.macApp))
	case goosWindows:
		if local := h.env.Getenv("LOCALAPPDATA"); local != "" && isDir(filepath.Join(local, "Programs", h.v.winDir)) {
			return true
		}
	}

	if runtime.GOOS != goosDarwin {
		_, err := h.env.LookPath(h.v.cli)

		return err == nil
	}

	return false
}

func (h *vscode) extensionInstalled() bool {
	entries, err := os.ReadDir(h.extDir)
	if err != nil {
		return false
	}

	return slices.ContainsFunc(entries, func(e os.DirEntry) bool { return strings.HasPrefix(e.Name(), extensionPrefix) })
}

func (h *vscode) read() (string, error) { return readText(h.settings, "{}\n") }

// load parses settings.json; it must be an object.
func load(text string) (map[string]any, error) {
	v, err := jsonc.Loads(text)
	if err != nil {
		return nil, err
	}

	m, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("top level is not an object")
	}

	return m, nil
}

// truthy is Python truthiness of a decoded JSON value.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return pyjson.Repr(x) != "0" && pyjson.Repr(x) != "0.0"
	}
}

func (h *vscode) wrapperIsRouter(v any) bool {
	s, ok := v.(string)

	return ok && h.env.IsRouter(s)
}

func hasWrapper(list any) bool {
	l, ok := list.([]any)

	return ok && slices.ContainsFunc(l, func(e any) bool { return e == wrapperKey })
}

func (h *vscode) Check() Check {
	if !h.installed() {
		return Check{Status: NotInstalled}
	}

	where := h.env.Tilde(h.settings)

	text, err := h.read()
	if err == nil {
		var data map[string]any

		if data, err = load(text); err == nil {
			return h.checkData(data, where)
		}
	}

	return Check{Status: Error, Where: where, Detail: fmt.Sprintf("can't parse settings.json: %v", err)}
}

func (h *vscode) checkData(data map[string]any, where string) Check {
	noExt := ""
	if !h.extensionInstalled() {
		noExt = "Claude Code extension not installed"
	}

	w := data[wrapperKey]

	switch {
	case !truthy(w):
		return Check{Status: Available, Where: where, Detail: noExt}
	case !h.wrapperIsRouter(w):
		return Check{Status: Drift, Where: where, Detail: fmt.Sprintf("%s is %s", wrapperKey, pyjson.Repr(w))}
	case !hasWrapper(data[profilesKey]):
		return Check{Status: Drift, Where: where, Detail: fmt.Sprintf("%s is not in %s: other profiles won't route", wrapperKey, profilesKey)}
	default:
		return Check{Status: Configured, Where: where, Detail: noExt}
	}
}

func (h *vscode) write(ctx *Ctx, text string, expected map[string]any, msg string) error {
	return writeSettings(ctx, h.v.name, h.settings, text, expected, msg)
}

// writeSettings re-parses the edited text and writes it only when it holds exactly the expected settings.
func writeSettings(ctx *Ctx, owner, path, text string, expected map[string]any, msg string) error {
	after, err := load(text)
	if err != nil {
		return fmt.Errorf("edit of %s produced invalid JSONC (%w); nothing written", path, err)
	}

	if !jsonc.Equal(after, expected) {
		return fmt.Errorf("edit of %s changed more than intended; nothing written", path)
	}

	if ctx.Act(msg) {
		return ctx.WriteText(owner, path, text)
	}

	return nil
}

func (h *vscode) Apply(ctx *Ctx) error {
	state := h.Check()

	switch state.Status {
	case NotInstalled:
		return fmt.Errorf("%s is not installed", h.v.title)
	case Error:
		return errors.New(state.Detail)
	case Configured:
		ctx.Printf("  already configured (%s)", state.Where)

		return nil
	}

	text, err := h.read()
	if err != nil {
		return err
	}

	before, err := load(text)
	if err != nil {
		return err
	}

	text, expected, err := h.setWrapper(text, before)
	if err != nil {
		return err
	}

	if w := before[wrapperKey]; truthy(w) && !h.env.IsRouter(pyStr(w)) {
		ctx.Printf("  note: replacing %s = %s", wrapperKey, pyjson.Repr(w))
	}

	return h.write(ctx, text, expected, fmt.Sprintf("set %s -> %s in %s", wrapperKey, h.env.Tilde(h.env.Router), h.env.Tilde(h.settings)))
}

// setWrapper edits text so the wrapper is the router and is applied to every profile; it returns the edited text
// and the settings it must parse to.
func (h *vscode) setWrapper(text string, before map[string]any) (string, map[string]any, error) {
	profiles := []any{}
	if l, ok := before[profilesKey].([]any); ok {
		profiles = slices.Clone(l)
	}

	if !hasWrapper(profiles) {
		profiles = append(profiles, wrapperKey)
	}

	wanted := []struct {
		key   string
		value any
	}{{wrapperKey, h.env.Router}, {profilesKey, profiles}}

	expected := maps.Clone(before)

	for _, w := range wanted {
		expected[w.key] = w.value

		if cur, ok := before[w.key]; ok && jsonc.Equal(cur, w.value) {
			continue
		}

		var err error
		if text, err = jsonc.SetMember(text, w.key, w.value); err != nil {
			return "", nil, err
		}
	}

	return text, expected, nil
}

// pyStr is str() of a decoded value: strings as they are, the rest as repr.
func pyStr(v any) string {
	if s, ok := v.(string); ok {
		return s
	}

	return pyjson.Repr(v)
}

func (h *vscode) Remove(ctx *Ctx) error {
	if !isFile(h.settings) {
		ctx.Printf("  nothing to remove")

		return nil
	}

	text, err := h.read()
	if err != nil {
		return err
	}

	before, err := load(text)
	if err != nil {
		return err
	}

	if w := before[wrapperKey]; truthy(w) && !h.wrapperIsRouter(w) {
		ctx.Printf("  %s is %s, not klauds-route; leaving it", wrapperKey, pyjson.Repr(w))

		return nil
	}

	text, expected, err := unsetWrapper(text, before)
	if err != nil {
		return err
	}

	if jsonc.Equal(expected, before) {
		ctx.Printf("  nothing to remove")

		return nil
	}

	return h.write(ctx, text, expected, fmt.Sprintf("remove %s from %s", wrapperKey, h.env.Tilde(h.settings)))
}

// unsetWrapper drops the wrapper and its entry in applyToAllProfiles (the whole key when nothing else is left).
func unsetWrapper(text string, before map[string]any) (string, map[string]any, error) {
	expected := maps.Clone(before)
	delete(expected, wrapperKey)

	var err error

	if _, ok := before[wrapperKey]; ok {
		if text, err = jsonc.RemoveMember(text, wrapperKey); err != nil {
			return "", nil, err
		}
	}

	l, ok := before[profilesKey].([]any)
	if !ok || !hasWrapper(l) {
		return text, expected, nil
	}

	rest := slices.DeleteFunc(slices.Clone(l), func(e any) bool { return e == wrapperKey })
	if len(rest) > 0 {
		expected[profilesKey] = rest
		text, err = jsonc.SetMember(text, profilesKey, rest)
	} else {
		delete(expected, profilesKey)
		text, err = jsonc.RemoveMember(text, profilesKey)
	}

	return text, expected, err
}

// supportBase is where editors keep user data: Application Support (macOS), %APPDATA% (Windows), else
// $XDG_CONFIG_HOME or ~/.config.
func supportBase(env Env) string {
	switch runtime.GOOS {
	case goosDarwin:
		return filepath.Join(env.Home, "Library", "Application Support")
	case goosWindows:
		if a := env.Getenv("APPDATA"); a != "" {
			return a
		}

		return filepath.Join(env.Home, "AppData", "Roaming")
	default:
		if x := env.Getenv("XDG_CONFIG_HOME"); x != "" {
			return x
		}

		return filepath.Join(env.Home, ".config")
	}
}

func vscodeHosts(env Env) []Host {
	hosts := make([]Host, 0, len(variants))

	for _, v := range variants {
		support := filepath.Join(supportBase(env), v.supportDir)
		notes := []string{
			fmt.Sprintf("Reload every %s window (Developer: Reload Window).", v.title),
			"The panel's account display reads ~/.claude; run /status in a session to see the routed account.",
		}

		if !v.verified {
			notes = append(notes, fmt.Sprintf("Not verified on %s: check `klauds which` against /status after reloading.", v.title))
		}

		hosts = append(hosts, &vscode{
			env: env, v: v, support: support, settings: filepath.Join(support, "User", "settings.json"),
			extDir: filepath.Join(env.Home, v.extDir, "extensions"), notes: notes,
		})
	}

	return hosts
}
