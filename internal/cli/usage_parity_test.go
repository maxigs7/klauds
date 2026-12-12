//go:build !windows

package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// usageFixture adds status line records, an old record, junk files and a settings override to a fixture.
func usageFixture(t *testing.T, f *fixture, now int64) {
	t.Helper()

	dir := func(acct string) string {
		d := filepath.Join(f.cfg, "state", "usage", acct)
		mkdir(t, d)

		return d
	}
	work, client := dir("work"), dir("client")
	week := time.Unix(now+2*86400+1800, 0).UTC().Format("2006-01-02T15:04:05+00:00")

	writeFile(t, filepath.Join(work, "s1.json"), fmt.Sprintf(`{"session_id":"s1","updated_at":%d,"cwd":%q,"model":"Opus",
"cost_usd":0.5,"lines_added":10,"lines_removed":2,"input_tokens":1500,"output_tokens":250000,
"rate_limits":{"five_hour":{"used_percentage":42.5,"resets_at":%d},"seven_day":{"used_percentage":85,"resets_at":%q}}}`,
		now-120, f.project, now+3630, week), 0o600)
	writeFile(t, filepath.Join(work, "s2.json"), fmt.Sprintf(`{"session_id":"s2","updated_at":%d,"cwd":%q,
"cost_usd":1.25,"input_tokens":2000000.0,"output_tokens":7,"lines_added":3,"lines_removed":0,
"rate_limits":{"five_hour":{"used_percentage":10,"resets_at":%d}}}`, now-3*86400, f.user, now-100), 0o600)
	writeFile(t, filepath.Join(work, "s3.json"), fmt.Sprintf(`{"updated_at":%d,"cwd":"/nonexistent/dir","cost_usd":0.1}`, now-10*86400), 0o600)
	writeFile(t, filepath.Join(work, "broken.json"), "{", 0o600)
	writeFile(t, filepath.Join(work, "notes.txt"), "x", 0o600)

	old := filepath.Join(work, "old.json")
	writeFile(t, old, fmt.Sprintf(`{"updated_at":%d}`, now-40*86400), 0o600)

	stale := time.Unix(now-40*86400, 0)
	if err := os.Chtimes(old, stale, stale); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(client, "s4.json"), fmt.Sprintf(`{"updated_at":%d,"cost_usd":3}`, now-20*86400), 0o600)
	writeFile(t, filepath.Join(f.cfg, "settings.work.json"), "{}", 0o600)
}

var header = regexp.MustCompile(`(?m)^(Claude accounts  ·  ).*$|("generated_at": )"[^"]*"`)

func TestUsageParityWithBash(t *testing.T) {
	t.Parallel()

	script, bash := parityTools(t)
	if _, err := exec.LookPath("python3"); err != nil {
		t.Skip("python3 not found")
	}

	tests := [][]string{
		{"overview"},
		{"usage"},
		{"usage", "--details"},
		{"usage", "--json"},
		{"usage", "work", "--details"},
		{"usage", "ghost", "work", "nope"},
	}

	for _, args := range tests {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			t.Parallel()

			now := time.Now().Unix()
			fb, fg := newFixture(t), newFixture(t)
			usageFixture(t, fb, now)
			usageFixture(t, fg, now)

			bashOut, bashErr, bashCode := runBashIn(t, bash, script, fb, nil, "", args)
			if bashOut == "" && bashErr == "" {
				t.Fatal("bash printed nothing: the comparison would pass vacuously")
			}

			goOut, goErr := fg.run(t, args...)

			norm := func(s string, f *fixture) string {
				return header.ReplaceAllString(strings.ReplaceAll(s, f.root, "{root}"), "$1$2<now>")
			}

			if norm(bashOut, fb) != norm(goOut, fg) {
				t.Errorf("stdout:\nbash %s\ngo   %s", norm(bashOut, fb), norm(goOut, fg))
			}

			if bashCode != exitCode(goErr) || norm(bashErr, fb) != norm(errLine(goErr), fg) {
				t.Errorf("error: bash %d %q, go %d %v", bashCode, bashErr, exitCode(goErr), goErr)
			}

			for _, f := range []*fixture{fb, fg} {
				if _, err := os.Stat(filepath.Join(f.cfg, "state", "usage", "work", "old.json")); !errors.Is(err, os.ErrNotExist) {
					t.Errorf("record older than 30 days kept: %v", err)
				}
			}
		})
	}
}

