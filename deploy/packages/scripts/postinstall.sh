#!/bin/sh
# Register the service; never start it on first install (configure first), restart it on
# upgrade when it was running.
set -e

if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
  if systemctl is-active --quiet lootarr; then
    systemctl restart lootarr || true
  else
    echo "lootarr installed. Start it with: systemctl enable --now lootarr"
  fi
elif command -v rc-service >/dev/null 2>&1; then
  if rc-service lootarr status >/dev/null 2>&1; then
    rc-service lootarr restart || true
  else
    echo "lootarr installed. Start it with: rc-update add lootarr && rc-service lootarr start"
  fi
fi
echo "Config: /etc/lootarr/lootarr.yml  Data: /var/lib/lootarr  Web UI: http://localhost:8090"
