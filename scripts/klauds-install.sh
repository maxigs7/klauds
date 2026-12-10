#!/bin/bash
# Installs klauds from a GitHub release (published as the release asset klauds-install.sh):
#
#   curl -fsSL https://github.com/maxigs7/klauds/releases/latest/download/klauds-install.sh | bash
#
# Downloads klauds.tar.gz, checks it against SHA256SUMS, puts it in ~/Library/Application Support/
# Klauds/klauds (the folder the menu bar app also manages), links the commands into ~/.local/bin and
# starts `klauds setup`. Re-running it updates in place. A klauds that resolves elsewhere (a git
# checkout) is left alone unless KLAUDS_FORCE=1.
#
# Env: KLAUDS_VERSION (tag, default latest), KLAUDS_REPO (default maxigs7/klauds),
#      KLAUDS_BASE_URL (download folder, overrides both; e.g. file:///path/to/dist for testing),
#      KLAUDS_INSTALL_DIR, KLAUDS_NO_SETUP=1 (skip the wizard), KLAUDS_FORCE=1,
#      KLAUDS_APP (path of a Klauds.app to replace with the release's Klauds.dmg; `klauds update` sets it),
#      KLAUDS_APP_RELAUNCH=0 (leave a running app alone; the app sets it when it updates itself).
set -eu

REPO="${KLAUDS_REPO:-maxigs7/klauds}"
VERSION="${KLAUDS_VERSION:-latest}"
DEST="${KLAUDS_INSTALL_DIR:-$HOME/Library/Application Support/Klauds/klauds}"
if [ -n "${KLAUDS_BASE_URL:-}" ]; then
  BASE="$KLAUDS_BASE_URL"
elif [ "$VERSION" = latest ]; then
  BASE="https://github.com/$REPO/releases/latest/download"
else
  BASE="https://github.com/$REPO/releases/download/$VERSION"
fi

say() { printf 'klauds-install: %s\n' "$*"; }
die() { say "$*" >&2; exit 1; }

[ "$(uname -s)" = Darwin ] || die "klauds runs on macOS only"
if ! /usr/bin/xcode-select -p >/dev/null 2>&1; then
  die "klauds needs python3 from the Command Line Tools: run  xcode-select --install  and try again"
fi

existing="$HOME/.local/bin/klauds"
if [ -e "$existing" ] && [ -z "${KLAUDS_FORCE:-}" ]; then
  current_root="$(dirname "$(dirname "$(readlink -f "$existing")")")"
  if [ "$current_root" != "$(cd "$DEST" 2>/dev/null && pwd -P || echo "$DEST")" ]; then
    die "$existing already runs klauds from $current_root; update that copy instead (or KLAUDS_FORCE=1)"
  fi
fi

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
  got="$(shasum -a 256 "$tmp/$1" | cut -d' ' -f1)"
  [ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for $1 (expected ${want:-none}, got $got)"
}

# Swaps the app in only after the download checks out; a running KlaudsBar keeps the old copy until it restarts.
# Fetched with curl, the app carries no quarantine flag, so Gatekeeper lets an ad-hoc build open.
if [ -n "${KLAUDS_APP:-}" ]; then
  fetch Klauds.dmg
  mnt="$tmp/mnt"
  mkdir "$mnt"
  hdiutil attach -quiet -nobrowse -readonly -noautoopen -mountpoint "$mnt" "$tmp/Klauds.dmg"
  [ -d "$mnt/Klauds.app" ] || die "Klauds.dmg holds no Klauds.app"
  rm -rf "$KLAUDS_APP.new"
  ditto "$mnt/Klauds.app" "$KLAUDS_APP.new"
  hdiutil detach -quiet "$mnt"
  mnt=""
fi

fetch klauds.tar.gz

tar -xzf "$tmp/klauds.tar.gz" -C "$tmp"
[ -x "$tmp/klauds/bin/klauds" ] || die "unexpected archive layout"
mkdir -p "$(dirname "$DEST")"
if [ -e "$DEST" ]; then
  rm -rf "$DEST.old"
  mv "$DEST" "$DEST.old"
fi
mv "$tmp/klauds" "$DEST"
rm -rf "$DEST.old"
say "installed klauds $(cat "$DEST/VERSION") in $DEST"

KLAUDS_NO_SETUP=1 /bin/bash "$DEST/install.sh"

if [ -n "${KLAUDS_APP:-}" ]; then
  relaunch=0
  if [ "${KLAUDS_APP_RELAUNCH:-1}" = 1 ] && pgrep -x KlaudsBar >/dev/null; then
    relaunch=1
    pkill -x KlaudsBar || true
    for _ in 1 2 3 4 5 6 7 8 9 10; do pgrep -x KlaudsBar >/dev/null || break; sleep 0.3; done
  fi
  rm -rf "$KLAUDS_APP.old"
  [ ! -e "$KLAUDS_APP" ] || mv "$KLAUDS_APP" "$KLAUDS_APP.old"
  mv "$KLAUDS_APP.new" "$KLAUDS_APP"
  rm -rf "$KLAUDS_APP.old"
  say "installed Klauds.app $(/usr/bin/defaults read "$KLAUDS_APP/Contents/Info" CFBundleShortVersionString) in $KLAUDS_APP"
  [ "$relaunch" = 0 ] || open "$KLAUDS_APP"
fi

# Under `curl | bash` stdin is the script itself: the wizard reads the terminal directly.
if [ -z "${KLAUDS_NO_SETUP:-}" ] && [ -t 1 ] && { : </dev/tty; } 2>/dev/null; then
  "$DEST/bin/klauds" setup </dev/tty
elif [ -z "${KLAUDS_NO_SETUP:-}" ]; then
  say "next: klauds setup"
fi
case ":$PATH:" in
  *":$HOME/.local/bin:"*) ;;
  *) say "add ~/.local/bin to your PATH:  echo 'export PATH=\"\$HOME/.local/bin:\$PATH\"' >> ~/.zshrc" ;;
esac
