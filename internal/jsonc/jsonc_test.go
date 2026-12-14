package jsonc

import (
	"errors"
	"maps"
	"testing"
)

const wrapper = "claudeCode.claudeProcessWrapper"

// texts are settings files as editors and people write them.
var texts = []string{
	"{}\n",
	"{}",
	"{\n}\n",
	"  {  }  ",
	"{\n  \"a\": 1\n}\n",
	"{\n  \"a\": 1,\n}\n",
	"{\n    \"a\": 1,\n    \"b\": [1, 2]\n}\n",
	"{\"a\": 1, \"b\": 2}",
	"{\"a\": 1, \"b\": 2,}",
	"{\n\t\"editor.fontSize\": 14, // size\n\t/* block */ \"x\": {\"y\": [true, null, -1.5e3]}\n}\n",
	"// header\n{\n  // the wrapper\n  \"" + wrapper + "\": \"/old\",\n  \"z\": \"q\\\"uote\"\n}\n",
	"{\n  \"" + wrapper + "\": \"/old\"\n}\n",
	"{\n  \"a\": 1,\n  \"" + wrapper + "\": \"/old\",\n  \"b\": 2\n}\n",
	"{\n  \"a\": 1,\n  \"" + wrapper + "\": \"/old\"\n}\n",
	"{\n  \"a\": 1, \"" + wrapper + "\": \"/old\"\n}\n",
	"{\n  \"workbench.settings.applyToAllProfiles\": [\"x\"],\n  \"ünï\": \"código\"\n}\n",
	"{\r\n  \"a\": 1\r\n}\r\n",
	"{\"a\": \"https://x//y\", \"b\": \"/* not a comment */\"}",
	// malformed
	"",
	"[]",
	"{\"a\": 1",
	"{\"a\" 1}",
	"{\"a\": 1} trailing",
	"{\"a\": /* open",
	"{\"a\": \"open",
	"{\"a\": tru}",
	"{a: 1}",
}

type op struct {
	Text  string `json:"text"`
	Op    string `json:"op"` // loads, set, remove
	Key   string `json:"key"`
	Value any    `json:"value"`
}

type result struct {
	Out   string `json:"out"`
	Err   bool   `json:"err"`
	Value any    `json:"value"`
}

func ops() []op {
	var out []op

	for _, t := range texts {
		out = append(out,
			op{Text: t, Op: "loads"},
			op{Text: t, Op: "set", Key: wrapper, Value: "/Users/ana/.local/bin/klauds-route"},
			op{Text: t, Op: "set", Key: "workbench.settings.applyToAllProfiles", Value: []any{"x", wrapper}},
			op{Text: t, Op: "set", Key: "a", Value: []any{}},
			op{Text: t, Op: "set", Key: "ñ", Value: "C:\\Users\\Ana Ruiz\\klauds-route.exe"},
			op{Text: t, Op: "remove", Key: wrapper},
			op{Text: t, Op: "remove", Key: "a"},
			op{Text: t, Op: "remove", Key: "missing"},
		)
	}

	return out
}

func run(o op) result {
	var (
		out string
		err error
	)

	switch o.Op {
	case "loads":
		var v any

		v, err = Loads(o.Text)
		if err == nil {
			return result{Value: normalize(v)}
		}
	case "set":
		out, err = SetMember(o.Text, o.Key, o.Value)
	case "remove":
		out, err = RemoveMember(o.Text, o.Key)
	}

	if err != nil {
		if _, ok := errors.AsType[*Error](err); !ok {
			return result{Out: "non-jsonc error: " + err.Error(), Err: true}
		}

		return result{Err: true}
	}

	return result{Out: out}
}

// TestRoundTrip checks that every edit re-parses to exactly the intended settings.
func TestRoundTrip(t *testing.T) {
	t.Parallel()

	for _, o := range ops() {
		before, err := Loads(o.Text)
		if err != nil || o.Op == "loads" {
			continue
		}

		obj, ok := before.(map[string]any)
		if !ok {
			continue
		}

		r := run(o)
		if r.Err {
			continue
		}

		after, err := Loads(r.Out)
		if err != nil {
			t.Errorf("%s %q on %q gave invalid JSONC: %v\n%s", o.Op, o.Key, o.Text, err, r.Out)

			continue
		}

		want := maps.Clone(obj)

		if o.Op == "set" {
			want[o.Key] = o.Value
		} else {
			delete(want, o.Key)
		}

		if !Equal(after, want) {
			t.Errorf("%s %q on %q changed more than intended:\n%s", o.Op, o.Key, o.Text, r.Out)
		}
	}
}

func TestMembers(t *testing.T) {
	t.Parallel()

	text := "{\n  \"a\": 1, // c\n  \"b\": [2]\n}\n"

	open, closeIdx, ms, err := Members(text)
	if err != nil || open != 0 || text[closeIdx] != '}' || len(ms) != 2 {
		t.Fatalf("Members = %d %d %v %v", open, closeIdx, ms, err)
	}

	if ms[0].Key != "a" || text[ms[0].ValueStart:ms[0].ValueEnd] != "1" || text[ms[0].Comma] != ',' || ms[1].Comma != -1 {
		t.Errorf("members %+v", ms)
	}
}
