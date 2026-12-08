#!/bin/sh
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Data in /var/lib/lootarr and the lootarr user are kept; remove them by hand if wanted.
set -e

if [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1; then
  systemctl daemon-reload || true
fi
