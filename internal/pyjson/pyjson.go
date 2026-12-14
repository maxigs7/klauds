// Package pyjson writes values the way Python's json and repr() do, so output ported from the Python helpers
// stays byte-identical: float repr, json.dumps separators and escaping, and repr() of decoded JSON.
package pyjson

import (
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Float is repr(float): shortest round-trip digits, fixed notation for exponents in [-4, 16), always a ".0" on
// integral values, scientific otherwise ("1e+16", "1.5e-05").
func Float(f float64) string {
	exp := 0

	if f != 0 {
		e := strconv.FormatFloat(f, 'e', -1, 64)
		exp, _ = strconv.Atoi(e[strings.IndexByte(e, 'e')+1:])
	}

	if exp < -4 || exp >= 16 {
		return strconv.FormatFloat(f, 'e', -1, 64)
	}

	s := strconv.FormatFloat(f, 'f', -1, 64)
	if !strings.Contains(s, ".") {
		s += ".0"
	}

	return s
}

// Number is how Python re-prints a decoded JSON number: ints keep their digits, floats go through repr.
func Number(n json.Number) string {
	if !strings.ContainsAny(string(n), ".eE") {
		return string(n)
	}

	f, err := n.Float64()
	if err != nil {
		return string(n)
	}

	return Float(f)
}

// Dumps is json.dumps(v) with default separators (", ", ": "); asciiOnly is ensure_ascii. v holds what
// encoding/json decodes with UseNumber: nil, bool, json.Number, string, []any, map[string]any. Map keys are
// sorted (Go maps have no order); callers that need order build the text themselves.
func Dumps(v any, asciiOnly bool) string {
	var b strings.Builder

	dumps(&b, v, asciiOnly)

	return b.String()
}

func dumps(b *strings.Builder, v any, ascii bool) {
	switch x := v.(type) {
	case nil:
		b.WriteString("null")
	case bool:
		b.WriteString(strconv.FormatBool(x))
	case json.Number:
		b.WriteString(Number(x))
	case float64:
		b.WriteString(Float(x))
	case int:
		b.WriteString(strconv.Itoa(x))
	case string:
		b.WriteString(String(x, ascii))
	case []string:
		items := make([]any, len(x))
		for i, s := range x {
			items[i] = s
		}

		dumpList(b, items, ascii)
	case []any:
		dumpList(b, x, ascii)
	case map[string]any:
		dumpMap(b, x, ascii)
	default:
		fmt.Fprintf(b, "%v", x)
	}
}

func dumpList(b *strings.Builder, items []any, ascii bool) {
	b.WriteByte('[')

	for i, e := range items {
		if i > 0 {
			b.WriteString(", ")
		}

		dumps(b, e, ascii)
	}

	b.WriteByte(']')
}

func dumpMap(b *strings.Builder, m map[string]any, ascii bool) {
	b.WriteByte('{')

	for i, k := range sortedKeys(m) {
		if i > 0 {
			b.WriteString(", ")
		}

		b.WriteString(String(k, ascii))
		b.WriteString(": ")
		dumps(b, m[k], ascii)
	}

	b.WriteByte('}')
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	sort.Strings(keys)

	return keys
}

var jsonEscapes = map[rune]string{'"': `\"`, '\\': `\\`, '\n': `\n`, '\r': `\r`, '\t': `\t`, '\b': `\b`, '\f': `\f`}

// String is json.dumps(s): \" \\ \n \r \t \b \f, other control characters as \u00XX, and with asciiOnly every
// non-ASCII character as \uXXXX (surrogate pairs above U+FFFF).
func String(s string, asciiOnly bool) string {
	var b strings.Builder

	b.WriteByte('"')

	for _, r := range s {
		if e, ok := jsonEscapes[r]; ok {
			b.WriteString(e)

			continue
		}

		switch {
		case r < 0x20 || (asciiOnly && r == 0x7f):
			fmt.Fprintf(&b, `\u%04x`, r)
		case asciiOnly && r > 0x7f:
			writeUEscape(&b, r)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteByte('"')

	return b.String()
}

func writeUEscape(b *strings.Builder, r rune) {
	if r > 0xffff {
		r -= 0x10000
		fmt.Fprintf(b, `\u%04x\u%04x`, 0xd800+(r>>10), 0xdc00+(r&0x3ff))

		return
	}

	fmt.Fprintf(b, `\u%04x`, r)
}

// Repr is Python's repr() of a decoded JSON value ('str', 1, 1.5, True, None, ['a'], {'k': 1}).
func Repr(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case bool:
		if x {
			return "True"
		}

		return "False"
	case json.Number:
		return Number(x)
	case float64:
		return Float(x)
	case string:
		return reprString(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = Repr(e)
		}

		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		parts := make([]string, 0, len(x))
		for _, k := range sortedKeys(x) {
			parts = append(parts, reprString(k)+": "+Repr(x[k]))
		}

		return "{" + strings.Join(parts, ", ") + "}"
	default:
		return fmt.Sprint(x)
	}
}

var reprEscapes = map[rune]string{'\\': `\\`, '\n': `\n`, '\r': `\r`, '\t': `\t`}

// reprString quotes with ' unless the string has ' and no ", like CPython.
func reprString(s string) string {
	quote := '\''
	if strings.ContainsRune(s, '\'') && !strings.ContainsRune(s, '"') {
		quote = '"'
	}

	var b strings.Builder

	b.WriteRune(quote)

	for _, r := range s {
		if e, ok := reprEscapes[r]; ok {
			b.WriteString(e)

			continue
		}

		switch {
		case r == quote:
			b.WriteByte('\\')
			b.WriteRune(r)
		case r == utf8.RuneError || !unicode.IsPrint(r) && r != ' ':
			writeHexEscape(&b, r)
		default:
			b.WriteRune(r)
		}
	}

	b.WriteRune(quote)

	return b.String()
}

func writeHexEscape(b *strings.Builder, r rune) {
	switch {
	case r < 0x100:
		fmt.Fprintf(b, `\x%02x`, r)
	case r < 0x10000:
		fmt.Fprintf(b, `\u%04x`, r)
	default:
		fmt.Fprintf(b, `\U%08x`, r)
	}
}
