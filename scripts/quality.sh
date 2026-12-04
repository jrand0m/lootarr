#!/usr/bin/env bash
# Quality gate: coverage × complexity (CRAP) per function for Go packages.
# CRAP(f) = comp(f)^2 * (1 - cov(f))^3 + comp(f); fail when any function >= 10.
set -euo pipefail
# Use the pinned toolchain through mise when it is installed, plain go otherwise (CI).
run() { if command -v mise >/dev/null 2>&1; then mise exec -- "$@"; else "$@"; fi; }
# Quiet on success; on failure show the failing tests with their output,
# without the passing packages' summary lines.
out=$(mktemp)
trap 'rm -f "$out"' EXIT
if ! run go test -short -coverprofile=coverage.out ./cmd/... ./internal/... >"$out" 2>&1; then
	grep -Ev '^(ok|\?) |^[[:space:]]+[^[:space:]]+[[:space:]]+coverage: [0-9.]+% of statements$' "$out" >&2 || cat "$out" >&2
	exit 1
fi
run go run ./scripts/crap -profile coverage.out -max 10
