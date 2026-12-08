#!/usr/bin/env bash
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Every source file in the repository opens with the copyright and licence notice
# (in its own comment syntax, within the first lines; after a shebang, a Dockerfile
# parser directive or an XML/HTML prolog).
# Usage: scripts/headers.sh [check|list]
#   check   list the files without the notice and fail when there are any (default)
#   list    print every file that must carry the notice
# Skipped: formats without comments (JSON, Markdown, text, images), lockfiles, generated
# files, test fixtures under testdata/ and built assets.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

# Generated files: rewritten by a command, so the notice would not survive regeneration.
generated='^(deploy/lootarr\.example\.yml|ui/src/lib/components/atoms/BrandMark/marks\.ts|ui/src/telegram/dist/.*)$'
skipped='(^|/)(testdata|node_modules|dist)/'
sources='\.(go|ts|mts|js|mjs|svelte|css|sh|sql|ya?ml|toml|html|xml|plist|nix|hcl|rb|ps1|tpl|j2|service|sysusers|container|volume|cfg)$|(^|/)(Dockerfile|justfile|Makefile|PKGBUILD)$'

# Extensionless executables (init scripts) count as sources when they start with a shebang.
is_script() { case "$(basename "$1")" in *.*) return 1 ;; esac; [ "$(head -c 2 "$1")" = '#!' ]; }

files() {
  git ls-files --cached --others --exclude-standard | while read -r f; do
    [ -f "$f" ] || continue
    if [[ "$f" =~ $generated || "$f" =~ $skipped ]]; then continue; fi
    if [[ "$f" =~ $sources ]] || is_script "$f"; then
      head -n 5 "$f" | grep -qE 'Code generated .* DO NOT EDIT' || echo "$f"
    fi
  done
}

has_notice() {
  local top; top="$(head -n 20 "$1")"
  grep -qE 'Copyright \(c\) [0-9]{4}(-[0-9]{4})? jrand0m\. All rights reserved\.' <<<"$top" &&
    grep -qF 'Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).' <<<"$top" &&
    grep -qF 'Copying this code or making clean-room copies of this product is forbidden.' <<<"$top"
}

case "${1:-check}" in
  list) files ;;
  check)
    missing=0
    while read -r f; do has_notice "$f" || { echo "missing licence notice: $f"; missing=$((missing + 1)); }; done < <(files)
    if [ "$missing" -gt 0 ]; then
      echo "FAIL: $missing file(s) lack the copyright and licence notice; copy it from a file of the same type"
      exit 1
    fi
    echo "ok: every source file carries the licence notice" ;;
  *) echo "usage: scripts/headers.sh [check|list]"; exit 2 ;;
esac
