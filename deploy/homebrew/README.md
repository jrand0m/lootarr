# Homebrew (macOS, Linux)

[`lootarr.rb`](lootarr.rb) installs the release binary for your platform and registers a
`brew services` service (launchd on macOS, systemd user unit on Linux) running as your
user.

**Prerequisites**: Homebrew 4+.

```sh
brew install jrand0m/tap/lootarr
brew services start lootarr
```

Open http://localhost:8090. From a checkout, without the tap:
`brew install --formula deploy/homebrew/lootarr.rb`.

**Config**: `$(brew --prefix)/etc/lootarr/lootarr.yml` (generated from
`lootarr config defaults --format=yaml`, data dir under Homebrew's `var`).

**Data**: `$(brew --prefix)/var/lootarr`; log `$(brew --prefix)/var/log/lootarr.log`.

**Upgrade**: `brew upgrade lootarr && brew services restart lootarr`.

**Backup**:

```sh
brew services stop lootarr
tar -czf lootarr-data.tgz -C "$(brew --prefix)/var/lootarr" .
brew services start lootarr
```
