package jsonc

import (
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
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

const pyDriver = `
import json, sys
sys.path.insert(0, sys.argv[1])
from integrations import jsonc
res = []
for o in json.loads(sys.stdin.buffer.read().decode("utf-8")):  # not the console code page
    try:
        if o["op"] == "loads":
            res.append({"out": "", "err": False, "value": jsonc.loads(o["text"])})
        elif o["op"] == "set":
            res.append({"out": jsonc.set_member(o["text"], o["key"], o["value"]), "err": False, "value": None})
        else:
            res.append({"out": jsonc.remove_member(o["text"], o["key"]), "err": False, "value": None})
    except jsonc.JsoncError:
        res.append({"out": "", "err": True, "value": None})
sys.stdout.buffer.write(json.dumps(res).encode("ascii"))
`

// TestParityWithPython runs every operation through lib/integrations/jsonc.py and this package.
func TestParityWithPython(t *testing.T) {
	t.Parallel()

	python, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not found")
	}

	lib, err := filepath.Abs(filepath.Join("..", "..", "lib"))
	if err != nil {
		t.Fatal(err)
	}

	in, _ := json.Marshal(ops())

	cmd := exec.CommandContext(t.Context(), python, "-I", "-c", pyDriver, lib) // #nosec G204 -- test driver
	cmd.Stdin = strings.NewReader(string(in))
	cmd.Stderr = os.Stderr

	raw, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}

	var want []result
	if err := json.Unmarshal(raw, &want); err != nil {
		t.Fatal(err)
	}

	if len(want) != len(ops()) {
		t.Fatalf("python returned %d results for %d operations", len(want), len(ops()))
	}

	errs := 0

	for i, o := range ops() {
		if want[i].Err {
			errs++
		}

		got := run(o)
		w := want[i]

		if got.Err != w.Err || got.Out != w.Out || !Equal(got.Value, normalize(w.Value)) {
			t.Errorf("%s %q on %q:\ngo     %+v\npython %+v", o.Op, o.Key, o.Text, got, w)
		}
	}

	if errs == 0 || errs == len(want) {
		t.Errorf("%d of %d operations failed in Python: the fixtures do not cover both outcomes", errs, len(want))
	}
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
