# NixOS (flake)

[`flake.nix`](flake.nix) packages the release binary for Linux and macOS (amd64, arm64),
pinned to the archive checksums from the release's `SHA256SUMS`, and provides the
`services.lootarr` NixOS module ([`module.nix`](module.nix)): a dedicated `lootarr` user,
the state directory `/var/lib/lootarr`, `/etc/lootarr/lootarr.yml` generated from Nix and
the same systemd sandbox as [`../systemd/lootarr.service`](../systemd/lootarr.service).

**Prerequisites**: NixOS 25.05 or later with flakes enabled.

```nix
# flake.nix of your system
{
  inputs.lootarr.url = "github:jrand0m/lootarr?dir=deploy/nixos";
  outputs = { nixpkgs, lootarr, ... }: {
    nixosConfigurations.myhost = nixpkgs.lib.nixosSystem {
      system = "x86_64-linux";
      modules = [
        lootarr.nixosModules.default
        {
          services.lootarr = {
            enable = true;
            openFirewall = true;
            mediaPaths = [ "/srv/media" ];      # downloads + library, one filesystem
            group = "media";                     # a group that may write it (create it yourself)
            credentials.tmdb_api_key = "/run/secrets/tmdb_api_key";
            settings.metadata.tmdb = {
              type = "tmdb";
              apiKey = "\${file:/run/credentials/lootarr.service/tmdb_api_key}";
            };
          };
        }
      ];
    };
  };
}
```

`nixos-rebuild switch`, then open http://localhost:8090. Without a NixOS system:
`nix run github:jrand0m/lootarr?dir=deploy/nixos -- --data.dir=$HOME/.local/share/lootarr`.

| Option | Default | |
|---|---|---|
| `port` | `8090` | sets `server.address` |
| `openFirewall` | `false` | |
| `settings` | `{}` | `lootarr.yml` as Nix; `lootarr config defaults --format=yaml` lists every key |
| `configFile` | `null` | a ready `lootarr.yml` instead of `settings` |
| `mediaPaths` / `readOnlyMediaPaths` | `[]` | writable paths / shadow mode |
| `credentials` | `{}` | `LoadCredential=` files, referenced as `${file:/run/credentials/lootarr.service/<name>}` |
| `environmentFile` | `null` | values for `${env:NAME}` references |
| `user` / `group` | `lootarr` | |

Secrets are only ever references: write `''${…}` inside Nix `''` strings and `"\${…}"` in
double-quoted ones so Nix does not interpolate them.

**Data**: `/var/lib/lootarr`.

**Upgrade**: `nix flake update lootarr`, then `nixos-rebuild switch`.

**Backup**: `systemctl stop lootarr`, archive `/var/lib/lootarr`, `systemctl start lootarr`.

**Check**: `nix flake check ./deploy/nixos` builds the package, renders the unit of a sample
system and runs `lootarr config validate` on its generated config.
