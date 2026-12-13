#!/usr/bin/env bash
# Regenerates THIRD_PARTY_LICENSES.md from the module cache for the exact
# dependency versions pinned in go.mod. Run after changing dependencies:
#
#   make licenses
#
set -euo pipefail

cd "$(dirname "$0")/.."
MODCACHE="$(go env GOMODCACHE)"
OUT="THIRD_PARTY_LICENSES.md"

# Locate a module's license file in the module cache (upper-case letters in
# module paths are escaped as "!" + lower-case, per the module cache layout).
licfile() {
  local mod="$1" ver="$2" esc dir lic
  esc="$(printf '%s' "$mod" | perl -pe 's/([A-Z])/!\l$1/g')"
  dir="$MODCACHE/${esc}@${ver}"
  lic="$(ls "$dir" 2>/dev/null | grep -iE '^(LICENSE|COPYING|LICENCE)(\.md|\.txt)?$' | head -1 || true)"
  [ -n "$lic" ] && [ -f "$dir/$lic" ] && echo "$dir/$lic"
  return 0
}

# Classify a license from its text, so a new dependency is never mislabelled.
lictype() {
  local f
  f="$(licfile "$1" "$2")"
  if [ -z "$f" ]; then echo "Unknown"; return; fi
  if grep -q "Apache License" "$f"; then echo "Apache-2.0"
  elif grep -q "Permission is hereby granted" "$f"; then echo "MIT"
  elif grep -qE "Permission to use, copy, modify, and(/or)? distribute" "$f"; then echo "ISC"
  elif grep -q "Redistribution and use" "$f"; then
    if grep -qiE "Neither the name|names of its contributors|name of the copyright holder" "$f"; then echo "BSD-3-Clause"; else echo "BSD-2-Clause"; fi
  else echo "Unknown"
  fi
}

# Modules actually compiled into the binary (excludes the main module).
# Use a while-read loop for portability (macOS ships bash 3.2 without mapfile).
MODS=()
while IFS= read -r line; do
  [ -n "$line" ] && MODS+=("$line")
done < <(
  go list -deps -f '{{if .Module}}{{.Module.Path}} {{.Module.Version}}{{end}}' ./... \
    | grep -v "^github.com/mertgundoganx/gload" | sort -u
)

{
  echo "# Third-Party Licenses"
  echo ""
  echo "gload is distributed as a compiled binary that statically links the Go"
  echo "libraries listed below. Their licenses (all permissive) require that the"
  echo "original copyright and permission notices be preserved in distributions."
  echo "This file reproduces those notices in full."
  echo ""
  echo "Regenerate with \`make licenses\` after changing dependencies."
  echo ""
  echo "## Summary"
  echo ""
  echo "| Module | Version | License |"
  echo "|---|---|---|"
  for entry in "${MODS[@]}"; do
    mod="${entry%% *}"; ver="${entry##* }"
    echo "| \`$mod\` | $ver | $(lictype "$mod" "$ver") |"
  done
  echo ""
  echo "---"
  echo ""
  for entry in "${MODS[@]}"; do
    mod="${entry%% *}"; ver="${entry##* }"
    lic="$(licfile "$mod" "$ver")"
    echo "## $mod"
    echo ""
    echo "Version: $ver — License: $(lictype "$mod" "$ver")"
    echo ""
    if [ -n "$lic" ]; then
      echo '```'
      cat "$lic"
      echo '```'
    else
      echo "> License file not found in module cache; run \`go mod download $mod\`."
    fi
    echo ""
  done
} > "$OUT"

echo "Wrote $OUT ($(grep -c '^## ' "$OUT") sections)."
