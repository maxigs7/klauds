package tray

import "testing"

func TestPanelHeight(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct{ content, workArea, want int }{
		{content: 527, workArea: 900, want: 527},
		{content: 1351, workArea: 900, want: 876},
		{content: 1351, workArea: 0, want: 1351}, // unknown screen: no limit
		{content: 10, workArea: 900, want: 80},
		{content: 527, workArea: 50, want: 80},
	} {
		if got := PanelHeight(tt.content, MaxPanelHeight(tt.workArea)); got != tt.want {
			t.Errorf("content %d on %d = %d, want %d", tt.content, tt.workArea, got, tt.want)
		}
	}
}

func TestFailedSnapshot(t *testing.T) {
	t.Parallel()

	last := Snapshot{Overview: &Overview{GeneratedAt: "2026-12-14T12:00:00Z"}}

	if s := FailedSnapshot(last, "permission denied", false); s.Overview != last.Overview || s.Error != "permission denied" || s.NeedsSetup {
		t.Errorf("failed refresh = %+v, want the last overview and the error", s)
	}

	if s := FailedSnapshot(Snapshot{}, "permission denied", false); s.Overview != nil {
		t.Errorf("first refresh failed: overview = %+v, want nil", s.Overview)
	}

	if s := FailedSnapshot(last, "no accounts", true); s.Overview != nil || !s.NeedsSetup {
		t.Errorf("no accounts = %+v, want no overview and NeedsSetup", s)
	}
}
