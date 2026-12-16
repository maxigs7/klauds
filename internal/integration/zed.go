package integration

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"slices"

	"github.com/maxigs7/klauds/internal/jsonc"
	"github.com/maxigs7/klauds/internal/pyjson"
)

// Zed runs Claude through an ACP adapter (claude-agent-acp, "claude-acp" in its agent registry), which launches the
// binary $CLAUDE_CODE_EXECUTABLE names with cwd = the thread's project folder, so the router needs no hints. The
// adapter passes settings over stdin: the claude on PATH must be 2.1.327 or newer.
const (
	zedServers    = "agent_servers"
	zedAgent      = "claude-acp"
	zedEnv        = "env"
	zedExecutable = "CLAUDE_CODE_EXECUTABLE"
)

type zed struct {
	env      Env
	settings string
	dirs     []string // any of them means Zed is here
}

func newZed(env Env) *zed {
	var config, data string

	switch runtime.GOOS {
	case goosDarwin:
		config = filepath.Join(env.Home, ".config", "zed") // not Application Support, and XDG is ignored
		data = filepath.Join(supportBase(env), "Zed")
	case goosWindows:
		config = filepath.Join(supportBase(env), "Zed")
	default:
		config = filepath.Join(supportBase(env), "zed")
	}

	dirs := []string{config}
	if data != "" {
		dirs = append(dirs, data, "/Applications/Zed.app")
	}

	return &zed{env: env, settings: filepath.Join(config, "settings.json"), dirs: dirs}
}

func (h *zed) Name() string  { return "zed" }
func (h *zed) Title() string { return "Zed" }

func (h *zed) Notes() []string {
	return []string{
		"Restart Zed: threads already open keep the claude they started with.",
		"Threads run the claude on PATH, not the one bundled with Zed's adapter; it must be 2.1.327 or newer.",
	}
}

func (h *zed) installed() bool {
	return slices.ContainsFunc(h.dirs, isDir)
}

func (h *zed) load() (string, map[string]any, error) {
	text, err := readText(h.settings, "{}\n")
	if err != nil {
		return "", nil, err
	}

	data, err := load(text)
	if err != nil {
		return "", nil, fmt.Errorf("can't parse settings.json: %w", err)
	}

	return text, data, nil
}

// object returns the object at key of m, nil when the key is missing.
func object(m map[string]any, key string) (map[string]any, error) {
	v, ok := m[key]
	if !ok {
		return nil, nil
	}

	o, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s is not an object", key)
	}

	return o, nil
}

// agent returns the claude-acp entry and its env; either is nil when missing.
func (h *zed) agent(data map[string]any) (agent, env map[string]any, err error) {
	servers, err := object(data, zedServers)
	if err != nil {
		return nil, nil, err
	}

	if agent, err = object(servers, zedAgent); err != nil {
		return nil, nil, err
	}

	env, err = object(agent, zedEnv)

	return agent, env, err
}

func (h *zed) Check() Check {
	if !h.installed() {
		return Check{Status: NotInstalled}
	}

	where := h.env.Tilde(h.settings)

	_, data, err := h.load()
	if err != nil {
		return Check{Status: Error, Where: where, Detail: err.Error()}
	}

	agent, env, err := h.agent(data)
	if err != nil {
		return Check{Status: Error, Where: where, Detail: err.Error()}
	}

	v := env[zedExecutable]

	switch {
	case agent == nil:
		return Check{Status: Available, Where: where, Detail: "Claude Agent not added in Zed"}
	case !truthy(v):
		return Check{Status: Available, Where: where}
	case !h.env.IsRouter(pyStr(v)):
		return Check{Status: Drift, Where: where, Detail: fmt.Sprintf("%s is %s", zedExecutable, pyjson.Repr(v))}
	default:
		return Check{Status: Configured, Where: where}
	}
}

func (h *zed) Apply(ctx *Ctx) error {
	state := h.Check()

	switch state.Status {
	case NotInstalled:
		return errors.New("zed is not installed")
	case Error:
		return errors.New(state.Detail)
	case Configured:
		ctx.Printf("  already configured (%s)", state.Where)

		return nil
	}

	text, data, err := h.load()
	if err != nil {
		return err
	}

	agent, env, err := h.agent(data)
	if err != nil {
		return err
	}

	if v := env[zedExecutable]; truthy(v) {
		ctx.Printf("  note: replacing %s = %s", zedExecutable, pyjson.Repr(v))
	}

	if agent == nil {
		ctx.Printf("  note: adding Claude Agent (%s) to Zed's agents", zedAgent)

		agent = map[string]any{"type": "registry"}

		if text, err = jsonc.SetPath(text, []string{zedServers, zedAgent, "type"}, "registry"); err != nil {
			return err
		}
	}

	if text, err = jsonc.SetPath(text, []string{zedServers, zedAgent, zedEnv, zedExecutable}, h.env.Router); err != nil {
		return err
	}

	if env == nil {
		env = map[string]any{}
	}

	env[zedExecutable] = h.env.Router
	agent[zedEnv] = env

	servers, _ := data[zedServers].(map[string]any)
	if servers == nil {
		servers = map[string]any{}
	}

	servers[zedAgent] = agent
	data[zedServers] = servers

	return writeSettings(ctx, h.Name(), h.settings, text, data,
		fmt.Sprintf("set %s -> %s in %s", zedExecutable, h.env.Tilde(h.env.Router), h.env.Tilde(h.settings)))
}

// Remove drops the executable (and the env it leaves empty); the agent itself stays in Zed.
func (h *zed) Remove(ctx *Ctx) error {
	text, data, err := h.load()
	if err != nil {
		return err
	}

	agent, env, err := h.agent(data)
	if err != nil {
		return err
	}

	v, ok := env[zedExecutable]
	if !ok {
		ctx.Printf("  nothing to remove")

		return nil
	}

	if truthy(v) && !h.env.IsRouter(pyStr(v)) {
		ctx.Printf("  %s is %s, not klauds-route; leaving it", zedExecutable, pyjson.Repr(v))

		return nil
	}

	path := []string{zedServers, zedAgent, zedEnv}

	if len(env) > 1 {
		delete(env, zedExecutable)

		path = append(path, zedExecutable)
	} else {
		delete(agent, zedEnv)
	}

	if text, err = jsonc.RemovePath(text, path); err != nil {
		return err
	}

	return writeSettings(ctx, h.Name(), h.settings, text, data,
		fmt.Sprintf("remove %s from %s", zedExecutable, h.env.Tilde(h.settings)))
}
