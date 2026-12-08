"""Host integrations registry. To add a host: write a module exposing
`integrations(env) -> List[Integration]` and list it in MODULES."""

from typing import List

from . import terminal, vscode
from .base import Env, Integration

MODULES = (terminal, vscode)


def all_integrations(env: Env) -> List[Integration]:
    out: List[Integration] = []
    for mod in MODULES:
        out.extend(mod.integrations(env))
    return out
