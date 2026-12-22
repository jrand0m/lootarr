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
#   4. database size of 1 000 archived torrents on the same library: the records (magnet, files,
#      identity check) within 5 MiB and their 50 KiB .torrent files within 100 MiB
#   5. idle memory with those 1 000 torrents against the same library without them: the live Go heap
#      within 1 MiB everywhere, RSS within 1 MiB on Linux (macOS reports its physical footprint)
#   6. idle memory with books on against the same library plus 10 000 book entries with books off:
#      the live Go heap within 2 MiB everywhere, RSS within 2 MiB on Linux, each the median of
#      three starts per side
set -euo pipefail
bin="${1:-$(ls -t bin/lootarr-* 2>/dev/null | head -1)}"
max_bin_mib=36
max_idle_mib=40
fed_extra_kb=$((4 * 1024))
torrents=1000
max_records_kib=$((5 * 1024))
max_metadata_kib=$((100 * 1024))
archive_extra_kb=1024
settle_s=20
size=$(wc -c < "$bin")
mib=$(( size / 1048576 ))
echo "binary $bin: ${mib} MiB (budget ${max_bin_mib} MiB)"
[ "$mib" -le "$max_bin_mib" ] || { echo "FAIL: binary over budget" >&2; exit 1; }

work=$(mktemp -d)
pid=""
stop() { [ -z "$pid" ] || { kill "$pid" 2>/dev/null || true; wait "$pid" 2>/dev/null || true; pid=""; }; }
trap 'stop; rm -rf "$work"' EXIT

