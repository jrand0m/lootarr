# Linux packages (.deb, .rpm, .apk)

Built with [nfpm](https://nfpm.goreleaser.com) from the release binary
([`nfpm.yaml`](nfpm.yaml)). Each package installs:

| Path | What |
|---|---|
| `/usr/bin/lootarr` | the static binary |
| `/etc/lootarr/lootarr.yml` | default config (kept when edited) from [`../systemd/lootarr.yml`](../systemd/lootarr.yml) |
| `/etc/lootarr/secrets/` | root-only directory for `LoadCredential=` files |
| `/usr/lib/systemd/system/lootarr.service` + `/usr/lib/sysusers.d/lootarr.conf` | hardened unit and system user (deb, rpm) |
| `/etc/init.d/lootarr` | OpenRC service (apk) |

The `lootarr` system user is created on install. The service is not started on first
install; upgrades restart it when it was running. Removal stops it and keeps
`/var/lib/lootarr`.

**Prerequisites**: Debian/Ubuntu, Fedora/RHEL/openSUSE or Alpine on amd64 or arm64.

```sh
sudo apt install ./lootarr_0.17.0_amd64.deb          # Debian, Ubuntu
sudo dnf install ./lootarr-0.17.0-1.x86_64.rpm       # Fedora, RHEL
sudo apk add --allow-untrusted ./lootarr_0.17.0_x86_64.apk   # Alpine
sudo systemctl enable --now lootarr                 # Alpine: rc-update add lootarr && rc-service lootarr start
```

Open http://localhost:8090. Media paths, groups and secrets: see
[`../systemd/README.md`](../systemd/README.md).

**Data**: `/var/lib/lootarr`.

**Upgrade**: install the newer package the same way.

**Backup**: stop the service, archive `/var/lib/lootarr`, start it again.

**Building locally** (from the repository root):

```sh
just build go linux/amd64
install -D bin/lootarr-linux-amd64 dist/package/lootarr
VERSION=0.17.0 ARCH=amd64 nfpm package --config deploy/packages/nfpm.yaml --packager deb --target dist/
```

Releases build the packages in the same pinned builder as the archives (`just build release`), so they are reproducible and listed in `SHA256SUMS` with provenance and SBOM attestations.
