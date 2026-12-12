#!/bin/bash
# Builds Klauds.app: universal binary, the klauds CLI (the universal Go binary) embedded in Resources/klauds and
# installed on first run.
#   ./build.sh              ad-hoc signed (runs on this Mac; others must allow it in Privacy & Security)
#   ./build.sh --install    also copies it to ~/Applications and opens it
# Env: SIGN_IDENTITY="Developer ID Application: …" signs with hardened runtime for notarization (package.sh).
#      ARCHS="arm64" builds a single architecture (default: arm64 x86_64).
#      KLAUDS_BINARY: a darwin klauds binary to embed (release.sh passes GoReleaser's); default: built here with go.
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

# App icon, drawn by icon/main.swift (the same design as icon/klauds.svg).
swiftc -O -o build/make-icon icon/main.swift
rm -rf build/AppIcon.iconset
build/make-icon build/AppIcon.iconset
iconutil -c icns -o "$APP/Contents/Resources/AppIcon.icns" build/AppIcon.iconset

# The CLI the app installs into ~/Library/Application Support/Klauds/klauds (bin/klauds, bin/klauds-route -> klauds,
# the layout klauds-install.sh makes); .bundle-id tells it when to update.
KLAUDS_BINARY="${KLAUDS_BINARY:-}"
if [ -z "$KLAUDS_BINARY" ]; then
  ldflags="-s -w -X github.com/maxigs7/klauds/internal/version.Version=$VERSION"
  ldflags="$ldflags -X github.com/maxigs7/klauds/internal/version.Commit=$(git -C "$ROOT" rev-parse --short HEAD 2>/dev/null || echo none)"
  ldflags="$ldflags -X github.com/maxigs7/klauds/internal/version.Date=$(date -u +%Y-%m-%dT%H:%M:%SZ)"
  slices=()
  for a in arm64 amd64; do
    (cd "$ROOT" && CGO_ENABLED=0 GOOS=darwin GOARCH=$a go build -trimpath -ldflags "$ldflags" -o "menubar/build/klauds-$a" ./cmd/klauds)
    slices+=("build/klauds-$a")
  done
  lipo -create -output build/klauds "${slices[@]}"
  KLAUDS_BINARY=build/klauds
fi
KL="$APP/Contents/Resources/klauds"
mkdir -p "$KL/bin"
install -m 0755 "$KLAUDS_BINARY" "$KL/bin/klauds"
ln -s klauds "$KL/bin/klauds-route"
cp "$ROOT/README.md" "$ROOT/LICENSE" "$ROOT/VERSION" "$KL/"
# Notarization wants every executable signed: the CLI gets the app's identity (and hardened runtime) first.
if [ "$SIGN_IDENTITY" = "-" ]; then
  codesign --force --sign - "$KL/bin/klauds"
else
  codesign --force --options runtime --timestamp --sign "$SIGN_IDENTITY" "$KL/bin/klauds"
fi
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
