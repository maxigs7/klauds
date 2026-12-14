package usage

import (
	"encoding/json"
	"math"
	"strconv"
	"strings"
)

// StatusLine is the default line of `klauds statusline`: folder · model · 5h N% · 7d N% (port of its jq filter).
// ok is false where the jq filter would fail and print nothing.
func StatusLine(input []byte) (string, bool) {
	var in map[string]json.RawMessage
	if err := json.Unmarshal(input, &in); err != nil {
		return "", false
	}

	var parts []string

	dir := alt(obj(in["workspace"])["current_dir"], alt(in["cwd"], json.RawMessage(`""`)))

	var d string
	if json.Unmarshal(dir, &d) != nil {
		return "", false
	}

	if last := lastSeg(d); last != "" {
		parts = append(parts, last)
	}

	if m := str(obj(in["model"])["display_name"]); m != "" {
		parts = append(parts, m)
	}

	rl := obj(in["rate_limits"])
	for _, w := range []struct{ key, label string }{{"five_hour", "5h"}, {"seven_day", "7d"}} {
		raw := alt(obj(rl[w.key])["used_percentage"], nil)
		if raw == nil {
			continue
		}

		var pct float64
		if json.Unmarshal(raw, &pct) != nil {
			return "", false
		}

		parts = append(parts, w.label+" "+strconv.FormatFloat(math.Round(pct), 'f', -1, 64)+"%")
	}

	return strings.Join(parts, " · "), true
}

// lastSeg is jq's split("/") | last, also splitting on '\' for Windows paths.
func lastSeg(p string) string {
	if i := strings.LastIndexAny(p, `/\`); i >= 0 {
		return p[i+1:]
	}

	return p
}
