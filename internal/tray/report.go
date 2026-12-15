package tray

import (
	"errors"
	"os/exec"
	"strconv"
	"strings"
)

// reportLines is how much of a command's output a report keeps, from the end (KlaudsBar's).
const reportLines = 25

// Report is a finished action as the panel shows it: what ran, whether it worked, and the tail of its output.
type Report struct {
	Title string `json:"title"`
	OK    bool   `json:"ok"`
	Text  string `json:"text"`
}

// NewReport reports an action with its output; err makes it a failure ("failed (exit N)" for a command).
func NewReport(title, output string, err error) Report {
	text := tail(output, reportLines)

	if err == nil {
		if text == "" {
			text = "Done."
		}

		return Report{Title: title, OK: true, Text: text}
	}

	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		title += " failed (exit " + strconv.Itoa(exit.ExitCode()) + ")"
	} else {
		title += " failed"
		text = strings.TrimSpace(strings.Join([]string{text, err.Error()}, "\n"))
	}

	return Report{Title: title, Text: text}
}

func tail(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}

	return strings.TrimSpace(strings.Join(lines, "\n"))
}
