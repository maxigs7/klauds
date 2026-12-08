"""Usage dashboard for every account: plan limits, time to reset and recent activity.

Reads what the status line records through `klauds record-usage` (see klauds_overview), so it runs
no claude process: `claude -p /usage` no longer prints plan limits. Python 3.9 compatible.
"""

import argparse
import datetime
import json
import os
import sys
import time
from typing import Any, Dict, List, Optional

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
from klauds_overview import overview  # noqa: E402

HOME = os.path.expanduser("~")
BAR = 20
WINDOWS = (("five_hour", "Session (5h)"), ("seven_day", "Week"))


class Style:
    def __init__(self, on: bool) -> None:
        self.on = on

    def __call__(self, code: str, text: str) -> str:
        return f"\033[{code}m{text}\033[0m" if self.on else text


def color_for(pct: float) -> str:
    return "31" if pct >= 80 else "33" if pct >= 60 else "32"


def parse(ts: Optional[str]) -> Optional[datetime.datetime]:
    return datetime.datetime.fromisoformat(ts) if ts else None


def until(when: datetime.datetime, now: datetime.datetime) -> str:
    left = int((when - now).total_seconds())
    if left <= 0:
        return "now"
    d, h, m = left // 86400, left % 86400 // 3600, left % 3600 // 60
    return f"{d}d {h}h" if d else f"{h}h {m:02d}m" if h else f"{m}m"


def ago(when: datetime.datetime, now: datetime.datetime) -> str:
    return "just now" if (now - when).total_seconds() < 60 else f"{until(now, when)} ago"


def tokens(n: int) -> str:
    return f"{n / 1e6:.1f}M" if n >= 1_000_000 else f"{n // 1000}k" if n >= 1000 else str(n)


def totals_line(t: Dict[str, Any]) -> str:
    s = t["sessions"]
    return (f"{s} session{'' if s == 1 else 's'} · {tokens(t['input_tokens'] + t['output_tokens'])} tokens"
            f" · ≈${t['cost_usd']:.2f} · +{t['lines_added']}/−{t['lines_removed']}")


def short_path(p: str) -> str:
    return "~" + p[len(HOME):] if p == HOME or p.startswith(HOME + "/") else p


def render(data: Dict[str, Any], st: Style, details: bool) -> str:
    now = datetime.datetime.fromisoformat(data["generated_at"])
    lines = [st("1", "Claude accounts") + st("2", f"  ·  {now:%a %d %b %H:%M}"), ""]
    hints = []
    for acc in data["accounts"]:
        who = f"{acc['email']} · {acc['organization'] or 'personal'}" if acc["email"] else "not signed in"
        open_ = acc["sessions"]
        lines.append(st("1;36", f"{acc['name']:<12}") + st("2", who)
                     + (st("32", f"  ● {open_} open") if open_ else ""))

        limits = acc["limits"]
        if limits:
            for key, label in WINDOWS:
                w = limits.get(key)
                if not w:
                    continue
                used = w["used"]
                filled = min(BAR, round(used / 100 * BAR))
                bar = st(color_for(used), "█" * filled) + st("2", "░" * (BAR - filled))
                resets = parse(w["resets_at"])
                if w["reset_passed"]:
                    reset = "reset since last seen"
                elif resets:
                    reset = f"resets {resets:%a %H:%M} (in {until(resets, now)})"
                else:
                    reset = ""
                lines.append(f"  {label:<14}{bar} {st(color_for(used), f'{used:>3.0f}%')}"
                             f"  {st('2', f'{max(0.0, 100 - used):.0f}% left')}  {st('2', reset)}")
                if used >= 80:
                    hints.append(f"{acc['name']}: {label.lower()} at {used:.0f}%"
                                 + (f", resets in {until(resets, now)}" if resets else ""))
            lines.append(st("2", f"  limits seen {ago(parse(limits['updated_at']), now)}"))
        elif acc["email"]:
            lines.append(st("2", "  no plan limits recorded yet (they come from this account's status line)"))

        act = acc["activity"]
        if act["today"]["sessions"]:
            lines.append(f"  {'Today':<14}{totals_line(act['today'])}")
        if details and act["week"]["sessions"] > act["today"]["sessions"]:
            lines.append(f"  {'7 days':<14}{totals_line(act['week'])}")
        if not act["week"]["sessions"] and act["last_active"]:
            lines.append(st("2", f"  last active {ago(parse(act['last_active']), now)}"))
        if details and acc["recent_dirs"]:
            lines.append(st("2", f"  {'Recent':<14}" + ", ".join(short_path(d) for d in acc["recent_dirs"])))
        lines.append("")

    if hints:
        lines.append(st("1;33", "Near the limit"))
        lines += [f"  {h}" for h in hints] + [""]
    if not details:
        lines.append(st("2", "(--details for 7-day activity and recent folders)"))
    return "\n".join(lines).rstrip()


def main() -> None:
    ap = argparse.ArgumentParser(prog="klauds usage")
    ap.add_argument("accounts", nargs="*", help="limit to these accounts")
    ap.add_argument("--json", action="store_true", help="machine-readable output (same shape as `klauds overview`)")
    ap.add_argument("--details", action="store_true", help="7-day activity and recent folders")
    ap.add_argument("--watch", nargs="?", const=60, type=int, metavar="SECONDS",
                    help="refresh every SECONDS (default 60) until Ctrl-C")
    args = ap.parse_args()

    ca_home = os.environ["CA_HOME"]
    st = Style(sys.stdout.isatty() and not os.environ.get("NO_COLOR") and not args.json)

    while True:
        data = overview(ca_home)
        if args.accounts:
            unknown = set(args.accounts) - {a["name"] for a in data["accounts"]}
            if unknown:
                sys.exit(f"klauds: unknown account(s): {', '.join(sorted(unknown))}")
            data["accounts"] = [a for a in data["accounts"] if a["name"] in args.accounts]
        if args.json:
            print(json.dumps(data, indent=2, ensure_ascii=False))
        else:
            out = render(data, st, args.details)
            if args.watch:
                out = "\033[H\033[2J" + out + st("2", f"\n\nrefreshing every {args.watch}s · Ctrl-C to quit")
            print(out, flush=True)
        if not args.watch:
            return
        time.sleep(args.watch)


if __name__ == "__main__":
    try:
        main()
    except KeyboardInterrupt:
        pass
