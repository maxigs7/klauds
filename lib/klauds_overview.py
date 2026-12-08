"""JSON overview of every account for the menu bar app: identity, open sessions, routes, and the
plan limits and activity the status line records through `klauds record-usage`.

Plan limits come from the status line because `claude -p /usage` no longer prints them.
Python 3.9 compatible.
"""

import datetime
import json
import os
import subprocess
from typing import Any, Dict, List, Optional, Tuple

HOME = os.path.expanduser("~")
KEEP_DAYS = 30
TOTAL_KEYS = ("cost_usd", "input_tokens", "output_tokens", "lines_added", "lines_removed")


def expand(path: str) -> str:
    if path == "~":
        return HOME
    return os.path.join(HOME, path[2:]) if path.startswith("~/") else path


def read_table(path: str) -> List[Tuple[str, str]]:
    rows: List[Tuple[str, str]] = []
    try:
        fh = open(path)
    except OSError:
        return rows
    with fh:
        for line in fh:
            parts = line.split()
            if len(parts) >= 2 and not parts[0].startswith("#"):
                rows.append((parts[0], parts[1]))
    return rows


def identity(config_dir: str, is_default: bool) -> Dict[str, Optional[str]]:
    path = os.path.join(HOME, ".claude.json") if is_default else os.path.join(config_dir, ".claude.json")
    try:
        with open(path) as fh:
            account = json.load(fh).get("oauthAccount") or {}
    except (OSError, ValueError):
        account = {}
    return {"email": account.get("emailAddress"), "organization": account.get("organizationName")}


def claude_processes() -> List[str]:
    """Command line + environment of every running claude binary (MCP servers and other
    children inherit CLAUDE_CONFIG_DIR too, so they are filtered out by argv[0])."""
    try:
        out = subprocess.run(["ps", "-Eww", "-axo", "command="], capture_output=True, text=True, timeout=5).stdout
    except (OSError, subprocess.TimeoutExpired):
        return []
    procs = []
    for line in out.splitlines():
        argv0 = line.split(" ", 1)[0]
        if os.path.basename(argv0) == "claude" or "/claude/versions/" in argv0:
            procs.append(line + " ")
    return procs


def iso(ts: Optional[float]) -> Optional[str]:
    if ts is None:
        return None
    return datetime.datetime.fromtimestamp(ts).astimezone().isoformat(timespec="seconds")


def to_epoch(value: Any) -> Optional[float]:
    if isinstance(value, (int, float)):
        return float(value)
    if isinstance(value, str) and value:
        try:
            return float(value)
        except ValueError:
            pass
        try:
            return datetime.datetime.fromisoformat(value.replace("Z", "+00:00")).timestamp()
        except ValueError:
            return None
    return None


def load_records(usage_dir: str, now: float) -> List[Dict[str, Any]]:
    records = []
    try:
        names = os.listdir(usage_dir)
    except OSError:
        return records
    for name in names:
        if not name.endswith(".json"):
            continue
        path = os.path.join(usage_dir, name)
        try:
            if now - os.path.getmtime(path) > KEEP_DAYS * 86400:
                os.remove(path)
                continue
            with open(path) as fh:
                rec = json.load(fh)
        except (OSError, ValueError):
            continue
        if isinstance(rec, dict) and isinstance(rec.get("updated_at"), (int, float)):
            records.append(rec)
    return records


def window(raw: Any, now: float) -> Optional[Dict[str, Any]]:
    if not isinstance(raw, dict) or raw.get("used_percentage") is None:
        return None
    try:
        used = float(raw["used_percentage"])
    except (TypeError, ValueError):
        return None
    resets = to_epoch(raw.get("resets_at"))
    if resets is not None and resets <= now:
        return {"used": 0.0, "resets_at": None, "reset_passed": True}
    return {"used": used, "resets_at": iso(resets), "reset_passed": False}


def limits(records: List[Dict[str, Any]], now: float) -> Optional[Dict[str, Any]]:
    for rec in sorted(records, key=lambda r: r["updated_at"], reverse=True):
        rl = rec.get("rate_limits")
        if not isinstance(rl, dict):
            continue
        five, week = window(rl.get("five_hour"), now), window(rl.get("seven_day"), now)
        if five or week:
            return {"five_hour": five, "seven_day": week, "updated_at": iso(rec["updated_at"])}
    return None


def totals(records: List[Dict[str, Any]], since: float) -> Dict[str, Any]:
    out: Dict[str, Any] = {"sessions": 0, **{k: 0 for k in TOTAL_KEYS}}
    for rec in records:
        if rec["updated_at"] < since:
            continue
        out["sessions"] += 1
        for k in TOTAL_KEYS:
            v = rec.get(k)
            if isinstance(v, (int, float)):
                out[k] += v
    out["cost_usd"] = round(float(out["cost_usd"]), 4)
    return out


def recent_dirs(records: List[Dict[str, Any]], limit: int = 5) -> List[str]:
    seen: List[str] = []
    for rec in sorted(records, key=lambda r: r["updated_at"], reverse=True):
        cwd = rec.get("cwd")
        if isinstance(cwd, str) and cwd not in seen and os.path.isdir(cwd):
            seen.append(cwd)
            if len(seen) == limit:
                break
    return seen


def overview(ca_home: str) -> Dict[str, Any]:
    now_dt = datetime.datetime.now().astimezone()
    now = now_dt.timestamp()
    midnight = now_dt.replace(hour=0, minute=0, second=0, microsecond=0).timestamp()
    routes = read_table(os.path.join(ca_home, "routes"))
    procs = claude_processes()
    accounts = []
    for name, raw_dir in read_table(os.path.join(ca_home, "accounts")):
        is_default = raw_dir == "default"
        config_dir = os.path.join(HOME, ".claude") if is_default else expand(raw_dir)
        records = load_records(os.path.join(ca_home, "state", "usage", name), now)
        override = os.path.join(ca_home, f"settings.{name}.json")
        needle = f" CLAUDE_CONFIG_DIR={config_dir} "
        accounts.append({
            "name": name,
            "config_dir": config_dir,
            "is_default": is_default,
            **identity(config_dir, is_default),
            "sessions": None if is_default else sum(1 for p in procs if needle in p),
            "routes": [prefix for prefix, acct in routes if acct == name],
            "recent_dirs": recent_dirs(records),
            "settings_override": override if os.path.isfile(override) else None,
            "limits": limits(records, now),
            "activity": {
                "today": totals(records, midnight),
                "week": totals(records, now - 7 * 86400),
                "last_active": iso(max((r["updated_at"] for r in records), default=None)),
            },
        })
    return {"generated_at": iso(now), "config_home": ca_home, "accounts": accounts}


if __name__ == "__main__":
    print(json.dumps(overview(os.environ["CA_HOME"]), indent=2, ensure_ascii=False))
