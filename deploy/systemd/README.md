# systemd (native binary)

`lootarr.service` runs the static binary as the dedicated `lootarr` system user with
systemd's sandbox: read-only system (`ProtectSystem=strict`), no home directories, private
`/tmp` and devices, no capabilities, a system-call allow-list, and write access only to
`/var/lib/lootarr` and the media path. The `.deb`, `.rpm` and `.apk` packages install
these same files.

**Prerequisites**: Linux with systemd 250+; the release archive for your architecture.

```sh
sudo install -m 0755 lootarr /usr/bin/lootarr
sudo install -m 0644 lootarr.sysusers /usr/lib/sysusers.d/lootarr.conf && sudo systemd-sysusers
sudo install -d -m 0755 /etc/lootarr
sudo install -m 0640 -g lootarr lootarr.yml /etc/lootarr/lootarr.yml
sudo install -m 0644 lootarr.service /etc/systemd/system/lootarr.service
sudo systemctl daemon-reload && sudo systemctl enable --now lootarr
```

Open http://localhost:8090. Logs: `journalctl -u lootarr -f`. Health:
`lootarr healthcheck --configFile=/etc/lootarr/lootarr.yml`.

**Local changes** go in a drop-in (`sudo systemctl edit lootarr`), for example another
media path or a shared group:

```ini
[Service]
ReadWritePaths=/mnt/media
SupplementaryGroups=media
```

**Secrets**: put each in a root-only file under `/etc/lootarr/secrets/`, add
`LoadCredential=name:/etc/lootarr/secrets/name`, and reference it in `lootarr.yml` as
`${file:/run/credentials/lootarr.service/name}`.

**Config**: [`lootarr.yml`](lootarr.yml), generated from
`lootarr config defaults --format=yaml` with `data.dir: /var/lib/lootarr`.

**Data**: `/var/lib/lootarr`.

**Upgrade**: replace `/usr/bin/lootarr` and `sudo systemctl restart lootarr` (packages do
this for you).

**Backup**:

```sh
sudo systemctl stop lootarr
sudo tar -czf lootarr-data.tgz -C /var/lib/lootarr .
sudo systemctl start lootarr
```
