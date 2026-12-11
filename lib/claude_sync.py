"""Shares global Claude Code config across account dirs.

Hub = ~/.claude (where skill installers and Claude Desktop write). For every other account:
  * skills/agents/commands/output-styles entries are mirrored as symlinks
  * CLAUDE.md imports the hub CLAUDE.md (imports the hub already provides are dropped)
  * ide/ points at the hub's, where VS Code writes its lock files
  * a fresh account (no projects/ or file-history/ yet) keeps its history in the hub's
For every account and the hub itself:
  * settings.json gets settings.shared.json (+ settings.<account>.json) merged in
  * user-scope MCP servers from mcp.shared.json are added via `claude mcp add-json`
History: share-history moves an account's projects/ and file-history/ into the hub and links
them; import-history copies them from any old config dir into the hub.
move relocates an account dir (or detaches an account from the default ~/.claude).
remove unregisters an account: routes, login, dir (kept in backups/), its history merged into the hub.

Ownership is tracked in $CA_HOME/state/<account>.json, so sync only ever removes what the
shared files listed; anything else written by the user or by Claude stays untouched.
Python 3.9 compatible (macOS Command Line Tools).
"""

import argparse
import copy
import datetime
import filecmp
import hashlib
import json
import os
import re
import shutil
import subprocess
import sys
from typing import Any, Dict, List, Optional, Tuple

HOME = os.path.expanduser("~")
HUB = os.path.abspath(os.environ.get("KLAUDS_HUB") or os.path.join(HOME, ".claude"))
CONTAINERS = ("skills", "agents", "commands", "output-styles")
SKIP_NAMES = {"synced", ".trash", ".DS_Store"}  # synced = per-account claude.ai skills
IMPORT_LINE = "@" + (HUB.replace(HOME, "~", 1) if HUB.startswith(HOME + "/") else HUB) + "/CLAUDE.md"
IMPORT_MARK = "<!-- klauds: shared global instructions -->"
DEFAULT_STATE = os.environ.get("KLAUDS_HUB_STATE") or os.path.join(HOME, ".claude.json")
# Files that embed the config dir as an absolute path.
# Session transcripts (resume) and edit checkpoints (rewind), keyed by project path / session id.
HISTORY_DIRS = ("projects", "file-history")
PATH_FILES = ("settings.json", "plugins/installed_plugins.json", "plugins/known_marketplaces.json", ".claude.json")

Account = Tuple[str, str]  # (name, absolute dir) ; dir == HUB for "default"


class Ctx:
    def __init__(self, ca_home: str, dry: bool) -> None:
        self.ca_home = ca_home
        self.dry = dry
        self.stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")
        self.changes = 0

    def act(self, msg: str) -> bool:
        print(("  would " if self.dry else "  ") + msg)
        self.changes += 1
        return not self.dry

    def backup(self, account: str, path: str, rel: str) -> None:
        dst = os.path.join(self.ca_home, "backups", self.stamp, account, rel)
        os.makedirs(os.path.dirname(dst), exist_ok=True)
        if os.path.islink(path) or os.path.isfile(path):
            shutil.copy2(path, dst, follow_symlinks=False)
        elif os.path.isdir(path):
            shutil.copytree(path, dst, symlinks=True)


# ---------------------------------------------------------------- config / state

def expand(p: str) -> str:
    return os.path.join(HOME, p[2:]) if p.startswith("~/") else (HOME if p == "~" else p)


def read_accounts(ca_home: str) -> List[Account]:
    out = []
    with open(os.path.join(ca_home, "accounts")) as fh:
        for line in fh:
            parts = line.split()
            if not parts or parts[0].startswith("#") or len(parts) < 2:
                continue
            out.append((parts[0], HUB if parts[1] == "default" else os.path.abspath(expand(parts[1]))))
    return out


def load_json(path: str, default: Any) -> Any:
    try:
        with open(path) as fh:
            return json.load(fh)
    except FileNotFoundError:
        return copy.deepcopy(default)


def write_json(path: str, data: Any) -> None:
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".klauds.tmp"
    with open(tmp, "w") as fh:
        json.dump(data, fh, indent=2, ensure_ascii=False)
        fh.write("\n")
    os.replace(tmp, path)


