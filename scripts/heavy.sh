#!/usr/bin/env bash
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.
# Run a heavy command (the -race suite, repeated test runs) under ONE machine-wide lock, and only
# while the machine has room for it: timing-sensitive tests and parallel suites fight over the same
# cores otherwise. The just recipes that run something heavy go through here.
# Usage: scripts/heavy.sh <command…>        e.g. scripts/heavy.sh go test -race ./...
#        scripts/heavy.sh workers           print the worker count a run would get now
#
#   GATE_LOCK        lock file (default ~/.cache/gate-lock/heavy.lock, shared with other tools
#                    that use the same convention)
#   GATE_LOAD_MAX    opt-in: wait while the 1-min load average is above this (e.g. 20 for 2 × 10
#                    cores); unset = no load wait, the lock alone serialises heavy runs
#   GATE_LOAD_WAIT   give up after waiting this many seconds for the load to drop (default 3600)
#   GATE_LOAD_POLL   seconds between load checks (default 30)
# Exports to the command: GATE_LOCK_HELD (nested calls run straight through), GATE_WORKERS
# (max(1, cores/2 − load/cores)).
# Lock tool: /usr/bin/lockf (macOS), flock (Linux), else a mkdir lock with a stale-pid check.
# Re-entrant: a command already under the lock (GATE_LOCK_HELD, or a parent process holding the
# lock file, such as a lockf/flock wrapper) runs without taking it again.
set -euo pipefail
self="$(cd "$(dirname "$0")" && pwd)/$(basename "$0")"
lock="${GATE_LOCK:-$HOME/.cache/gate-lock/heavy.lock}"

cores() { getconf _NPROCESSORS_ONLN 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 2; }
load1() { # 1-minute load average; GATE_LOAD_CMD overrides (tests)
  if [ -n "${GATE_LOAD_CMD:-}" ]; then eval "$GATE_LOAD_CMD"; return; fi
  if [ -r /proc/loadavg ]; then cut -d' ' -f1 /proc/loadavg; else sysctl -n vm.loadavg | tr -d '{}' | awk '{print $1}'; fi
}
workers() { # max(1, cores/2 − load/cores), integers
  awk -v c="$(cores)" -v l="$(load1)" 'BEGIN { w = int(c / 2 - l / c); print (w < 1 ? 1 : w) }'
}

wait_for_room() {
  [ -n "${GATE_LOAD_MAX:-}" ] || return 0
  local max="$GATE_LOAD_MAX" limit="${GATE_LOAD_WAIT:-3600}" poll="${GATE_LOAD_POLL:-30}" waited=0 l
  while l="$(load1)"; awk -v l="$l" -v m="$max" 'BEGIN { exit !(l > m) }'; do
    [ "$waited" -lt "$limit" ] || { echo "heavy: load $l stayed above $max for ${limit}s; refusing to start" >&2; exit 75; }
    [ "$waited" -gt 0 ] || echo "heavy: load $l is above $max (GATE_LOAD_MAX); waiting…" >&2
    sleep "$poll"; waited=$(( waited + poll ))
  done
}

run_locked() { # runs with the lock held
  wait_for_room
  GATE_WORKERS="$(workers)"; export GATE_WORKERS GATE_LOCK_HELD="$lock"
  echo "heavy: running with $GATE_WORKERS workers (load $(load1), $(cores) cores): $*" >&2
  exec "$@"
}

ancestor_holds() { # a parent process has the lock file open (lockf/flock keep it open while the child runs)
  command -v lsof >/dev/null && [ -e "$lock" ] || return 1
  local holders p; holders=" $(lsof -t -- "$lock" 2>/dev/null | tr '\n' ' ') "
  [ "$holders" != "  " ] || return 1
  p=$PPID
  while [ -n "$p" ] && [ "$p" -gt 1 ]; do
    case "$holders" in *" $p "*) return 0 ;; esac
    p="$(ps -o ppid= -p "$p" 2>/dev/null | tr -d ' ')"
  done
  return 1
}

case "${1:-}" in
  "") echo "usage: scripts/heavy.sh <command…> | workers" >&2; exit 2 ;;
  workers) workers; exit 0 ;;
  --locked) shift; run_locked "$@" ;;
esac

if [ "${GATE_LOCK_HELD:-}" = "$lock" ] || ancestor_holds; then
  GATE_LOCK_HELD="$lock" GATE_WORKERS="${GATE_WORKERS:-$(workers)}" exec "$@"
fi
mkdir -p "$(dirname "$lock")"
# A link to a lock file whose folder is gone (a cleared temp dir) is dropped and recreated.
if [ -L "$lock" ] && [ ! -e "$lock" ] && ! (: >>"$lock") 2>/dev/null; then rm -f "$lock"; fi
echo "heavy: waiting for $lock" >&2
if [ -x /usr/bin/lockf ] && [ -z "${GATE_LOCK_TOOL:-}" ] || [ "${GATE_LOCK_TOOL:-}" = lockf ]; then
  exec /usr/bin/lockf -k "$lock" "$self" --locked "$@"
elif command -v flock >/dev/null && [ -z "${GATE_LOCK_TOOL:-}" ] || [ "${GATE_LOCK_TOOL:-}" = flock ]; then
  exec flock "$lock" "$self" --locked "$@"
fi
# Portable fallback: a lock directory next to the file, owned by this pid until it exits.
until mkdir "$lock.d" 2>/dev/null; do
  pid="$(cat "$lock.d/pid" 2>/dev/null || true)"
  if [ -n "$pid" ] && ! kill -0 "$pid" 2>/dev/null; then rm -rf "$lock.d"; continue; fi
  sleep 5
done
echo $$ >"$lock.d/pid"
trap 'rm -rf "$lock.d"' EXIT
"$self" --locked "$@"
