package usage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func appendFile(t *testing.T, path, content string) {
	t.Helper()

	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = f.Close() }()

	if _, err := f.WriteString(content); err != nil {
		t.Fatal(err)
	}
}

// assistant is one transcript line of an assistant message with usage.
func assistant(id, ts string, in, cacheCreate, cacheRead, out int) string {
	return `{"type":"assistant","timestamp":"` + ts + `","cwd":"/p","message":{"id":"` + id + `","model":"claude-x",` +
		`"usage":{"input_tokens":` + itoa(int64(in)) + `,"cache_creation_input_tokens":` + itoa(int64(cacheCreate)) +
		`,"cache_read_input_tokens":` + itoa(int64(cacheRead)) + `,"output_tokens":` + itoa(int64(out)) + "}}}\n"
}

func TestTranscripts(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	p := config.Paths{Home: filepath.Join(home, "cfg"), UserHome: home}
	hub := filepath.Join(home, ".claude")
	projects := filepath.Join(hub, "projects", "-p")
	work, desk := filepath.Join(home, "w"), filepath.Join(home, "d")
	accts := []config.Account{{Name: "work", Dir: work}, {Name: "desk", Dir: desk}}
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)
	ts := "2026-12-12T14:00:00.000Z"

	if err := os.MkdirAll(work, 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.Symlink(filepath.Join(hub, "projects"), filepath.Join(work, "projects")); err != nil {
		t.Fatal(err)
	}

	// work ran "a" (its history says so); Desktop ran "b" under ~/.claude, signed in as desk's Anthropic account.
	writeFile(t, filepath.Join(work, "history.jsonl"), `{"display":"x","sessionId":"a"}`+"\n")
	writeFile(t, filepath.Join(home, ".claude.json"), `{"oauthAccount":{"accountUuid":"u1"}}`)
	writeFile(t, filepath.Join(desk, ".claude.json"), `{"oauthAccount":{"accountUuid":"u1"}}`)
	writeFile(t, filepath.Join(work, ".claude.json"), `{"oauthAccount":{"accountUuid":"u2"}}`)

	// A message's usage repeats on each of its content lines; the unterminated last line is still being written.
	a := filepath.Join(projects, "a.jsonl")
	writeFile(t, a, `{"type":"user","timestamp":"`+ts+`","cwd":"/p"}`+"\n"+
		assistant("m1", ts, 10, 100, 5000, 7)+assistant("m1", ts, 10, 100, 5000, 7)+
		assistant("m2", ts, 1, 0, 9000, 3)+`{"type":"assistant","timestamp":"`+ts)
	writeFile(t, filepath.Join(projects, "a", "subagents", "agent-1.jsonl"), assistant("m3", ts, 2, 20, 0, 4))
	writeFile(t, filepath.Join(projects, "b.jsonl"), assistant("m4", ts, 5, 50, 0, 6))

	old := filepath.Join(projects, "old.jsonl")
	writeFile(t, old, assistant("m5", "2026-10-01T00:00:00Z", 1, 1, 0, 1))

	if err := os.Chtimes(old, now.AddDate(0, -2, 0), now.AddDate(0, -2, 0)); err != nil {
		t.Fatal(err)
	}

	// "s" drew a status line: its record keeps cost and takes the transcript's tokens.
	writeFile(t, filepath.Join(projects, "s.jsonl"), assistant("m6", ts, 3, 30, 0, 9))
	writeFile(t, filepath.Join(Dir(p, "work"), "s.json"),
		`{"session_id":"s","updated_at":`+itoa(now.Unix()-60)+`,"cost_usd":0.5,"input_tokens":99999,"output_tokens":1}`)

	build := func() Overview {
		return Builder{Paths: p, Now: func() time.Time { return now }, Sessions: func(string) int { return 0 }}.Build(accts)
	}

	check := func(o Overview, name string, sessions int, in, out string) {
		t.Helper()

		for _, st := range o.Accounts {
			if st.Name != name {
				continue
			}

			w := st.Activity.Week
			if w.Sessions != sessions || w.InputTokens.String() != in || w.OutputTokens.String() != out {
				t.Errorf("%s: %d sessions, %s in, %s out; want %d, %s, %s", name, w.Sessions, w.InputTokens, w.OutputTokens, sessions, in, out)
			}
		}
	}

	o := build()
	check(o, "work", 2, "166", "23") // a: 110 + 1 + 22 in, 7 + 3 + 4 out; s: 33 in, 9 out (cost from its record)
	check(o, "desk", 1, "55", "6")

	if c := o.Accounts[0].Activity.Week.CostUSD.String(); c != "0.5" {
		t.Errorf("work cost = %s", c)
	}

	// Finishing the partial line and adding a message is read from the saved offset, not from the start.
	appendFile(t, a, `"}`+"\n"+assistant("m7", "2026-12-12T14:30:00Z", 1000, 0, 0, 100))
	check(build(), "work", 2, "1166", "123")

	state, err := os.ReadFile(filepath.Join(p.Home, "state", "usage", transcriptsFile))
	if err != nil || strings.Contains(string(state), "old.jsonl") {
		t.Errorf("state: %v\n%s", err, state)
	}

	// A rewritten (shorter) transcript is read again from the start.
	writeFile(t, filepath.Join(projects, "b.jsonl"), assistant("m8", ts, 1, 0, 0, 1))
	check(build(), "desk", 1, "1", "1")
}

