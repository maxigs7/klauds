// Package jsonc parses editor settings files (JSON with // and /* */ comments and trailing commas) and sets or
// removes members in place, so comments and formatting elsewhere survive. Port of
// lib/integrations/jsonc.py: callers re-parse the result and compare it with what they meant to write, so a
// scanner mistake cannot corrupt a file.
package jsonc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/maxigs7/klauds/internal/pyjson"
)

// Error is a parse error; its text follows the Python module's.
type Error struct{ msg string }

func (e *Error) Error() string { return e.msg }

func errorf(format string, a ...any) error { return &Error{fmt.Sprintf(format, a...)} }

var literal = regexp.MustCompile(`\A(?:-?[0-9][0-9.eE+-]*|true|false|null)`)

// Member is a top-level member: byte offsets into the text.
type Member struct {
	Key                  string
	Start                int // opening quote of the key
	ValueStart, ValueEnd int
	Comma                int // index of the comma after the value, -1 if none
}

// errEOF stands for Python's IndexError: reading past the end of the text.
var errEOF = errors.New("unexpected end of file")

type scanner struct{ t string }

func (s scanner) at(i int) (byte, error) {
	if i >= len(s.t) || i < 0 {
		return 0, errEOF
	}

	return s.t[i], nil
}

func (s scanner) skipWS(i int) (int, error) {
	n := len(s.t)
	for i < n {
		switch {
		case strings.ContainsRune(" \t\r\n", rune(s.t[i])):
			i++
		case strings.HasPrefix(s.t[i:], "//"):
			j := strings.IndexByte(s.t[i:], '\n')
			if j < 0 {
				i = n
			} else {
				i += j + 1
			}
		case strings.HasPrefix(s.t[i:], "/*"):
			j := strings.Index(s.t[i+2:], "*/")
			if j < 0 {
				return 0, errorf("unterminated block comment")
			}

			i += 2 + j + 2
		default:
			return i, nil
		}
	}

	return i, nil
}

func (s scanner) skipString(i int) (int, error) {
	c, err := s.at(i)
	if err != nil {
		return 0, err
	}

	if c != '"' {
		return 0, errorf("expected a string at offset %d", i)
	}

	for i++; i < len(s.t); i++ {
		switch s.t[i] {
		case '\\':
			i++
		case '"':
			return i + 1, nil
		}
	}

	return 0, errorf("unterminated string")
}

func (s scanner) skipValue(i int) (int, error) {
	c, err := s.at(i)
	if err != nil {
		return 0, err
	}

	switch c {
	case '"':
		return s.skipString(i)
	case '{', '[':
		return s.skipContainer(i, c)
	}

	m := literal.FindStringIndex(s.t[i:])
	if m == nil {
		return 0, errorf("unexpected character at offset %d", i)
	}

	return i + m[1], nil
}

func (s scanner) skipContainer(i int, open byte) (int, error) {
	closer := byte('}')
	if open == '[' {
		closer = ']'
	}

	i, err := s.skipWS(i + 1)
	if err != nil {
		return 0, err
	}

	for {
		c, err := s.at(i)
		if err != nil {
			return 0, err
		}

		if c == closer {
			return i + 1, nil
		}

		if i, err = s.element(i, open, closer); err != nil {
			return 0, err
		}
	}
}

// element skips one member or item of a container and the separator after it.
func (s scanner) element(i int, open, closer byte) (int, error) {
	var err error

	if open == '{' {
		if i, err = s.member(i); err != nil {
			return 0, err
		}
	}

	if i, err = s.skipValue(i); err != nil {
		return 0, err
	}

	if i, err = s.skipWS(i); err != nil {
		return 0, err
	}

	c, err := s.at(i)

	switch {
	case err != nil:
		return 0, err
	case c == ',':
		return s.skipWS(i + 1)
	case c != closer:
		return 0, errorf("expected ',' or '%c' at offset %d", closer, i)
	default:
		return i, nil
	}
}

// member skips `"key" :` and the whitespace after it, returning the value's offset.
func (s scanner) member(i int) (int, error) {
	j, err := s.skipString(i)
	if err != nil {
		return 0, err
	}

	if j, err = s.skipWS(j); err != nil {
		return 0, err
	}

	if c, err := s.at(j); err != nil {
		return 0, err
	} else if c != ':' {
		return 0, errorf("expected ':' at offset %d", j)
	}

	return s.skipWS(j + 1)
}

// Members returns the offsets of the top-level '{' and '}' and the members in order.
func Members(t string) (openIdx, closeIdx int, ms []Member, err error) {
	openIdx, closeIdx, ms, err = members(scanner{t})
	if errors.Is(err, errEOF) {
		err = errorf("unexpected end of file")
	}

	return openIdx, closeIdx, ms, err
}

