"""Minimal JSONC support for editor settings files: parse, and set / remove top-level members
in place so comments and formatting elsewhere survive. Callers re-parse the result and compare
it with what they meant to write (see vscode.py), so a scanner mistake can't corrupt a file.
Python 3.9 compatible.
"""

import json
import re
from dataclasses import dataclass
from typing import Any, List, Optional, Tuple

LITERAL = re.compile(r"-?[0-9][0-9.eE+-]*|true|false|null")


class JsoncError(ValueError):
    pass


@dataclass(frozen=True)
class Member:
    key: str
    start: int             # opening quote of the key
    value_start: int
    value_end: int
    comma: Optional[int]   # index of the comma after the value, if any


def _skip_ws(t: str, i: int) -> int:
    n = len(t)
    while i < n:
        if t[i] in " \t\r\n":
            i += 1
        elif t.startswith("//", i):
            j = t.find("\n", i)
            i = n if j < 0 else j + 1
        elif t.startswith("/*", i):
            j = t.find("*/", i + 2)
            if j < 0:
                raise JsoncError("unterminated block comment")
            i = j + 2
        else:
            break
    return i


def _skip_string(t: str, i: int) -> int:
    if t[i] != '"':
        raise JsoncError(f"expected a string at offset {i}")
    i += 1
    while i < len(t):
        if t[i] == "\\":
            i += 2
            continue
        if t[i] == '"':
            return i + 1
        i += 1
    raise JsoncError("unterminated string")


def _skip_value(t: str, i: int) -> int:
    c = t[i]
    if c == '"':
        return _skip_string(t, i)
    if c in "{[":
        close = "}" if c == "{" else "]"
        i = _skip_ws(t, i + 1)
        while t[i] != close:
            if c == "{":
                i = _skip_ws(t, _skip_string(t, i))
                if t[i] != ":":
                    raise JsoncError(f"expected ':' at offset {i}")
                i = _skip_ws(t, i + 1)
            i = _skip_ws(t, _skip_value(t, i))
            if t[i] == ",":
                i = _skip_ws(t, i + 1)
            elif t[i] != close:
                raise JsoncError(f"expected ',' or '{close}' at offset {i}")
        return i + 1
    m = LITERAL.match(t, i)
    if not m:
        raise JsoncError(f"unexpected character at offset {i}")
    return m.end()


def members(t: str) -> Tuple[int, int, List[Member]]:
    """(index of the top-level '{', index of its '}', members in order)."""
    try:
        i = _skip_ws(t, 0)
        if t[i] != "{":
            raise JsoncError("top level is not an object")
        open_idx = i
        i = _skip_ws(t, i + 1)
        out: List[Member] = []
        while t[i] != "}":
            key_end = _skip_string(t, i)
            key = json.loads(t[i:key_end])
            j = _skip_ws(t, key_end)
            if t[j] != ":":
                raise JsoncError(f"expected ':' at offset {j}")
            vs = _skip_ws(t, j + 1)
            ve = _skip_value(t, vs)
            j = _skip_ws(t, ve)
            comma = j if t[j] == "," else None
            out.append(Member(key, i, vs, ve, comma))
            if comma is not None:
                i = _skip_ws(t, comma + 1)
            elif t[j] == "}":
                i = j
            else:
                raise JsoncError(f"expected ',' or '}}' at offset {j}")
        if _skip_ws(t, i + 1) != len(t):
            raise JsoncError("content after the top-level object")
        return open_idx, i, out
    except IndexError:
        raise JsoncError("unexpected end of file") from None


def loads(t: str) -> Any:
    """Parses JSONC: // and /* */ comments, trailing commas."""
    out: List[str] = []
    i, n = 0, len(t)
    try:
        while i < n:
            c = t[i]
            if c == '"':
                j = _skip_string(t, i)
                out.append(t[i:j])
                i = j
            elif t.startswith("//", i) or t.startswith("/*", i):
                i = _skip_ws(t, i)
                out.append(" ")
            elif c == ",":
                j = _skip_ws(t, i + 1)
                if not (j < n and t[j] in "}]"):
                    out.append(",")
                i += 1
            else:
                out.append(c)
                i += 1
        return json.loads("".join(out))
    except (IndexError, ValueError) as e:
        raise JsoncError(str(e)) from None


def _line_start(t: str, i: int) -> int:
    return t.rfind("\n", 0, i) + 1


def _indent(t: str, ms: List[Member]) -> str:
    if ms:
        ls = _line_start(t, ms[0].start)
        if t[ls:ms[0].start].strip() == "":
            return t[ls:ms[0].start]
    return "  "


def render(value: Any, indent: str) -> str:
    """JSON for a member value, nested lines indented one level below `indent`."""
    if isinstance(value, list) and value:
        inner = ",\n".join(indent + "  " + json.dumps(v, ensure_ascii=False) for v in value)
        return "[\n" + inner + "\n" + indent + "]"
    return json.dumps(value, ensure_ascii=False)


def set_member(t: str, key: str, value: Any) -> str:
    open_idx, close_idx, ms = members(t)
    ind = _indent(t, ms)
    for m in ms:
        if m.key == key:
            return t[:m.value_start] + render(value, ind) + t[m.value_end:]
    line = f"{json.dumps(key)}: {render(value, ind)}"
    ls = _line_start(t, close_idx)
    if ls > open_idx and t[ls:close_idx].strip() == "":
        # '}' on its own line: add a line above it, and a comma after the last member.
        t = t[:ls] + ind + line + "\n" + t[ls:]
        if ms and ms[-1].comma is None:
            t = t[:ms[-1].value_end] + "," + t[ms[-1].value_end:]
        return t
    if not ms and t[open_idx + 1:close_idx].strip() == "":
        return t[:open_idx + 1] + "\n" + ind + line + "\n" + t[close_idx:]
    sep = (", " if ms[-1].comma is None else " ") if ms else ""
    return t[:close_idx].rstrip() + sep + line + t[close_idx:]


def remove_member(t: str, key: str) -> str:
    _, _, ms = members(t)
    for k, m in enumerate(ms):
        if m.key != key:
            continue
        start, end = m.start, (m.comma + 1 if m.comma is not None else m.value_end)
        ls = _line_start(t, start)
        nl = t.find("\n", end)
        if t[ls:start].strip() == "" and nl >= 0 and t[end:nl].strip() == "":
            start, end = ls, nl + 1
        t = t[:start] + t[end:]
        if m.comma is None and k > 0 and ms[k - 1].comma is not None:
            c = ms[k - 1].comma  # it was the last member: the one before it is now last
            t = t[:c] + t[c + 1:]
        return t
    return t