def state_path(ctx: Ctx, account: str) -> str:
    return os.path.join(ctx.ca_home, "state", account + ".json")


# ---------------------------------------------------------------- deep merge

def merge_into(target: Dict[str, Any], src: Dict[str, Any]) -> None:
    """dicts recurse, lists union (order kept), scalars overwrite."""
    for k, v in src.items():
        cur = target.get(k)
        if isinstance(v, dict) and isinstance(cur, dict):
            merge_into(cur, v)
        elif isinstance(v, list) and isinstance(cur, list):
            cur.extend(copy.deepcopy(x) for x in v if x not in cur)
        else:
            target[k] = copy.deepcopy(v)


def subtract(prev: Dict[str, Any], desired: Dict[str, Any]) -> Dict[str, Any]:
    """Parts of prev no longer present in desired."""
    out: Dict[str, Any] = {}
    for k, pv in prev.items():
        if k not in desired:
            out[k] = pv
            continue
        dv = desired[k]
        if isinstance(pv, dict) and isinstance(dv, dict):
            sub = subtract(pv, dv)
            if sub:
                out[k] = sub
        elif isinstance(pv, list) and isinstance(dv, list):
            sub = [x for x in pv if x not in dv]
            if sub:
                out[k] = sub
    return out


def remove_from(target: Dict[str, Any], stale: Dict[str, Any]) -> None:
    for k, sv in stale.items():
        if k not in target:
            continue
        cur = target[k]
        if isinstance(sv, dict) and isinstance(cur, dict):
            remove_from(cur, sv)
            if not cur:
                del target[k]
        elif isinstance(sv, list) and isinstance(cur, list):
            target[k] = [x for x in cur if x not in sv]
            if not target[k]:
                del target[k]
        elif cur == sv:
            del target[k]


def common(values: List[Any]) -> Optional[Any]:
    """Settings every account agrees on (lists: intersection)."""
    first = values[0]
    if all(isinstance(v, dict) for v in values):
        out = {}
        for k in first:
            if all(k in v for v in values):
                c = common([v[k] for v in values])
                if c is not None:
                    out[k] = c
        return out or None
    if all(isinstance(v, list) for v in values):
        out_l = [x for x in first if all(x in v for v in values[1:])]
        return out_l or None
    return first if all(v == first for v in values) else None


# ---------------------------------------------------------------- sync steps

def desired_link(hub_entry: str) -> str:
    if os.path.islink(hub_entry):
        return os.path.realpath(hub_entry)
    return hub_entry


def sync_links(ctx: Ctx, name: str, acct_dir: str, state: Dict[str, Any]) -> None:
    managed = set(state.get("links", []))
    now = set()
    for cont in CONTAINERS:
        hub_c = os.path.join(HUB, cont)
        acc_c = os.path.join(acct_dir, cont)
        if not os.path.isdir(hub_c):
            continue
        if os.path.islink(acc_c):
            if os.path.realpath(acc_c) == os.path.realpath(hub_c):
                continue  # whole container already points at the hub
            print(f"  skip {cont}/: is a symlink to {os.readlink(acc_c)}")
            continue
        for entry in sorted(os.listdir(hub_c)):
            if entry in SKIP_NAMES or entry.startswith("."):
                continue
            rel = f"{cont}/{entry}"
            want = desired_link(os.path.join(hub_c, entry))
            dst = os.path.join(acc_c, entry)
            if os.path.islink(dst):
                if os.path.realpath(dst) == os.path.realpath(want):
                    now.add(rel)
                    continue
                if rel in managed or not os.path.exists(dst):
                    if ctx.act(f"relink {rel} -> {want}"):
                        os.unlink(dst)
                        os.symlink(want, dst)
                    now.add(rel)
                else:
                    print(f"  keep {rel}: account-specific link -> {os.readlink(dst)}")
                continue
            if os.path.exists(dst):
                print(f"  keep {rel}: account-specific copy (delete it to share the hub's)")
                continue
            if ctx.act(f"link {rel} -> {want}"):
                os.makedirs(acc_c, exist_ok=True)
                os.symlink(want, dst)
            now.add(rel)
    for rel in sorted(managed - now):
        dst = os.path.join(acct_dir, rel)
        if os.path.islink(dst) and ctx.act(f"unlink {rel} (gone from hub)"):
            os.unlink(dst)
    state["links"] = sorted(now)


