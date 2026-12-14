package hubsync

import (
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