# idle_rss_kb <data-dir> [lootarr flags...] starts the server, lets it settle and prints its RSS in KiB
# (or what the probe function named by $probe prints for its pid and data dir).
idle_rss_kb() {
  local dir=$1; shift
  "$bin" --data.dir="$dir" --server.address=127.0.0.1:0 "$@" >"$dir/server.log" 2>&1 & pid=$!
  sleep "$settle_s"
  kill -0 "$pid" 2>/dev/null || { cat "$dir/server.log" >&2; echo "FAIL: lootarr exited during the idle run" >&2; exit 1; }
  "${probe:-rss_kb}" "$pid" "$dir"
  stop
}
rss_kb() {
  local dir=$1 kb least="" i; shift
  "$bin" --data.dir="$dir" --server.address=127.0.0.1:0 "$@" >"$dir/server.log" 2>&1 & pid=$!
  sleep "$settle_s"
  kill -0 "$pid" 2>/dev/null || { cat "$dir/server.log" >&2; echo "FAIL: lootarr exited during the idle run" >&2; exit 1; }
  for ((i = 0; i < ${samples:-1}; i++)); do
    if [ "$i" -gt 0 ]; then sleep 1; fi
    kb=$("${probe:-rss_kb}" "$pid")
    if [ -z "$least" ] || [ "$kb" -lt "$least" ]; then least=$kb; fi
  done
  echo "$least"
  stop
}
rss_kb() { ps -o rss= -p "$1" | tr -d ' '; }
# footprint_kb <pid> prints the physical footprint in KiB: on macOS, RSS shrinks as the system compresses
# an idle process's pages under memory pressure, the footprint counts them, so it holds still.
footprint_kb() {
  footprint -f bytes --noCategories -p "$1" 2>/dev/null | awk '$1 == "phys_footprint:" { printf "%d\n", $2 / 1024 }'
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

# Torrent archive: the same library with 1 000 torrent records, without and with their .torrent files.
# db_kib <data-dir> prints the database size in KiB, its write-ahead log included.
db_kib() {
  local f bytes=0
  for f in "$1/lootarr.db" "$1/lootarr.db-wal"; do
    if [ -f "$f" ]; then bytes=$((bytes + $(wc -c < "$f"))); fi
  done
  echo $((bytes / 1024))
}
"$work/budgetfixture" -torrents "$torrents" -metadata=false "$work/records" 5000
"$work/budgetfixture" -torrents "$torrents" "$work/archive" 5000
base_kib=$(db_kib "$work/fixture")
records_kib=$(( $(db_kib "$work/records") - base_kib ))
metadata_kib=$(( $(db_kib "$work/archive") - base_kib - records_kib ))
echo "database, ${torrents} torrents: records ${records_kib} KiB (budget $((max_records_kib/1024)) MiB), .torrent files $((metadata_kib/1024)) MiB (${metadata_kib} KiB; budget $((max_metadata_kib/1024)) MiB)"
[ "$records_kib" -le "$max_records_kib" ] || { echo "FAIL: torrent records over budget" >&2; exit 1; }
[ "$metadata_kib" -le "$max_metadata_kib" ] || { echo "FAIL: torrent metadata over budget" >&2; exit 1; }
# Without and with the torrents back to back on fresh copies. Two readings: the process's memory (RSS
# on Linux; on macOS the physical footprint, reported only: it moves by several MiB between identical
# runs) and the Go heap still live after the server's last collection (the runtime's GC trace), which
# is what the archive would grow if anything held records or .torrent files.
archive_probe() {
  local live
  live=$(grep '^gc ' "$2/server.log" | tail -1 | sed -nE 's/.*->([0-9]+) MB, [0-9]+ MB goal.*/\1/p')
  [ -n "$live" ] || { echo "FAIL: no garbage collection traced during the idle run" >&2; exit 1; }
  echo "$("$mem" "$1") $live"
}
mem=rss_kb mem_name="idle RSS"
if [ "$(uname -s)" = Darwin ]; then mem=footprint_kb mem_name="idle footprint"; fi
cp -R "$work/fixture" "$work/bare"
bare=$(GODEBUG=gctrace=1 probe=archive_probe idle_rss_kb "$work/bare")
archive=$(GODEBUG=gctrace=1 probe=archive_probe idle_rss_kb "$work/archive")
read -r bare_kb bare_heap <<<"$bare"
read -r archive_kb archive_heap <<<"$archive"
echo "${mem_name}, 5000 movies: $((bare_kb/1024)) MiB without torrents, $((archive_kb/1024)) MiB with ${torrents} archived torrents (${bare_kb} KiB, ${archive_kb} KiB, $((archive_kb - bare_kb)) KiB difference; budget +$((archive_extra_kb/1024)) MiB$([ "$mem" = rss_kb ] || echo ', not gated on macOS'))"
echo "live Go heap after the last collection, 5000 movies: ${bare_heap} MB without torrents, ${archive_heap} MB with ${torrents} archived torrents (budget +$((archive_extra_kb/1024)) MiB)"
[ "$archive_heap" -le $((bare_heap + archive_extra_kb / 1024)) ] || {
  echo "FAIL: ${torrents} archived torrents add $((archive_heap - bare_heap)) MB of live heap, budget $((archive_extra_kb/1024)) MiB" >&2; exit 1; }
[ "$mem" != rss_kb ] || [ "$archive_kb" -le $((bare_kb + archive_extra_kb)) ] || {
  echo "FAIL: ${torrents} archived torrents add $((archive_kb - bare_kb)) KiB ${mem_name}, budget ${archive_extra_kb} KiB" >&2; exit 1; }

# Books run: the same 5 000 movies plus 500 authors, 5 000 works and 10 000 book entries, books on.
# The wanted index of the books must stay within 2 MiB of the library with books off: the live Go heap
# everywhere, RSS on Linux (macOS reports its physical footprint), read as for the torrent archive.
# Identical starts differ by 1-3 MiB of RSS, so each side is the median of three starts. All six run
# side by side on their own copies: both sides see the same load and it takes one settling time.
book_extra_kb=$((2 * 1024))
book_starts=3
# median <column> <file...> prints the middle value of one column over the files.
median() {
  local column=$1; shift
  awk -v c="$column" '{ print $c }' "$@" | sort -n | sed -n "$(( ($# + 1) / 2 ))p"
}
"$work/budgetfixture" -books "$work/books" 5000
starts=()
for ((i = 1; i <= book_starts; i++)); do
  for side in off on; do cp -R "$work/books" "$work/books-$side-$i"; done
done
for ((i = 1; i <= book_starts; i++)); do
  GODEBUG=gctrace=1 probe=archive_probe idle_rss_kb "$work/books-off-$i" >"$work/off-$i.probe" & starts+=($!)
  GODEBUG=gctrace=1 probe=archive_probe idle_rss_kb "$work/books-on-$i" --mediaKinds.book.mode=active >"$work/on-$i.probe" & starts+=($!)
done
failed=""
for start in "${starts[@]}"; do wait "$start" || failed=1; done # every start ends before a failure does
[ -z "$failed" ] || { echo "FAIL: a books run did not finish" >&2; exit 1; }
off_kb=$(median 1 "$work"/off-*.probe) off_heap=$(median 2 "$work"/off-*.probe)
on_kb=$(median 1 "$work"/on-*.probe) on_heap=$(median 2 "$work"/on-*.probe)
for side in off on; do echo "books $side, each start (KiB, live MB): $(paste -sd, "$work"/$side-*.probe | tr '\n' ' ')"; done
echo "${mem_name}, 5000 movies + 10000 book entries, median of ${book_starts} starts: $((off_kb/1024)) MiB books off, $((on_kb/1024)) MiB books on (${off_kb} KiB, ${on_kb} KiB; budget +$((book_extra_kb/1024)) MiB$([ "$mem" = rss_kb ] || echo ', not gated on macOS'))"
echo "live Go heap after the last collection, 5000 movies + 10000 book entries, median of ${book_starts} starts: ${off_heap} MB books off, ${on_heap} MB books on (budget +$((book_extra_kb/1024)) MiB)"
[ "$on_heap" -le $((off_heap + book_extra_kb / 1024)) ] || {
  echo "FAIL: books add $((on_heap - off_heap)) MB of live heap, budget $((book_extra_kb/1024)) MiB" >&2; exit 1; }
[ "$mem" != rss_kb ] || [ "$on_kb" -le $((off_kb + book_extra_kb)) ] || {
  echo "FAIL: books add $((on_kb - off_kb)) KiB ${mem_name}, budget ${book_extra_kb} KiB" >&2; exit 1; }
