#!/bin/bash
# Builds Klauds.app: universal binary, the klauds CLI embedded in Resources/klauds (installed on first run).
#   ./build.sh              ad-hoc signed (runs on this Mac; others must allow it in Privacy & Security)
#   ./build.sh --install    also copies it to ~/Applications and opens it
# Env: SIGN_IDENTITY="Developer ID Application: …" signs with hardened runtime for notarization (package.sh).
#      ARCHS="arm64" builds a single architecture (default: arm64 x86_64).
set -eu
cd "$(dirname "$0")"

ROOT="$(cd .. && pwd -P)"
APP="build/Klauds.app"
DEST="$HOME/Applications/Klauds.app"
VERSION="$(cat ../VERSION)"
SIGN_IDENTITY="${SIGN_IDENTITY:--}"
arch_flags=()
for a in ${ARCHS:-arm64 x86_64}; do arch_flags+=(--arch "$a"); done

swift build -c release "${arch_flags[@]}"
BIN="$(swift build -c release "${arch_flags[@]}" --show-bin-path)/KlaudsBar"

rm -rf "$APP"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources/klauds"
cp "$BIN" "$APP/Contents/MacOS/KlaudsBar"

# App icon, drawn from the same CloudMark geometry as the menu bar icon.
swiftc -O -o build/make-icon icon/main.swift Sources/KlaudsBar/CloudMark.swift
rm -rf build/AppIcon.iconset
build/make-icon build/AppIcon.iconset
iconutil -c icns -o "$APP/Contents/Resources/AppIcon.icns" build/AppIcon.iconset

# The CLI the app installs into ~/Library/Application Support/Klauds/klauds; .bundle-id tells it when to update.
KL="$APP/Contents/Resources/klauds"
rsync -a --exclude __pycache__ --exclude .DS_Store "$ROOT/bin" "$ROOT/lib" "$ROOT/config" "$ROOT/install.sh" "$ROOT/README.md" "$ROOT/LICENSE" "$ROOT/VERSION" "$KL/"
(cd "$KL" && find . -type f ! -name .bundle-id -print0 | sort -z | xargs -0 shasum -a 256 | shasum -a 256 | cut -c1-16) > "$KL/.bundle-id"

cat > "$APP/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>dev.klauds.menubar</string>
  <key>CFBundleName</key><string>Klauds</string>
  <key>CFBundleDisplayName</key><string>Klauds</string>
  <key>CFBundleExecutable</key><string>KlaudsBar</string>
  <key>CFBundleIconFile</key><string>AppIcon</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$VERSION</string>
  <key>CFBundleVersion</key><string>$(date +%Y%m%d%H%M)</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
PLIST

if [ "$SIGN_IDENTITY" = "-" ]; then
  codesign --force --sign - "$APP"
else
  codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$APP"
fi
codesign --verify --strict "$APP"
echo "built $PWD/$APP ($VERSION, $(lipo -archs "$APP/Contents/MacOS/KlaudsBar"), signed: $SIGN_IDENTITY)"

if [ "${1:-}" = "--install" ]; then
  pkill -x KlaudsBar 2>/dev/null || true
  for _ in 1 2 3 4 5 6 7 8 9 10; do pgrep -x KlaudsBar >/dev/null || break; sleep 0.3; done
  mkdir -p "$HOME/Applications"
  rm -rf "$DEST"
  ditto "$APP" "$DEST"
  open "$DEST"
  echo "installed $DEST"
fi
