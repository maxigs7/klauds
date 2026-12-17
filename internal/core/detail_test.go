package core

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/maxigs7/klauds/internal/session"
	"github.com/maxigs7/klauds/internal/usage"
)

func TestAccountDetail(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\nme default\n")

	p, err := k.Paths()
	if err != nil {
		t.Fatal(err)
	}

	record := func(account, id string, ago int64, rest string) {
		t.Helper()

		dir := usage.Dir(p, account)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatal(err)
		}

		body := fmt.Sprintf(`{"session_id":%q,"updated_at":%d,"cwd":"/src/%s"%s}`, id, k.Now().Unix()-ago, id, rest)
		if err := os.WriteFile(filepath.Join(dir, id+".json"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	record("work", "older", 7200, `,"model":"Opus 5.5","input_tokens":100,"output_tokens":20`)
	record("work", "newer", 60, "")
	record("work", "first", 30, "") // still open
	record("me", "other", 60, "")

	d, err := k.AccountDetail("work")
	if err != nil {
		t.Fatal(err)
	}

	if len(d.Open) != 2 || d.Open[0].SessionID != "second" || d.Open[1].SessionID != "first" {
		t.Errorf("open = %+v, want second then first", d.Open)
	}

	if len(d.Recent) != 2 || d.Recent[0].ID != "newer" || d.Recent[1].ID != "older" {
		t.Fatalf("recent = %+v, want newer then older", d.Recent)
	}

	older := d.Recent[1]
	if older.InputTokens != 100 || older.OutputTokens != 20 ||
		older.Model != "Opus 5.5" || older.Cwd != "/src/older" || older.UpdatedAt.Unix() != k.Now().Unix()-7200 {
		t.Errorf("older = %+v", older)
	}
}

func TestAccountDetailResumable(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\n")

	p, accts, err := k.Accounts()
	if err != nil {
		t.Fatal(err)
	}

	write := func(path, body string) {
		t.Helper()

		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	here := t.TempDir()

	for id, dir := range map[string]string{"ok": here, "moved": filepath.Join(here, "gone"), "empty": here} {
		write(filepath.Join(usage.Dir(p, "work"), id+".json"),
			fmt.Sprintf(`{"session_id":%q,"updated_at":%d,"cwd":%q}`, id, k.Now().Unix()-60, dir))

		if id != "empty" {
			write(filepath.Join(p.ConfigDir(accts[0]), "projects", "-src", id+".jsonl"), "")
		}
	}

	d, err := k.AccountDetail("work")
	if err != nil {
		t.Fatal(err)
	}

	if len(d.Recent) != 3 {
		t.Fatalf("recent = %+v, want 3", d.Recent)
	}

	for _, r := range d.Recent {
		if r.NoFolder != (r.ID == "moved") || r.NoTranscript != (r.ID == "empty") {
			t.Errorf("%s: no folder = %v, no transcript = %v", r.ID, r.NoFolder, r.NoTranscript)
		}
	}
}

func TestAccountDetailErrors(t *testing.T) {
	t.Parallel()

	k, _ := newKlauds(t, "work ~/.klauds/work\n")
	if _, err := k.AccountDetail("gone"); err == nil {
		t.Error("an unknown account should fail")
	}

	k.Sessions = func(string) ([]session.Session, error) { return nil, os.ErrPermission }
	if _, err := k.AccountDetail("work"); err == nil {
		t.Error("unreadable sessions should fail, not look like none")
	}
}
