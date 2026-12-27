# Documentation

Start with the [project README](../README.md): what lootarr is, how to install it and how to
connect other tools to it.

## Run it

- [Install](../README.md#install): binary or container.
- [Deployment samples](../deploy/README.md): Compose, Kubernetes, systemd, NAS and more.
- [Verifying a release](../VERIFYING.md): checksums, attestations, signature, rebuild.
- [Build from source](../README.md#build-from-source).

## How it is built

- [Architecture](architecture.md): parts, data, outside services and the reasons behind them.

## Operate it

- [Configuration reference](configuration.md): every setting with its default.
- [Settings in the web UI](settings.md): how the UI and the config file live together.
- [Logs, backups and restore](backups-and-logs.md).
- [Automation rules](automation.md): what lootarr does on its own, and undo.
- [Changelog](../CHANGELOG.md): read it before upgrading.
- [Security policy](../SECURITY.md): reporting and supported versions.

## Use it

- [Library: recycle area and unmapped files](library.md).
- [Torrents: archive, removal after import and cleanup](torrents.md).
- [Federation](federation.md): several instances sharing what they want.
- [Calendar feed](calendar-feed.md).

## Extend it

- [Plugin modules](plugins.md): install, limits and how to write one.
- [Telegram bot](../plugins/telegram/README.md).
- [Direct-play quality profiles](../plugins/direct-play-profiles/README.md).
- [Transmission](../plugins/transmission/README.md) and [rTorrent](../plugins/rtorrent/README.md)
  download clients.

## Words used here

| Word | Meaning |
|---|---|
| Item | One thing in your library that lootarr looks after, such as a movie, a series or an album. |
| Monitored | lootarr searches for this item. |
| Release | One offer of an item on an indexer. |
| Decision | Accept or reject for a release, with the reasons. |
| Grab | Sending an accepted release to a download client. |
| Import | Filing a finished download into the library. |
| Quality profile | Which qualities you accept for an item and where upgrades stop. |
| Cutoff | The quality at which upgrades stop. |
| Custom format | A named set of matching conditions that a profile can score. |
| Blocklist | Releases that lootarr will not grab again. |
| Shadow mode | A media kind is decided and recorded, and your download client and files stay untouched. |
| Rule | A named automatic action, such as a clean-up, with its own mode. |
| Plugin module | A WebAssembly file that adds an integration at run time. |
| Peer | Another lootarr instance that shares wanted lists with this one. |