def hub_provides(acct_dir: str, line: str) -> bool:
    """A relative @import the hub CLAUDE.md also makes, of a file identical to the hub's."""
    target = line[1:].strip()
    if not line.startswith("@") or target.startswith(("/", "~")):
        return False
    hub_md = os.path.join(HUB, "CLAUDE.md")
    if not os.path.isfile(hub_md) or line not in [l.strip() for l in open(hub_md).read().splitlines()]:
        return False
    mine, theirs = os.path.join(acct_dir, target), os.path.join(HUB, target)
    return os.path.isfile(theirs) and (not os.path.exists(mine) or filecmp.cmp(mine, theirs, shallow=False))


def sync_claude_md(ctx: Ctx, name: str, acct_dir: str) -> None:
    path = os.path.join(acct_dir, "CLAUDE.md")
    text = open(path).read() if os.path.exists(path) else ""
    lines = text.splitlines()
    dupes = [l.strip() for l in lines if hub_provides(acct_dir, l.strip())]
    has_import = any(l.strip() == IMPORT_LINE for l in lines)
    if has_import and not dupes:
        return
    if not has_import:
        ctx.act(f"add '{IMPORT_LINE}' to CLAUDE.md")
    for d in dupes:
        ctx.act(f"drop '{d}' from CLAUDE.md (the hub CLAUDE.md imports it)")
    if ctx.dry:
        return
    if os.path.exists(path):
        ctx.backup(name, path, "CLAUDE.md")
    body = "\n".join(l for l in lines if l.strip() not in dupes).strip("\n")
    head = "" if has_import else f"{IMPORT_MARK}\n{IMPORT_LINE}\n"
    with open(path, "w") as fh:
        fh.write(head + ("\n" + body + "\n" if body else ""))


def sync_history(ctx: Ctx, name: str, acct_dir: str) -> None:
    for d in HISTORY_DIRS:
        dst = os.path.join(acct_dir, d)
        if os.path.lexists(dst):
            continue  # existing history: opt in with share-history
        hub_d = os.path.join(HUB, d)
        if ctx.act(f"link {d}/ -> {tilde(hub_d)} (history kept in the hub)"):
            os.makedirs(hub_d, exist_ok=True)
            os.symlink(hub_d, dst)


def sync_ide(ctx: Ctx, name: str, acct_dir: str) -> None:
    """VS Code announces each window in <its config dir>/ide/*.lock, i.e. the hub's.
    Pointing every account's ide/ there lets a routed CLI find the editor (/ide)."""
    hub_ide = os.path.join(HUB, "ide")
    dst = os.path.join(acct_dir, "ide")
    if os.path.islink(dst) and os.path.realpath(dst) == os.path.realpath(hub_ide):
        return
    if os.path.islink(dst):
        print(f"  keep ide/: links to {os.readlink(dst)}")
        return
    if not ctx.act(f"link ide/ -> {hub_ide}"):
        return
    os.makedirs(hub_ide, mode=0o700, exist_ok=True)
    if os.path.isdir(dst):
        for entry in os.listdir(dst):
            if not os.path.exists(os.path.join(hub_ide, entry)):
                shutil.move(os.path.join(dst, entry), os.path.join(hub_ide, entry))
        if os.listdir(dst):
            ctx.backup(name, dst, "ide")
            shutil.rmtree(dst)
        else:
            os.rmdir(dst)
    os.symlink(hub_ide, dst)


def sync_settings(ctx: Ctx, name: str, acct_dir: str, state: Dict[str, Any]) -> None:
    shared = load_json(os.path.join(ctx.ca_home, "settings.shared.json"), None)
    if shared is None:
        print("  skip settings: no settings.shared.json (run: klauds init-shared)")
        return
    desired: Dict[str, Any] = copy.deepcopy(shared)
    merge_into(desired, load_json(os.path.join(ctx.ca_home, f"settings.{name}.json"), {}))

    path = os.path.join(acct_dir, "settings.json")
    current = load_json(path, {})
    result = copy.deepcopy(current)
    remove_from(result, subtract(state.get("settings", {}), desired))
    merge_into(result, desired)

    if result != current:
        keys = sorted(k for k in set(result) | set(current) if result.get(k) != current.get(k))
        if ctx.act(f"update settings.json: {', '.join(keys)}"):
            if os.path.exists(path):
                ctx.backup(name, path, "settings.json")
            write_json(path, result)
    state["settings"] = desired


