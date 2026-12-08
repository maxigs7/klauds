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
#      KLAUDS_INSTALL_DIR, KLAUDS_NO_SETUP=1 (skip the wizard), KLAUDS_FORCE=1.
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
trap 'rm -rf "$tmp"' EXIT
say "downloading $BASE/klauds.tar.gz"
curl -fsSL "$BASE/klauds.tar.gz" -o "$tmp/klauds.tar.gz"
curl -fsSL "$BASE/SHA256SUMS" -o "$tmp/SHA256SUMS"
want="$(awk '$2 == "klauds.tar.gz" || $2 == "*klauds.tar.gz" {print $1}' "$tmp/SHA256SUMS")"
got="$(shasum -a 256 "$tmp/klauds.tar.gz" | cut -d' ' -f1)"
[ -n "$want" ] && [ "$want" = "$got" ] || die "checksum mismatch for klauds.tar.gz (expected ${want:-none}, got $got)"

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
