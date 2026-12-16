#!/bin/bash
# Windows CI (Git Bash): builds two local releases of the app and its CLI, VERSION's and an older one, then runs
# scripts/test-app-windows.ps1, which installs the old one and updates it to the new one with the app open.
# It installs for the current user: run it on a throwaway machine only.
set -eu
[ "${CI:-}" = true ] || { echo "test-app-windows: CI only, it installs Klauds for this user" >&2; exit 2; }
ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
cd "$ROOT"
OUT="$ROOT/dist-app/test"
NEW="$(cat VERSION)"
OLD=0.0.1
trap 'echo "$NEW" > "$ROOT/VERSION"' EXIT

for v in "$OLD" "$NEW"; do
  echo "$v" > VERSION
  scripts/release-app.sh windows
  rel="$OUT/$v"
  mkdir -p "$rel"
  mv dist-app/Klauds-windows-amd64-setup.exe "$rel/"
  cp scripts/install.ps1 "$rel/"
  # klauds.exe at the root, as GoReleaser packs it.
  stage="$(mktemp -d)"
  (cd app/bin/klauds && cp bin/klauds.exe README.md LICENSE VERSION "$stage/")
  (cd "$stage" && 7z a -tzip "$rel/klauds_windows_amd64.zip" klauds.exe README.md LICENSE VERSION >/dev/null)
  (cd "$rel" && sha256sum -- *.exe *.ps1 *.zip > SHA256SUMS)
done

api="$OUT/api/repos/maxigs7/klauds/releases"
mkdir -p "$api"
echo "{\"tag_name\": \"v$NEW\"}" > "$api/latest"

pwsh -NoProfile -File scripts/test-app-windows.ps1 -Releases "$(cygpath -w "$OUT")" -Old "$OLD" -New "$NEW"