def normalize_mcp(cfg: Dict[str, Any]) -> Dict[str, Any]:
    out = {k: v for k, v in cfg.items() if v not in ({}, [], None, "")}
    if "command" in out:
        out.setdefault("type", "stdio")
    return out


def state_file_for(acct_dir: str) -> str:
    return DEFAULT_STATE if acct_dir == HUB else os.path.join(acct_dir, ".claude.json")


def run_claude(acct_dir: str, args: List[str]) -> None:
    binary = os.environ.get("CA_CLAUDE_BIN")
    if not binary:
        sys.exit("CA_CLAUDE_BIN not set (run through klauds)")
    env = dict(os.environ)
    for var in ("CLAUDE_CONFIG_DIR", "CLAUDE_CODE_USER_EMAIL", "CLAUDE_CODE_ACCOUNT_UUID",
                "CLAUDE_CODE_ORGANIZATION_UUID"):
        env.pop(var, None)  # a host's identity would be written into this account's .claude.json
    if acct_dir != HUB:
        env["CLAUDE_CONFIG_DIR"] = acct_dir
    res = subprocess.run([binary] + args, env=env, capture_output=True, text=True, cwd=HOME)
    if res.returncode != 0:
        print(f"  error: claude {' '.join(args[:4])}: {(res.stderr or res.stdout).strip()[:300]}")


def sync_mcp(ctx: Ctx, name: str, acct_dir: str, state: Dict[str, Any]) -> None:
    """User-scope MCP servers live in .claude.json, which Claude rewrites constantly:
    go through `claude mcp` instead of editing the file."""
    shared = load_json(os.path.join(ctx.ca_home, "mcp.shared.json"), None)
    if shared is None:
        return
    desired = shared.get("mcpServers", {})
    current = (load_json(state_file_for(acct_dir), {}) or {}).get("mcpServers") or {}
    for srv, cfg in desired.items():
        have = current.get(srv)
        if have is not None and normalize_mcp(have) == normalize_mcp(cfg):
            continue
        verb = "add" if have is None else "replace"
        if ctx.act(f"{verb} MCP server {srv} (user scope)"):
            if have is not None:
                run_claude(acct_dir, ["mcp", "remove", "--scope", "user", srv])
            run_claude(acct_dir, ["mcp", "add-json", "--scope", "user", srv, json.dumps(cfg)])
    for srv in sorted(set(state.get("mcp", [])) - set(desired)):
        if srv in current and ctx.act(f"remove MCP server {srv} (gone from mcp.shared.json)"):
            run_claude(acct_dir, ["mcp", "remove", "--scope", "user", srv])
    state["mcp"] = sorted(desired)


def cmd_sync(ctx: Ctx, accounts: List[Account], only: Optional[str]) -> None:
    for name, acct_dir in accounts:
        if only and name != only:
            continue
        print(f"[{name}] {acct_dir.replace(HOME, '~')}")
        if not ctx.dry:
            os.makedirs(acct_dir, exist_ok=True)
        state = load_json(state_path(ctx, name), {})
        if acct_dir != HUB:
            sync_links(ctx, name, acct_dir, state)
            sync_claude_md(ctx, name, acct_dir)
            sync_ide(ctx, name, acct_dir)
            sync_history(ctx, name, acct_dir)
        sync_settings(ctx, name, acct_dir, state)
        sync_mcp(ctx, name, acct_dir, state)
        if not ctx.dry:
            write_json(state_path(ctx, name), state)
    if not only and HUB not in [d for _, d in accounts]:
        print(f"[hub] {HUB.replace(HOME, '~')} (Claude Desktop, VS Code panel)")
        state = load_json(state_path(ctx, "_hub"), {})
        sync_settings(ctx, "_hub", HUB, state)
        sync_mcp(ctx, "_hub", HUB, state)
        if not ctx.dry:
            write_json(state_path(ctx, "_hub"), state)
    print("dry run: nothing written" if ctx.dry else f"done ({ctx.changes} changes)")