func TestTranscriptOwner(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	p := config.Paths{Home: filepath.Join(home, "cfg"), UserHome: home}
	projects := filepath.Join(home, ".claude", "projects", "-p")
	now := time.Date(2026, 12, 12, 15, 0, 0, 0, time.UTC)

	login := func(uuid string) string { return `{"oauthAccount":{"accountUuid":"` + uuid + `"}}` }

	// work and twin share a login; hub is the account ~/.claude is signed in as.
	accts := []config.Account{}

	for _, a := range []struct{ name, uuid, history string }{
		{"hub", "u1", "resumed"},
		{"work", "u2", "resumed"},
		{"twin", "u2", "shared"},
		{"relogged", "u3", "relogged"},
	} {
		dir := filepath.Join(home, a.name)
		accts = append(accts, config.Account{Name: a.name, Dir: dir})
		writeFile(t, filepath.Join(dir, ".claude.json"), login(a.uuid))
		writeFile(t, filepath.Join(dir, "history.jsonl"), `{"sessionId":"`+a.history+`"}`+"\n")
	}

	writeFile(t, filepath.Join(home, ".claude.json"), login("u1"))

	tests := []struct {
		sid    string
		owners []string
		want   string
	}{
		{"owner-only", []string{"u2"}, "work"},
		{"shared", []string{"u2"}, "twin"},
		{"resumed", []string{"u1", "u2"}, "work"},
		{"relogged", []string{"gone"}, "relogged"},
		{"unknown", []string{"gone"}, ""},
		{"no-owner", nil, "hub"},
	}

	for _, tt := range tests {
		var lines strings.Builder
		for _, u := range tt.owners {
			lines.WriteString(`{"type":"session-owner","accountUuid":"` + u + `","sessionId":"` + tt.sid + `"}` + "\n")
		}

		writeFile(t, filepath.Join(projects, tt.sid+".jsonl"), lines.String()+assistant("m", "2026-12-12T14:00:00Z", 1, 0, 0, 1))
	}

	// A subagent's transcript has no owner of its own.
	writeFile(t, filepath.Join(projects, "owner-only", "subagents", "agent-1.jsonl"), assistant("s", "2026-12-12T14:00:00Z", 1, 0, 0, 1))

	b := Builder{Paths: p}
	statePath := filepath.Join(p.Home, "state", "usage", transcriptsFile)

	check := func() {
		t.Helper()

		sessions := b.transcriptSessions(accts, epoch(now))
		for _, tt := range tests {
			if s := sessions[tt.sid]; s == nil || s.owner != tt.want {
				t.Errorf("%s: %+v, want owner %q", tt.sid, s, tt.want)
			}
		}
	}

	check()
	check() // from the saved state

	// State of a version that did not keep owners is dropped, though its offsets are at the end of the files.
	state, err := os.ReadFile(statePath)
	if err != nil {
		t.Fatal(err)
	}

	old := strings.NewReplacer(`"version":`+itoa(transcriptsVersion)+`,`, "", `"owner":"u2",`, "", `"owner":"gone",`, "").Replace(string(state))
	if strings.Contains(old, `"owner"`) || strings.Contains(old, `"version"`) {
		t.Fatalf("old state still has owners or a version: %s", old)
	}

	writeFile(t, statePath, old)
	check()
}

func TestHubOwner(t *testing.T) {
	t.Parallel()

	home := t.TempDir()
	b := Builder{Paths: config.Paths{Home: filepath.Join(home, "cfg"), UserHome: home}}

	if got := b.hubOwner([]config.Account{{Name: "x", Dir: filepath.Join(home, "x")}}); got != "" {
		t.Errorf("no hub login: owner %q", got)
	}

	if got := b.hubOwner([]config.Account{{Name: "x", Dir: filepath.Join(home, "x")}, {Name: "me", Dir: config.DefaultDir}}); got != "me" {
		t.Errorf("default account: owner %q", got)
	}

	if got := sessionOf(filepath.Join("p", "sid", "subagents", "agent-1.jsonl")); got != "sid" {
		t.Errorf("sessionOf subagent = %q", got)
	}
}