func TestRecordUsageParityWithBash(t *testing.T) {
	t.Parallel()

	script, bash := parityTools(t)

	jq, err := exec.LookPath("jq")
	if err != nil {
		t.Skip("jq not found (bash record-usage needs it)")
	}

	full := `{"session_id":"abc-1","cwd":"/w","workspace":{"current_dir":"/w/proj"},"model":{"display_name":"Opus 4.7"},
"cost":{"total_cost_usd":0.123,"total_lines_added":4,"total_lines_removed":1},
"context_window":{"total_input_tokens":1200,"total_output_tokens":30},
"rate_limits":{"five_hour":{"used_percentage":41.6,"resets_at":1800000000},"seven_day":{"used_percentage":7}}}`

	tests := []struct {
		name, configDir, input string
		args                   []string
		file                   string // record expected under state/usage, "" = none
	}{
		{"full", "{user}/.klauds/work", full, []string{"record-usage"}, "work/abc-1.json"},
		{"minimal", "{user}/.klauds/work", `{"session_id":"m","cwd":"/c"}`, []string{"record-usage"}, "work/m.json"},
		{"default account", "", `{"session_id":"d"}`, []string{"record-usage"}, "me/d.json"},
		{"unknown dir", "/other", `{"session_id":"x"}`, []string{"record-usage"}, ""},
		{"unsafe id", "{user}/.klauds/work", `{"session_id":"../x"}`, []string{"record-usage"}, ""},
		{"not json", "{user}/.klauds/work", `nope`, []string{"record-usage"}, ""},
		{"statusline default", "{user}/.klauds/work", full, []string{"statusline"}, ""},
		{"statusline empty", "{user}/.klauds/work", `{"session_id":"e"}`, []string{"statusline"}, ""},
		{"statusline command", "{user}/.klauds/work", full, []string{"statusline", "--", "wc", "-c"}, ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			fb, fg := newFixture(t), newFixture(t)

			env := func(f *fixture) map[string]string {
				m := map[string]string{"PATH": filepath.Dir(jq) + ":/usr/bin:/bin"}
				if tt.configDir != "" {
					m["CLAUDE_CONFIG_DIR"] = strings.ReplaceAll(tt.configDir, "{user}", f.user)
				}

				return m
			}

			bashOut, _, bashCode := runBashIn(t, bash, script, fb, env(fb), tt.input, tt.args)

			maps.Copy(fg.env, env(fg))

			fg.stdin = tt.input
			goOut, goErr := fg.run(t, tt.args...)

			if bashOut != goOut || bashCode != exitCode(goErr) {
				t.Errorf("bash %d %q, go %d %q (%v)", bashCode, bashOut, exitCode(goErr), goOut, goErr)
			}

			if tt.args[0] == "statusline" {
				waitForRecords(t, fb, fg)
			}

			b, g := records(t, fb), records(t, fg)
			if !equalJSON(b, g) {
				t.Errorf("records:\nbash %v\ngo   %v", b, g)
			}

			if tt.file != "" {
				if _, ok := g[tt.file]; !ok {
					t.Errorf("no record %s: %v", tt.file, g)
				}
			} else if tt.args[0] == "record-usage" && len(g) != 0 {
				t.Errorf("unexpected records %v", g)
			}
		})
	}
}

// waitForRecords gives bash's background record-usage time to finish.
func waitForRecords(t *testing.T, fb, fg *fixture) {
	t.Helper()

	want := len(records(t, fg))
	for range 50 {
		if len(records(t, fb)) >= want {
			return
		}

		time.Sleep(100 * time.Millisecond)
	}
}

// records reads every record under state/usage, keyed by "<account>/<file>", with updated_at dropped.
func records(t *testing.T, f *fixture) map[string]map[string]any {
	t.Helper()

	out := map[string]map[string]any{}
	root := filepath.Join(f.cfg, "state", "usage")

	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".") {
			return nil //nolint:nilerr // a missing dir means no records; dot files are writes in progress
		}

		b, err := os.ReadFile(path) // #nosec G304 -- test fixture
		if err != nil {
			t.Fatal(err)
		}

		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("%s: %v", path, err)
		}

		if _, ok := m["updated_at"].(float64); !ok {
			t.Errorf("%s: updated_at %v", path, m["updated_at"])
		}

		delete(m, "updated_at")

		rel, _ := filepath.Rel(root, path)
		out[filepath.ToSlash(rel)] = m

		return nil
	})

	return out
}

func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)

	return bytes.Equal(x, y)
}

func parityTools(t *testing.T) (script, bash string) {
	t.Helper()

	script, err := filepath.Abs(filepath.Join("..", "..", "bin", "klauds"))
	if err != nil {
		t.Fatal(err)
	}

	bash, err = exec.LookPath("bash")
	if err != nil {
		t.Skip("bash not found")
	}

	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("bin/klauds needs /usr/bin/python3")
	}

	return script, bash
}
