package tray

import (
	"testing"
	"time"

	"github.com/maxigs7/klauds/internal/core"
	"github.com/maxigs7/klauds/internal/session"
	"github.com/maxigs7/klauds/internal/usage"
)

func TestFromDetail(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)

	d := FromDetail(core.AccountDetail{
		Name: "work",
		Open: []session.Session{
			{PID: 7, Cwd: "/src/api", Status: "busy", Entrypoint: "cli", StartedAt: at.UnixMilli()},
			{PID: 8, Entrypoint: "claude-desktop"},
		},
		Recent: []core.RecentSession{
			{RecentSession: usage.RecentSession{
				ID: "a", Cwd: "/src/web", Model: "claude-opus-5-5", UpdatedAt: at, InputTokens: 100, OutputTokens: 20,
			}},
			{RecentSession: usage.RecentSession{ID: "b"}, NoFolder: true},
			{RecentSession: usage.RecentSession{ID: "c"}, NoFolder: true, NoTranscript: true},
		},
	})

	if o := d.Open[0]; o.Dir != "/src/api" || o.Status != "busy" || o.App != "" || o.StartedAt == nil {
		t.Errorf("open = %+v", o)
	} else if got, err := time.Parse(time.RFC3339, *o.StartedAt); err != nil || !got.Equal(at) {
		t.Errorf("started at %q, want %v", *o.StartedAt, at)
	}

	if o := d.Open[1]; o.App != "Claude Desktop" || o.StartedAt != nil {
		t.Errorf("desktop = %+v, want its app and no start", o)
	}

	if r := d.Recent[0]; r.Tokens != 120 || r.Model != "Opus 5.5" {
		t.Errorf("recent = %+v", r)
	}

	for i, want := range []string{"", "Folder no longer exists", "Conversation no longer saved"} {
		if got := d.Recent[i].NoResume; got != want {
			t.Errorf("recent %d: no resume = %q, want %q", i, got, want)
		}
	}

	if empty := FromDetail(core.AccountDetail{}); empty.Open == nil || empty.Recent == nil {
		t.Error("lists should be empty, not nil (JSON [] for the frontend)")
	}
}

func TestModelLabel(t *testing.T) {
	t.Parallel()

	for in, want := range map[string]string{
		"claude-opus-5-5":            "Opus 5.5",
		"claude-sonnet-4-20250514":   "Sonnet 4",
		"claude-haiku-4-5-20251001":  "Haiku 4.5",
		"claude-opus-4-6[1m]":        "Opus 4.6",
		"claude-3-5-sonnet-20241022": "claude-3-5-sonnet-20241022",
		"Opus 5.5":                   "Opus 5.5",
		"":                           "",
	} {
		if got := modelLabel(in); got != want {
			t.Errorf("modelLabel(%q) = %q, want %q", in, got, want)
		}
	}
}
