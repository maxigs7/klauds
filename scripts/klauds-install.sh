#!/bin/bash
# Installs klauds on macOS or Linux from a GitHub release (published as the release asset klauds-install.sh):
#
#   curl -fsSL https://github.com/maxigs7/klauds/releases/latest/download/klauds-install.sh | bash
#
# Downloads klauds_<os>_<arch>.tar.gz, checks it against SHA256SUMS, puts the binary in the install folder
# (macOS: ~/Library/Application Support/Klauds/klauds, the folder the Klauds app also manages; Linux:
# ${XDG_DATA_HOME:-~/.local/share}/klauds), links klauds and klauds-route into ~/.local/bin and starts
# `klauds setup`. Re-running it updates in place. A klauds that resolves elsewhere (a git checkout) is left alone
# unless KLAUDS_FORCE=1.
#
# Env: KLAUDS_VERSION (tag, default latest), KLAUDS_REPO (default maxigs7/klauds),
#      KLAUDS_BASE_URL (download folder, overrides both; e.g. file:///path/to/dist for testing),
#      KLAUDS_INSTALL_DIR, KLAUDS_BIN_DIR (default ~/.local/bin), KLAUDS_NO_SETUP=1 (skip the wizard),
#      KLAUDS_FORCE=1, KLAUDS_APP (macOS: the Klauds app to install or replace from Klauds.dmg; 1 means Klauds.app in
#      /Applications, else ~/Applications; `klauds update` sets it to the installed one. On Linux install the
#      release's .deb or .rpm instead), KLAUDS_APP_RELAUNCH=0 (leave a running app alone; the app of 0.2.x sets it and
#      restarts itself). KLAUDS_DESKTOP is KLAUDS_APP as the 1.0.0 alphas send it.
set -eu

REPO="${KLAUDS_REPO:-maxigs7/klauds}"
VERSION="${KLAUDS_VERSION:-latest}"
if [ -n "${KLAUDS_BASE_URL:-}" ]; then
  BASE="$KLAUDS_BASE_URL"
elif [ "$VERSION" = latest ]; then
  BASE="https://github.com/$REPO/releases/latest/download"
else
  BASE="https://github.com/$REPO/releases/download/$VERSION"
fi

say() { printf 'klauds-install: %s\n' "$*"; }
die() { say "$*" >&2; exit 1; }

case "$(uname -s)" in
  Darwin) os=darwin; arch=all; DEST="${KLAUDS_INSTALL_DIR:-$HOME/Library/Application Support/Klauds/klauds}" ;;
  Linux)
    os=linux
    case "$(uname -m)" in
      x86_64 | amd64) arch=amd64 ;;
      aarch64 | arm64) arch=arm64 ;;
      *) die "no klauds build for $(uname -m)" ;;
    esac
    DEST="${KLAUDS_INSTALL_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/klauds}"
    ;;
  *) die "this installer is for macOS and Linux; on Windows run install.ps1" ;;
esac
BIN_DIR="${KLAUDS_BIN_DIR:-$HOME/.local/bin}"
APP="${KLAUDS_APP:-${KLAUDS_DESKTOP:-}}"
[ -z "$APP" ] || [ "$os" = darwin ] || die "KLAUDS_APP: on Linux install the release's .deb or .rpm"
if [ "$APP" = 1 ]; then
  if [ -w /Applications ]; then APP="/Applications/Klauds.app"; else APP="$HOME/Applications/Klauds.app"; fi
fi
# The 1.0.0 alphas installed the app as "Klauds (new).app", beside the Klauds.app of 0.2.x: this one replaces both.
ALPHA=""
if [ -n "$APP" ]; then
  for a in "${KLAUDS_DESKTOP:-}" "$(dirname "$APP")/Klauds (new).app"; do
    if [ "$(basename "$a")" = "Klauds (new).app" ] && [ -d "$a" ]; then ALPHA="$a"; break; fi
  done
  [ "$(basename "$APP")" != "Klauds (new).app" ] || APP="$(dirname "$APP")/Klauds.app"
fi
ARCHIVE="klauds_${os}_${arch}.tar.gz"

existing="$BIN_DIR/klauds"
if [ -e "$existing" ] && [ -z "${KLAUDS_FORCE:-}" ]; then
  current_root="$(dirname "$(dirname "$(readlink -f "$existing")")")"
  if [ "$current_root" != "$(cd "$DEST" 2>/dev/null && pwd -P || echo "$DEST")" ]; then
    die "$existing already runs klauds from $current_root; update that copy instead (or KLAUDS_FORCE=1)"
  fi
fi

sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1"; else shasum -a 256 "$1"; fi | cut -d' ' -f1
}

