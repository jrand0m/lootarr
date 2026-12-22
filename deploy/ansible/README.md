# Ansible

The [`lootarr`](roles/lootarr) role installs lootarr in one of two modes:

- **binary** (default): downloads the release archive for the host's architecture, checks it
  against the pinned SHA-256, installs `/usr/local/bin/lootarr`, a `lootarr` system user,
  `/etc/lootarr/lootarr.yml` (validated by `lootarr config validate` before it is written)
  and the hardened unit from [`../systemd/lootarr.service`](../systemd/lootarr.service) with a
  drop-in for the binary path, media path and environment file.
- **container**: runs the pinned image under Docker as uid 65532 with a read-only root
  filesystem, no capabilities, tmpfs `/tmp`, a memory limit and the health check (needs the
  `community.docker` collection, see [`requirements.yml`](requirements.yml)).

Both are idempotent: a second run changes nothing, and a change to the config or the
version restarts lootarr.

**Prerequisites**: Ansible 2.15+; target hosts with systemd (binary) or Docker (container),
amd64 or arm64.

```sh
cd deploy/ansible
printf '[lootarr]\nmediaserver.example.com\n' > inventory.ini
ansible-galaxy collection install -r requirements.yml    # container mode only
ansible-playbook -i inventory.ini playbook.yml
```

Open `http://<host>:8090`.

| Variable | Default | |
|---|---|---|
| `lootarr_install_mode` | `binary` | or `container` |
| `lootarr_version` | `0.16.1` | with `lootarr_archive_sha256` for the binary |
| `lootarr_port` | `8090` | |
| `lootarr_media_dir` | `/srv/media` | downloads and library, one filesystem; `/media` in the container |
| `lootarr_media_readonly` | `false` | shadow mode |
| `lootarr_config` | `{}` | merged into `lootarr.yml`; `lootarr config defaults --format=yaml` lists every key |
| `lootarr_env` | `{}` | values for `${env:NAME}` references, in `/etc/lootarr/lootarr.env` (0600); keep them in Ansible Vault |
| `lootarr_user` / `lootarr_group` | `lootarr` | binary mode; a shared media group lets lootarr write the library |
| `lootarr_service_manage` | `true` | `false` installs without starting (hosts without systemd) |

**Data**: `/var/lib/lootarr` (binary) or the `lootarr-data` Docker volume (container).

**Upgrade**: raise `lootarr_version` (and the checksums, from the release's `SHA256SUMS`) and
run the playbook again.

**Backup**: stop lootarr, archive the data directory or volume, start it again.

**Test**: `ansible-lint` in this directory; `molecule test` in `roles/lootarr` runs binary mode
in a Debian container (Docker and the molecule Docker driver required).
