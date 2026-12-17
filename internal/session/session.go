// Package session lists the Claude Code processes running on an account, from the files Claude Code itself keeps
// in <config dir>/sessions/<pid>.json (phase 0, S6). It replaces `ps -E` matching on CLAUDE_CONFIG_DIR and also
// sees sessions started without the router, Claude Desktop's and the default account's.
package session

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// procStartLayout is how Claude Code writes procStart: `ps -o lstart` in UTC.
const procStartLayout = "Mon Jan _2 15:04:05 2006"

// startTolerance absorbs the one-second granularity of procStart.
const startTolerance = 2 * time.Second

// Session is the part of a sessions/<pid>.json file klauds uses.
type Session struct {
	PID        int    `json:"pid"`
	ProcStart  string `json:"procStart"`
	PIDDomain  string `json:"pidDomain"`
	SessionID  string `json:"sessionId"`
	Cwd        string `json:"cwd"`
	Kind       string `json:"kind"`       // interactive, bg, ...
	Entrypoint string `json:"entrypoint"` // cli, claude-desktop, ...
	Status     string `json:"status"`     // idle, busy, waiting
	Version    string `json:"version"`
	StartedAt  int64  `json:"startedAt"` // Unix milliseconds
}

// Prober reports whether a pid is running and, when it can tell, when it started.
type Prober interface {
	// Start returns the process start time; alive=false when no such process. ok=false when the start time
	// cannot be read (alive is still meaningful).
	Start(pid int) (start time.Time, alive, ok bool)
}

// Lister reads sessions of config dirs, using Prober to drop stale files.
type Lister struct {
	Prober Prober
}

// NewLister returns a Lister for this OS.
func NewLister() Lister { return Lister{Prober: osProber{}} }

// Open returns the live sessions of configDir, oldest pid first. A missing sessions/ dir means none.
// Unreadable or malformed files are skipped: they are Claude Code's, not ours.
func (l Lister) Open(configDir string) ([]Session, error) {
	entries, err := os.ReadDir(filepath.Join(configDir, "sessions"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	var out []Session

	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}

		s, ok := readSession(filepath.Join(configDir, "sessions", e.Name()))
		if ok && l.live(s) {
			out = append(out, s)
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].PID < out[j].PID })

	return out, nil
}

func readSession(path string) (Session, bool) {
	b, err := os.ReadFile(path) // #nosec G304 -- files of a config dir klauds manages
	if err != nil {
		return Session{}, false
	}

	var s Session
	if err := json.Unmarshal(b, &s); err != nil || s.PID <= 0 {
		return Session{}, false
	}

	return s, true
}

// live is true when the pid runs and, if both start times are known, they match (no pid reuse).
func (l Lister) live(s Session) bool {
	start, alive, ok := l.Prober.Start(s.PID)
	if !alive {
		return false
	}

	want, err := time.ParseInLocation(procStartLayout, strings.TrimSpace(s.ProcStart), time.UTC)
	if !ok || err != nil {
		return true // format unknown (e.g. Windows, not seen yet): trust the pid
	}

	d := start.Sub(want)

	return d < startTolerance && d > -startTolerance
}
