# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# lootarr — all project interaction goes through just.
# Convention: just <domain> <subdomain> <targets…> <options>

set shell := ["bash", "-euo", "pipefail", "-c"]
set positional-arguments

x := "mise exec --"

default:
    @just --list --unsorted

# ── setup ────────────────────────────────────────────────────────────────────
# just setup [all|tools|ui|go]
setup target="all":
    #!/usr/bin/env bash
    set -euo pipefail
    r() { for i in 1 2 3 4 5; do "$@" && return 0; echo "retry $i…" >&2; sleep $((i*5)); done; return 1; }
    case "{{target}}" in
      tools) r mise install ;;
      go)    r {{x}} go mod download ;;
      ui)    cd ui && r {{x}} npm ci --no-audit --no-fund ;;
      all)   just setup tools; just setup go; just setup ui ;;
      *) echo "unknown target {{target}} (all|tools|go|ui)"; exit 2 ;;
    esac

# ── build ────────────────────────────────────────────────────────────────────
# just build [all|ui|go|storybook|image|release] [os/arch]   e.g. just build go linux/arm64
# just build plugins [id|all]   reproducible plugin modules (<id>-<version>.wasm + manifest) in dist/plugins/
# (release: the six archives, plugin modules and the OCI image in dist/, built in the pinned builder)
build target="all" platform="":
    #!/usr/bin/env bash
    set -euo pipefail
    platform="{{platform}}"
    # version, commit, tag, build date and dirty flag of this checkout
    set -a; eval "$(scripts/release.sh env)"; set +a
    case "{{target}}" in
      ui)
        cd ui && {{x}} npm run build ;;
      storybook)
        cd ui && {{x}} npm run build-storybook ;;
      go)
        plat="{{platform}}"; [ -z "$plat" ] && plat="$({{x}} go env GOOS)/$({{x}} go env GOARCH)"
        os="${plat%/*}"; arch="${plat#*/}"
        mkdir -p bin
        out="bin/lootarr-${os}-${arch}"
        {{x}} scripts/gobuild.sh "$os" "$arch" "$out"
        ls -lh "$out" ;;
      plugins)
        {{x}} scripts/plugins.sh build dist/plugins "${platform:-all}" ;;
      all)
        just build ui; just build go {{platform}} ;;
      image)
        docker buildx build --platform "${platform:-linux/amd64,linux/arm64}" \
          --build-arg VERSION --build-arg COMMIT --build-arg TAG --build-arg DIRTY --build-arg SOURCE_DATE_EPOCH -t lootarr:dev . ;;
      release)
        PLATFORMS="${platform:-linux/amd64,linux/arm64}" scripts/release.sh build dist ;;
      *) echo "unknown target {{target}} (all|ui|go|storybook|image|release|plugins)"; exit 2 ;;
    esac

# ── verify ───────────────────────────────────────────────────────────────────
# just verify release <tag>        rebuild a published release; identical / first difference per artifact
# just verify rebuild [ref]        build twice from scratch and compare (default: this working tree)
# just verify compare <dir> <dir>  compare two build outputs (archives/ and image/ in each)
verify target ref="" other="":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{target}}" in
      release) [ -n "{{ref}}" ] || { echo "usage: just verify release <tag>"; exit 2; }; scripts/release.sh verify "{{ref}}" ;;
      rebuild) scripts/release.sh twice "{{ref}}" ;;
      compare) scripts/release.sh compare "{{ref}}" "{{other}}" ;;
      *) echo "unknown target {{target}} (release|rebuild|compare)"; exit 2 ;;
    esac

# ── run ──────────────────────────────────────────────────────────────────────
# just run [dev|ui|storybook]
run target="dev":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{target}}" in
      dev)       mkdir -p data && {{x}} go run ./cmd/lootarr --data.dir=./data ;;
      ui)        cd ui && {{x}} npm run dev ;;
      storybook) cd ui && {{x}} npm run storybook ;;
      *) echo "unknown target {{target}} (dev|ui|storybook)"; exit 2 ;;
    esac

# ── test ─────────────────────────────────────────────────────────────────────
# just test [fast|full|go|ui|budget] [package-pattern]
# just test flaky <package> [n] [test-regexp]   run a package's tests n times (default 20) under -race, one
#                                              run at a time, and list every test that failed in any run
# just test container [docker|podman]   build the image and run it unprivileged, any-uid and read-only
# go, full and flaky are heavy: they hold one machine-wide lock, so they run one at a time
# (scripts/heavy.sh; GATE_LOCK picks the lock file, GATE_LOAD_MAX=<n> also waits for load <= n).
# just test go: package parallelism -p=max(3, workers) unless GOFLAGS sets -p; a package that only
# timed out is run again alone with -p=1 before it counts as failed (scripts/gotest.sh).
test kind="fast" pkg="./..." n="20" run="":
    #!/usr/bin/env bash
    set -euo pipefail
    [ -n "${GATE_LOCK_HELD:-}" ] || case "{{kind}}" in
      go|full|flaky) exec scripts/heavy.sh just test "$@" ;;
    esac
    case "{{kind}}" in
      fast)   {{x}} go test -short -timeout 300s {{pkg}} ;;
      go)     {{x}} scripts/gotest.sh {{pkg}} ;;
      flaky)  scripts/flaky.sh "{{pkg}}" "{{n}}" "{{run}}" ;;
      ui)     cd ui && {{x}} npm run test ;;
      budget) just build go && scripts/budget.sh ;;
      full)   just test go; just test ui; just test budget ;;
      container)
        engine="{{pkg}}"; [ "$engine" = "./..." ] && engine=docker
        set -a; eval "$(scripts/release.sh env)"; set +a
        "$engine" build --build-arg VERSION --build-arg COMMIT --build-arg TAG --build-arg DIRTY --build-arg SOURCE_DATE_EPOCH \
          -t lootarr:container-test .
        scripts/container-test.sh lootarr:container-test "$engine" ;;
      *) echo "unknown kind {{kind}} (fast|full|go|flaky|ui|budget|container)"; exit 2 ;;
    esac

