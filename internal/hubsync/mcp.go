package hubsync

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/maxigs7/klauds/internal/ojson"
)

// ErrNoClaude means an MCP server had to change and no claude binary was found.
var ErrNoClaude = errors.New("claude binary not found on PATH")

// stateFileFor is the .claude.json Claude Code keeps next to a config dir (~/.claude.json for the hub).
func (s *Syncer) stateFileFor(dir string) string {
	if s.isHub(dir) {
		return s.hubState
	}

	return filepath.Join(dir, ".claude.json")
}

// truthy is Python's bool() of a decoded JSON value.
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
	case *ojson.Object:
		return x.Len() > 0
	case json.Number:
		f, err := x.Float64()

		return err != nil || f != 0
	default:
		return true
	}
}

// userServers reads the user-scope MCP servers from a .claude.json.
func (s *Syncer) userServers(dir string) (*ojson.Object, error) {
	path := s.stateFileFor(dir)

	v, _, err := loadJSON(path)
	if err != nil || !truthy(v) {
		return ojson.NewObject(), err
	}

	o, err := asObject(v, path)
	if err != nil {
		return nil, err
	}

	srv, _ := o.Get("mcpServers")
	if !truthy(srv) {
		return ojson.NewObject(), nil
	}

	return asObject(srv, path+": mcpServers")
}

// normalizeMCP drops empty fields and makes stdio, the default type, explicit.
func normalizeMCP(cfg any) any {
	o, ok := cfg.(*ojson.Object)
	if !ok {
		return cfg
	}

	out := ojson.NewObject()

	for _, k := range o.Keys() {
		v, _ := o.Get(k)
		if v == nil || ojson.Equal(v, "") || ojson.Equal(v, []any{}) || ojson.Equal(v, ojson.NewObject()) {
			continue
		}

		out.Set(k, v)
	}

	if out.Has("command") {
		out.SetDefault("type", "stdio")
	}

	return out
}

// syncMCP adds the servers of mcp.shared.json to the account's user scope through `claude mcp` (Claude rewrites
// .claude.json constantly, so the file is never edited), and removes the ones dropped from it.
func (s *Syncer) syncMCP(ctx context.Context, dir string, state *ojson.Object) error {
	path := filepath.Join(s.home, "mcp.shared.json")

	v, ok, err := loadJSON(path)
	if err != nil || !ok || v == nil {
		return err
	}

	shared, err := asObject(v, path)
	if err != nil {
		return err
	}

	desired := ojson.NewObject()
	if d, ok := shared.Get("mcpServers"); ok {
		if desired, err = asObject(d, path+": mcpServers"); err != nil {
			return err
		}
	}

	current, err := s.userServers(dir)
	if err != nil {
		return err
	}

	for _, srv := range desired.Keys() {
		if err := s.syncServer(ctx, dir, srv, desired, current); err != nil {
			return err
		}
	}

	if err := s.removeServers(ctx, dir, stringList(state, "mcp"), desired, current); err != nil {
		return err
	}

	names := desired.Keys()
	slices.Sort(names)
	state.Set("mcp", anyList(names))

	return nil
}

func (s *Syncer) syncServer(ctx context.Context, dir, srv string, desired, current *ojson.Object) error {
	cfg, _ := desired.Get(srv)
	have, _ := current.Get(srv)

	if have != nil && ojson.Equal(normalizeMCP(have), normalizeMCP(cfg)) {
		return nil
	}

	verb := "add"
	if have != nil {
		verb = "replace"
	}

	if !s.act(verb + " MCP server " + srv + " (user scope)") {
		return nil
	}

	if have != nil {
		if err := s.runClaude(ctx, dir, "mcp", "remove", "--scope", "user", srv); err != nil {
			return err
		}
	}

	return s.runClaude(ctx, dir, "mcp", "add-json", "--scope", "user", srv, ojson.Compact(cfg))
}

func (s *Syncer) removeServers(ctx context.Context, dir string, before []string, desired, current *ojson.Object) error {
	gone := slices.Clone(before)
	slices.Sort(gone)
	gone = slices.Compact(gone)

	for _, srv := range gone {
		if desired.Has(srv) || !current.Has(srv) || !s.act("remove MCP server "+srv+" (gone from mcp.shared.json)") {
			continue
		}

		if err := s.runClaude(ctx, dir, "mcp", "remove", "--scope", "user", srv); err != nil {
			return err
		}
	}

	return nil
}

// identityVars would write the host's identity into this account's .claude.json.
var identityVars = []string{"CLAUDE_CONFIG_DIR", "CLAUDE_CODE_USER_EMAIL", "CLAUDE_CODE_ACCOUNT_UUID", "CLAUDE_CODE_ORGANIZATION_UUID"}

// runClaude runs `claude <args>` for the account from the user's home; a failure is reported, not fatal.
func (s *Syncer) runClaude(ctx context.Context, dir string, args ...string) error {
	if s.claude == "" {
		return ErrNoClaude
	}

	env := make([]string, 0, len(s.environ)+1)

	for _, kv := range s.environ {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.ContainsFunc(identityVars, func(v string) bool { return sameVar(v, name) }) {
			env = append(env, kv)
		}
	}

	if !s.isHub(dir) {
		env = append(env, "CLAUDE_CONFIG_DIR="+dir)
	}

	cmd := exec.CommandContext(ctx, s.claude, args...) // #nosec G204 -- the real claude binary with fixed mcp arguments
	cmd.Env, cmd.Dir = env, s.userHome

	var out, errb bytes.Buffer

	cmd.Stdout, cmd.Stderr = &out, &errb

	err := cmd.Run()
	if _, failed := errors.AsType[*exec.ExitError](err); !failed {
		return err
	}

	msg := errb.String()
	if msg == "" {
		msg = out.String()
	}

	s.printf("  error: claude %s: %s", strings.Join(args[:min(4, len(args))], " "), truncate(pyStrip(msg), 300))

	return nil
}

// sameVar compares environment variable names the way the OS does.
func sameVar(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}

	return a == b
}

// truncate keeps the first n characters.
func truncate(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}

	return string([]rune(s)[:n])
}
