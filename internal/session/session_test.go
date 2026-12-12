package session

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

type fakeProber map[int]time.Time // pid → start; missing = dead; zero time = alive, start unknown

func (f fakeProber) Start(pid int) (time.Time, bool, bool) {
	t, ok := f[pid]

	return t, ok, ok && !t.IsZero()
}

func writeSession(t *testing.T, dir, name, body string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Join(dir, "sessions"), 0o700); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "sessions", name), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func sessionJSON(pid int, procStart string) string {
	return fmt.Sprintf(`{"pid":%d,"procStart":%q,"pidDomain":"darwin","kind":"interactive","entrypoint":"cli","status":"idle","extra":[1,2]}`, pid, procStart)
}

func TestOpen(t *testing.T) {
	t.Parallel()

	start := time.Date(2026, 12, 11, 14, 54, 28, 0, time.UTC)
	dir := t.TempDir()

	writeSession(t, dir, "10.json", sessionJSON(10, "Fri Dec 11 14:54:28 2026")) // live, start matches
	writeSession(t, dir, "11.json", sessionJSON(11, "Fri Dec 11 14:54:28 2026")) // pid reused: other start
	writeSession(t, dir, "12.json", sessionJSON(12, "Fri Dec 11 14:54:28 2026")) // dead
	writeSession(t, dir, "13.json", sessionJSON(13, "Fri Dec 11 14:54:28 2026")) // alive, start unknown
	writeSession(t, dir, "14.json", sessionJSON(14, "12/11/2026 14:54"))         // unknown format: pid only
	writeSession(t, dir, "9.json", sessionJSON(9, "Fri Dec  1 02:03:04 2026"))   // padded day
	writeSession(t, dir, "15.json", "{not json")                                 // malformed
	writeSession(t, dir, "16.json", `{"pid":0}`)                                 // no pid
	writeSession(t, dir, "10.abc.key", "secret")                                 // not a session file
	writeSession(t, dir, "17.json", sessionJSON(17, "Fri Dec 11 14:54:29 2026")) // 1 s off: tolerated

	l := Lister{Prober: fakeProber{
		9:  time.Date(2026, 12, 1, 2, 3, 4, 0, time.UTC),
		10: start,
		11: start.Add(time.Hour),
		13: {},
		14: start,
		17: start,
	}}

	got, err := l.Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	var pids []int
	for _, s := range got {
		pids = append(pids, s.PID)
	}

	want := []int{9, 10, 13, 14, 17}
	if fmt.Sprint(pids) != fmt.Sprint(want) {
		t.Errorf("live pids = %v, want %v", pids, want)
	}

	if got[1].Entrypoint != "cli" || got[1].Status != "idle" || got[1].Kind != "interactive" {
		t.Errorf("fields not parsed: %+v", got[1])
	}
}

func TestOpenNoSessionsDir(t *testing.T) {
	t.Parallel()

	got, err := Lister{Prober: fakeProber{}}.Open(t.TempDir())
	if err != nil || got != nil {
		t.Errorf("Open = %v, %v; want nothing", got, err)
	}
}

// TestOSProber checks the real probe against this process and an exited one.
func TestOSProber(t *testing.T) {
	t.Parallel()

	p := osProber{}

	start, alive, ok := p.Start(os.Getpid())
	if !alive {
		t.Fatal("this process reported dead")
	}

	if runtime.GOOS == "darwin" || runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		if !ok {
			t.Fatal("start time unavailable for this process")
		}

		if age := time.Since(start); age < 0 || age > time.Hour {
			t.Errorf("start %v is %v ago", start, age)
		}
	}

	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), self, "-test.run=^$")
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}

	if _, alive, _ := p.Start(cmd.Process.Pid); alive {
		t.Logf("pid %d reported alive after exit (reused?)", cmd.Process.Pid)
	}
}

// TestLiveSelf writes a session file for this process with the real start time, like Claude Code does.
func TestLiveSelf(t *testing.T) {
	t.Parallel()

	start, _, ok := osProber{}.Start(os.Getpid())
	if !ok {
		t.Skip("start time unavailable on this OS")
	}

	dir := t.TempDir()
	writeSession(t, dir, "self.json", sessionJSON(os.Getpid(), start.UTC().Format(procStartLayout)))
	writeSession(t, dir, "reused.json", sessionJSON(os.Getpid(), start.Add(-time.Hour).UTC().Format(procStartLayout)))

	got, err := NewLister().Open(dir)
	if err != nil {
		t.Fatal(err)
	}

	if len(got) != 1 {
		t.Errorf("got %d sessions, want only the one with the matching start: %+v", len(got), got)
	}
}
