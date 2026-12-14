package usage

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

// Dir is where the status line records of account live: <config home>/state/usage/<account>.
func Dir(p config.Paths, account string) string {
	return filepath.Join(p.Home, "state", "usage", account)
}

// ErrSkip means the input is not recorded (unknown config dir, no or unsafe session id, not JSON).
var ErrSkip = errors.New("not recorded")

// AccountFor is the account whose config dir is configDir ("" = Claude Code's default dir, a "default" account).
func AccountFor(accounts []config.Account, configDir string) (config.Account, bool) {
	want := configDir
	if want == "" {
		want = config.DefaultDir
	}

	for _, a := range accounts {
		if a.Dir == want {
			return a, true
		}
	}

	return config.Account{}, false
}

// Record stores the totals and plan limits of one status line render as state/usage/<account>/<session>.json
// (port of `klauds record-usage`, same keys as its jq filter).
func Record(p config.Paths, account string, input []byte, now time.Time) error {
	var in map[string]json.RawMessage
	if err := json.Unmarshal(input, &in); err != nil {
		return ErrSkip
	}

	sid := str(in["session_id"])
	if sid == "" || strings.ContainsAny(sid, `/\`) || strings.HasPrefix(sid, ".") {
		return ErrSkip
	}

	cost, ctx, workspace, model := obj(in["cost"]), obj(in["context_window"]), obj(in["workspace"]), obj(in["model"])

	cwd := alt(workspace["current_dir"], in["cwd"])
	rec := []kv{
		{"session_id", in["session_id"]},
		{"updated_at", json.RawMessage(itoa(now.Unix()))},
		{"cwd", orNull(cwd)},
		{"model", orNull(model["display_name"])},
		{"cost_usd", alt(cost["total_cost_usd"], zero)},
		{"lines_added", alt(cost["total_lines_added"], zero)},
		{"lines_removed", alt(cost["total_lines_removed"], zero)},
		{"input_tokens", alt(ctx["total_input_tokens"], zero)},
		{"output_tokens", alt(ctx["total_output_tokens"], zero)},
		{"rate_limits", alt(in["rate_limits"], null)},
	}

	var buf bytes.Buffer

	buf.WriteByte('{')

	for i, f := range rec {
		if i > 0 {
			buf.WriteByte(',')
		}

		k, _ := json.Marshal(f.k)
		buf.Write(k)
		buf.WriteByte(':')

		if err := json.Compact(&buf, f.v); err != nil {
			return ErrSkip
		}
	}

	buf.WriteString("}\n")

	dir := Dir(p, account)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}

	tmp, err := os.CreateTemp(dir, "."+sid+".*")
	if err != nil {
		return err
	}

	_, err = tmp.Write(buf.Bytes())
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), filepath.Join(dir, sid+".json"))
	}

	if err != nil {
		_ = os.Remove(tmp.Name())
	}

	return err
}

type kv struct {
	k string
	v json.RawMessage
}

var (
	zero = json.RawMessage("0")
	null = json.RawMessage("null")
)

func itoa(n int64) string { b, _ := json.Marshal(n); return string(b) }

// alt is jq's `a // b`: a unless it is missing, null or false.
func alt(a, b json.RawMessage) json.RawMessage {
	t := strings.TrimSpace(string(a))
	if t == "" || t == "null" || t == "false" {
		return b
	}

	return a
}

func orNull(v json.RawMessage) json.RawMessage { return alt(v, null) }

func obj(v json.RawMessage) map[string]json.RawMessage {
	var m map[string]json.RawMessage

	_ = json.Unmarshal(v, &m)

	return m
}

func str(v json.RawMessage) string {
	var s string
	if json.Unmarshal(v, &s) != nil {
		return ""
	}

	return s
}
