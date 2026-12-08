#!/usr/bin/env bash
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Footprint budget gate: binary size and idle memory. Usage: scripts/budget.sh [binary]
#   1. binary size
#   2. idle RSS of an empty install (Linux only; other systems count shared pages differently)
#   3. idle RSS with federation on (three unreachable peers) against the same 5 000-movie library
#      with federation off, after the one-time first capture: the difference is the federation's
#      share and must stay within 4 MiB
set -euo pipefail
bin="${1:-$(ls -t bin/lootarr-* 2>/dev/null | head -1)}"
max_bin_mib=30
max_idle_mib=40
fed_extra_kb=$((4 * 1024))
settle_s=20
size=$(wc -c < "$bin")
mib=$(( size / 1048576 ))
echo "binary $bin: ${mib} MiB (budget ${max_bin_mib} MiB)"
[ "$mib" -le "$max_bin_mib" ] || { echo "FAIL: binary over budget" >&2; exit 1; }

work=$(mktemp -d)
pid=""
stop() { [ -z "$pid" ] || { kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; pid=""; }; }
trap 'stop; rm -rf "$work"' EXIT

# idle_rss_kb <data-dir> [lootarr flags...] starts the server, lets it settle and prints its RSS in KiB.
idle_rss_kb() {
  local dir=$1; shift
  "$bin" --data.dir="$dir" --server.address=127.0.0.1:0 "$@" >"$dir/server.log" 2>&1 & pid=$!
  sleep "$settle_s"
  kill -0 "$pid" 2>/dev/null || { cat "$dir/server.log" >&2; echo "FAIL: lootarr exited during the idle run" >&2; exit 1; }
  ps -o rss= -p "$pid" | tr -d ' '
  stop
}

if [ "$(uname -s)" = Linux ] && [ -x "$bin" ]; then
  mkdir "$work/empty"
  rss_kb=$(idle_rss_kb "$work/empty")
  echo "idle RSS: $((rss_kb/1024)) MiB (budget ${max_idle_mib} MiB)"
  [ "$rss_kb" -le $((max_idle_mib*1024)) ] || { echo "FAIL: idle RSS over budget" >&2; exit 1; }
fi

# Federation run: the same fixture library, federation off and on.
go build -o "$work/budgetfixture" ./scripts/budgetfixture
mkdir "$work/fixture"
"$work/budgetfixture" "$work/fixture" 5000
fed_flags=(--federation.enabled=true --federation.node.id=budget --federation.node.name=Budget)
for peer in pa pb pc; { # closed local ports: every peer is unreachable
  fed_flags+=(--federation.peers.$peer.url=https://127.0.0.1:1 --federation.peers.$peer.token=budget-token-$peer-0123456789abcdef
    --federation.peers.$peer.kinds.0=movie)
}
cp -R "$work/fixture" "$work/plain"; cp -R "$work/fixture" "$work/fed"
plain_kb=$(idle_rss_kb "$work/plain")
# The first start captures the whole library once; the budget is for a running federation, so the
# gate measures the next start on the same data and only reports the first one.
first_kb=$(idle_rss_kb "$work/fed" "${fed_flags[@]}")
fed_kb=$(idle_rss_kb "$work/fed" "${fed_flags[@]}")
echo "first start with federation (one-time library capture): $((first_kb/1024)) MiB (${first_kb} KiB)"
echo "idle RSS, 5000 movies: $((plain_kb/1024)) MiB plain, $((fed_kb/1024)) MiB with federation on 3 unreachable peers (${plain_kb} KiB, ${fed_kb} KiB; budget +$((fed_extra_kb/1024)) MiB)"
[ "$fed_kb" -le $((plain_kb + fed_extra_kb)) ] || {
  echo "FAIL: federation adds $(( (fed_kb - plain_kb) / 1024 )) MiB idle RSS, budget $((fed_extra_kb/1024)) MiB" >&2; exit 1; }
