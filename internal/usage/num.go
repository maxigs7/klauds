// Package usage records what Claude Code's status line reports (session totals and plan limits) and builds the
// per-account overview the menu bar app and `klauds usage` read. Output matches lib/klauds_overview.py and
// lib/claude_usage.py, numbers included: Python keeps ints and floats apart, so Num does too.
package usage

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/maxigs7/klauds/internal/pyjson"
)

// Num is a JSON number that remembers whether Python would hold it as an int or a float.
type Num struct {
	F     float64
	Float bool
}

// numOf reads a decoded JSON value as Python's json module would type it; ok is false for non-numbers.
func numOf(v any) (Num, bool) {
	n, ok := v.(json.Number)
	if !ok {
		return Num{}, false
	}

	f, err := strconv.ParseFloat(string(n), 64)
	if err != nil {
		return Num{}, false
	}

	return Num{F: f, Float: strings.ContainsAny(string(n), ".eE")}, true
}

// Add is Python's +: int + int stays int, anything with a float is a float.
func (n Num) Add(o Num) Num { return Num{F: n.F + o.F, Float: n.Float || o.Float} }

// String is Python's str() / repr().
func (n Num) String() string {
	if !n.Float {
		return strconv.FormatFloat(n.F, 'f', 0, 64)
	}

	return pyjson.Float(n.F)
}

// MarshalJSON writes what json.dumps writes.
func (n Num) MarshalJSON() ([]byte, error) { return []byte(n.String()), nil }

// round4 is Python's round(x, 4) (correctly rounded, half to even on the exact binary value).
func round4(f float64) float64 {
	r, _ := strconv.ParseFloat(strconv.FormatFloat(f, 'f', 4, 64), 64)

	return r
}
