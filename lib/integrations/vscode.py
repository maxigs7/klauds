"""VS Code and its forks: the Claude Code extension's `claudeCode.claudeProcessWrapper` setting.

The extension runs the wrapper with the bundled claude binary as $1 and cwd = workspace folder,
which is klauds-route's wrapper mode. The setting goes in the default profile's settings.json
and is applied to every profile through `workbench.settings.applyToAllProfiles`.
settings.json is JSONC: it is edited in place (jsonc.py) and the result is re-parsed and
compared with the intended settings before anything is written.
"""

import os
from typing import Any, Dict, List

from . import jsonc
from .base import AVAILABLE, CONFIGURED, DRIFT, ERROR, NOT_INSTALLED, Check, Ctx, Env, Integration

WRAPPER = "claudeCode.claudeProcessWrapper"
PROFILES = "workbench.settings.applyToAllProfiles"
EXTENSION_PREFIX = "anthropic.claude-code-"

# name, title, ~/Library/Application Support/<dir>, /Applications/<app>, ~/<ext dir>, verified
VARIANTS = (
    ("vscode", "VS Code", "Code", "Visual Studio Code.app", ".vscode", True),
    ("vscode-insiders", "VS Code Insiders", "Code - Insiders", "Visual Studio Code - Insiders.app", ".vscode-insiders", True),
    ("cursor", "Cursor", "Cursor", "Cursor.app", ".cursor", False),
    ("windsurf", "Windsurf", "Windsurf", "Windsurf.app", ".windsurf", False),
    ("vscodium", "VSCodium", "VSCodium", "VSCodium.app", ".vscode-oss", False),
)


class VSCodeFamily(Integration):
    def __init__(self, env: Env, name: str, title: str, support_dir: str, app: str, ext_dir: str, verified: bool) -> None:
        super().__init__(env)
        self.name, self.title = name, title
        self.support = os.path.join(env.home, "Library", "Application Support", support_dir)
        self.app = os.path.join("/Applications", app)
        self.ext_dir = os.path.join(env.home, ext_dir, "extensions")
        self.settings = os.path.join(self.support, "User", "settings.json")
        notes = [f"Reload every {title} window (Developer: Reload Window).",
                 "The panel's account display reads ~/.claude; run /status in a session to see the routed account."]
        if not verified:
            notes.append(f"Not verified on {title}: check `klauds which` against /status after reloading.")
        self.notes = tuple(notes)

    def _extension_installed(self) -> bool:
        try:
            return any(n.startswith(EXTENSION_PREFIX) for n in os.listdir(self.ext_dir))
        except OSError:
            return False

    def _read(self) -> str:
        try:
            with open(self.settings) as fh:
                return fh.read()
        except FileNotFoundError:
            return "{}\n"

    def _wanted(self, data: Dict[str, Any]) -> Dict[str, Any]:
        profiles = data.get(PROFILES) if isinstance(data.get(PROFILES), list) else []
        return {WRAPPER: self.env.router, PROFILES: profiles + ([WRAPPER] if WRAPPER not in profiles else [])}

    def check(self) -> Check:
        if not (os.path.isdir(self.support) or os.path.isdir(self.app)):
            return Check(NOT_INSTALLED)
        where = self.env.tilde(self.settings)
        try:
            data = jsonc.loads(self._read())
        except jsonc.JsoncError as e:
            return Check(ERROR, where, f"can't parse settings.json: {e}")
        no_ext = "" if self._extension_installed() else "Claude Code extension not installed"
        wrapper = data.get(WRAPPER)
        if not wrapper:
            return Check(AVAILABLE, where, no_ext)
        if not isinstance(wrapper, str) or not self.env.is_router(wrapper):
            return Check(DRIFT, where, f"{WRAPPER} is {wrapper!r}")
        profiles = data.get(PROFILES)
        if not (isinstance(profiles, list) and WRAPPER in profiles):
            return Check(DRIFT, where, f"{WRAPPER} is not in {PROFILES}: other profiles won't route")
        return Check(CONFIGURED, where, no_ext)

    def _write(self, ctx: Ctx, text: str, expected: Dict[str, Any], msg: str) -> None:
        try:
            after = jsonc.loads(text)
        except jsonc.JsoncError as e:
            raise SystemExit(f"klauds: edit of {self.settings} produced invalid JSONC ({e}); nothing written")
        if after != expected:
            raise SystemExit(f"klauds: edit of {self.settings} changed more than intended; nothing written")
        if ctx.act(msg):
            ctx.write_text(self.name, self.settings, text)

    def apply(self, ctx: Ctx) -> None:
        state = self.check()
        if state.status == NOT_INSTALLED:
            raise SystemExit(f"klauds: {self.title} is not installed")
        if state.status == ERROR:
            raise SystemExit(f"klauds: {state.detail}")
        if state.status == CONFIGURED:
            print(f"  already configured ({state.where})")
            return
        text = self._read()
        before = jsonc.loads(text)
        wanted = self._wanted(before)
        for key, value in wanted.items():
            if before.get(key) != value:
                text = jsonc.set_member(text, key, value)
        if before.get(WRAPPER) and not self.env.is_router(str(before.get(WRAPPER))):
            print(f"  note: replacing {WRAPPER} = {before[WRAPPER]!r}")
        self._write(ctx, text, {**before, **wanted},
                    f"set {WRAPPER} -> {self.env.tilde(self.env.router)} in {self.env.tilde(self.settings)}")

    def remove(self, ctx: Ctx) -> None:
        if not os.path.isfile(self.settings):
            print("  nothing to remove")
            return
        text = self._read()
        before = jsonc.loads(text)
        wrapper = before.get(WRAPPER)
        if wrapper and not (isinstance(wrapper, str) and self.env.is_router(wrapper)):
            print(f"  {WRAPPER} is {wrapper!r}, not klauds-route; leaving it")
            return
        expected = {k: v for k, v in before.items() if k != WRAPPER}
        if WRAPPER in before:
            text = jsonc.remove_member(text, WRAPPER)
        profiles = before.get(PROFILES)
        if isinstance(profiles, list) and WRAPPER in profiles:
            rest = [p for p in profiles if p != WRAPPER]
            if rest:
                text = jsonc.set_member(text, PROFILES, rest)
                expected[PROFILES] = rest
            else:
                text = jsonc.remove_member(text, PROFILES)
                expected.pop(PROFILES, None)
        if expected == before:
            print("  nothing to remove")
            return
        self._write(ctx, text, expected, f"remove {WRAPPER} from {self.env.tilde(self.settings)}")


def integrations(env: Env) -> List[Integration]:
    return [VSCodeFamily(env, *v) for v in VARIANTS]
