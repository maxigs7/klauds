"""klauds setup: interactive first run (safe to re-run).

Steps: accounts (offering to adopt a Claude Code login already on this Mac), routes, hosts, shared
settings, usage tracking through the status line, sync, sign-in, doctor. Each step shows what is in
place and changes nothing without a yes. --yes takes every default without asking (sign-in is skipped).

Env: CA_HOME, CA_ROUTER, CA_ROUTER_ON_PATH, CA_CLAUDE_BIN (as for integrations), KLAUDS_BIN.
Python 3.9 compatible.
"""

import argparse
import glob
import json
import os
import re
import shlex
import shutil
import subprocess
import sys
from typing import Any, Dict, List, Optional, Tuple

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # -I drops the script dir

from integrations import all_integrations  # noqa: E402
from integrations.base import AVAILABLE, CONFIGURED, DRIFT, ERROR, Ctx as HostCtx  # noqa: E402
from klauds_integrations import make_env  # noqa: E402

HOME = os.path.expanduser("~")
HUB = os.path.join(HOME, ".claude")
NAME_RE = re.compile(r"^[a-z0-9][a-z0-9_-]{0,30}$")
KLAUDS = os.environ.get("KLAUDS_BIN") or os.path.join(
    os.path.dirname(os.path.dirname(os.path.abspath(__file__))), "bin", "klauds")
ACCOUNTS_HEADER = """# <account>   <config dir>
# Every dir gets its own login, .claude.json, org policies and settings, so accounts run at the
# same time. "default" maps an account onto ~/.claude itself. Edit with `klauds setup` or by hand.
"""
ROUTES_HEADER = """# <path prefix>          <account>
# Longest matching prefix wins; "*" is the account for every other folder. A .klauds-account file
# in a folder (or a parent) overrides these; KLAUDS_ACCOUNT=<name> overrides everything.
"""


def tilde(p: str) -> str:
    return "~" + p[len(HOME):] if p == HOME or p.startswith(HOME + "/") else p


def expand(p: str) -> str:
    return HOME if p == "~" else os.path.join(HOME, p[2:]) if p.startswith("~/") else os.path.abspath(p)


# ---------------------------------------------------------------- prompts

class UI:
    def __init__(self, auto: bool) -> None:
        self.auto = auto
        self.color = sys.stdout.isatty() and not os.environ.get("NO_COLOR")

    def style(self, code: str, text: str) -> str:
        return f"\033[{code}m{text}\033[0m" if self.color else text

    def step(self, n: int, title: str, about: str) -> None:
        print("\n" + self.style("1", f"{n}. {title}"))
        print(self.style("2", f"   {about}"))

    def info(self, msg: str) -> None:
        print(f"   {msg}")

    def ok(self, msg: str) -> None:
        print(f"   {self.style('32', 'ok')}  {msg}")

    def yes(self, question: str, default: bool = True) -> bool:
        if self.auto:
            self.info(f"{question} {'yes' if default else 'no'}")
            return default
        hint = "[Y/n]" if default else "[y/N]"
        while True:
            answer = input(f"   {question} {hint} ").strip().lower()
            if not answer:
                return default
            if answer in ("y", "yes", "s", "si", "sí"):
                return True
            if answer in ("n", "no"):
                return False

    def ask(self, question: str, default: str = "") -> str:
        if self.auto:
            return default
        answer = input(f"   {question}" + (f" [{default}]" if default else "") + ": ").strip()
        return answer or default

    def choose(self, question: str, options: List[str], default: str) -> str:
        while True:
            answer = self.ask(f"{question} ({'/'.join(options)})", default)
            if answer in options:
                return answer
            self.info(f"pick one of: {', '.join(options)}")


def run_klauds(*args: str) -> bool:
    return subprocess.run([KLAUDS, *args]).returncode == 0


# ---------------------------------------------------------------- config files

def rows(path: str) -> List[Tuple[str, str]]:
    out = []
    try:
        with open(path) as fh:
            for line in fh:
                parts = line.split()
                if len(parts) >= 2 and not parts[0].startswith("#"):
                    out.append((parts[0], parts[1]))
    except FileNotFoundError:
        pass
    return out


def append_line(path: str, line: str, header: str) -> None:
    text = ""
    if os.path.isfile(path):
        with open(path) as fh:
            text = fh.read()
    else:
        text = header
    if text and not text.endswith("\n"):
        text += "\n"
    with open(path, "w") as fh:
        fh.write(text + line + "\n")


