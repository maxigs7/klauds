#!/bin/bash
# Links the commands into ~/.local/bin and seeds the config. Idempotent.
set -eu
ROOT="$(cd "$(dirname "$0")" && pwd -P)"
BIN_DIR="${BIN_DIR:-$HOME/.local/bin}"
CA_HOME="${KLAUDS_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/klauds}"

chmod +x "$ROOT/bin/"*
mkdir -p "$BIN_DIR" "$CA_HOME"
for f in klauds-route klauds; do
  ln -sfn "$ROOT/bin/$f" "$BIN_DIR/$f"
  echo "linked $BIN_DIR/$f"
done
for f in accounts routes; do
  if [ -f "$CA_HOME/$f" ]; then echo "kept   $CA_HOME/$f"
  else cp "$ROOT/config/$f.example" "$CA_HOME/$f"; echo "seeded $CA_HOME/$f"; fi
done

echo
if [ -t 0 ] && [ -t 1 ] && [ -z "${KLAUDS_NO_SETUP:-}" ]; then
  exec "$ROOT/bin/klauds" setup
fi
echo "Next: klauds setup   (accounts, routes, hosts, usage tracking, sign-in; asks before each change)"
