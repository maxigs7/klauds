package integration

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func zedHost(t *testing.T, settings string) (*zed, func() string) {
	t.Helper()

	h := newZed(testEnv(t))
	if err := os.MkdirAll(filepath.Dir(h.settings), 0o750); err != nil {
		t.Fatal(err)
	}

	if settings != "" {
		if err := os.WriteFile(h.settings, []byte(settings), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return h, func() string {
		b, err := os.ReadFile(h.settings)
		if err != nil {
			t.Fatal(err)
		}

		return string(b)
	}
}

func TestZed(t *testing.T) {
	t.Parallel()

	const noEnv = `{
  // agents
  "agent_servers": {
    "codex-acp": {
      "type": "registry",
    },
    "claude-acp": {
      "type": "registry"
    }
  },
  "base_keymap": "VSCode",
}
`

	const wired = `{
  // agents
  "agent_servers": {
    "codex-acp": {
      "type": "registry",
    },
    "claude-acp": {
      "type": "registry",
      "env": {
        "CLAUDE_CODE_EXECUTABLE": "ROUTER"
      }
    }
  },
  "base_keymap": "VSCode",
}
`

	const added = `{
  "agent_servers": {
    "claude-acp": {
      "type": "registry",
      "env": {
        "CLAUDE_CODE_EXECUTABLE": "ROUTER"
      }
    }
  }
}
`

	const otherEnv = `{"agent_servers": {"claude-acp": {"type": "registry", "env": {"A": "1"}}}}`

	tests := []struct {
		name, before, status, after, removed string
	}{
		{"agent without env", noEnv, Available, wired, noEnv},
		{"no settings file", "", Available, added, "{\n  \"agent_servers\": {\n    \"claude-acp\": {\n      \"type\": \"registry\"\n    }\n  }\n}\n"},
		{"empty containers", "{\n  \"agent_servers\": {}\n}\n", Available, added, ""},
		{"other env", otherEnv, Available, strings.Replace(otherEnv, `"1"`, `"1", "CLAUDE_CODE_EXECUTABLE": "ROUTER"`, 1), strings.Replace(otherEnv, `"1"`, `"1" `, 1)},
		{"other binary", strings.Replace(wired, "ROUTER", "/opt/claude", 1), Drift, wired, noEnv},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			h, read := zedHost(t, tt.before)
			c, out := ctx(h.env, false)

			if got := h.Check(); got.Status != tt.status {
				t.Fatalf("before: %+v, want %s", got, tt.status)
			}

			if err := h.Apply(c); err != nil {
				t.Fatal(err)
			}

			router := strings.ReplaceAll(h.env.Router, `\`, `\\`) // as JSON
			if got, want := read(), strings.Replace(tt.after, "ROUTER", router, 1); got != want {
				t.Errorf("applied:\n%s\nwant:\n%s", got, want)
			}

			if got := h.Check(); got.Status != Configured {
				t.Errorf("after: %+v", got)
			}

			if err := h.Remove(c); err != nil {
				t.Fatal(err)
			}

			if got := read(); tt.removed != "" && got != tt.removed {
				t.Errorf("removed:\n%s\nwant:\n%s", got, tt.removed)
			}

			if got := h.Check(); got.Status != Available {
				t.Errorf("after remove: %+v\n%s", got, out)
			}
		})
	}
}

func TestZedLeavesAlone(t *testing.T) {
	t.Parallel()

	const foreign = `{"agent_servers": {"claude-acp": {"env": {"CLAUDE_CODE_EXECUTABLE": "/opt/claude"}}}}`

	h, read := zedHost(t, foreign)
	c, _ := ctx(h.env, false)

	if err := h.Remove(c); err != nil || read() != foreign {
		t.Errorf("remove touched a foreign executable: %v\n%s", err, read())
	}

	dry, _ := ctx(h.env, true)
	if err := h.Apply(dry); err != nil || read() != foreign {
		t.Errorf("dry run wrote: %v\n%s", err, read())
	}

	for _, broken := range []string{`[1]`, `{"agent_servers": null}`, `{"agent_servers": {"claude-acp": {"env": []}}}`} {
		h, read := zedHost(t, broken)

		if got := h.Check(); got.Status != Error {
			t.Errorf("%s: %+v", broken, got)
		}

		if err := h.Apply(c); err == nil || read() != broken {
			t.Errorf("%s: apply = %v, file %s", broken, err, read())
		}
	}
}