func members(s scanner) (openIdx, closeIdx int, ms []Member, err error) {
	i, err := s.skipWS(0)
	if err != nil {
		return 0, 0, nil, err
	}

	if c, err := s.at(i); err != nil {
		return 0, 0, nil, err
	} else if c != '{' {
		return 0, 0, nil, errorf("top level is not an object")
	}

	openIdx = i

	if i, err = s.skipWS(i + 1); err != nil {
		return 0, 0, nil, err
	}

	for {
		c, err := s.at(i)
		if err != nil {
			return 0, 0, nil, err
		}

		if c == '}' {
			break
		}

		m, next, err := s.topMember(i)
		if err != nil {
			return 0, 0, nil, err
		}

		ms = append(ms, m)
		i = next
	}

	end, err := s.skipWS(i + 1)
	if err != nil {
		return 0, 0, nil, err
	}

	if end != len(s.t) {
		return 0, 0, nil, errorf("content after the top-level object")
	}

	return openIdx, i, ms, nil
}

func (s scanner) topMember(i int) (Member, int, error) {
	keyEnd, err := s.skipString(i)
	if err != nil {
		return Member{}, 0, err
	}

	var key string
	if err := json.Unmarshal([]byte(s.t[i:keyEnd]), &key); err != nil {
		return Member{}, 0, errorf("%s", err)
	}

	vs, err := s.member(i)
	if err != nil {
		return Member{}, 0, err
	}

	ve, err := s.skipValue(vs)
	if err != nil {
		return Member{}, 0, err
	}

	j, err := s.skipWS(ve)
	if err != nil {
		return Member{}, 0, err
	}

	c, err := s.at(j)
	if err != nil {
		return Member{}, 0, err
	}

	m := Member{Key: key, Start: i, ValueStart: vs, ValueEnd: ve, Comma: -1}

	switch c {
	case ',':
		m.Comma = j

		next, err := s.skipWS(j + 1)

		return m, next, err
	case '}':
		return m, j, nil
	default:
		return Member{}, 0, errorf("expected ',' or '}' at offset %d", j)
	}
}

// Loads parses JSONC into what encoding/json decodes with UseNumber.
func Loads(t string) (any, error) {
	plain, err := strip(t)
	if err != nil {
		return nil, err
	}

	dec := json.NewDecoder(strings.NewReader(plain))
	dec.UseNumber()

	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, &Error{err.Error()}
	}

	if dec.More() {
		return nil, errorf("extra data after the JSON value")
	}

	return v, nil
}

// strip turns JSONC into JSON: comments become a space, trailing commas go.
func strip(t string) (string, error) {
	s := scanner{t}

	var out strings.Builder

	for i := 0; i < len(t); {
		next, text, err := s.stripStep(i)
		if err != nil {
			return "", err
		}

		out.WriteString(text)

		i = next
	}

	return out.String(), nil
}

// stripStep handles the token at i: the offset after it and what it becomes.
func (s scanner) stripStep(i int) (int, string, error) {
	t := s.t

	switch c := t[i]; {
	case c == '"':
		j, err := s.skipString(i)
		if err != nil {
			return 0, "", err
		}

		return j, t[i:j], nil
	case strings.HasPrefix(t[i:], "//") || strings.HasPrefix(t[i:], "/*"):
		j, err := s.skipWS(i)

		return j, " ", err
	case c == ',':
		j, err := s.skipWS(i + 1)
		if err != nil {
			return 0, "", err
		}

		if j < len(t) && (t[j] == '}' || t[j] == ']') {
			return i + 1, "", nil
		}

		return i + 1, ",", nil
	default:
		return i + 1, string(c), nil
	}
}

func lineStart(t string, i int) int { return strings.LastIndexByte(t[:i], '\n') + 1 }

func indentOf(t string, ms []Member) string {
	if len(ms) > 0 {
		ls := lineStart(t, ms[0].Start)
		if strings.TrimSpace(t[ls:ms[0].Start]) == "" {
			return t[ls:ms[0].Start]
		}
	}

	return "  "
}

// Render is the JSON of a member value; a non-empty list goes one item per line, indented below indent.
func Render(value any, indent string) string {
	if l, ok := value.([]any); ok && len(l) > 0 {
		items := make([]string, len(l))
		for i, v := range l {
			items[i] = indent + "  " + pyjson.Dumps(v, false)
		}

		return "[\n" + strings.Join(items, ",\n") + "\n" + indent + "]"
	}

	return pyjson.Dumps(value, false)
}

// SetMember sets top-level key to value: replaces its value in place, or adds it as the last member.
func SetMember(t, key string, value any) (string, error) {
	return setMember(t, key, func(indent string) string { return Render(value, indent) })
}

