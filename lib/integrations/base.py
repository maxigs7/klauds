"""Contract every host integration implements.

A host is an app that launches `claude` (a shell, an editor, an SDK app). An integration wires
one host to klauds-route and can report whether that wiring is in place. One module may
register several integrations (e.g. one per VS Code fork).
Python 3.9 compatible.
"""

import datetime
import os
import shutil
from dataclasses import dataclass
from typing import Tuple

NOT_INSTALLED = "not installed"
AVAILABLE = "available"
CONFIGURED = "configured"
DRIFT = "drift"
ERROR = "error"


@dataclass(frozen=True)
class Env:
    home: str
    ca_home: str
    router: str  # path hosts should launch: the klauds-route on PATH, else the repo copy
    router_on_path: bool

    def tilde(self, path: str) -> str:
        return "~" + path[len(self.home):] if path == self.home or path.startswith(self.home + "/") else path

    def is_router(self, path: str) -> bool:
        return os.path.realpath(os.path.expanduser(path)) == os.path.realpath(self.router)


@dataclass(frozen=True)
class Check:
    status: str
    where: str = ""   # file (and line) the integration reads and writes
    detail: str = ""


class Ctx:
    def __init__(self, env: Env, dry: bool) -> None:
        self.env = env
        self.dry = dry
        self.stamp = datetime.datetime.now().strftime("%Y%m%d-%H%M%S")

    def act(self, msg: str) -> bool:
        print(("  would " if self.dry else "  ") + msg)
        return not self.dry

    def write_text(self, owner: str, path: str, text: str) -> None:
        """Backs the file up to $CA_HOME/backups/<stamp>/integrations/<owner>/, then writes it
        atomically. Symlinked files (dotfile repos) are written through, keeping the link."""
        real = os.path.realpath(path)
        if os.path.isfile(real):
            dst = os.path.join(self.env.ca_home, "backups", self.stamp, "integrations", owner, os.path.basename(real))
            os.makedirs(os.path.dirname(dst), exist_ok=True)
            shutil.copy2(real, dst)
        os.makedirs(os.path.dirname(real), exist_ok=True)
        tmp = real + ".klauds.tmp"
        with open(tmp, "w") as fh:
            fh.write(text)
        if os.path.exists(real):
            shutil.copymode(real, tmp)
        os.replace(tmp, real)


class Integration:
    name = ""
    title = ""
    notes: Tuple[str, ...] = ()  # printed after apply: reload steps, known limits

    def __init__(self, env: Env) -> None:
        self.env = env

    def check(self) -> Check:
        raise NotImplementedError

    def apply(self, ctx: Ctx) -> None:
        raise NotImplementedError

    def remove(self, ctx: Ctx) -> None:
        raise NotImplementedError
