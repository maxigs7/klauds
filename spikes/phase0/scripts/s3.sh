#!/usr/bin/env bash
# S3 (bash / Git Bash): exit codes, crash, stdin piping, PATH shim and recursion guard through the router.
# usage: s3.sh <bin dir>   — prints RESULT lines, always exits 0.
set -u
bin="$1"; exe=""; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) exe=".exe" ;; esac
router="$bin/router$exe"; stub="$bin/claude-stub$exe"
shell_name="bash-$(uname -s | cut -d_ -f1)"
res() { printf 'RESULT {"spike":"S3","shell":"%s","probe":"%s","ok":%s,"detail":"%s"}\n' "$shell_name" "$1" "$2" "$3"; }

for code in 0 1 42; do
  STUB_EXIT=$code "$router" "$stub" 2>/dev/null; got=$?
  [ "$got" = "$code" ] && ok=true || ok=false
  res "exit-$code" "$ok" "got $got"
done

STUB_PANIC=1 "$router" "$stub" 2>/dev/null; got=$?
[ "$got" != 0 ] && ok=true || ok=false
res "crash-nonzero" "$ok" "got $got"

# shellcheck disable=SC2209
out="$(printf 'hello\n' | STUB_MODE=echo "$router" "$stub")"
[ "$out" = "hello" ] && ok=true || ok=false
res "stdin-pipe" "$ok" "got ${out//\"/}"

tmp="$(mktemp -d)"; mkdir -p "$tmp/shims" "$tmp/real"
cp "$router" "$tmp/shims/claude$exe"; cp "$stub" "$tmp/real/claude$exe"
line="$(PATH="$tmp/shims:$tmp/real:$PATH" claude --x 2>&1 >/dev/null | grep '^STUB ')"
case "$line" in *'"--x"'*) ok=true ;; *) ok=false ;; esac
case "${line//\\\\//}" in *'/real/claude'*) ;; *) ok=false ;; esac # JSON on Windows escapes \ as \\
# shellcheck disable=SC1003
res "path-shim-resolves-real" "$ok" "$(printf '%s' "$line" | tr -d '"\\' | cut -c1-200)"

PATH="$tmp/shims:/usr/bin:/bin" claude --x >/dev/null 2>&1; got=$?
[ "$got" = 127 ] && ok=true || ok=false
res "shim-without-real" "$ok" "got $got"

KLAUDS_REAL_BIN="$tmp/shims/claude$exe" "$tmp/shims/claude$exe" --x >/dev/null 2>&1; got=$?
[ "$got" = 126 ] && ok=true || ok=false
res "recursion-guard" "$ok" "got $got"
rm -rf "$tmp"
