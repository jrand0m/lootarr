# Deploying lootarr

Pick your platform, copy the sample, set the media path and start it. Every sample runs
lootarr unprivileged (uid/gid 65532 in containers, a dedicated `lootarr` user natively),
with a read-only root filesystem and tmpfs `/tmp` where the platform allows, no
capabilities, a health check on `GET /api/v1/health` (`lootarr healthcheck` in
containers; it counts a server that is still backing up or migrating its database as
alive, `lootarr healthcheck ready` waits for it to be ready), a restart policy and a pinned version. Secrets are only ever references
(`${env:NAME}`, `${file:/path}`) to environment variables, Docker/Kubernetes secrets or
systemd credentials.

| Platform | Sample | One command |
|---|---|---|
| Docker | [`docker/`](docker) | `MEDIA_DIR=/srv/media docker/run.sh` |
| Docker Compose | [`compose/`](compose) (also with qBittorrent) | `docker compose up -d` |
| Kubernetes, Helm | [`helm/`](helm) | `helm install lootarr deploy/helm/lootarr -n lootarr --create-namespace` |
| Kubernetes, Kustomize | [`kubernetes/`](kubernetes) | `kubectl apply -k deploy/kubernetes/base` |
| Linux, systemd | [`systemd/`](systemd) | `systemctl enable --now lootarr` |
| Podman, rootless | [`podman/`](podman) | `systemctl --user start lootarr` |
| Debian, Fedora, Alpine packages | [`packages/`](packages) | `apt install ./lootarr_*.deb` |
| Homebrew (macOS, Linux) | [`homebrew/`](homebrew) | `brew install jrand0m/tap/lootarr` |
| Windows (Scoop, winget, service) | [`windows/`](windows) | `scoop install -g …/lootarr.json; lootarr service install` |
| macOS, launchd | [`launchd/`](launchd) | `launchctl bootstrap gui/$(id -u) …plist` |
| From source (`go install`) | [`go-install/`](go-install) | `go install github.com/jrand0m/lootarr/cmd/lootarr@v0.17.0` |
| Unraid | [`unraid/`](unraid) | Docker → Add Container → lootarr |
| Synology, TrueNAS SCALE, QNAP, UGREEN | [`nas/`](nas) | paste `nas/compose.yml` as a project |
| Docker Swarm | [`swarm/`](swarm) | `docker stack deploy -c stack.yml lootarr` |
| HashiCorp Nomad | [`nomad/`](nomad) | `nomad job run lootarr.nomad.hcl` |
| Arch Linux (AUR) | [`aur/`](aur) | `makepkg -si` |
| Proxmox VE (LXC) | [`proxmox/`](proxmox) | `bash lootarr-lxc.sh` on the host |
| NixOS (flake) | [`nixos/`](nixos) | `services.lootarr.enable = true;` |
| Ansible | [`ansible/`](ansible) | `ansible-playbook -i inventory.ini playbook.yml` |
| Portainer, CasaOS, Umbrel | [`appstores/`](appstores) | add the template / app store, install lootarr |

| Default | Container | Native |
|---|---|---|
| Port | 8090 | 8090 |
| Data | `/data` | `/var/lib/lootarr` |
| Config | `/etc/lootarr/lootarr.yml` | `/etc/lootarr/lootarr.yml` |
| User | 65532:65532 | `lootarr` |
| Media | `/media`, read-write (read-only for shadow mode) | your path |

Configuration: a config file is the only source when present, so samples that embed one
mark which settings are generated from `lootarr config defaults --format=yaml`;
[`lootarr.example.yml`](lootarr.example.yml) lists every option. Without a file lootarr runs
on its defaults (or `LOOTARR_*` variables) and is configured in the web UI.

Downloads and the library belong on **one filesystem**, mounted at the **same path** in
lootarr and the download client, so imports are hardlinks.

Check the samples: `just deploy validate all` (lint, render, dry-run; tools that are not
installed are skipped) and `just deploy smoke <docker|compose|helm|kubernetes|podman|packages|proxmox>`.
`just release pins <vX.Y.Z>` moves every sample, checksums included, to a published release.
