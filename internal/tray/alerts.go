package tray

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"time"
)

// AlertAt is the used percent of a plan limit that is worth a notification, as the panel's high level.
const AlertAt = 80

// sameWindow is how far apart two reset times of one limit window can be: the next window resets hours later.
const sameWindow = time.Hour

// LimitAlert is a plan limit that passed AlertAt, as a notification: no email or path, only the account's name.
type LimitAlert struct {
	ID      string // one per account and limit, so a new one replaces the last
	Account string
	Title   string
	Body    string

	resetsAt string
}

// Alerts are the limit alerts already sent: the reset time of the window each one was about, by LimitAlert.ID.
type Alerts map[string]string

// AlertsFile is where the sent alerts are kept, next to the settings file.
func AlertsFile(configDir string) string {
	return filepath.Join(configDir, "Klauds", "alerts.json")
}

// LoadAlerts reads path; a missing or broken file is no alerts sent.
func LoadAlerts(path string) (Alerts, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- the app's own file
	if errors.Is(err, fs.ErrNotExist) {
		return Alerts{}, nil
	}

	if err != nil {
		return Alerts{}, err
	}

	var a Alerts
	if err := json.Unmarshal(b, &a); err != nil || a == nil {
		return Alerts{}, err
	}

	return a, nil
}

// Save writes the sent alerts to path.
func (a Alerts) Save(path string) error { return writeJSON(path, a) }

// Due are the limits of o at AlertAt or more that were not alerted in their current window. A window that reset since
// it was seen says nothing about usage now.
func (a Alerts) Due(o Overview) []LimitAlert {
	var due []LimitAlert

	for _, acct := range o.Accounts {
		if acct.Limits == nil {
			continue
		}

		for _, l := range []struct {
			id, name, layout string
			window           *Window
		}{
			{LimitFiveHour, "session (5h)", "15:04", acct.Limits.FiveHour},
			{LimitSevenDay, "weekly", "Mon 2 Jan, 15:04", acct.Limits.SevenDay},
		} {
			w := l.window
			if w == nil || w.ResetPassed || w.Used < AlertAt {
				continue
			}

			alert := LimitAlert{
				ID: acct.Name + "/" + l.id, Account: acct.Name,
				Title: fmt.Sprintf("%s: %s limit at %d%%", acct.Name, l.name, int(math.Round(w.Used))),
			}

			if w.ResetsAt != nil {
				alert.resetsAt = *w.ResetsAt
				if at, err := time.Parse(time.RFC3339, *w.ResetsAt); err == nil {
					alert.Body = "Resets " + at.Local().Format(l.layout) + "."
				}
			}

			if sent, ok := a[alert.ID]; !ok || !inWindow(sent, alert.resetsAt) {
				due = append(due, alert)
			}
		}
	}

	return due
}

// Sent records alert, so that it is not due again in the same window.
func (a Alerts) Sent(alert LimitAlert) { a[alert.ID] = alert.resetsAt }

// inWindow reports whether two reset times are of the same window; ones that are not times have to be equal.
func inWindow(a, b string) bool {
	at, errA := time.Parse(time.RFC3339, a)
	bt, errB := time.Parse(time.RFC3339, b)

	if errA != nil || errB != nil {
		return a == b
	}

	return at.Sub(bt).Abs() < sameWindow
}
