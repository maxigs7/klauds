// Package ojson is JSON that keeps object key order and compares like Python, so files the Python helpers
// rewrote (settings.json, state files) come out byte-identical: json.load / json.dump(indent=2) semantics.
//
// Values are nil, bool, json.Number, string, []any and *Object.
package ojson

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/maxigs7/klauds/internal/pyjson"
)

// Object is a JSON object in key order. The zero value is empty and ready to use.
type Object struct {
	keys []string
	vals map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object { return &Object{vals: map[string]any{}} }

// Keys returns the keys in order.
func (o *Object) Keys() []string { return append([]string(nil), o.keys...) }

// Len is the number of members.
func (o *Object) Len() int { return len(o.keys) }

// Get returns a member.
func (o *Object) Get(k string) (any, bool) {
	v, ok := o.vals[k]

	return v, ok
}

// Has reports whether k is a member.
func (o *Object) Has(k string) bool {
	_, ok := o.vals[k]

	return ok
}

// Set adds k at the end, or replaces its value in place (Python dict assignment).
func (o *Object) Set(k string, v any) {
	if o.vals == nil {
		o.vals = map[string]any{}
	}

	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}

	o.vals[k] = v
}

// SetDefault is dict.setdefault: set k only when absent.
func (o *Object) SetDefault(k string, v any) {
	if !o.Has(k) {
		o.Set(k, v)
	}
}

// Delete removes k.
func (o *Object) Delete(k string) {
	if _, ok := o.vals[k]; !ok {
		return
	}

	delete(o.vals, k)

	for i, key := range o.keys {
		if key == k {
			o.keys = append(o.keys[:i], o.keys[i+1:]...)

			break
		}
	}
}

// ErrTrailing means the input holds more than one JSON value.
var ErrTrailing = errors.New("extra data after the JSON value")

// Decode reads one JSON value keeping key order; a repeated key keeps its first position and last value.
func Decode(b []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()

	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}

	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, ErrTrailing
	}

	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}

	switch t := tok.(type) {
	case json.Delim:
		if t == '[' {
			return decodeArray(dec)
		}

		return decodeObject(dec)
	default:
		return t, nil
	}
}

func decodeArray(dec *json.Decoder) (any, error) {
	out := []any{}

	for dec.More() {
		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}

		out = append(out, v)
	}

	_, err := dec.Token()

	return out, err
}

func decodeObject(dec *json.Decoder) (any, error) {
	o := NewObject()

	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}

		k, ok := tok.(string)
		if !ok {
			return nil, fmt.Errorf("object key is %v, not a string", tok)
		}

		v, err := decodeValue(dec)
		if err != nil {
			return nil, err
		}

		o.Set(k, v)
	}

	_, err := dec.Token()

	return o, err
}

// Clone is copy.deepcopy.
func Clone(v any) any {
	switch x := v.(type) {
	case *Object:
		out := NewObject()
		for _, k := range x.keys {
			out.Set(k, Clone(x.vals[k]))
		}

		return out
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = Clone(e)
		}

		return out
	default:
		return v
	}
}

// number is a value as Python compares it: ints, floats and bools by value.
func number(v any) (float64, bool) {
	switch x := v.(type) {
	case json.Number:
		f, err := x.Float64()

		return f, err == nil
	case bool:
		if x {
			return 1, true
		}

		return 0, true
	default:
		return 0, false
	}
}

// Equal is Python's ==: numbers (and bools) by value, objects regardless of key order, lists in order.
func Equal(a, b any) bool {
	if na, ok := number(a); ok {
		nb, ok := number(b)

		return ok && na == nb
	}

	switch x := a.(type) {
	case nil:
		return b == nil
	case string:
		y, ok := b.(string)

		return ok && x == y
	case []any:
		y, ok := b.([]any)

		return ok && equalLists(x, y)
	case *Object:
		y, ok := b.(*Object)

		return ok && equalObjects(x, y)
	default:
		return false
	}
}

func equalLists(x, y []any) bool {
	if len(x) != len(y) {
		return false
	}

	for i := range x {
		if !Equal(x[i], y[i]) {
			return false
		}
	}

	return true
}

func equalObjects(x, y *Object) bool {
	if x.Len() != y.Len() {
		return false
	}

	for _, k := range x.keys {
		yv, ok := y.vals[k]
		if !ok || !Equal(x.vals[k], yv) {
			return false
		}
	}

	return true
}

// Contains is Python's `v in list`.
func Contains(list []any, v any) bool {
	for _, e := range list {
		if Equal(e, v) {
			return true
		}
	}

	return false
}

// Indent is json.dump(v, indent=2, ensure_ascii=False) plus the trailing newline klauds writes.
func Indent(v any) []byte {
	var b strings.Builder

	indent(&b, v, "")
	b.WriteByte('\n')

	return []byte(b.String())
}

func indent(b *strings.Builder, v any, pad string) {
	inner := pad + "  "

	switch x := v.(type) {
	case *Object:
		if x.Len() == 0 {
			b.WriteString("{}")

			return
		}

		b.WriteString("{\n")

		for i, k := range x.keys {
			if i > 0 {
				b.WriteString(",\n")
			}

			b.WriteString(inner + pyjson.String(k, false) + ": ")
			indent(b, x.vals[k], inner)
		}

		b.WriteString("\n" + pad + "}")
	case []any:
		if len(x) == 0 {
			b.WriteString("[]")

			return
		}

		b.WriteString("[\n")

		for i, e := range x {
			if i > 0 {
				b.WriteString(",\n")
			}

			b.WriteString(inner)
			indent(b, e, inner)
		}

		b.WriteString("\n" + pad + "]")
	default:
		b.WriteString(pyjson.Dumps(v, false))
	}
}

// Compact is json.dumps(v): ", " and ": " separators, non-ASCII escaped.
func Compact(v any) string {
	switch x := v.(type) {
	case *Object:
		parts := make([]string, len(x.keys))
		for i, k := range x.keys {
			parts[i] = pyjson.String(k, true) + ": " + Compact(x.vals[k])
		}

		return "{" + strings.Join(parts, ", ") + "}"
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = Compact(e)
		}

		return "[" + strings.Join(parts, ", ") + "]"
	default:
		return pyjson.Dumps(v, true)
	}
}
