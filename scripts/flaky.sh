#!/usr/bin/env bash
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.
# Find flaky tests: build one package's test binary once (with -race), run it n times, and list
# every test that failed in any run with its failure count.
# Usage (through just): just test flaky <package> [n] [test-regexp]
# Exit: 0 when every run passed, 1 when any test failed (flaky or always), 2 on usage errors.
set -euo pipefail
pkg="${1:?usage: just test flaky <package> [n] [test-regexp]}" n="${2:-20}" run="${3:-}"
[[ "$n" =~ ^[1-9][0-9]*$ ]] || { echo "flaky: n must be a positive number" >&2; exit 2; }
dirs="$(go list -f '{{.Dir}}' "$pkg")"
[ "$(wc -l <<<"$dirs" | tr -d " ")" = 1 ] || { echo "flaky: one package at a time ($pkg matches several)" >&2; exit 2; }
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
go test -race -c -o "$tmp/pkg.test" "$pkg"
[ -x "$tmp/pkg.test" ] || { echo "flaky: $pkg has no tests"; exit 0; }
args=(-test.count=1 -test.timeout="${FLAKY_TIMEOUT:-900s}")
[ -z "$run" ] || args+=(-test.run "$run")
failed_runs=0
for i in $(seq 1 "$n"); do
  if (cd "$dirs" && "$tmp/pkg.test" "${args[@]}" >"$tmp/run-$i.log" 2>&1); then
    printf '.'
  else
    printf 'F'; failed_runs=$((failed_runs + 1))
    # A timeout panic names no "--- FAIL" line: record it under the test that was running.
    { grep -oE -- '--- FAIL: [^ ]+' "$tmp/run-$i.log" | sed 's/--- FAIL: //'
      grep -q '^panic: test timed out' "$tmp/run-$i.log" && echo "(timeout) $(grep -A2 '^running tests:' "$tmp/run-$i.log" | sed -n '2p' | awk '{print $1}')"
    } | sort -u >>"$tmp/failures" || true
    cp "$tmp/run-$i.log" "${FLAKY_LOGS:-$tmp}/flaky-run-$i.log" 2>/dev/null || true
  fi
done
echo
if [ "$failed_runs" = 0 ]; then echo "flaky: $pkg passed $n of $n runs"; exit 0; fi
echo "flaky: $pkg failed $failed_runs of $n runs"
sort "$tmp/failures" | uniq -c | sort -rn | awk -v n="$n" '{ c = $1; $1 = ""; printf "  %-60s failed %d/%d%s\n", substr($0, 2), c, n, (c < n ? "  (flaky)" : "") }'
echo "keep the failing logs with FLAKY_LOGS=<dir>"
exit 1
