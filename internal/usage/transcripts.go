package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/maxigs7/klauds/internal/config"
)

// Sessions that never draw a status line (Claude Desktop's Code tab, terminals without one) still leave
// transcripts: projects/<project>/<session>.jsonl, plus <session>/subagents/*.jsonl. They are read incrementally
// (offsets in state/usage/transcripts.json) and become session records of the account that ran them: the one signed in
// as the transcript's session-owner, else the one whose history.jsonl names the session, else, for a transcript
// without an owner, the account signed in as the ~/.claude login (Desktop runs there).
// Transcripts carry no cost or line counts; tokens are new input (input + cache creation) and output. They are also
// the token counts of sessions that have a status line record, whose own numbers are a snapshot of the context.

const transcriptsFile = "transcripts.json"

// transcriptsVersion goes up when transcripts must be read again for something earlier versions did not keep.
const transcriptsVersion = 2

type transcriptState struct {
	Version int                    `json:"version"`
	Files   map[string]*transcript `json:"files"`
}

// transcript is how far one file was read and what it added up to.
type transcript struct {
	Offset  int64   `json:"offset"`
	Session string  `json:"session"`
	Owner   string  `json:"owner,omitempty"` // accountUuid of the last session-owner line
	Cwd     string  `json:"cwd,omitempty"`
	Model   string  `json:"model,omitempty"`
	Last    float64 `json:"last"`
	LastID  string  `json:"last_id,omitempty"` // a message's usage repeats on each of its lines
	Input   int64   `json:"input_tokens"`
	Output  int64   `json:"output_tokens"`
}

