#!/bin/bash
# Builds the release assets into dist/ (fixed names, so .../releases/latest/download/<name> works):
#   klauds.tar.gz        the CLI (bin, lib, config, install.sh, README.md, LICENSE, VERSION) under klauds/
#   Klauds.dmg           the menu bar app (universal; embeds the same CLI)
#   klauds-install.sh    the curl | bash installer
#   SHA256SUMS
#
#   scripts/release.sh             build only
#   scripts/release.sh --publish   also create GitHub release v<VERSION> with gh (fails if it exists)
#   --cli-only                     skip the app (no Swift toolchain needed)
# Signing and notarization of the app: SIGN_IDENTITY / NOTARY_PROFILE, see menubar/package.sh.
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
cd "$ROOT"

publish=0; app=1
for arg in "$@"; do
  case "$arg" in
    --publish) publish=1 ;;
    --cli-only) app=0 ;;
    *) echo "usage: scripts/release.sh [--publish] [--cli-only]" >&2; exit 2 ;;
  esac
done

VERSION="$(cat VERSION)"
TAG="v$VERSION"
DIST="$ROOT/dist"
rm -rf "$DIST"
mkdir -p "$DIST"

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
mkdir "$stage/klauds"
rsync -a --exclude __pycache__ --exclude .DS_Store bin lib config install.sh README.md LICENSE VERSION "$stage/klauds/"
chmod +x "$stage/klauds/bin/"* "$stage/klauds/install.sh"
COPYFILE_DISABLE=1 tar -czf "$DIST/klauds.tar.gz" -C "$stage" klauds
cp scripts/klauds-install.sh "$DIST/klauds-install.sh"

if [ "$app" = 1 ]; then
  menubar/package.sh
  cp "menubar/dist/Klauds-$VERSION.dmg" "$DIST/Klauds.dmg"
fi

(cd "$DIST" && shasum -a 256 -- * > SHA256SUMS)
echo "release $TAG assets in $DIST:"
ls -l "$DIST"

if [ "$publish" = 1 ]; then
  notes="Install the CLI:

\`\`\`bash
curl -fsSL https://github.com/maxigs7/klauds/releases/download/$TAG/klauds-install.sh | bash
\`\`\`

Menu bar app: download **Klauds.dmg** and drag Klauds to Applications."
  if [ -z "${NOTARY_PROFILE:-}" ] && [ "$app" = 1 ]; then
    notes="$notes The app is not notarized: open it once from System Settings > Privacy & Security (Open Anyway)."
  fi
  gh release create "$TAG" "$DIST"/* --title "klauds $VERSION" --notes "$notes" --verify-tag
fi
