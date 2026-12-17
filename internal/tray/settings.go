package tray

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Refresh interval bounds, in seconds.
const (
	MinRefresh     = 15
	MaxRefresh     = 3600
	defaultRefresh = 60
)

// The plan limits the tray icon can follow.
const (
	LimitFiveHour = "fiveHour"
	LimitSevenDay = "sevenDay"
	LimitHighest  = "highest" // whichever of the two is higher
)

// Settings are the app's preferences, kept in a JSON file.
type Settings struct {
	// Terminal is where sessions, sign in and setup open: a TerminalOption ID, "" for the OS default.
	Terminal string `json:"terminal"`
	// RefreshSeconds is how often the overview is rebuilt with the panel closed.
	RefreshSeconds int `json:"refreshSeconds"`
	// ShowPercentage puts the peak usage next to the tray icon (macOS menu bar only).
	ShowPercentage bool `json:"showPercentage"`
	// UsageLimit is the plan limit the tray icon and its percentage follow: LimitFiveHour, LimitSevenDay or
	// LimitHighest.
	UsageLimit string `json:"usageLimit"`
	// CheckUpdates looks for a newer release at start and twice a day.
	CheckUpdates bool `json:"checkUpdates"`
	// AlertLimits sends a notification when a plan limit of an account passes AlertAt.
	AlertLimits bool `json:"alertLimits"`
}

// DefaultSettings are the settings before the user changes any.
func DefaultSettings() Settings {
	return Settings{RefreshSeconds: defaultRefresh, ShowPercentage: true, UsageLimit: LimitFiveHour, CheckUpdates: true}
}

// Normalized keeps the refresh interval within bounds (0 means the default) and replaces an unknown usage limit by the
// default.
func (s Settings) Normalized() Settings {
	switch {
	case s.RefreshSeconds == 0:
		s.RefreshSeconds = defaultRefresh
	case s.RefreshSeconds < MinRefresh:
		s.RefreshSeconds = MinRefresh
	case s.RefreshSeconds > MaxRefresh:
		s.RefreshSeconds = MaxRefresh
	}

	switch s.UsageLimit {
	case LimitFiveHour, LimitSevenDay, LimitHighest:
	default:
		s.UsageLimit = LimitFiveHour
	}

	return s
}

// SettingsFile is where the settings live: <user config dir>/Klauds/app.json.
func SettingsFile(configDir string) string {
	return filepath.Join(configDir, "Klauds", "app.json")
}

// LoadSettings reads path; a missing file gives the defaults, missing fields keep theirs.
func LoadSettings(path string) (Settings, error) {
	s := DefaultSettings()

	b, err := os.ReadFile(path) // #nosec G304 -- the app's own settings file
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}

	if err != nil {
		return s, err
	}

	if err := json.Unmarshal(b, &s); err != nil {
		return DefaultSettings(), err
	}

	return s.Normalized(), nil
}

// SaveSettings writes s to path, replacing the file in one step.
func SaveSettings(path string, s Settings) error { return writeJSON(path, s.Normalized()) }

// writeJSON writes v to path, replacing the file in one step.
func writeJSON(path string, v any) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return err
	}

	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}

	tmp, err := os.CreateTemp(filepath.Dir(path), ".app-*.json")
	if err != nil {
		return err
	}

	_, err = tmp.Write(append(b, '\n'))
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}

	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}

	if err != nil {
		_ = os.Remove(tmp.Name())
	}

	return err
}
