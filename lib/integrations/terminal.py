"""Terminal: a `claude` shell function in the shell's rc file that calls klauds-route.

klauds owns only the block between its markers; a definition written by hand is reported,
never edited.
"""

import os
import re
import shutil
from typing import List, Optional, Tuple

from .base import AVAILABLE, CONFIGURED, DRIFT, NOT_INSTALLED, Check, Ctx, Env, Integration

BEGIN = "# >>> klauds >>>"
END = "# <<< klauds <<<"
DEFINES = re.compile(r"^\s*(?:function\s+claude\b|claude\s*\(\s*\)|alias\s+claude=)")


class ShellRc(Integration):
    def __init__(self, env: Env, name: str, title: str, rc: str, reload: str) -> None:
        super().__init__(env)
        self.name, self.title, self.rc = name, title, rc
        self.notes = (f"Open a new terminal or run `{reload}`.",)

    def _in_use(self) -> bool:
        login_shell = os.path.basename(os.environ.get("SHELL", ""))
        return os.path.isfile(self.rc) or (login_shell == self.name and shutil.which(self.name) is not None)

    def _lines(self) -> List[str]:
        try:
            with open(self.rc) as fh:
                return fh.read().splitlines()
        except FileNotFoundError:
            return []

    def _last_definition(self, lines: List[str]) -> Optional[Tuple[int, bool]]:
        """(1-based line, routes through klauds-route) of the definition the shell ends up with."""
        found = None
        for i, line in enumerate(lines):
            if DEFINES.match(line):
                body = " ".join(lines[i:i + 3])
                found = (i + 1, "klauds-route" in body)
        return found

    def _block(self, lines: List[str]) -> Optional[Tuple[int, int]]:
        if BEGIN in lines and END in lines[lines.index(BEGIN):]:
            b = lines.index(BEGIN)
            return b, lines.index(END, b)
        return None

    def check(self) -> Check:
        rc = self.env.tilde(self.rc)
        if not self._in_use():
            return Check(NOT_INSTALLED)
        found = self._last_definition(self._lines())
        if found is None:
            return Check(AVAILABLE, rc)
        line, routed = found
        if routed:
            return Check(CONFIGURED, f"{rc}:{line}")
        return Check(DRIFT, f"{rc}:{line}", "claude is defined there without klauds-route")

    def apply(self, ctx: Ctx) -> None:
        state = self.check()
        if state.status == CONFIGURED:
            print(f"  already configured ({state.where})")
            return
        if state.status == DRIFT:
            print(f"  note: the definition at {state.where} will be shadowed by the klauds block")
        cmd = "klauds-route" if self.env.router_on_path else self.env.router
        block = [BEGIN, "# Claude account picked by folder (see `klauds which`)", f'claude() {{ {cmd} "$@"; }}', END]
        lines = self._lines()
        if lines and lines[-1].strip():
            block.insert(0, "")
        if ctx.act(f"append the klauds block to {self.env.tilde(self.rc)}"):
            ctx.write_text(self.name, self.rc, "\n".join(lines + block) + "\n")

    def remove(self, ctx: Ctx) -> None:
        lines = self._lines()
        span = self._block(lines)
        if span is None:
            state = self.check()
            if state.status in (CONFIGURED, DRIFT):
                print(f"  claude is defined by hand at {state.where}; edit it there")
            else:
                print("  nothing to remove")
            return
        b, e = span
        if b > 0 and not lines[b - 1].strip():
            b -= 1
        if ctx.act(f"remove the klauds block from {self.env.tilde(self.rc)}"):
            ctx.write_text(self.name, self.rc, "\n".join(lines[:b] + lines[e + 1:]) + "\n")


def integrations(env: Env) -> List[Integration]:
    zdot = os.environ.get("ZDOTDIR") or env.home
    return [
        ShellRc(env, "zsh", "zsh", os.path.join(zdot, ".zshrc"), "source ~/.zshrc"),
        ShellRc(env, "bash", "bash", os.path.join(env.home, ".bashrc"), "source ~/.bashrc"),
    ]
