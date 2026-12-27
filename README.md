<p align="center">
  <img src="docs/assets/banner.png" alt="Pixel-art scene at sunset: a pirate seen from behind raises his cutlass as a plank and grappling lines bridge the gap to a sailing ship whose deck holds heaps of gold and an open chest, with the word lootarr in gold letters">
</p>

<p align="center">
  <a href="https://github.com/jrand0m/lootarr/actions/workflows/ci.yml"><img src="https://github.com/jrand0m/lootarr/actions/workflows/ci.yml/badge.svg?branch=master" alt="CI status"></a>
  <a href="https://github.com/jrand0m/lootarr/actions/workflows/security.yml"><img src="https://github.com/jrand0m/lootarr/actions/workflows/security.yml/badge.svg?branch=master" alt="Security checks status"></a>
  <a href="https://github.com/jrand0m/lootarr/releases/latest"><img src="docs/assets/badges/release.svg" alt="Latest release"></a>
  <a href="LICENSE"><img src="docs/assets/badges/license.svg" alt="License: PolyForm Strict 1.0.0"></a>
  <a href="go.mod"><img src="docs/assets/badges/go.svg" alt="Built with Go"></a>
  <a href="https://github.com/jrand0m/lootarr/pkgs/container/lootarr"><img src="docs/assets/badges/ghcr.svg" alt="Container image on ghcr.io"></a>
  <a href="https://jrand0m.github.io/lootarr/"><img src="docs/assets/badges/website.svg" alt="Website"></a>
</p>
<p align="center">
  <a href="VERIFYING.md"><img src="docs/assets/badges/reproducible.svg" alt="Reproducible builds"></a>
  <a href="VERIFYING.md"><img src="docs/assets/badges/cosign.svg" alt="Image signed with cosign"></a>
  <a href="VERIFYING.md"><img src="docs/assets/badges/provenance.svg" alt="SLSA provenance and SBOM attestations"></a>
</p>

# lootarr

**A compact media automation server, compiled to native code for the machine it runs on.**

