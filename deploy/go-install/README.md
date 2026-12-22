# Go toolchain (`go install`)

The Go counterpart of `cargo install`: builds lootarr from source into `$(go env GOPATH)/bin`.

**Prerequisites**: Go (the version in [`go.mod`](../../go.mod)); for the web UI also Node.js
(the version in [`.tool-versions`](../../.tool-versions)).

```sh
CGO_ENABLED=0 go install -trimpath github.com/jrand0m/lootarr/cmd/lootarr@v0.16.1
lootarr --data.dir="$HOME/.local/share/lootarr"
```

The web UI bundle is built by Node.js and is not part of the Go module, so this binary
serves the API, health endpoint and integrations without the browser UI. For the full
binary, build from a checkout:

```sh
git clone https://github.com/jrand0m/lootarr && cd lootarr
git checkout v0.16.1
just setup all && just build all       # bin/lootarr-<os>-<arch>, UI embedded
```

Or take the release archive, which always has the UI.

Run it as a service with [`../systemd`](../systemd) (Linux) or [`../launchd`](../launchd)
(macOS).

**Data**: whatever `--data.dir` (or `data.dir` in the config file) names.

**Upgrade**: run the same `go install` with the new version.

**Backup**: stop lootarr and archive the data directory.
