# Docker Swarm

[`stack.yml`](stack.yml): one replica, stop-first updates, non-root, read-only root
filesystem with tmpfs `/tmp`, no capabilities, health check, memory limit. The config is
a Swarm config; secrets are Swarm secrets read as `${file:/run/secrets/name}`.

**Prerequisites**: a Swarm manager; the node holding the media share labelled
`lootarr=true`, with `/srv/media` writable by uid 65532.

```sh
docker node update --label-add lootarr=true <node>
docker config create lootarr_yml ../compose/lootarr.yml      # edit the indexer URL first
printf %s 'qbittorrent-password' | docker secret create qbit_password -
TMDB_API_KEY=… INDEXER_API_KEY=… docker stack deploy -c stack.yml lootarr
```

**Config**: [`../compose/lootarr.yml`](../compose/lootarr.yml) (generated from
`lootarr config defaults --format=yaml`). Swarm configs are immutable: create
`lootarr_yml_v2` and point the stack at it to change it.

**Data**: the volume `lootarr_lootarr-data` on the labelled node.

**Upgrade**: change the image tag and `docker stack deploy -c stack.yml lootarr` again.

**Backup**: `docker service scale lootarr_lootarr=0`, archive the volume on the node,
scale back to 1.