It is for people who run a media library at home, on a Raspberry Pi, a NAS or a small VPS.
You run your own copy. It is released and in development, before 1.0: get it from the
[releases](https://github.com/jrand0m/lootarr/releases) page. All pages are listed in the
[documentation index](docs/README.md); [`docs/architecture.md`](docs/architecture.md) shows how it
is built.

lootarr watches for the movies, series, music and books you want, searches your indexers, sends the best
release to your download client, and files the result into your library: renamed,
hardlinked and announced to your media server. Indexer management, quality decisions,
downloads, imports and notifications live in **one process with one SQLite file**.

Running the usual set of separate managed-runtime applications for this costs about a
gigabyte of RAM. lootarr does the same job in a single static binary that idles
**under 50 MiB**, which leaves a Raspberry Pi, a NAS or a small VPS free for everything else.

| | lootarr |
|---|---|
| Idle memory | 36 MiB RSS empty, 44 MiB with 5 000 movies |
| Busy (real library, ~700 torrents in the client) | ~110 MiB RSS |
| Binary | one static file, 28–31 MiB, web UI embedded |
| Container image | ~12 MB compressed, linux/amd64 and linux/arm64 |
| Runtime dependencies | none: no runtime, interpreter or database server |
| Storage | one SQLite file plus one key file |
| Platforms | Linux, macOS, Windows on x86_64 and arm64 |

## Features

- **Movies and TV**: add from TMDB, automatic search on add and on release, season packs as
  one grab, upgrades within your quality profile, RSS sync, interactive search that shows
  *why* each release was accepted or rejected, manual grab with confirmation for overrides.
- **Music**: artists, albums and tracks from MusicBrainz, with the same search, decisions and
  import.
- **Books**: ebooks and audiobooks by author, with book metadata from Open Library. This kind
  starts switched off (`mediaKinds.book.mode`).
- **Indexers**: Torznab/Newznab and built-in tracker definitions, health tracking, back-off
  on failing indexers.
- **Download clients**: qBittorrent and SABnzbd-compatible clients built in, others as plugin
  modules; live queue with pause, resume, priority and remove, and stalled torrents rotated
  out for ones that move.
- **Migration**: reads an existing Sonarr, Radarr, Lidarr or Prowlarr (library, queue,
  history, profiles, custom formats, naming, indexers) and shows the plan before writing.
- **Chat bot**: a Telegram bot for status, search, priorities and health.
- **Import**: hardlink-first import (copy fallback), naming templates, upgrades move the old
  file to a recycle folder, media-server refresh (Plex).
- **Safety**: releases whose payload contains executables (`.exe`, `.scr`, …) are removed,
  blocklisted and searched again automatically, before anything reaches your library.
- **Notifications**: shoutrrr-style service URLs (ntfy, Pushover, Telegram, Discord,
  e-mail, …), with a lean native build that ships only ntfy, Pushover and webhooks.
- **Shadow mode**: per media kind, lootarr can decide everything and record what it
  *would* grab without touching your download client or files. Use it to try lootarr next
  to an existing setup.
- **Plugins**: indexers, download clients, metadata sources, media servers and notifiers
  are plugins with typed settings. The web UI renders their forms from the plugin manifest.
- **Live web UI**: pushed updates over Server-Sent Events, no polling. Under 100 KiB
  gzipped on first load.

Movies, TV, music and books are supported. Books are the newest and start switched off.

## Install

### Binaries

Download the archive for your platform from the [releases](https://github.com/jrand0m/lootarr/releases) page and unpack it.

```bash
./lootarr --data.dir=./data          # then open http://localhost:8090
```

### Verifying a release

Every release is reproducible: anyone can rebuild a tag and get the same bytes. Each
release ships `SHA256SUMS`, an SBOM per archive and per image platform, and
build-provenance attestations; the image also carries a keyless cosign signature.

```bash
sha256sum -c SHA256SUMS --ignore-missing
gh attestation verify lootarr-linux-arm64.tar.gz --repo jrand0m/lootarr
gh attestation verify oci://ghcr.io/jrand0m/lootarr:v1.2.3 --repo jrand0m/lootarr
cosign verify ghcr.io/jrand0m/lootarr:v1.2.3 \
  --certificate-identity-regexp '^https://github.com/jrand0m/lootarr/' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com
just verify release v1.2.3       # rebuild from source and compare byte for byte
```

[`VERIFYING.md`](VERIFYING.md) explains each step, including the rebuild with
plain `docker` and no other tools. `lootarr version --json` and System › About show which
commit a running binary was built from.

### Container

```bash
docker run -d --name lootarr -p 8090:8090 \
  -v lootarr-data:/data -v /srv/media:/media \
  ghcr.io/jrand0m/lootarr:latest
```

The image is `scratch` plus the binary, CA roots and a non-root user (uid 65532), about
12 MB compressed, for `linux/amd64` and `linux/arm64`. Mount downloads and library on **one
filesystem** at the same path your download client sees, so imports are hardlinks
instead of copies. See [`deploy/`](deploy) for Compose, Kubernetes, systemd and more.

When the download client sees the same folders under other paths (another host, or a
container with different mounts), give it a `pathMap`: one `remote=local` entry per
folder, for example `/downloads=/media/downloads`. Its connection test warns when a
save folder it reports cannot be found here.

## Configuration

Configuration has exactly one source per start, chosen in this order:

1. a YAML file: `--configFile=/etc/lootarr/lootarr.yml` (watched; most sections apply live);
2. command-line arguments: `--indexers.myindexer.type=torznab --indexers.myindexer.url=…`;
3. environment variables: `LOOTARR_INDEXERS_MYINDEXER_TYPE=torznab`;
4. built-in defaults.

The three forms map one to one, and `lootarr config export --format=yaml|env` converts
between them. Secrets are never written in plain text: use `${env:NAME}` or
`${file:/run/secrets/name}` references.

Every setting, with its default, its argument and variable forms and a short explanation, is
listed in [`docs/configuration.md`](docs/configuration.md).
[`deploy/lootarr.example.yml`](deploy/lootarr.example.yml) is a commented file holding every
default, ready to copy and edit.

Download clients, notifications, media servers and metadata providers can also be added in the
web UI; [`docs/settings.md`](docs/settings.md) covers how they live beside the config file.

Several instances can share what they want: [`docs/federation.md`](docs/federation.md) covers peers,
tokens, membership modes, download hints and fetching files from a peer.
How lootarr keeps every torrent's magnet, lets imported torrents leave the client and clears the
backlog is in [`docs/torrents.md`](docs/torrents.md).

What the automation rules do, their modes, Run now and the 30-day undo are in
[`docs/automation.md`](docs/automation.md).

Episodes and release dates can appear in your own calendar app: [`docs/calendar-feed.md`](docs/calendar-feed.md)
covers subscribing, what the address grants and how to end it.

lootarr keeps a rotating log file and weekly backups in the data folder; System › Logs and
System › Backups show them, and [`docs/backups-and-logs.md`](docs/backups-and-logs.md) covers
what an archive holds, retention and restoring one.

```bash
lootarr config defaults          # every setting, its default and what it does
lootarr config defaults --format=yaml > lootarr.yml   # the same as a commented config file
lootarr config validate --plan   # check a config and print what it would change
lootarr config schema            # every key, its type and default as JSON Schema
lootarr healthcheck              # exit status for container health checks
```

Forgot the admin password? Pipe a new one in; the running server keeps going and every
session is signed out:

```bash
printf '%s\n' "$NEW_PASSWORD" | lootarr admin reset-password      # add --username=… to rename
printf '%s\n' "$NEW_PASSWORD" | docker exec -i lootarr /lootarr admin reset-password
```

## Plugin modules

Download clients that are not built in can be added as sandboxed WebAssembly modules, without a
new lootarr build: drop the `.wasm` file into `<data>/plugins` or run `lootarr plugin load
mymodule.wasm`. `lootarr plugin list|test|unload|rollback` manage them. How to write one with the
Go SDK, the limits and the settings rules are in [`docs/plugins.md`](docs/plugins.md).

## Using lootarr with Jellyseerr or Homepage

lootarr can answer the parts of the Sonarr, Radarr, Lidarr and Prowlarr APIs that request
managers and dashboards use, so those tools work without changes. Each one is off until you
switch it on (the section applies live):

```yaml
legacy:
  sonarr:   { enabled: true }   # TV:      /legacy/sonarr   (API v3)
  radarr:   { enabled: true }   # movies:  /legacy/radarr   (API v3)
  lidarr:   { enabled: true }   # music:   /legacy/lidarr   (API v1, read-only)
  prowlarr: { enabled: true }   # indexers: /legacy/prowlarr (API v1, read-only)
```

or `--legacy.sonarr.enabled=true` / `LOOTARR_LEGACY_SONARR_ENABLED=true`. Then point the tool
at the matching base URL and use lootarr's API key (Settings › General, or
`GET /api/v1/auth/apikey`):

- **Jellyseerr**: add a Sonarr server with URL base `/legacy/sonarr` and a Radarr server with
  URL base `/legacy/radarr` on lootarr's host and port (`8090` by default), with lootarr's API
  key. Behind a base path, prefix it: `/lootarr/legacy/sonarr`.
- **Homepage**: widgets of type `sonarr`, `radarr`, `lidarr` and `prowlarr` with
  `url: http://lootarr:8090/legacy/<app>` and `key:` set to lootarr's API key.

Requests go through the same TV, movie and queue services as lootarr's own UI, so adding a
series here behaves exactly like adding it in the UI, shadow mode included. Only the endpoints
these tools use are implemented; anything else under `/legacy` answers 404.

## Connecting an AI assistant (MCP)

lootarr speaks the [Model Context Protocol](https://modelcontextprotocol.io), so an AI
assistant can answer "what's downloading?" or "is anything unhealthy?" and, when you allow it,
request a movie, a show, an album or a single track. It is off until you switch it on (the
section applies live):

```yaml
mcp:
  enabled: true
  scope: read          # read: only tools that change nothing; write: requests, searches, monitoring
  # tools: [find_media, request_status, get_health]   # expose only these
  # rateLimit: 60      # calls per minute per key; 0 = unlimited
  # allowedOrigins: ["http://localhost:6274"]          # browser-based clients, e.g. MCP Inspector
```

**Over HTTP** (Streamable HTTP): point the client at `http://<host>:8090/mcp` (behind a base
path, `/lootarr/mcp`) and send an API key as `Authorization: Bearer <key>` or `X-Api-Key`.
Use the main API key, or issue a **read-only key** that can only call read tools:
`GET /api/v1/auth/apikey/readonly` (created on first call; `POST …/readonly/rotate` replaces it,
`DELETE /api/v1/auth/apikey/readonly` revokes it). The read-only key opens nothing but `/mcp`.

**Over stdio** for a local agent: run `lootarr mcp stdio` with the same configuration as the
server (for example `--configFile=/etc/lootarr/lootarr.yml`). While the server is running it
relays to the server's endpoint with the stored API key; otherwise it runs lootarr in-process
for the session. Nothing new listens on the network either way. A desktop client entry looks
like:

```json
{ "mcpServers": { "lootarr": { "command": "lootarr", "args": ["mcp", "stdio", "--configFile=/etc/lootarr/lootarr.yml"] } } }
```

Tools: `find_media`, `request_movie`, `request_show`, `request_music` (artist, album or track —
a track is requested as the album, EP or single that holds it), `request_book`,
`request_status`, `cancel_request`, `search_library`, `get_item`, `list_wanted`,
`get_calendar`, `get_history`, `get_health`, `search_releases` (preview, never grabs),
`list_profiles`, `list_root_folders`, `set_monitored`, `start_search` and `rescan_item`.
Download clients: `list_downloaders`, `get_queue`, `get_download`, `test_downloader`,
`pause_download`, `resume_download`, `set_download_priority`, `recheck_download`,
`reannounce_download`, `set_download_category`, `remove_download`, `retry_import`,
`pause_all`, `resume_all`, `set_speed_limits`, `toggle_alt_speed` and `grab_release` (a release
from `search_releases`). A client without a capability answers `unsupported`; in shadow mode
a downloader write is recorded and not sent.
Health checks: `test_indexer` (refused while the indexer waits out a rate limit) and
`check_root_folders`; with `test_downloader` they need only read scope, and every call is kept in
History with the `reason` given.
Prioritised downloads: `list_priorities`, `prioritize_download`, `stop_priority`,
`answer_priority`, `list_priority_releases` and `grab_priority_release` (see below).
Torrents: `list_torrent_archive`, `get_torrent`, `torrent_cleanup`, `confirm_torrent_cleanup`,
`redownload_release`, `list_redownload_offers` and `answer_redownload_offer`.
Resources: `lootarr://queue`, `lootarr://health` and `lootarr://item/{kind}/{id}`, with
change notifications for subscribers.

Every tool goes through the same services as the UI (a kind in shadow mode records decisions
and grabs nothing; a disabled kind is refused with the reason). Tools that change anything are
marked as such, so the client asks you first, and need `scope: write` plus the main key. Every
call is recorded in History as `mcp.called` with the client name, tool, arguments (secrets
redacted) and outcome. Lists are paged (50 items by default).

## Build from source

Requirements: Go and Node.js (versions in `.tool-versions`) and [`just`](https://github.com/casey/just).

```bash
just setup                       # Go modules and UI dependencies
just build all                   # UI bundle + native binary in bin/
just build go linux/arm64        # cross-compile: linux|darwin|windows × amd64|arm64 (also armv7)
just test full                   # Go tests with -race, UI tests, size and memory budget
just run dev                     # serve on :8090 with ./data
just run storybook               # the component library
```

Builds are `CGO_ENABLED=0`, so cross-compiling needs no C toolchain. Release builds run in
a pinned builder (Docker with BuildKit): `just build release` writes the archives, packages and
the image to `dist/`, and `just verify rebuild` builds twice from scratch and compares.

## Project status

Young. Movies, TV and music work end to end, along with migration from existing
installations and the compatibility API for third-party tools. Books arrived in v0.17.0. Expect
breaking changes to the configuration and database until 1.0; read the
[changelog](CHANGELOG.md) before upgrading.

## Contributors

Thanks to everyone who has contributed to lootarr:

- [fossilized](https://github.com/fossilized)
- [maksymx](https://github.com/maksymx)
- L. Shapirov
- [ITProfeska](https://github.com/ITProfeska)

## License

Copyright (c) 2026 jrand0m. All rights reserved.

The source is published for reading and for verifying the releases built from it, under the
[PolyForm Strict License 1.0.0](LICENSE). The licence permits using lootarr for personal and
other noncommercial purposes as it describes.

Copying this code, in whole or in part, is forbidden. Making clean-room or "white room"
re-implementations of this product is forbidden as well.