package hubsync

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/maxigs7/klauds/internal/ojson"
)

func obj(t *testing.T, s string) *ojson.Object {
	t.Helper()

	v, err := ojson.Decode([]byte(s))
	if err != nil {
		t.Fatalf("%s: %v", s, err)
	}

	o, ok := v.(*ojson.Object)
	if !ok {
		t.Fatalf("%s is not an object", s)
	}

	return o
}

func TestMergeInto(t *testing.T) {
	t.Parallel()

	tests := []struct{ target, src, want string }{
		{`{}`, `{"a": 1}`, `{"a": 1}`},
		{`{"a": 1, "b": 2}`, `{"a": 3}`, `{"a": 3, "b": 2}`},
		{`{"p": {"allow": ["x"], "mode": "a"}}`, `{"p": {"allow": ["y", "x", "y"], "deny": []}}`, `{"p": {"allow": ["x", "y"], "mode": "a", "deny": []}}`},
		{`{"a": [1, 2]}`, `{"a": [2.0, 3]}`, `{"a": [1, 2, 3]}`},
		{`{"a": {"x": 1}}`, `{"a": [1]}`, `{"a": [1]}`},
		{`{"a": [1]}`, `{"a": {"x": 1}}`, `{"a": {"x": 1}}`},
		{`{"z": 1, "a": 2}`, `{"m": 3, "a": 4}`, `{"z": 1, "a": 4, "m": 3}`},
	}

	for _, tt := range tests {
		target := obj(t, tt.target)
		MergeInto(target, obj(t, tt.src))

		if got := ojson.Compact(target); got != ojson.Compact(obj(t, tt.want)) {
			t.Errorf("merge %s into %s = %s, want %s", tt.src, tt.target, got, tt.want)
		}
	}
}

func TestSubtractAndRemove(t *testing.T) {
	t.Parallel()

	// What sync wrote last time (prev), what the shared files say now (desired), the account's file (current).
	prev := obj(t, `{"model": "opus", "env": {"A": "1", "B": "2"}, "permissions": {"allow": ["x", "y"]}, "gone": true}`)
	desired := obj(t, `{"model": "sonnet", "env": {"A": "1"}, "permissions": {"allow": ["x"]}}`)
	current := obj(t, `{"model": "opus", "env": {"A": "1", "B": "2", "C": "mine"}, "permissions": {"allow": ["x", "y", "z"]}, "gone": true, "mine": 1}`)

	stale := Subtract(prev, desired)
	if got := ojson.Compact(stale); got != `{"env": {"B": "2"}, "permissions": {"allow": ["y"]}, "gone": true}` {
		t.Errorf("subtract = %s", got)
	}

	RemoveFrom(current, stale)
	MergeInto(current, desired)

	if got := ojson.Compact(current); got != `{"model": "sonnet", "env": {"A": "1", "C": "mine"}, "permissions": {"allow": ["x", "z"]}, "mine": 1}` {
		t.Errorf("sync result = %s", got)
	}
}

func TestRemoveKeepsChangedScalar(t *testing.T) {
	t.Parallel()

	target := obj(t, `{"model": "changed by hand", "l": ["a"], "o": {"k": 1}}`)
	RemoveFrom(target, obj(t, `{"model": "opus", "l": ["a"], "o": {"k": 1}}`))

	if got := ojson.Compact(target); got != `{"model": "changed by hand"}` {
		t.Errorf("remove = %s", got)
	}
}