def cmd_init_shared(ctx: Ctx, accounts: List[Account], force: bool) -> None:
    """Seeds the shared files with what every existing account already agrees on."""
    dirs = [d for _, d in accounts if os.path.isdir(d)]
    if HUB not in dirs and os.path.isdir(HUB):
        dirs.append(HUB)

    out = os.path.join(ctx.ca_home, "settings.shared.json")
    present = [s for s in (load_json(os.path.join(d, "settings.json"), None) for d in dirs) if s is not None]
    if os.path.exists(out) and not force:
        print(f"keep {out} (--force regenerates)")
    elif present:
        shared = common(present) or {}
        print(f"settings identical in {len(present)} accounts: {sorted(shared)}")
        if ctx.act(f"write {out}"):
            write_json(out, shared)

    out = os.path.join(ctx.ca_home, "mcp.shared.json")
    servers = [(load_json(state_file_for(d), {}) or {}).get("mcpServers") or {} for d in dirs]
    if os.path.exists(out) and not force:
        print(f"keep {out} (--force regenerates)")
    elif servers:
        same = {k: v for k, v in servers[0].items()
                if all(k in o and normalize_mcp(o[k]) == normalize_mcp(v) for o in servers[1:])}
        print(f"MCP servers identical in {len(servers)} accounts: {sorted(same)}")
        if ctx.act(f"write {out}"):
            write_json(out, {"mcpServers": {k: normalize_mcp(v) for k, v in same.items()}})


# ---------------------------------------------------------------- shared history

def running_for(acct_dir: str) -> List[str]:
    try:
        ps = subprocess.run(["ps", "-Eww", "-axo", "pid=,command="], capture_output=True, text=True).stdout
    except OSError:
        return []
    needle = f"CLAUDE_CONFIG_DIR={acct_dir}"
    return [l.split()[0] for l in ps.splitlines() if needle in l and "claude" in l and "claude_sync" not in l]


def merge_tree(ctx: Ctx, src: str, dst: str, move: bool) -> Tuple[int, int, List[str]]:
    """Moves/copies every file of src into dst. Existing files are never overwritten:
    identical ones are counted, different ones reported as conflicts and left in src."""
    done = same = 0
    conflicts: List[str] = []
    if not os.path.isdir(src):
        return done, same, conflicts
    for root, _dirs, files in os.walk(src):
        for f in files:
            s = os.path.join(root, f)
            if os.path.islink(s):
                continue
            rel = os.path.relpath(s, src)
            d = os.path.join(dst, rel)
            if not os.path.exists(d):
                done += 1
                if not ctx.dry:
                    os.makedirs(os.path.dirname(d), exist_ok=True)
                    (shutil.move if move else shutil.copy2)(s, d)
            elif filecmp.cmp(s, d, shallow=False):
                same += 1
            else:
                conflicts.append(rel)
    return done, same, conflicts


def report(label: str, verb: str, dst: str, done: int, same: int, conflicts: List[str]) -> None:
    print(f"  {label}: {verb} {done} files into {tilde(dst)}, {same} identical, {len(conflicts)} conflicts")
    for c in conflicts[:20]:
        print(f"    conflict {c}: hub copy kept")
    if len(conflicts) > 20:
        print(f"    … {len(conflicts) - 20} more")


def cmd_share_history(ctx: Ctx, accounts: List[Account], name: str) -> None:
    acct = dict(accounts).get(name)
    if acct is None:
        sys.exit(f"unknown account '{name}'")
    if acct == HUB:
        sys.exit(f"'{name}' is the hub; its history is the shared store")
    pids = running_for(acct)
    if pids:
        msg = f"close Claude sessions of '{name}' first (pids: {' '.join(pids)})"
        if not ctx.dry:
            sys.exit(msg)
        print("  note: " + msg)
    print(f"[{name}]")
    for d in HISTORY_DIRS:
        hub_d = os.path.join(HUB, d)
        src = os.path.join(acct, d)
        if os.path.islink(src) and os.path.realpath(src) == os.path.realpath(hub_d):
            print(f"  {d}/ already shared")
            continue
        if not os.path.islink(src):
            report(d, "move", hub_d, *merge_tree(ctx, src, hub_d, move=True))
        if ctx.act(f"replace {tilde(src)} with a symlink to {tilde(hub_d)}"):
            if os.path.lexists(src):
                keep = os.path.join(ctx.ca_home, "backups", ctx.stamp, name, d)
                os.makedirs(os.path.dirname(keep), exist_ok=True)
                shutil.move(src, keep)
                print(f"  leftovers backed up to {tilde(keep)}")
            os.makedirs(hub_d, exist_ok=True)
            os.symlink(hub_d, src)


