#!/bin/bash
# Builds dist/Klauds-<version>.dmg for other Macs.
#   ./package.sh                                   ad-hoc: recipients allow it once in Privacy & Security
#   SIGN_IDENTITY="Developer ID Application: Name (TEAMID)" NOTARY_PROFILE=klauds ./package.sh
#                                                  signed, notarized and stapled: opens without warnings
# NOTARY_KEYCHAIN: keychain holding that profile when it is not the login keychain (CI).
# One-time notary setup: xcrun notarytool store-credentials klauds --apple-id <id> --team-id <TEAMID>
set -eu
cd "$(dirname "$0")"

VERSION="$(cat ../VERSION)"
DMG="dist/Klauds-$VERSION.dmg"
SIGN_IDENTITY="${SIGN_IDENTITY:--}"
NOTARY_PROFILE="${NOTARY_PROFILE:-}"

[ -z "$NOTARY_PROFILE" ] || [ "$SIGN_IDENTITY" != "-" ] || { echo "NOTARY_PROFILE needs SIGN_IDENTITY (Developer ID)" >&2; exit 1; }

SIGN_IDENTITY="$SIGN_IDENTITY" ./build.sh

stage="$(mktemp -d)"
trap 'rm -rf "$stage"' EXIT
ditto build/Klauds.app "$stage/Klauds.app"
ln -s /Applications "$stage/Applications"
mkdir -p dist
rm -f "$DMG"
hdiutil create -volname "Klauds $VERSION" -srcfolder "$stage" -ov -format UDZO "$DMG" >/dev/null

if [ "$SIGN_IDENTITY" != "-" ]; then
  codesign --force --timestamp --sign "$SIGN_IDENTITY" "$DMG"
fi
if [ -n "$NOTARY_PROFILE" ]; then
  xcrun notarytool submit "$DMG" --keychain-profile "$NOTARY_PROFILE" ${NOTARY_KEYCHAIN:+--keychain "$NOTARY_KEYCHAIN"} --wait
  xcrun stapler staple "$DMG"
  spctl --assess --type open --context context:primary-signature -v "$DMG"
else
  echo "note: not notarized; on other Macs open it once from System Settings > Privacy & Security (Open Anyway)"
fi
echo "packaged $PWD/$DMG"
