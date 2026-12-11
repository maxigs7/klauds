"""Print code context around marker strings inside a Claude Code binary or extension.js (read-only).

usage: python3 -I extract.py <file> <pattern> [--before N] [--after N] [--max K]
"""
import argparse
import mmap

ap = argparse.ArgumentParser()
ap.add_argument("file")
ap.add_argument("pattern")
ap.add_argument("--before", type=int, default=600)
ap.add_argument("--after", type=int, default=600)
ap.add_argument("--max", type=int, default=3)
a = ap.parse_args()

with open(a.file, "rb") as fh:
    m = mmap.mmap(fh.fileno(), 0, access=mmap.ACCESS_READ)
    pat = a.pattern.encode()
    i, n = m.find(pat), 0
    while i != -1 and n < a.max:
        print(f"== {a.pattern} @ {i}")
        print(m[max(0, i - a.before):i + len(pat) + a.after].decode("utf-8", "replace"))
        print()
        n += 1
        i = m.find(pat, i + 1)
