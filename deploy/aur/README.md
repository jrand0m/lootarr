# Arch Linux (AUR `lootarr-bin`)

[`PKGBUILD`](PKGBUILD) packages the release binary with the hardened systemd unit and the
`lootarr` system user from [`../systemd`](../systemd); those three files are published next
to the PKGBUILD in the AUR repository. The binary hashes come from the release
`SHA256SUMS`; the local-file hashes are checked by `just deploy validate aur` (refresh them
with `updpkgsums` after changing `../systemd`).

**Prerequisites**: Arch Linux (x86_64 or aarch64), `base-devel`.

```sh
cp ../systemd/lootarr.service ../systemd/lootarr.sysusers ../systemd/lootarr.yml .
makepkg -si                       # or, once published: yay -S lootarr-bin
sudo systemctl enable --now lootarr
```

**Data**: `/var/lib/lootarr`; config `/etc/lootarr/lootarr.yml` (kept on upgrade).

**Upgrade**: bump `pkgver` and the hashes (`updpkgsums`), `makepkg -si`, or let your AUR
helper do it.

**Backup**: stop the service, archive `/var/lib/lootarr`, start it again.
