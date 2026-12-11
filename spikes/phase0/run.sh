#!/usr/bin/env bash
# Builds the phase 0 spikes and runs every probe this OS can run (macOS, Linux, Windows Git Bash).
# Same entry point locally and in CI. Results: "RESULT {json}" lines on stdout, also in $OUT (default ./out/results.txt).
#
#   spikes/phase0/run.sh            build + run
#   spikes/phase0/run.sh --build    build only (binaries in $BIN, default ./out/bin)
set -eu
HERE="$(cd "$(dirname "$0")" && pwd -P)"
cd "$HERE"
BIN="${BIN:-$HERE/out/bin}"
OUT="${OUT:-$HERE/out/results.txt}"
ext=""; case "$(uname -s)" in MINGW*|MSYS*|CYGWIN*) ext=".exe" ;; esac

need() { command -v "$1" >/dev/null || { echo "missing: $1 ($2)" >&2; exit 1; }; }
need go "brew install go"
need node "brew install node"

mkdir -p "$BIN" "$(dirname "$OUT")"
go vet ./...
go build -o "$BIN/router$ext" ./router
go build -o "$BIN/claude-stub$ext" ./stubclaude
go build -o "$BIN/links$ext" ./links
go build -o "$BIN/ctrlsend$ext" ./ctrlsend
[ -n "${GITHUB_ENV:-}" ] && echo "BIN=$BIN" >> "$GITHUB_ENV"
[ "${1:-}" = "--build" ] && { echo "built into $BIN"; exit 0; }

: > "$OUT"
bash scripts/s3.sh "$BIN" | tee -a "$OUT"
node scripts/s2_spawn.js "$BIN" | tee -a "$OUT"
"$BIN/links$ext" | tee -a "$OUT"
node scripts/fs_junction.js | tee -a "$OUT"
if command -v bun >/dev/null; then bun scripts/fs_junction.js | tee -a "$OUT"
else echo "skip: bun not installed (brew install oven-sh/bun/bun)" >&2; fi

fails="$(grep -c '"ok":false' "$OUT" || true)"
echo "---- $(grep -c '^RESULT ' "$OUT") results, $fails not ok ($OUT)"
