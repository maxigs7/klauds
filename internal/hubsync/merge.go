// Package hubsync shares global Claude Code config across account dirs (port of lib/claude_sync.py sync and
// init-shared). The hub is ~/.claude. Every other account gets the hub's skills, agents, commands and output
// styles as links, a CLAUDE.md that imports the hub's, the hub's ide/ and, when fresh, the hub's history. Every
// account and the hub get settings.shared.json (+ settings.<account>.json) merged into settings.json and the
// MCP servers of mcp.shared.json. What sync added is recorded in <config home>/state/<account>.json, so it only
// ever removes what the shared files once listed.
package hubsync

import "github.com/maxigs7/klauds/internal/ojson"

// MergeInto merges src into target: objects recurse, lists union (order kept), scalars overwrite.
func MergeInto(target, src *ojson.Object) {
	for _, k := range src.Keys() {
		v, _ := src.Get(k)
		cur, _ := target.Get(k)

		vo, vObj := v.(*ojson.Object)
		co, cObj := cur.(*ojson.Object)
		vl, vList := v.([]any)
		cl, cList := cur.([]any)

		switch {
		case vObj && cObj:
			MergeInto(co, vo)
		case vList && cList:
			for _, x := range vl {
				if !ojson.Contains(cl, x) {
					cl = append(cl, ojson.Clone(x))
				}
			}

			target.Set(k, cl)
		default:
			target.Set(k, ojson.Clone(v))
		}
	}
}

// Subtract returns the parts of prev no longer present in desired.
func Subtract(prev, desired *ojson.Object) *ojson.Object {
	out := ojson.NewObject()

	for _, k := range prev.Keys() {
		pv, _ := prev.Get(k)

		dv, ok := desired.Get(k)
		if !ok {
			out.Set(k, pv)

			continue
		}

		po, pObj := pv.(*ojson.Object)
		do, dObj := dv.(*ojson.Object)
		pl, pList := pv.([]any)
		dl, dList := dv.([]any)

		switch {
		case pObj && dObj:
			if sub := Subtract(po, do); sub.Len() > 0 {
				out.Set(k, sub)
			}
		case pList && dList:
			if sub := without(pl, dl); len(sub) > 0 {
				out.Set(k, sub)
			}
		}
	}

	return out
}

// without is [x for x in list if x not in drop].
func without(list, drop []any) []any {
	out := []any{}

	for _, x := range list {
		if !ojson.Contains(drop, x) {
			out = append(out, x)
		}
	}

	return out
}

// RemoveFrom deletes stale parts from target: objects recurse (and go when emptied), list items go (and the list
// when emptied), a scalar goes only while it still has the stale value.
func RemoveFrom(target, stale *ojson.Object) {
	for _, k := range stale.Keys() {
		cur, ok := target.Get(k)
		if !ok {
			continue
		}

		sv, _ := stale.Get(k)
		so, sObj := sv.(*ojson.Object)
		co, cObj := cur.(*ojson.Object)
		sl, sList := sv.([]any)
		cl, cList := cur.([]any)

		switch {
		case sObj && cObj:
			RemoveFrom(co, so)

			if co.Len() == 0 {
				target.Delete(k)
			}
		case sList && cList:
			if rest := without(cl, sl); len(rest) > 0 {
				target.Set(k, rest)
			} else {
				target.Delete(k)
			}
		case ojson.Equal(cur, sv):
			target.Delete(k)
		}
	}
}

// Common returns what every value agrees on (objects: shared keys recursively, lists: intersection), nil if
// nothing. Port of common(); values must not be empty.
func Common(values []any) any {
	if objs, ok := allObjects(values); ok {
		return commonObjects(objs)
	}

	if lists, ok := allLists(values); ok {
		return commonLists(lists)
	}

	first := values[0]
	for _, v := range values[1:] {
		if !ojson.Equal(v, first) {
			return nil
		}
	}

	return first
}

// commonObjects keeps the keys every object has, with what their values have in common.
func commonObjects(objs []*ojson.Object) any {
	out := ojson.NewObject()

	for _, k := range objs[0].Keys() {
		col := make([]any, 0, len(objs))

		for _, o := range objs {
			v, has := o.Get(k)
			if !has {
				col = nil

				break
			}

			col = append(col, v)
		}

		if col == nil {
			continue
		}

		if c := Common(col); c != nil {
			out.Set(k, c)
		}
	}

	if out.Len() == 0 {
		return nil
	}

	return out
}

// commonLists is the intersection, in the first list's order.
func commonLists(lists [][]any) any {
	out := []any{}

	for _, x := range lists[0] {
		if everyContains(lists[1:], x) {
			out = append(out, x)
		}
	}

	if len(out) == 0 {
		return nil
	}

	return out
}

func everyContains(lists [][]any, x any) bool {
	for _, l := range lists {
		if !ojson.Contains(l, x) {
			return false
		}
	}

	return true
}

func allObjects(values []any) ([]*ojson.Object, bool) {
	out := make([]*ojson.Object, 0, len(values))

	for _, v := range values {
		o, ok := v.(*ojson.Object)
		if !ok {
			return nil, false
		}

		out = append(out, o)
	}

	return out, true
}

func allLists(values []any) ([][]any, bool) {
	out := make([][]any, 0, len(values))

	for _, v := range values {
		l, ok := v.([]any)
		if !ok {
			return nil, false
		}

		out = append(out, l)
	}

	return out, true
}
