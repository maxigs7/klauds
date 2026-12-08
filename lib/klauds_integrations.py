"""klauds integrations / integrate / doctor: wire hosts (shells, editors) to klauds-route.

  integrations [--json]                    every known host, its state and how to enable it
  integrate <host>... [--remove] [--dry-run]
  doctor                                   router checks + every host in use; exit 1 on problems

Env: CA_HOME, CA_ROUTER (path hosts should launch), CA_ROUTER_ON_PATH (1/0), CA_CLAUDE_BIN.
Python 3.9 compatible.
"""

import argparse
import json
import os
import sys
from typing import List

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # -I drops the script dir

from integrations import all_integrations  # noqa: E402
from integrations.base import (  # noqa: E402
    AVAILABLE, CONFIGURED, DRIFT, ERROR, NOT_INSTALLED, Ctx, Env, Integration)

ORDER = {CONFIGURED: 0, DRIFT: 1, ERROR: 1, AVAILABLE: 2, NOT_INSTALLED: 3}


def make_env() -> Env:
    home = os.path.expanduser("~")
    ca_home = os.environ.get("CA_HOME") or os.path.join(
        os.environ.get("XDG_CONFIG_HOME", os.path.join(home, ".config")), "klauds")
    router = os.environ.get("CA_ROUTER") or os.path.join(
        os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "bin", "klauds-route")
    return Env(home, ca_home, router, os.environ.get("CA_ROUTER_ON_PATH") == "1")


def cmd_list(items: List[Integration], as_json: bool) -> None:
    rows = [(i, i.check()) for i in items]
    if as_json:
        print(json.dumps([{"name": i.name, "title": i.title, "status": c.status, "where": c.where,
                           "detail": c.detail} for i, c in rows], indent=2))
        return
    rows.sort(key=lambda r: ORDER[r[1].status])
    width = max(len(i.name) for i, _ in rows)
    for i, c in rows:
        hint = ""
        if c.status == AVAILABLE:
            hint = (f"({c.detail})  " if c.detail else "") + f"-> klauds integrate {i.name}"
        elif c.status in (DRIFT, ERROR):
            hint = c.detail + (f"  -> klauds integrate {i.name}" if c.status == DRIFT else "")
        elif c.detail:
            hint = c.detail
        print(f"  {i.name:<{width}}  {c.status:<13}  {c.where:<40}  {hint}".rstrip())
    todo = [i.name for i, c in rows if c.status in (AVAILABLE, DRIFT)]
    if todo:
        print(f"\nsuggested: klauds integrate {' '.join(todo)}")


def cmd_integrate(items: List[Integration], names: List[str], remove: bool, dry: bool, env: Env) -> None:
    by_name = {i.name: i for i in items}
    unknown = [n for n in names if n not in by_name]
    if unknown:
        sys.exit(f"klauds: unknown host {', '.join(unknown)} (known: {', '.join(by_name)})")
    ctx = Ctx(env, dry)
    for n in names:
        i = by_name[n]
        print(f"{i.title}:")
        if remove:
            i.remove(ctx)
        else:
            was = i.check().status
            i.apply(ctx)
            if not dry and was != CONFIGURED:
                for note in i.notes:
                    print(f"  - {note}")


def cmd_doctor(items: List[Integration], env: Env) -> int:
    problems = 0

    def report(ok: bool, msg: str) -> None:
        nonlocal problems
        problems += 0 if ok else 1
        print(f"  {'ok ' if ok else 'FIX'}  {msg}")

    print("router:")
    report(env.router_on_path, f"klauds-route on PATH ({env.tilde(env.router)})")
    claude_bin = os.environ.get("CA_CLAUDE_BIN", "")
    report(bool(claude_bin), f"real claude binary ({env.tilde(claude_bin) if claude_bin else 'not found on PATH'})")
    report(os.path.isfile(os.path.join(env.ca_home, "accounts")), f"{env.tilde(env.ca_home)}/accounts")
    print("hosts:")
    for i in items:
        c = i.check()
        if c.status == NOT_INSTALLED:
            continue
        ok = c.status == CONFIGURED
        msg = f"{i.name}: {c.status}" + (f" ({c.where})" if c.where else "") + (f" - {c.detail}" if c.detail else "")
        if c.status == AVAILABLE:
            print(f"  -    {msg}")  # not wired, not a fault
        else:
            report(ok, msg)
    return 1 if problems else 0


def main() -> None:
    ap = argparse.ArgumentParser(prog="klauds")
    ap.add_argument("command", choices=["integrations", "integrate", "doctor"])
    ap.add_argument("hosts", nargs="*")
    ap.add_argument("--remove", action="store_true")
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--json", action="store_true")
    args = ap.parse_intermixed_args()

    env = make_env()
    items = all_integrations(env)
    if args.command == "integrations":
        cmd_list(items, args.json)
    elif args.command == "integrate":
        if not args.hosts:
            sys.exit("usage: klauds integrate <host>... [--remove] [--dry-run]  (see `klauds integrations`)")
        cmd_integrate(items, args.hosts, args.remove, args.dry_run, env)
    else:
        sys.exit(cmd_doctor(items, env))


if __name__ == "__main__":
    main()
