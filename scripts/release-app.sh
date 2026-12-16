#!/bin/bash
# Builds the Klauds app's release assets for one OS into dist-app/ (fixed names, see docs/plans/app.md A5):
#   darwin   Klauds.dmg                        universal; holds Klauds.app
#   windows  Klauds-windows-amd64-setup.exe    NSIS, per user (%LOCALAPPDATA%\Programs\Klauds)
#   linux    klauds-app_amd64.deb, klauds-app_x86_64.rpm
# Each carries the klauds CLI it installs on first run (app/build/bundlecli). Needs go, wails3, pnpm (and makensis on
# Windows). macOS signing: SIGN_IDENTITY (a Developer ID Application identity, hardened runtime) and NOTARY_PROFILE (a
# `xcrun notarytool store-credentials` profile; NOTARY_KEYCHAIN if it is not in the login keychain); otherwise ad-hoc.
set -eu
ROOT="$(cd "$(dirname "$0")/.." && pwd -P)"
OUT="$ROOT/dist-app"
VERSION="$(cat "$ROOT/VERSION")"
os="${1:?usage: scripts/release-app.sh darwin|windows|linux}"

mkdir -p "$OUT" # shared: the release job gathers the other OSes' assets here too
cd "$ROOT/app"
rm -rf bin

case "$os" in
  darwin)
    wails3 task darwin:package:universal
    app="Klauds.app"
    dmg="$OUT/Klauds.dmg"
    mv bin/klauds-app.app "bin/$app"
    plutil -replace CFBundleVersion -string "$(date +%Y%m%d%H%M)" "bin/$app/Contents/Info.plist"
    cli="bin/$app/Contents/Resources/klauds/bin/klauds"
    if [ -n "${SIGN_IDENTITY:-}" ]; then
      # Notarization wants every executable signed with the hardened runtime: the CLI first, then the app.
      codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$cli"
      codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "bin/$app"
    else
      codesign --force --sign - "$cli"
      # Ad-hoc, the default requirement is this build's hash, and macOS would refuse the next build's login item.
      codesign --force --sign - --requirements '=designated => identifier "dev.klauds.app"' "bin/$app"
    fi
    codesign --verify --deep --strict "bin/$app"

    stage="$(mktemp -d)"
    ditto "bin/$app" "$stage/$app"
    ln -s /Applications "$stage/Applications"
    hdiutil create -volname "Klauds $VERSION" -srcfolder "$stage" -ov -format UDZO "$dmg" >/dev/null
    rm -rf "$stage"
    if [ -n "${SIGN_IDENTITY:-}" ]; then
      codesign --force --timestamp --sign "$SIGN_IDENTITY" "$dmg"
    fi
    if [ -n "${NOTARY_PROFILE:-}" ]; then
      xcrun notarytool submit "$dmg" --keychain-profile "$NOTARY_PROFILE" \
        ${NOTARY_KEYCHAIN:+--keychain "$NOTARY_KEYCHAIN"} --wait
      xcrun stapler staple "$dmg"
    fi
    ;;
  windows)
    wails3 task windows:package ARCH=amd64
    cp bin/*-amd64-installer.exe "$OUT/Klauds-windows-amd64-setup.exe"
    ;;
  linux)
    wails3 task linux:create:deb
    wails3 task linux:create:rpm
    cp bin/*.deb "$OUT/klauds-app_amd64.deb"
    cp bin/*.rpm "$OUT/klauds-app_x86_64.rpm"
    ;;
  *) echo "usage: scripts/release-app.sh darwin|windows|linux" >&2; exit 2 ;;
esac
ls -l "$OUT"