type transcriptLine struct {
	Type      string `json:"type"`
	Timestamp string `json:"timestamp"`
	Cwd       string `json:"cwd"`
	Message   *struct {
		ID    string `json:"id"`
		Model string `json:"model"`
		Usage *struct {
			Input         int64 `json:"input_tokens"`
			CacheCreation int64 `json:"cache_creation_input_tokens"`
			Output        int64 `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`
}

// sessionTotals is one session's transcripts, summed, and the account that ran it ("" if none is known).
type sessionTotals struct {
	transcript

	owner string
}

// transcriptSessions reads the transcripts and returns their sessions by id.
func (b Builder) transcriptSessions(accounts []config.Account, now float64) map[string]*sessionTotals {
	statePath := filepath.Join(b.Paths.Home, "state", "usage", transcriptsFile)
	st := loadTranscriptState(statePath)
	seen := map[string]bool{}

	for _, root := range b.projectRoots(accounts) {
		for _, f := range transcriptFiles(root) {
			seen[f] = true
			readTranscript(st, f, now)
		}
	}

	for f := range st.Files {
		if !seen[f] {
			delete(st.Files, f)
		}
	}

	if len(st.Files) > 0 || isFile(statePath) {
		if data, err := json.Marshal(st); err == nil {
			_ = os.MkdirAll(filepath.Dir(statePath), 0o700)
			_ = config.WriteAtomic(statePath, data)
		}
	}

	return b.attribute(accounts, st, now)
}

// projectRoots are the distinct projects/ folders of the hub and of every account (most link to the hub's).
func (b Builder) projectRoots(accounts []config.Account) []string {
	var roots []string

	add := func(dir string) {
		p := filepath.Join(dir, "projects")
		if r, err := filepath.EvalSymlinks(p); err == nil && isDir(r) && !slices.Contains(roots, r) {
			roots = append(roots, r)
		}
	}

	add(filepath.Join(b.Paths.UserHome, ".claude"))

	for _, a := range accounts {
		add(b.Paths.ConfigDir(a))
	}

	return roots
}

func transcriptFiles(root string) []string {
	top, _ := filepath.Glob(filepath.Join(root, "*", "*.jsonl"))
	sub, _ := filepath.Glob(filepath.Join(root, "*", "*", "subagents", "*.jsonl"))

	return append(top, sub...)
}

// sessionOf is the session a transcript belongs to: its name, or for a subagent the folder of its parent session.
func sessionOf(path string) string {
	if filepath.Base(filepath.Dir(path)) == "subagents" {
		return filepath.Base(filepath.Dir(filepath.Dir(path)))
	}

	return strings.TrimSuffix(filepath.Base(path), ".jsonl")
}

func loadTranscriptState(path string) *transcriptState {
	st := &transcriptState{}

	if b, err := os.ReadFile(path); err == nil { // #nosec G304 -- klauds' own state file
		_ = json.Unmarshal(b, st)
	}

	if st.Version != transcriptsVersion || st.Files == nil {
		return &transcriptState{Version: transcriptsVersion, Files: map[string]*transcript{}}
	}

	return st
}

// readTranscript adds the complete lines written since the last read; a file older than the records' 30 days is
// forgotten, a shorter one is read again from the start.
func readTranscript(st *transcriptState, path string, now float64) {
	info, err := os.Stat(path)
	if err != nil || now-epoch(info.ModTime()) > keepDays*86400 {
		delete(st.Files, path)

		return
	}

	t := st.Files[path]
	if t == nil || info.Size() < t.Offset {
		t = &transcript{Session: sessionOf(path)}
		st.Files[path] = t
	}

	if info.Size() == t.Offset {
		return
	}

	f, err := os.Open(path) // #nosec G304 -- Claude Code's transcripts
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()

	if _, err := f.Seek(t.Offset, io.SeekStart); err != nil {
		return
	}

	r := bufio.NewReaderSize(f, 1<<20)

	for {
		line, err := r.ReadBytes('\n')
		if err != nil { // an unterminated last line is still being written: read it next time
			return
		}

		t.Offset += int64(len(line))
		t.addOwner(line)
		t.add(line)
	}
}

// addOwner keeps the account of a session-owner line, which has no timestamp.
func (t *transcript) addOwner(line []byte) {
	if !bytes.Contains(line, []byte(`"session-owner"`)) {
		return
	}

	var l struct {
		Type    string `json:"type"`
		Account string `json:"accountUuid"`
	}

	if json.Unmarshal(line, &l) == nil && l.Type == "session-owner" && l.Account != "" {
		t.Owner = l.Account
	}
}

func (t *transcript) add(line []byte) {
	if !bytes.Contains(line, []byte(`"timestamp"`)) {
		return
	}

	var l transcriptLine
	if json.Unmarshal(line, &l) != nil {
		return
	}

	if l.Cwd != "" {
		t.Cwd = l.Cwd
	}

	if ts, err := time.Parse(time.RFC3339Nano, l.Timestamp); err == nil && epoch(ts) > t.Last {
		t.Last = epoch(ts)
	}

	m := l.Message
	if l.Type != "assistant" || m == nil || m.Usage == nil || (m.ID != "" && m.ID == t.LastID) {
		return
	}

	t.LastID = m.ID
	t.Input += m.Usage.Input + m.Usage.CacheCreation
	t.Output += m.Usage.Output

	if m.Model != "" && !strings.HasPrefix(m.Model, "<") {
		t.Model = m.Model
	}
}

// attribute sums the transcripts per session and finds the account that ran each.
func (b Builder) attribute(accounts []config.Account, st *transcriptState, now float64) map[string]*sessionTotals {
	ownerOf := b.ownerLookup(accounts)
	sessions := map[string]*sessionTotals{}

	for _, path := range sortedKeys(st.Files) {
		t := st.Files[path]
		if t.Last == 0 || now-t.Last > keepDays*86400 {
			continue
		}

		s := sessions[t.Session]
		if s == nil {
			s = &sessionTotals{transcript: transcript{Session: t.Session}}
			sessions[t.Session] = s
		}

		s.Input += t.Input
		s.Output += t.Output
		s.Owner = cmpOr(t.Owner, s.Owner)

		if t.Last >= s.Last {
			s.Last = t.Last
		}

		if s.Cwd == "" || filepath.Base(filepath.Dir(path)) != "subagents" {
			s.Cwd = cmpOr(t.Cwd, s.Cwd)
			s.Model = cmpOr(t.Model, s.Model)
		}
	}

	for sid, s := range sessions {
		s.owner = ownerOf(sid, s.Owner)
	}

	return sessions
}

// ownerLookup returns a func that names the account that ran a session, given its session-owner's accountUuid ("" if
// the transcript has none). Accounts can share an Anthropic login: history.jsonl then tells them apart. An owner that
// matches no account is not the hub's: "".
func (b Builder) ownerLookup(accounts []config.Account) func(sid, uuid string) string {
	histories := make([]map[string]bool, len(accounts))
	uuids := make([]string, len(accounts))

	for i, a := range accounts {
		histories[i] = historySessions(filepath.Join(b.Paths.ConfigDir(a), "history.jsonl"))
		uuids[i] = b.loginUUID(a)
	}

	hubOwner := b.hubOwner(accounts)

	return func(sid, uuid string) string {
		signedIn, named := "", ""

		for i, a := range accounts {
			match := uuid != "" && uuids[i] == uuid

			switch {
			case match && histories[i][sid]:
				return a.Name
			case match:
				signedIn = cmpOr(signedIn, a.Name)
			case histories[i][sid]:
				named = cmpOr(named, a.Name)
			}
		}

		if name := cmpOr(signedIn, named); name != "" || uuid != "" {
			return name
		}

		return hubOwner
	}
}

func tokenCount(n int64) json.Number { return json.Number(strconv.FormatInt(n, 10)) }

// withTranscripts sets the transcripts' token counts on the status line records of byAccount and adds a record for
// each other session with tokens, under the account that ran it.
func withTranscripts(byAccount map[string][]record, sessions map[string]*sessionTotals) {
	for _, rs := range byAccount {
		for _, r := range rs {
			sid, _ := r.fields["session_id"].(string)
			if s, ok := sessions[sid]; ok && s.Input+s.Output > 0 {
				r.fields["input_tokens"], r.fields["output_tokens"] = tokenCount(s.Input), tokenCount(s.Output)
				s.owner = "" // counted
			}
		}
	}

	for _, sid := range sortedKeys(sessions) {
		s := sessions[sid]
		if _, ok := byAccount[s.owner]; !ok || s.Input+s.Output == 0 {
			continue
		}

		byAccount[s.owner] = append(byAccount[s.owner], record{updatedAt: s.Last, fields: map[string]any{
			"session_id": sid, "cwd": s.Cwd, "model": s.Model, "source": "transcript",
			"input_tokens": tokenCount(s.Input), "output_tokens": tokenCount(s.Output),
		}})
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}

	return b
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// historySessions are the session ids of an account's history.jsonl (its prompts, one line each).
func historySessions(path string) map[string]bool {
	out := map[string]bool{}

	f, err := os.Open(path) // #nosec G304 -- an account's own history
	if err != nil {
		return out
	}
	defer func() { _ = f.Close() }()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 1<<20), 64<<20)

	for sc.Scan() {
		var l struct {
			SessionID string `json:"sessionId"`
		}

		if json.Unmarshal(sc.Bytes(), &l) == nil && l.SessionID != "" {
			out[l.SessionID] = true
		}
	}

	return out
}

// hubOwner is the account that sessions under ~/.claude belong to: a "default" account, else the one signed in as
// the same Anthropic account as ~/.claude's login (Claude Desktop's).
func (b Builder) hubOwner(accounts []config.Account) string {
	for _, a := range accounts {
		if a.IsDefault() {
			return a.Name
		}
	}

	hub := accountUUID(filepath.Join(b.Paths.UserHome, ".claude.json"))
	if hub == "" {
		return ""
	}

	for _, a := range accounts {
		if b.loginUUID(a) == hub {
			return a.Name
		}
	}

	return ""
}

// loginUUID is the Anthropic account a is signed in as; a default account keeps .claude.json next to ~/.claude.
func (b Builder) loginUUID(a config.Account) string {
	if a.IsDefault() {
		return accountUUID(filepath.Join(b.Paths.UserHome, ".claude.json"))
	}

	return accountUUID(filepath.Join(a.Dir, ".claude.json"))
}

func accountUUID(path string) string {
	b, err := os.ReadFile(path) // #nosec G304 -- an account's own state file
	if err != nil {
		return ""
	}

	var doc struct {
		OAuthAccount struct {
			UUID string `json:"accountUuid"`
		} `json:"oauthAccount"`
	}

	_ = json.Unmarshal(b, &doc)

	return doc.OAuthAccount.UUID
}
