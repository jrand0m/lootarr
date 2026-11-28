# macOS launchd (plain binary)

A LaunchAgent that starts lootarr at login as your user and restarts it if it exits with
an error. With Homebrew, prefer [`../homebrew`](../homebrew) (`brew services`).

**Prerequisites**: macOS 13+; the `lootarr-darwin-arm64` (Apple silicon) or
`lootarr-darwin-amd64` (Intel) release archive, unpacked.

```sh
mkdir -p ~/.local/bin ~/.config/lootarr "$HOME/Library/Application Support/lootarr"
install -m 0755 lootarr ~/.local/bin/lootarr
xattr -d com.apple.quarantine ~/.local/bin/lootarr 2>/dev/null || true
sed "s#__HOME__#$HOME#g" lootarr.yml > ~/.config/lootarr/lootarr.yml
sed "s#__HOME__#$HOME#g" com.github.jrand0m.lootarr.plist > ~/Library/LaunchAgents/com.github.jrand0m.lootarr.plist
launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/com.github.jrand0m.lootarr.plist
```

Open http://localhost:8090. Log: `~/Library/Logs/lootarr.log`.

**Config**: [`lootarr.yml`](lootarr.yml), generated from `lootarr config defaults --format=yaml`.

**Data**: `~/Library/Application Support/lootarr`.

**Upgrade**: replace `~/.local/bin/lootarr`, then
`launchctl kickstart -k "gui/$(id -u)/com.github.jrand0m.lootarr"`.

**Backup**:

```sh
launchctl bootout "gui/$(id -u)/com.github.jrand0m.lootarr"
tar -czf lootarr-data.tgz -C "$HOME/Library/Application Support/lootarr" .
launchctl bootstrap "gui/$(id -u)" ~/Library/LaunchAgents/com.github.jrand0m.lootarr.plist
```