func TestCommon(t *testing.T) {
	t.Parallel()

	tests := []struct {
		values []string
		want   string // "" = None
	}{
		{[]string{`{"a": 1, "b": 2}`, `{"b": 2, "a": 1}`}, `{"a": 1, "b": 2}`},
		{[]string{`{"a": 1, "b": 2}`, `{"a": 1, "b": 3}`}, `{"a": 1}`},
		{[]string{`{"a": 1}`, `{"b": 1}`}, ""},
		{[]string{`{"l": [1, 2, 3]}`, `{"l": [3, 1]}`, `{"l": [1, 3, 9]}`}, `{"l": [1, 3]}`},
		{[]string{`{"l": [1]}`, `{"l": [2]}`}, ""},
		{[]string{`{"o": {"x": 1, "y": 2}}`, `{"o": {"x": 1}}`}, `{"o": {"x": 1}}`},
		{[]string{`{"v": 0}`, `{"v": 0.0}`}, `{"v": 0}`},
		{[]string{`{"n": null}`, `{"n": null}`}, ""},
		{[]string{`{"a": 1}`}, `{"a": 1}`},
	}

	for _, tt := range tests {
		values := make([]any, len(tt.values))
		for i, v := range tt.values {
			values[i] = obj(t, v)
		}

		got := ""
		if c := Common(values); c != nil {
			got = ojson.Compact(c)
		}

		want := ""
		if tt.want != "" {
			want = ojson.Compact(obj(t, tt.want))
		}

		if got != want {
			t.Errorf("common %v = %s, want %s", tt.values, got, want)
		}
	}
}

const pyMerge = `
import json, sys
sys.path.insert(0, sys.argv[1])
import claude_sync as cs
out = []
for c in json.loads(sys.stdin.buffer.read().decode("utf-8")):
    a, b = c["a"], c["b"]
    if c["op"] == "merge":
        cs.merge_into(a, b); out.append(a)
    elif c["op"] == "subtract":
        out.append(cs.subtract(a, b))
    elif c["op"] == "remove":
        cs.remove_from(a, b); out.append(a)
    else:
        out.append(cs.common([a, b]))
sys.stdout.buffer.write(json.dumps(out).encode("ascii"))
`

// TestMergeParityWithPython runs every pair of samples through claude_sync.py's merge helpers and these.
func TestMergeParityWithPython(t *testing.T) {
	t.Parallel()

	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not found")
	}

	lib, err := filepath.Abs(filepath.Join("..", "..", "lib"))
	if err != nil {
		t.Fatal(err)
	}

	samples := []string{
		`{}`, `{"a": 1}`, `{"a": 1.0, "b": [1, 2]}`, `{"b": [2, 3, {"k": 1}], "a": {"x": null}}`,
		`{"a": {"x": 1, "y": [true]}, "c": "ñ"}`, `{"a": {"x": 2}, "b": [3, 1]}`, `{"c": "ñ", "b": [], "a": false}`,
		`{"a": [1, [2]], "b": {"k": 1}}`, `{"a": [[2], 1], "b": {}}`,
	}

	type kase struct {
		Op string          `json:"op"`
		A  json.RawMessage `json:"a"`
		B  json.RawMessage `json:"b"`
	}

	var cases []kase

	for _, op := range []string{"merge", "subtract", "remove", "common"} {
		for _, a := range samples {
			for _, b := range samples {
				cases = append(cases, kase{op, json.RawMessage(a), json.RawMessage(b)})
			}
		}
	}

	in, _ := json.Marshal(cases)

	cmd := exec.CommandContext(t.Context(), python, "-I", "-c", pyMerge, lib) // #nosec G204 -- test driver
	cmd.Stdin = strings.NewReader(string(in))
	cmd.Stderr = os.Stderr

	cmd.Env = append(os.Environ(), "HOME="+t.TempDir())

	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	want, err := ojson.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}

	wl, _ := want.([]any)
	if len(wl) != len(cases) {
		t.Fatalf("python returned %d results for %d cases", len(wl), len(cases))
	}

	for i, c := range cases {
		a, b := obj(t, string(c.A)), obj(t, string(c.B))

		var got any

		switch c.Op {
		case "merge":
			MergeInto(a, b)
			got = a
		case "subtract":
			got = Subtract(a, b)
		case "remove":
			RemoveFrom(a, b)
			got = a
		default:
			got = Common([]any{a, b})
		}

		if g, w := ojson.Compact(got), ojson.Compact(wl[i]); g != w {
			t.Errorf("%s %s %s:\ngo     %s\npython %s", c.Op, c.A, c.B, g, w)
		}
	}
}
