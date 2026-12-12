# shellcheck shell=bash
# Shared helpers for klauds-route / klauds. Bash 3.2 compatible (macOS /bin/bash).

CA_HOME="${KLAUDS_HOME:-${XDG_CONFIG_HOME:-$HOME/.config}/klauds}"
CA_ACCOUNTS_FILE="$CA_HOME/accounts"
CA_ROUTES_FILE="$CA_HOME/routes"
CA_MARKER=".klauds-account"

ca_die() { printf 'klauds: %s\n' "$*" >&2; exit 1; }

ca_expand() {
  case "$1" in
    "~") printf '%s\n' "$HOME" ;;
    "~/"*) printf '%s/%s\n' "$HOME" "${1:2}" ;;
    *) printf '%s\n' "$1" ;;
  esac
}

# Canonical physical path when it exists, expanded path otherwise.
ca_canon() {
  local p
  p="$(ca_expand "$1")"
  if [ -d "$p" ]; then (cd "$p" 2>/dev/null && pwd -P) || printf '%s\n' "$p"; else printf '%s\n' "${p%/}"; fi
}

ca_require_config() {
  [ -f "$CA_ACCOUNTS_FILE" ] || ca_die "missing $CA_ACCOUNTS_FILE (run \`klauds setup\`)"
}

# Prints "default" or the absolute config dir for an account; non-zero if unknown.
ca_account_dir() {
  local want="$1" name dir _
  while read -r name dir _; do
    case "$name" in ""|\#*) continue ;; esac
    if [ "$name" = "$want" ]; then
      if [ "$dir" = "default" ]; then echo default; else ca_expand "$dir"; fi
      return 0
    fi
  done < "$CA_ACCOUNTS_FILE"
  return 1
}

ca_account_names() {
  local name _
  while read -r name _; do
    case "$name" in ""|\#*) continue ;; esac
    echo "$name"
  done < "$CA_ACCOUNTS_FILE"
}

# Resolves the account for a directory. Prints "<account>\t<source>".
# Order: $KLAUDS_ACCOUNT > nearest .klauds-account marker > longest routes prefix > "*" route.
ca_resolve() {
  local dir="$1" d name prefix acct best="" best_len=-1 fallback=""

  if [ -n "${KLAUDS_ACCOUNT:-}" ]; then
    printf '%s\tenv KLAUDS_ACCOUNT\n' "$KLAUDS_ACCOUNT"; return 0
  fi

  d="$dir"
  while :; do
    if [ -f "$d/$CA_MARKER" ]; then
      read -r name _ < "$d/$CA_MARKER" || true
      [ -n "$name" ] && { printf '%s\tmarker %s/%s\n' "$name" "${d%/}" "$CA_MARKER"; return 0; }
    fi
    [ "$d" = "/" ] && break
    d="$(dirname "$d")"
  done

  if [ -f "$CA_ROUTES_FILE" ]; then
    while read -r prefix acct _; do
      case "$prefix" in ""|\#*) continue ;; esac
      if [ "$prefix" = "*" ]; then fallback="$acct"; continue; fi
      prefix="$(ca_canon "$prefix")"
      case "$dir/" in
        "$prefix"/*)
          if [ "${#prefix}" -gt "$best_len" ]; then best="$acct"; best_len="${#prefix}"; fi ;;
      esac
    done < "$CA_ROUTES_FILE"
  fi

  if [ -n "$best" ]; then printf '%s\troute\n' "$best"; return 0; fi
  if [ -n "$fallback" ]; then printf '%s\troute *\n' "$fallback"; return 0; fi
  return 1
}

# Real claude binary on PATH, skipping any entry that resolves to our router.
ca_real_claude() {
  local self="$1" c
  if [ -n "${KLAUDS_REAL_BIN:-}" ]; then echo "$KLAUDS_REAL_BIN"; return 0; fi
  for c in $(type -a -P claude 2>/dev/null); do
    [ "$(readlink -f "$c" 2>/dev/null || echo "$c")" = "$self" ] && continue
    echo "$c"; return 0
  done
  return 1
}

# Identity a host (e.g. Claude Desktop) exports for its own account; wrong for a routed one.
CA_HOST_IDENTITY_VARS="CLAUDE_CODE_USER_EMAIL CLAUDE_CODE_ACCOUNT_UUID CLAUDE_CODE_ORGANIZATION_UUID"

# Exports the environment for an account (unsets CLAUDE_CONFIG_DIR for "default").
ca_apply_account() {
  local acct="$1" dir v
  dir="$(ca_account_dir "$acct")" || ca_die "unknown account '$acct' (see $CA_ACCOUNTS_FILE)"
  for v in $CA_HOST_IDENTITY_VARS; do unset "$v"; done
  if [ "$dir" = "default" ]; then
    unset CLAUDE_CONFIG_DIR
  else
    mkdir -p "$dir"
    export CLAUDE_CONFIG_DIR="$dir"
  fi
  export KLAUDS_ACCOUNT_ACTIVE="$acct"
}

# Path of the .claude.json holding oauthAccount for an account.
ca_state_file() {
  local dir
  dir="$(ca_account_dir "$1")" || return 1
  if [ "$dir" = "default" ]; then echo "$HOME/.claude.json"; else echo "$dir/.claude.json"; fi
}
