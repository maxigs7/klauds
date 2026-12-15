#!/bin/bash
# Builds the release assets into dist/ (fixed names, so .../releases/latest/download/<name> works):
#   klauds_<os>_<arch>.tar.gz / .zip   the Go binary for each OS (darwin: universal, "all"), README, LICENSE, VERSION
#   Klauds.dmg                         the menu bar app (embeds the darwin binary)
#   KlaudsApp.dmg, KlaudsApp-windows-amd64-setup.exe, klauds-app_amd64.deb, klauds-app_x86_64.rpm
#                                      the Klauds app: the macOS one is built here (scripts/release-app.sh), the
#                                      others are taken from dist-app/ when present (the release workflow builds them
#                                      on their runners)
#   klauds-install.sh, install.ps1     the installers (macOS / Linux, Windows)
#   SHA256SUMS
#
#   scripts/release.sh             build only (a GoReleaser snapshot)
#   scripts/release.sh --publish   build at the tag v<VERSION> and create that GitHub release with gh
#   --cli-only                     skip the apps (no Swift toolchain, wails3 or pnpm needed)
# Needs go and goreleaser. Signing and notarization of the app: SIGN_IDENTITY / NOTARY_PROFILE, see menubar/package.sh.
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

if [ "$publish" = 1 ]; then
  [ "$(git describe --tags --exact-match 2>/dev/null)" = "$TAG" ] || { echo "HEAD is not tagged $TAG" >&2; exit 1; }
  goreleaser release --clean
else
  goreleaser release --snapshot --clean
fi
cp dist-go/klauds_*.tar.gz dist-go/klauds_*.zip "$DIST/"
cp scripts/klauds-install.sh scripts/install.ps1 "$DIST/"

if [ "$app" = 1 ]; then
  KLAUDS_BINARY="$ROOT/dist-go/klauds_darwin_all/klauds" menubar/package.sh
  cp "menubar/dist/Klauds-$VERSION.dmg" "$DIST/Klauds.dmg"
  # After GoReleaser, which refuses a modified tree: wails3 regenerates tracked icons.
  scripts/release-app.sh darwin
fi

if [ -d dist-app ] && [ -n "$(ls -A dist-app)" ]; then
  cp dist-app/* "$DIST/"
fi

(cd "$DIST" && shasum -a 256 -- * > SHA256SUMS)
echo "release $TAG assets in $DIST:"
ls -l "$DIST"

if [ "$publish" = 1 ]; then
  # The installers default to the latest release; KLAUDS_VERSION pins them to this one (a pre-release is never latest).
  notes="Install the CLI on macOS or Linux:

\`\`\`bash
curl -fsSL https://github.com/maxigs7/klauds/releases/download/$TAG/klauds-install.sh | KLAUDS_VERSION=$TAG bash
\`\`\`

On Windows (PowerShell):

\`\`\`powershell
\$env:KLAUDS_VERSION = '$TAG'; irm https://github.com/maxigs7/klauds/releases/download/$TAG/install.ps1 | iex
\`\`\`

Menu bar app (macOS): download **Klauds.dmg** and drag Klauds to Applications.

The new Klauds app (alpha, macOS / Windows / Linux; it replaces the menu bar app later): **KlaudsApp.dmg**,
**KlaudsApp-windows-amd64-setup.exe**, **klauds-app_amd64.deb** or **klauds-app_x86_64.rpm**. It installs the klauds
CLI on first run; \`klauds update\` updates it on macOS and Windows."
  if [ -z "${NOTARY_PROFILE:-}" ] && [ "$app" = 1 ]; then
    notes="$notes The app is not notarized: open it once from System Settings > Privacy & Security (Open Anyway)."
  fi
  # A version with a pre-release part (1.0.0-alpha.1) is published as a pre-release, so releases/latest
  # (the installers' default, `klauds update`, the app's update check) keeps pointing at the last stable one.
  prerelease=()
  case "$VERSION" in *-*) prerelease=(--prerelease) ;; esac
  gh release create "$TAG" "$DIST"/* --title "klauds $VERSION" --notes "$notes" --verify-tag ${prerelease[@]+"${prerelease[@]}"}
fi