def cmd_import_history(ctx: Ctx, source: str) -> None:
    """Copies the history of an old config dir (not an account anymore) into the hub."""
    src_root = os.path.abspath(expand(source))
    if os.path.realpath(src_root) == os.path.realpath(HUB):
        sys.exit("that is the hub itself")
    if not os.path.isdir(src_root):
        sys.exit(f"not a directory: {tilde(src_root)}")
    pids = running_for(src_root)
    if pids:
        print(f"  note: Claude sessions still use {tilde(src_root)} (pids: {' '.join(pids)}); their newest lines may be missed")
    print(f"[import] {tilde(src_root)} (copy; the source is left untouched)")
    for d in HISTORY_DIRS:
        src = os.path.join(src_root, d)
        if os.path.islink(src):
            print(f"  {d}/ is a symlink to {os.readlink(src)}; skipped")
            continue
        report(d, "copy" if not ctx.dry else "would copy", os.path.join(HUB, d),
               *merge_tree(ctx, src, os.path.join(HUB, d), move=False))
    if ctx.dry:
        print("dry run: nothing written")


# ---------------------------------------------------------------- move

def keychain_service(config_dir: str) -> str:
    return "Claude Code-credentials-" + hashlib.sha256(config_dir.encode()).hexdigest()[:8]


def tilde(p: str) -> str:
    return "~" + p[len(HOME):] if p.startswith(HOME + "/") else p


def rewrite_paths(path: str, old: str, new: str) -> bool:
    if not os.path.isfile(path):
        return False
    text = open(path).read()
    out = re.sub(re.escape(old) + r'(?=[/"\\]|$)', lambda _m: new, text)
    if out == text:
        return False
    with open(path, "w") as fh:
        fh.write(out)
    return True


def set_account_dir(ctx: Ctx, name: str, new_dir: str) -> None:
    path = os.path.join(ctx.ca_home, "accounts")
    lines = open(path).read().splitlines(True)
    with open(path, "w") as fh:
        for line in lines:
            parts = line.split()
            if parts and parts[0] == name:
                line = f"{name:<13} {tilde(new_dir)}\n"
            fh.write(line)


def cmd_move(ctx: Ctx, accounts: List[Account], name: str, target: str) -> None:
    old = dict(accounts)[name]
    new = os.path.abspath(expand(target))
    if new == old:
        sys.exit(f"'{name}' already lives in {tilde(new)}")
    if new == HUB or new.startswith(HUB + "/"):
        sys.exit("the target can't be inside the hub")
    if os.path.exists(new) and os.listdir(new):
        sys.exit(f"{tilde(new)} exists and is not empty")

    print(f"[{name}] {tilde(old)} -> {tilde(new)}")
    if old == HUB:
        detach_from_hub(ctx, name, new)
    else:
        pids = running_for(old)
        if pids:
            msg = f"close Claude sessions of '{name}' first (pids: {' '.join(pids)})"
            if not ctx.dry:
                sys.exit(msg)
            print("  note: " + msg)
        if ctx.act(f"move {tilde(old)} to {tilde(new)}"):
            os.makedirs(os.path.dirname(new), exist_ok=True)
            if os.path.isdir(new):
                os.rmdir(new)
            shutil.move(old, new)
        for rel in PATH_FILES:
            f = os.path.join(new if not ctx.dry else old, rel)
            if ctx.dry:
                if os.path.isfile(f) and old in open(f).read():
                    ctx.act(f"rewrite paths in {rel}")
            elif rewrite_paths(f, old, new):
                print(f"  rewrote paths in {rel}")
    if ctx.act(f"point '{name}' at {tilde(new)} in accounts"):
        set_account_dir(ctx, name, new)

    print(f"""
next:
  klauds login {name}     # new dir = new Keychain item ({keychain_service(new)})
  klauds sync {name}""")
    if old != HUB:
        print(f"""  old login, now unused: security delete-generic-password -s '{keychain_service(old)}'
  update anything that still names {tilde(old)} (shell aliases, scripts)""")
    else:
        print("  ~/.claude keeps its own login for Claude Desktop and the VS Code panel")


