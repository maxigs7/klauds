package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Claude Desktop keeps a list of its Code sessions per claude.ai account:
// <data dir>/claude-code-sessions/<accountUuid>/<organizationUuid>/local_*.json. Its transcripts have no session-owner,
// so the list is what tells who ran them.

// DesktopDir is Claude Desktop's data dir on goos.
func DesktopDir(goos, userHome string, getenv func(string) string) string {
	switch goos {
	case "darwin":
		return filepath.Join(userHome, "Library", "Application Support", "Claude")
	case "windows":
		return filepath.Join(cmpOr(getenv("APPDATA"), filepath.Join(userHome, "AppData", "Roaming")), "Claude")
	default:
		return filepath.Join(cmpOr(getenv("XDG_CONFIG_HOME"), filepath.Join(userHome, ".config")), "Claude")
	}
}

type desktopSession struct {
	uuid     string
	activity float64 // lastActivityAt
	written  float64 // the file's mtime
}

// ranAfter reports whether s, not o, says who ran the session. Switching accounts in Desktop can copy the records to
// the new account: the one with later activity went on with the session, and of two equal ones the older is the original.
func (s desktopSession) ranAfter(o desktopSession) bool {
	if s.activity != o.activity {
		return s.activity > o.activity
	}

	return s.written < o.written
}

// desktopOwners maps the sessions Desktop lists to the accountUuid that ran them; nil when there is no list.
func desktopOwners(dir string) map[string]string {
	root := filepath.Join(dir, "claude-code-sessions")
	if dir == "" || !isDir(root) {
		return nil
	}

	files, _ := filepath.Glob(filepath.Join(root, "*", "*", "local_*.json"))
	current, prior := map[string]desktopSession{}, map[string]desktopSession{}

	keep := func(m map[string]desktopSession, sid string, s desktopSession) {
		if had, ok := m[sid]; sid != "" && (!ok || s.ranAfter(had)) {
			m[sid] = s
		}
	}

	for _, f := range files {
		info, err := os.Stat(f)
		if err != nil {
			continue
		}

		b, err := os.ReadFile(f) // #nosec G304 -- Claude Desktop's session records
		if err != nil {
			continue
		}

		var r struct {
			Session  string   `json:"cliSessionId"`
			Prior    []string `json:"priorCliSessionIds"`
			Activity float64  `json:"lastActivityAt"`
		}

		if json.Unmarshal(b, &r) != nil {
			continue
		}

		s := desktopSession{uuid: filepath.Base(filepath.Dir(filepath.Dir(f))), activity: r.Activity, written: epoch(info.ModTime())}
		keep(current, r.Session, s)

		for _, sid := range r.Prior {
			keep(prior, sid, s)
		}
	}

	out := make(map[string]string, len(current)+len(prior))
	for sid, s := range prior {
		out[sid] = s.uuid
	}

	for sid, s := range current {
		out[sid] = s.uuid
	}

	return out
}
