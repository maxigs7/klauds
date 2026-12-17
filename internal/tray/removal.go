package tray

import "github.com/maxigs7/klauds/internal/core"

// Removal is what removing an account would do, for the sheet that asks.
type Removal struct {
	Text         string   `json:"text"`
	Pins         []string `json:"pins"` // folders that keep naming the account
	OpenSessions int      `json:"openSessions"`
}

// FromRemoval converts core's preview.
func FromRemoval(r core.Removal) Removal {
	return Removal{Text: r.Text, Pins: nonNil(r.Pins), OpenSessions: r.OpenSessions}
}