# ── fixtures ─────────────────────────────────────────────────────────────────
# just fixtures [check|update] [chat]   the chat bot's rendered messages (internal/chat/testdata/messages):
#                                       check fails on stale, missing or orphaned ones; update rewrites them
fixtures action="check" target="chat":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{target}}" in
      chat) ;;
      *) echo "usage: just fixtures [check|update] [chat]"; exit 2 ;;
    esac
    run=(-run 'TestMessageFixtures|TestFixtureMarks|TestEveryMessageTypeHasFixtures|TestFixturesUseMarksWhere|TestHandlesAreOnlyCode')
    case "{{action}}" in
      check)  {{x}} go test -count=1 ./internal/chat/ "${run[@]}" ;;
      update) {{x}} go test -count=1 ./internal/chat/ "${run[@]}" -update ;;
      *) echo "usage: just fixtures [check|update] [chat]"; exit 2 ;;
    esac

# ── site ─────────────────────────────────────────────────────────────────────
# just site [dev|build|check|preview|setup]   the public website in site/ (static files in site/dist/site)
# SITE_BASE=/lootarr/ just site build         build for a sub-path (the Pages workflow sets it)
site action="dev":
    #!/usr/bin/env bash
    set -euo pipefail
    r() { for i in 1 2 3 4 5; do "$@" && return 0; echo "retry $i…" >&2; sleep $((i*5)); done; return 1; }
    [ "{{action}}" = setup ] || [ -d site/node_modules ] || just site setup
    cd site
    case "{{action}}" in
      setup)   r {{x}} npm ci --no-audit --no-fund ;;
      dev)     {{x}} npm run dev ;;                                # http://localhost:5190
      build)   {{x}} npm run build ;;
      preview) {{x}} npm run build && {{x}} npm run preview ;;     # http://localhost:5191
      check)   {{x}} npm run check && {{x}} npm run test && {{x}} npm run build ;;
      *) echo "unknown action {{action}} (dev|build|check|preview|setup)"; exit 2 ;;
    esac

# ── docs ─────────────────────────────────────────────────────────────────────
# just docs [config] [out-dir]   regenerate the configuration reference and example file
docs target="config" out=".":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{target}}" in
      config)
        mkdir -p "{{out}}/docs" "{{out}}/deploy"
        {{x}} go run ./cmd/lootarr config defaults --format=markdown > "{{out}}/docs/configuration.md"
        {{x}} go run ./cmd/lootarr config defaults --format=yaml > "{{out}}/deploy/lootarr.example.yml" ;;
      *) echo "unknown target {{target}} (config)"; exit 2 ;;
    esac

# ── lint ─────────────────────────────────────────────────────────────────────
# just lint [all|go|ui|docs|quality|docker|headers]   headers: every source file carries the copyright and licence notice
lint target="all":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{target}}" in
      go)      test -z "$({{x}} gofmt -l cmd internal sdk plugins)" || { {{x}} gofmt -l cmd internal sdk plugins; exit 1; }; {{x}} go vet ./... ;;
      ui)      scripts/lint-ui-html.sh ui/src; cd ui && {{x}} npm run check ;;
      docs)
        tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
        just docs config "$tmp"
        for f in docs/configuration.md deploy/lootarr.example.yml; do
          diff -u "$f" "$tmp/$f" || { echo "$f is out of date: run just docs config"; exit 1; }
        done ;;
      quality) scripts/quality.sh ;;
      docker)  {{x}} scripts/dockerfile-paths.sh ;;
      headers) scripts/headers.sh check ;;
      all)     just lint go; just lint ui; just lint docs; just lint docker; just lint headers ;;
      *) echo "unknown target {{target}} (all|go|ui|docs|quality|docker|headers)"; exit 2 ;;
    esac

# ── deploy ───────────────────────────────────────────────────────────────────
# just deploy [validate|smoke] [all|<target>]   e.g. just deploy validate helm, just deploy smoke compose
deploy action="validate" target="all":
    {{x}} scripts/deploy-samples.sh {{action}} {{target}}

# ── release ──────────────────────────────────────────────────────────────────
# just release pins <vX.Y.Z> [SHA256SUMS]   move every deploy/ sample to a published release
# just release deps                         build tool pins (nfpm, BuildKit): consistent and current
release action version="" sums="":
    #!/usr/bin/env bash
    set -euo pipefail
    case "{{action}}" in
      pins) scripts/pins.sh "{{version}}" {{sums}} ;;
      deps) scripts/release.sh deps ;;
      *) echo "unknown action {{action}} (pins|deps)"; exit 2 ;;
    esac