def set_default_route(path: str, account: str) -> None:
    line = f"{'*':<24} {account}"
    if not os.path.isfile(path):
        append_line(path, line, ROUTES_HEADER)
        return
    with open(path) as fh:
        lines = fh.read().splitlines()
    for i, existing in enumerate(lines):
        parts = existing.split()
        if parts and parts[0] == "*":
            lines[i] = line
            break
    else:
        lines.append(line)
    with open(path, "w") as fh:
        fh.write("\n".join(lines) + "\n")


def load_json(path: str) -> Dict[str, Any]:
    try:
        with open(path) as fh:
            data = json.load(fh)
        return data if isinstance(data, dict) else {}
    except (OSError, ValueError):
        return {}


def write_json(path: str, data: Dict[str, Any]) -> None:
    tmp = path + ".klauds.tmp"
    with open(tmp, "w") as fh:
        json.dump(data, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    os.replace(tmp, path)


def account_dir(raw: str) -> str:
    return HUB if raw == "default" else expand(raw)


def identity(raw_dir: str) -> Optional[Tuple[str, Optional[str]]]:
    state = os.path.join(HOME, ".claude.json") if raw_dir == "default" else os.path.join(expand(raw_dir), ".claude.json")
    account = load_json(state).get("oauthAccount") or {}
    email = account.get("emailAddress")
    return (email, account.get("organizationName")) if email else None


def who(ident: Optional[Tuple[str, Optional[str]]]) -> str:
    return f"{ident[0]} · {ident[1] or 'personal'}" if ident else "not signed in"


def suggest_name(org: Optional[str], email: str, taken: List[str]) -> str:
    base = "personal"
    if org and "'s organization" not in org.lower():
        base = re.sub(r"[^a-z0-9]+", "-", org.lower()).strip("-").split("-")[0] or base
    elif email and email.split("@")[-1] not in ("gmail.com", "outlook.com", "hotmail.com", "icloud.com", "yahoo.com"):
        base = email.split("@")[-1].split(".")[0].lower() or base
    name, n = base[:30], 2
    while name in taken:
        name, n = f"{base[:28]}{n}", n + 1
    return name


# ---------------------------------------------------------------- steps

class Setup:
    def __init__(self, ui: UI, ca_home: str) -> None:
        self.ui = ui
        self.ca_home = ca_home
        self.accounts_file = os.path.join(ca_home, "accounts")
        self.routes_file = os.path.join(ca_home, "routes")
        self.shared_file = os.path.join(ca_home, "settings.shared.json")
        self.later: List[str] = []
        self.needs_sync = False
        self.relogin: List[str] = []  # moved accounts: their copied .claude.json names a login the new folder lacks

    def names(self) -> List[str]:
        return [n for n, _ in rows(self.accounts_file)]

    def add_account(self, name: str, raw_dir: str) -> None:
        append_line(self.accounts_file, f"{name:<12} {raw_dir}", ACCOUNTS_HEADER)
        if raw_dir != "default":
            os.makedirs(expand(raw_dir), exist_ok=True)
        self.needs_sync = True
        self.ui.ok(f"added {name} -> {raw_dir}")

    def ask_name(self, default: str) -> Optional[str]:
        while True:
            name = self.ui.ask("Account name", default)
            if not name:
                return None
            if not NAME_RE.match(name):
                self.ui.info("use lowercase letters, digits, - or _")
            elif name in self.names():
                self.ui.info(f"'{name}' already exists")
            else:
                return name

    # 1 ----------------------------------------------------------------
    def accounts(self) -> None:
        self.ui.step(1, "Accounts", "One per Claude login. Each lives in its own config folder, so they run side by side.")
        registered = rows(self.accounts_file)
        for name, raw in registered:
            self.ui.ok(f"{name:<12} {raw:<24} {who(identity(raw))}")
        self.adopt(registered)
        if not self.ui.auto:
            while True:
                default = "" if self.names() else "work"
                name = self.ui.ask("Add a new account? name (empty to go on)", default)
                if not name:
                    break
                if not NAME_RE.match(name) or name in self.names():
                    self.ui.info("use a new name of lowercase letters, digits, - or _")
                    continue
                folder = self.ui.ask("Config folder", f"~/.klauds/{name}")
                self.add_account(name, folder if folder == "default" else tilde(expand(folder)))
        if not self.names():
            self.ui.info("no accounts yet: the next steps need at least one (run `klauds setup` again)")

    def adopt(self, registered: List[Tuple[str, str]]) -> None:
        """Offers Claude Code logins found on this Mac that no account covers yet."""
        dirs = {os.path.realpath(account_dir(raw)) for _, raw in registered}
        emails = {i[0] for i in (identity(raw) for _, raw in registered) if i}
        found: List[Tuple[str, Tuple[str, Optional[str]]]] = []
        hub = identity("default")
        if hub and os.path.realpath(HUB) not in dirs and hub[0] not in emails:
            found.append(("default", hub))
        for d in sorted(glob.glob(os.path.join(HOME, ".claude-*"))):
            ident = identity(tilde(d))
            if os.path.isdir(d) and not os.path.islink(d) and ident and os.path.realpath(d) not in dirs and ident[0] not in emails:
                found.append((tilde(d), ident))
        for raw, ident in found:
            where = "~/.claude (Claude Code's default folder)" if raw == "default" else raw
            self.ui.info(f"found a Claude Code login in {where}: {who(ident)}")
            if not self.ui.yes("Add it as a klauds account?"):
                continue
            name = self.ask_name(suggest_name(ident[1], ident[0], self.names()))
            if not name:
                continue
            if raw != "default":
                self.add_account(name, raw)  # same folder = same Keychain item: stays signed in
                self.later.append(f"{name}: its history stays in {raw}; `klauds share-history {name}` merges it into the shared one")
                continue
            self.ui.info("Keep: it stays in ~/.claude, still signed in, shared with Claude Desktop and the VS Code panel.")
            self.ui.info(f"Move: its own folder ~/.klauds/{name}, so ~/.claude can hold another login; sign in again.")
            if self.ui.choose("Keep it or move it?", ["keep", "move"], "keep") == "keep":
                self.add_account(name, "default")
            else:
                self.add_account(name, "default")
                if run_klauds("move", name, f"~/.klauds/{name}"):
                    self.relogin.append(name)

    # 2 ----------------------------------------------------------------
    def routes(self) -> None:
        names = self.names()
        self.ui.step(2, "Routes", "Which account `claude` uses in each folder: the longest matching folder wins.")
        if not names:
            self.ui.info("skipped (no accounts)")
            return
        current = rows(self.routes_file)
        for prefix, acct in current:
            if prefix != "*":
                self.ui.ok(f"{prefix:<28} -> {acct}")
        default = next((a for p, a in current if p == "*"), "")
        if default not in names:
            default = ""
        if len(names) == 1:
            chosen = names[0]
        else:
            chosen = self.ui.choose("Account for every other folder", names, default or names[0])
        if chosen != default:
            set_default_route(self.routes_file, chosen)
            self.ui.ok(f"{'*':<28} -> {chosen}")
        else:
            self.ui.ok(f"{'* (every other folder)':<28} -> {default}")
        if len(names) == 1 or self.ui.auto:
            return
        while True:
            folder = self.ui.ask("Route a folder to another account? folder (empty to go on)")
            if not folder:
                break
            path = expand(folder)
            if not os.path.isdir(path) and not self.ui.yes(f"{tilde(path)} doesn't exist yet. Add it anyway?", False):
                continue
            acct = self.ui.choose("Account", names, names[0])
            append_line(self.routes_file, f"{tilde(path):<24} {acct}", ROUTES_HEADER)
            self.ui.ok(f"{tilde(path):<28} -> {acct}")

    # 3 ----------------------------------------------------------------
    def hosts(self) -> None:
        self.ui.step(3, "Hosts", "Apps that start `claude` (shells, editors) go through klauds-route to pick the account.")
        env = make_env()
        for item in all_integrations(env):
            check = item.check()
            if check.status == CONFIGURED:
                self.ui.ok(f"{item.title} ({check.where})")
            elif check.status in (AVAILABLE, DRIFT):
                detail = f" - {check.detail}" if check.detail else ""
                # A detail is a caveat (e.g. the editor lacks the Claude Code extension): default to no.
                if self.ui.yes(f"Wire {item.title} ({check.where}){detail}?", not check.detail):
                    item.apply(HostCtx(env, False))
                    self.later.extend(f"{item.title}: {note}" for note in item.notes)
            elif check.status == ERROR:
                self.ui.info(f"{item.title}: {check.detail}")

    # 4 ----------------------------------------------------------------
    def shared(self) -> None:
        self.ui.step(4, "Shared settings", "settings.shared.json and mcp.shared.json reach every account on `klauds sync`.")
        if not self.names():
            self.ui.info("skipped (no accounts)")
        elif os.path.isfile(self.shared_file):
            self.ui.ok(tilde(self.shared_file))
        elif self.ui.yes("Create them from what ~/.claude and your accounts already have in common?"):
            run_klauds("init-shared")
            self.needs_sync = True

    # 5 ----------------------------------------------------------------
    def statusline(self) -> None:
        self.ui.step(5, "Usage tracking", "The status line records plan limits and activity for `klauds usage` and the menu bar app.")
        if not self.names():
            self.ui.info("skipped (no accounts)")
            return
        shared = load_json(self.shared_file)
        command, source = (shared.get("statusLine") or {}).get("command"), "settings.shared.json"
        if not command:
            for d in [HUB] + [account_dir(raw) for _, raw in rows(self.accounts_file)]:
                command = (load_json(os.path.join(d, "settings.json")).get("statusLine") or {}).get("command")
                if command:
                    source = tilde(os.path.join(d, "settings.json"))
                    break
        klauds = tilde(shutil.which("klauds") or KLAUDS)
        if command and tracks_usage(command):
            if source == "settings.shared.json":
                self.ui.ok(f"status line records usage ({command})")
                return
            wanted = command
            question = f"Share the status line from {source} with every account?"
        elif command:
            self.ui.info(f"your status line ({source}): {command}")
            wanted = f"{klauds} statusline -- {command}"
            question = "Wrap it so it also records usage (it keeps showing the same line)?"
        else:
            wanted = f"{klauds} statusline"
            question = "Add a status line that records usage (folder · model · 5h % · 7d %)?"
        if self.ui.yes(question):
            shared["statusLine"] = {"type": "command", "command": wanted}
            write_json(self.shared_file, shared)
            self.ui.ok(f"statusLine in settings.shared.json: {wanted}")
            self.needs_sync = True

    # 6 ----------------------------------------------------------------
    def sync(self) -> None:
        self.ui.step(6, "Sync", "Links shared skills/agents/CLAUDE.md and merges the shared settings into every account.")
        if not self.names():
            self.ui.info("skipped (no accounts)")
        elif self.ui.yes("Run `klauds sync` now?", self.needs_sync):
            run_klauds("sync")

    # 7 ----------------------------------------------------------------
    def sign_in(self) -> None:
        self.ui.step(7, "Sign in", "Each account signs in once; the login is kept per config folder.")
        for name, raw in rows(self.accounts_file):
            ident = None if name in self.relogin else identity(raw)
            if ident:
                self.ui.ok(f"{name}: {who(ident)}")
            elif self.ui.auto:
                self.later.append(f"sign in {name}: klauds login {name}")
            elif self.ui.yes(f"Sign in {name} now? (opens the browser)"):
                run_klauds("login", name)
            else:
                self.later.append(f"sign in {name}: klauds login {name}")

    # 8 ----------------------------------------------------------------
    def finish(self) -> None:
        self.ui.step(8, "Check", "klauds doctor")
        run_klauds("doctor")
        bin_dir = os.path.dirname(os.path.abspath(os.path.expanduser("~/.local/bin/klauds")))
        if bin_dir not in os.environ.get("PATH", "").split(":"):
            self.later.append(f'{tilde(bin_dir)} is not on your PATH: add  export PATH="$HOME/.local/bin:$PATH"  to ~/.zshrc')
        print("\n" + self.ui.style("1", "Done.") + " Re-run `klauds setup` any time; it only offers what is missing.")
        for note in dict.fromkeys(self.later):
            print(f"   - {note}")


def tracks_usage(command: str) -> bool:
    if "klauds" in command and ("statusline" in command or "record-usage" in command):
        return True
    try:
        tokens = shlex.split(command)
    except ValueError:
        tokens = command.split()
    for token in tokens:
        path = expand(token) if token.startswith("~") else token
        if os.path.isfile(path) and os.path.getsize(path) < 1_000_000:
            try:
                with open(path, errors="replace") as fh:
                    if "record-usage" in fh.read():
                        return True
            except OSError:
                pass
    return False


def main() -> None:
    ap = argparse.ArgumentParser(prog="klauds setup")
    ap.add_argument("--yes", action="store_true", help="take every default without asking (no sign-in)")
    args = ap.parse_args()
    if not args.yes and not sys.stdin.isatty():
        sys.exit("klauds setup asks questions: run it in a terminal (or with --yes)")

    sys.stdout.reconfigure(line_buffering=True)  # keep order with the klauds subprocesses' output
    ca_home = os.environ["CA_HOME"]
    os.makedirs(ca_home, exist_ok=True)
    ui = UI(args.yes)
    print(ui.style("1", "klauds setup") + ui.style("2", f"  ·  config in {tilde(ca_home)}"))
    s = Setup(ui, ca_home)
    for step in (s.accounts, s.routes, s.hosts, s.shared, s.statusline, s.sync, s.sign_in, s.finish):
        step()


if __name__ == "__main__":
    try:
        main()
    except (KeyboardInterrupt, EOFError):
        print("\nsetup stopped; run `klauds setup` again to pick up where you left off")
        sys.exit(130)