tmp="$(mktemp -d)"
mnt=""
cleanup() {
  [ -z "$mnt" ] || hdiutil detach -quiet "$mnt" 2>/dev/null || true
  rm -rf "$tmp"
}
trap cleanup EXIT
curl -fsSL "$BASE/SHA256SUMS" -o "$tmp/SHA256SUMS"
fetch() {
  say "downloading $BASE/$1"
  curl -fsSL "$BASE/$1" -o "$tmp/$1"
  local want got
  want="$(awk -v f="$1" '$2 == f || $2 == "*" f {print $1}' "$tmp/SHA256SUMS")"
  got="$(sha256 "$tmp/$1")"
  [ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for $1 (expected ${want:-none}, got $got)"
}

# The app is unpacked next to its place once the download checks out, and swapped in after the CLI; a running one keeps
# the old copy until it restarts. Fetched with curl, it carries no quarantine flag, so Gatekeeper lets an ad-hoc build
# open.
if [ -n "$APP" ]; then
  fetch Klauds.dmg
  mnt="$tmp/mnt"
  mkdir "$mnt"
  hdiutil attach -quiet -nobrowse -readonly -noautoopen -mountpoint "$mnt" "$tmp/Klauds.dmg"
  [ -d "$mnt/Klauds.app" ] || die "Klauds.dmg holds no Klauds.app"
  mkdir -p "$(dirname "$APP")"
  rm -rf "$APP.new"
  ditto "$mnt/Klauds.app" "$APP.new"
  hdiutil detach -quiet "$mnt"
  mnt=""
fi

fetch "$ARCHIVE"
mkdir "$tmp/x"
tar -xzf "$tmp/$ARCHIVE" -C "$tmp/x"
[ -f "$tmp/x/klauds" ] || die "unexpected archive layout"

# The new tree is built next to the old one and swapped in; a running klauds keeps its open file.
new="$DEST.new"
rm -rf "$new"
mkdir -p "$new/bin"
install -m 0755 "$tmp/x/klauds" "$new/bin/klauds"
ln -s klauds "$new/bin/klauds-route"
for f in README.md LICENSE VERSION; do
  [ ! -f "$tmp/x/$f" ] || cp "$tmp/x/$f" "$new/$f"
done
"$new/bin/klauds" version >/dev/null || die "the downloaded klauds does not run on this machine"
if [ -e "$DEST" ]; then
  rm -rf "$DEST.old"
  mv "$DEST" "$DEST.old"
fi
mv "$new" "$DEST"
rm -rf "$DEST.old"
say "installed klauds $("$DEST/bin/klauds" version) in $DEST"

mkdir -p "$BIN_DIR"
for f in klauds klauds-route; do
  ln -sfn "$DEST/bin/$f" "$BIN_DIR/$f"
done
say "linked klauds and klauds-route in $BIN_DIR"

if [ -n "$APP" ]; then
  relaunch=0
  if [ "${KLAUDS_APP_RELAUNCH:-1}" = 1 ]; then
    for name in klauds-app KlaudsBar; do # KlaudsBar: the app of 0.2.x
      pgrep -x "$name" >/dev/null || continue
      relaunch=1
      pkill -x "$name" || true
      for _ in 1 2 3 4 5 6 7 8 9 10; do pgrep -x "$name" >/dev/null || break; sleep 0.3; done
    done
  elif [ -n "$ALPHA" ]; then
    # Left running, the alpha would answer for the new app: only one instance runs.
    ps -axo pid=,comm= | awk -v p="$ALPHA/Contents/MacOS/" 'index($0, p) {print $1}' |
      while read -r pid; do kill "$pid" || true; done
  fi
  rm -rf "$APP.old"
  [ ! -e "$APP" ] || mv "$APP" "$APP.old"
  mv "$APP.new" "$APP"
  rm -rf "$APP.old"
  say "installed the Klauds app $(/usr/bin/defaults read "$APP/Contents/Info" CFBundleShortVersionString) in $APP"
  if [ -n "$ALPHA" ]; then
    rm -rf "$ALPHA"
    say "it replaces $ALPHA"
  fi
  [ "$relaunch" = 0 ] || open "$APP"
fi

# Under `curl | bash` stdin is the script itself: the wizard reads the terminal directly.
if [ -z "${KLAUDS_NO_SETUP:-}" ] && [ -t 1 ] && { : </dev/tty; } 2>/dev/null; then
  "$DEST/bin/klauds" setup </dev/tty
elif [ -z "${KLAUDS_NO_SETUP:-}" ]; then
  say "next: klauds setup"
fi
case ":$PATH:" in
  *":$BIN_DIR:"*) ;;
  *) say "add $BIN_DIR to your PATH, e.g.  echo 'export PATH=\"$BIN_DIR:\$PATH\"' >> ~/.zshrc  (or ~/.bashrc)" ;;
esac