def detach_from_hub(ctx: Ctx, name: str, new: str) -> None:
    """Copy the account-specific parts of ~/.claude into a dir of its own.
    Shared content stays in the hub (sync links it back); history keeps living there."""
    copies = [
        (DEFAULT_STATE, ".claude.json"),
        (os.path.join(HUB, "settings.json"), "settings.json"),
        (os.path.join(HUB, "history.jsonl"), "history.jsonl"),
        (os.path.join(HUB, "plugins"), "plugins"),
        (os.path.join(HUB, "skills", "synced"), "skills/synced"),
    ]
    for src, rel in copies:
        if not os.path.lexists(src):
            continue
        if ctx.act(f"copy {tilde(src)} -> {rel}"):
            dst = os.path.join(new, rel)
            os.makedirs(os.path.dirname(dst), exist_ok=True)
            if os.path.isdir(src) and not os.path.islink(src):
                shutil.copytree(src, dst, symlinks=True)
            else:
                shutil.copy2(src, dst, follow_symlinks=False)
    plugins_old = os.path.join(HUB, "plugins")
    for rel in ("plugins/installed_plugins.json", "plugins/known_marketplaces.json"):
        if os.path.isfile(os.path.join(HUB, rel)) and ctx.act(f"rewrite plugin paths in {rel}"):
            rewrite_paths(os.path.join(new, rel), plugins_old, os.path.join(new, "plugins"))
    if ctx.act(f"link projects/ -> {tilde(os.path.join(HUB, 'projects'))} (history stays in the hub)"):
        os.makedirs(new, exist_ok=True)
        os.symlink(os.path.join(HUB, "projects"), os.path.join(new, "projects"))