// setMember is SetMember with the value's text made by render, given the indent of the members.
func setMember(t, key string, render func(indent string) string) (string, error) {
	openIdx, closeIdx, ms, err := Members(t)
	if err != nil {
		return "", err
	}

	ind := indentOf(t, ms)

	for _, m := range ms {
		if m.Key == key {
			return t[:m.ValueStart] + render(ind) + t[m.ValueEnd:], nil
		}
	}

	line := pyjson.String(key, true) + ": " + render(ind)

	if ls := lineStart(t, closeIdx); ls > openIdx && strings.TrimSpace(t[ls:closeIdx]) == "" {
		// '}' on its own line: add a line above it, and a comma after the last member.
		t = t[:ls] + ind + line + "\n" + t[ls:]

		if len(ms) > 0 && ms[len(ms)-1].Comma < 0 {
			end := ms[len(ms)-1].ValueEnd
			t = t[:end] + "," + t[end:]
		}

		return t, nil
	}

	if len(ms) == 0 && strings.TrimSpace(t[openIdx+1:closeIdx]) == "" {
		return t[:openIdx+1] + "\n" + ind + line + "\n" + t[closeIdx:], nil
	}

	sep := ""
	if len(ms) > 0 {
		sep = " "
		if ms[len(ms)-1].Comma < 0 {
			sep = ", "
		}
	}

	return pyRstrip(t[:closeIdx]) + sep + line + t[closeIdx:], nil
}

// pyRstrip is str.rstrip(): Python's whitespace set.
func pyRstrip(s string) string {
	return strings.TrimRightFunc(s, func(r rune) bool {
		return strings.ContainsRune(" \t\n\r\v\f\x1c\x1d\x1e\x1f\x85                 　", r)
	})
}

// RemoveMember deletes top-level key (its whole line when it sits alone on one) and keeps the commas valid.
func RemoveMember(t, key string) (string, error) {
	_, _, ms, err := Members(t)
	if err != nil {
		return "", err
	}

	for k, m := range ms {
		if m.Key != key {
			continue
		}

		start, end := m.Start, m.ValueEnd
		if m.Comma >= 0 {
			end = m.Comma + 1
		}

		ls := lineStart(t, start)

		if nl := strings.IndexByte(t[end:], '\n'); strings.TrimSpace(t[ls:start]) == "" && nl >= 0 && strings.TrimSpace(t[end:end+nl]) == "" {
			start, end = ls, end+nl+1
		}

		t = t[:start] + t[end:]

		if m.Comma < 0 && k > 0 && ms[k-1].Comma >= 0 {
			c := ms[k-1].Comma // it was the last member: the one before it is now last
			t = t[:c] + t[c+1:]
		}

		return t, nil
	}

	return t, nil
}

// SetPath sets the member at path (keys from the top level down) to value, adding the objects missing on the way.
func SetPath(t string, path []string, value any) (string, error) {
	key, rest := path[0], path[1:]
	if len(rest) == 0 {
		return SetMember(t, key, value)
	}

	_, _, ms, err := Members(t)
	if err != nil {
		return "", err
	}

	for _, m := range ms {
		if m.Key != key {
			continue
		}

		v := t[m.ValueStart:m.ValueEnd]
		if strings.HasPrefix(v, "{") && strings.TrimSpace(v[1:len(v)-1]) == "" {
			break // nothing inside to take the indent from: write it anew
		}

		if v, err = SetPath(v, rest, value); err != nil {
			return "", fmt.Errorf("%s: %w", key, err)
		}

		return t[:m.ValueStart] + v + t[m.ValueEnd:], nil
	}

	for _, k := range slices.Backward(rest) {
		value = map[string]any{k: value}
	}

	b, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return "", err
	}

	return setMember(t, key, func(indent string) string {
		return strings.ReplaceAll(string(b), "\n", "\n"+indent)
	})
}

// RemovePath deletes the member at path, if it is there.
func RemovePath(t string, path []string) (string, error) {
	key, rest := path[0], path[1:]
	if len(rest) == 0 {
		return RemoveMember(t, key)
	}

	_, _, ms, err := Members(t)
	if err != nil {
		return "", err
	}

	for _, m := range ms {
		if m.Key != key {
			continue
		}

		v, err := RemovePath(t[m.ValueStart:m.ValueEnd], rest)
		if err != nil {
			return "", fmt.Errorf("%s: %w", key, err)
		}

		return t[:m.ValueStart] + v + t[m.ValueEnd:], nil
	}

	return t, nil
}

// Equal compares decoded values like Python's ==: numbers by value, maps by keys, lists in order.
func Equal(a, b any) bool {
	return bytes.Equal(canon(a), canon(b))
}

func canon(v any) []byte {
	b, _ := json.Marshal(normalize(v))

	return b
}

func normalize(v any) any {
	switch x := v.(type) {
	case json.Number:
		f, _ := x.Float64()

		return f
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = normalize(e)
		}

		return out
	case []string:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = e
		}

		return out
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[k] = normalize(e)
		}

		return out
	default:
		return v
	}
}
