#!/usr/bin/env bash
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.
# The race-detector suite with coverage (just test go), tolerant of a busy machine:
# - package parallelism defaults to -p=max(3, GATE_WORKERS) unless GOFLAGS already sets -p;
# - a package that failed only by timing out (a timeout panic, no failed test) is run again alone
#   with -p=1; it counts as failed only when that run fails too. Real test failures never rerun.
# Usage: scripts/gotest.sh <package-pattern>
set -uo pipefail
pkg="${1:-./...}"
case " ${GOFLAGS:-} " in
  *" -p="*) ;;
  *) w="${GATE_WORKERS:-3}"; [ "$w" -ge 3 ] 2>/dev/null || w=3; export GOFLAGS="${GOFLAGS:+$GOFLAGS }-p=$w" ;;
esac
log="$(mktemp)"; trap 'rm -f "$log"' EXIT
echo "go test: GOFLAGS=$GOFLAGS" >&2
go test -race -timeout 900s -coverprofile=coverage.out "$pkg" 2>&1 | tee "$log"
rc=${PIPESTATUS[0]}
[ "$rc" != 0 ] || exit 0
# Output of each package is printed in one piece, ending with its "FAIL<TAB>pkg" line.
mapfile -t timed_out < <(awk '
  /^panic: test timed out/ { t = 1 }
  /^--- FAIL: / { f = 1 }
  /^(ok|FAIL|\?)[ \t]+[^ \t]+/ { if ($1 == "FAIL" && NF >= 2 && t && !f) print $2; t = 0; f = 0 }
' "$log" | sort -u)
failed="$(grep -cE '^FAIL[[:space:]]+[^[:space:]]+[[:space:]]' "$log" || true)"
if [ "${#timed_out[@]}" = 0 ] || [ "${#timed_out[@]}" != "$failed" ] || grep -qE '^(# |.*build failed)' "$log"; then
  exit "$rc"   # a real failure (or a build error): no reruns
fi
echo "go test: ${timed_out[*]} only timed out; running each again alone (-p=1)" >&2
GOFLAGS="$(sed -E 's/(^| )-p=[0-9]+//g' <<<"$GOFLAGS") -p=1"; export GOFLAGS
for p in "${timed_out[@]}"; do
  go test -race -timeout 900s -coverprofile="$log.cov" "$p" || { echo "go test: $p failed again alone" >&2; exit 1; }
  # Add its coverage to the suite's profile (same mode; the profile header is not repeated).
  [ ! -s "$log.cov" ] || { [ -s coverage.out ] || head -1 "$log.cov" >coverage.out; tail -n +2 "$log.cov" >>coverage.out; }
  rm -f "$log.cov"
done
echo "go test: the packages that timed out pass alone" >&2
exit 0
