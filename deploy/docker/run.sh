#!/bin/sh
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Start lootarr with one `docker run`: non-root, read-only root filesystem, no
# capabilities, health-checked, restarted by Docker. The health check is the image's own
# (`lootarr healthcheck`, exec form: the image has no shell, so --health-cmd cannot be used).
#
#   MEDIA_DIR=/srv/media ./run.sh            then open http://localhost:8090
#
# Optional: CONFIG=/path/to/lootarr.yml mounts a config file (see ../compose/lootarr.yml);
# without one lootarr runs on its defaults and is configured from the web UI.
set -eu

IMAGE="${IMAGE:-ghcr.io/jrand0m/lootarr:v0.16.1}"
NAME="${NAME:-lootarr}"
VOLUME="${VOLUME:-lootarr-data}"   # named volume for /data
PORT="${PORT:-8090}"
MEDIA_DIR="${MEDIA_DIR:-/srv/media}"
MEDIA_MODE="${MEDIA_MODE:-rw}"   # ro for shadow mode: lootarr never writes media

set -- --volume "$MEDIA_DIR:/media:$MEDIA_MODE"
if [ -n "${CONFIG:-}" ]; then
  set -- "$@" --volume "$CONFIG:/etc/lootarr/lootarr.yml:ro"
fi

docker volume create "$VOLUME" >/dev/null
docker run --detach --name "$NAME" \
  --restart unless-stopped \
  --user 65532:65532 \
  --read-only --tmpfs /tmp:rw,size=64m,mode=1777 \
  --cap-drop ALL --security-opt no-new-privileges \
  --memory 256m --pids-limit 256 --env GOMEMLIMIT=96MiB \
  --health-interval 30s --health-timeout 5s --health-start-period 15s --health-retries 3 \
  --publish "$PORT:8090" \
  --volume "$VOLUME:/data" \
  "$@" \
  "$IMAGE"
