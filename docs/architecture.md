# Architecture

lootarr is one process with an embedded web UI and one SQLite database. Integrations are plugins
inside that process.

## Overview

```mermaid
flowchart LR
  user[Browser, apps, assistants, chat] --> api[HTTP server]
  api --> pipeline[Media pipeline]
  pipeline --> db[(SQLite and data folder)]
  pipeline --> out[Outbound HTTP client]
  out --> ext[Indexers, download client, media server, metadata, notifications]
  pipeline --> files[Downloads and library folders]
```

## Parts

| Part | Code | What it does |
|---|---|---|
| Command line | `cmd/lootarr` | serves, checks and exports config, migrates, backs up, restores |
| HTTP server | `internal/api`, `internal/web` | REST API, sign-in, live events, the embedded UI |
| Web UI | `ui/` | Svelte app, built by Vite into a static bundle |
| Kernel | `internal/config`, `store`, `scheduler`, `events`, `health`, `httpx` | settings, database, jobs, event bus, health, outbound requests |
| Pipeline | `internal/app` wires it | joins the media kinds, queue, import and rules |
| Media kinds | `internal/movies`, `tv`, `music`, `books` | library items and their wanted lists |
| Search and decision | `internal/automation`, `parse`, `decide`, `profiles` | finds releases and explains each accept or reject |
| Download and import | `internal/queue`, `importer`, `keeper`, `rotator` | owns downloads, files the result, looks after torrents |
| Plugins | `internal/plugin`, `plugins`, `modules`, `wasm` | built-in and WebAssembly integrations |
| Module sources and SDK | `plugins/`, `sdk/go` | official modules and the kit for writing one |

`site/` holds the public website and `deploy/` the deployment samples.

## From wanted to library

1. You add an item, or a migration brings it in.
2. A search asks the indexers: on add, on release, from the RSS sync, from the backlog job or
   by hand.
3. Each release gets a decision with its reasons.
4. The accepted release goes to the download client.
5. The finished download is imported: hardlink first, copy as fallback.
6. The media server is refreshed and notifications go out.

The media kind's mode decides how far this goes: `disabled`, `shadow` (decide and record only) or
`active`.

## What it talks to

Outbound requests go through one shared client with timeouts, retries and per-host rate limits.

| Service | Built in | As a module |
|---|---|---|
| Indexers | Torznab and Newznab, bundled tracker definitions, other sources in `internal/plugins` | |
| Download clients | qBittorrent, SABnzbd-compatible | Transmission, rTorrent |
| Media server | Plex | |
| Metadata | TMDB, MusicBrainz, Open Library | |
| Notifications | service URLs, ntfy, Pushover, webhooks | |
| Chat | | Telegram |

lootarr also asks BitTorrent trackers for swarm sizes, downloads artwork into its cache, reads the
signed [plugin catalogue](plugins.md#the-catalogue), and can read an existing Sonarr, Radarr, Lidarr
or Prowlarr during a migration. [Federation](federation.md) connects it to other lootarr instances.

## What talks to it

| Entry | Path | Used by |
|---|---|---|
| Web UI | `/` | you, port `8090` by default |
| REST API | `/api/v1` | the UI and scripts |
| Health | `/api/v1/health`, `/api/v1/health/live` | containers and monitors |
| Live events | `/api/v1/events` | the UI (Server-Sent Events) |
| Compatibility API | `/legacy/<app>` | request managers and dashboards |
| MCP | `/mcp` or `lootarr mcp stdio` | AI assistants |

The compatibility API and MCP are off until you switch them on. See the README on the
[compatibility API](../README.md#using-lootarr-with-jellyseerr-or-homepage) and on
[MCP](../README.md#connecting-an-ai-assistant-mcp).

## Data

The data folder (`data.dir`) holds `lootarr.db`, `secret.key`, `logs/`, `backups/`, plugin modules
and the artwork cache. The key decrypts stored secrets, so keep it with the database. Backups hold
both. Downloads and library folders stay outside, and belong on one filesystem so that imports can
be hardlinks.

## Why it is built this way

| Choice | Reason |
|---|---|
| One static binary, one SQLite file | small machines; nothing else to install or operate |
| Pure Go, no cgo | simple cross-compiling for every supported platform |
| One pipeline for all media kinds | one queue, one history and one settings model |
| Modules in a WebAssembly sandbox | add integrations without a new build; limited access |
| Exactly one configuration source per start | it is always clear where a value comes from |
| Automatic actions are named rules | each one can be inspected, tried in dry-run and, where possible, undone |
| Reproducible, signed releases | anyone can [check](../VERIFYING.md) what they run |