def cmd_remove(ctx: Ctx, accounts: List[Account], name: str, route_to: Optional[str], keep_dir: bool) -> None:
    """Unregister an account: its routes, its login, its dir (into backups/) and its klauds state.
    History it still keeps on its own is moved into the hub first, so no transcript is lost."""
    by_name = dict(accounts)
    acct = by_name[name]
    if len(accounts) == 1:
        sys.exit(f"'{name}' is the only account")
    if route_to is not None and (route_to == name or route_to not in by_name):
        sys.exit(f"--route-to must name another account ({', '.join(n for n, _ in accounts if n != name)})")
    routes_path = os.path.join(ctx.ca_home, "routes")
    routes = open(routes_path).read().splitlines(True) if os.path.isfile(routes_path) else []
    hits = [l.split() for l in routes if len(l.split()) >= 2 and not l.startswith("#") and l.split()[1] == name]
    if any(p[0] == "*" for p in hits) and route_to is None:
        sys.exit(f"'{name}' is the account for every other folder (*): pass --route-to <account> or run klauds default <account> first")
    hub = acct == HUB
    if not hub:
        pids = running_for(acct)
        if pids:
            msg = f"close Claude sessions of '{name}' first (pids: {' '.join(pids)})"
            if not ctx.dry:
                sys.exit(msg)
            print("  note: " + msg)

    print(f"[{name}] {tilde(acct)}")
    for prefix, *_ in hits:
        verb = f"route {prefix} to '{route_to}'" if route_to else f"drop route {prefix}"
        ctx.act(verb + (" (falls back to *)" if not route_to else ""))
    if hits and not ctx.dry:
        ctx.backup(name, routes_path, "routes")
        with open(routes_path, "w") as fh:
            for line in routes:
                parts = line.split()
                if len(parts) >= 2 and not line.startswith("#") and parts[1] == name:
                    if not route_to:
                        continue
                    line = f"{parts[0]:<24} {route_to}\n"
                fh.write(line)

    if hub:
        print("  ~/.claude stays as it is: it is the hub, and Claude Desktop and the VS Code panel use its login")
    else:
        for d in HISTORY_DIRS:
            src = os.path.join(acct, d)
            if os.path.isdir(src) and not os.path.islink(src):
                report(d, "would move" if ctx.dry else "moved", os.path.join(HUB, d),
                       *merge_tree(ctx, src, os.path.join(HUB, d), move=True))
        signed_in = bool(load_json(state_file_for(acct), {}).get("oauthAccount"))
        if signed_in and ctx.act("sign out (claude auth logout)"):
            run_claude(acct, ["auth", "logout"])
        if not keep_dir and os.path.isdir(acct):
            keep = os.path.join(ctx.ca_home, "backups", ctx.stamp, name, "dir")
            if ctx.act(f"move {tilde(acct)} to {tilde(keep)}"):
                os.makedirs(os.path.dirname(keep), exist_ok=True)
                shutil.move(acct, keep)

    leftovers = [os.path.join(ctx.ca_home, "state", name + ".json"),
                 os.path.join(ctx.ca_home, "state", "usage", name),
                 os.path.join(ctx.ca_home, f"settings.{name}.json")]
    for path in leftovers:
        if os.path.lexists(path) and ctx.act(f"move {tilde(path)} to backups"):
            dst = os.path.join(ctx.ca_home, "backups", ctx.stamp, name, os.path.relpath(path, ctx.ca_home))
            os.makedirs(os.path.dirname(dst), exist_ok=True)
            shutil.move(path, dst)

    if ctx.act(f"remove '{name}' from accounts"):
        path = os.path.join(ctx.ca_home, "accounts")
        ctx.backup(name, path, "accounts")
        lines = open(path).read().splitlines(True)
        with open(path, "w") as fh:
            fh.writelines(l for l in lines if not (l.split() and l.split()[0] == name))

    if ctx.dry:
        return
    print(f"\nbackups: {tilde(os.path.join(ctx.ca_home, 'backups', ctx.stamp, name))}")
    if not hub:
        print(f"if the login is still in the Keychain: security delete-generic-password -s '{keychain_service(acct)}'")
    print(f"folders pinned to '{name}' with .klauds-account no longer route: re-pin them (klauds pin)")


# ---------------------------------------------------------------- main

def main() -> None:
    ap = argparse.ArgumentParser(prog="klauds")
    ap.add_argument("command", choices=["sync", "init-shared", "share-history", "move", "import-history", "remove"])
    ap.add_argument("account", nargs="?")
    ap.add_argument("target", nargs="?")
    ap.add_argument("--dry-run", action="store_true")
    ap.add_argument("--force", action="store_true")
    ap.add_argument("--route-to")
    ap.add_argument("--keep-dir", action="store_true")
    args = ap.parse_intermixed_args()

    ca_home = os.environ.get("CA_HOME") or os.path.join(
        os.environ.get("XDG_CONFIG_HOME", os.path.join(HOME, ".config")), "klauds")
    ctx = Ctx(ca_home, args.dry_run)
    accounts = read_accounts(ca_home)
    if args.command == "import-history":
        if not args.account:
            sys.exit("usage: klauds import-history <old config dir> [--dry-run]")
        cmd_import_history(ctx, args.account)
        return
    if args.account and args.account not in dict(accounts):
        sys.exit(f"unknown account '{args.account}'")

    if args.command == "sync":
        cmd_sync(ctx, accounts, args.account)
    elif args.command == "init-shared":
        cmd_init_shared(ctx, accounts, args.force)
    elif args.command == "move":
        if not (args.account and args.target):
            sys.exit("usage: klauds move <account> <new dir> [--dry-run]")
        cmd_move(ctx, accounts, args.account, args.target)
    elif args.command == "remove":
        if not args.account:
            sys.exit("usage: klauds remove <account> [--route-to <account>] [--keep-dir] [--dry-run]")
        cmd_remove(ctx, accounts, args.account, args.route_to, args.keep_dir)
    else:
        if not args.account:
            sys.exit("usage: klauds share-history <account>")
        cmd_share_history(ctx, accounts, args.account)


if __name__ == "__main__":
    main()
