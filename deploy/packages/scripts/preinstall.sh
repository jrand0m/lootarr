#!/bin/sh
# Copyright (c) 2026 jrand0m. All rights reserved.
# Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
# Copying this code or making clean-room copies of this product is forbidden.

# Create the lootarr system user and group before files are unpacked, so the config file
# can be group-owned by it. Idempotent; never touches an existing user.
set -e

if getent passwd lootarr >/dev/null 2>&1; then
  exit 0
fi

if command -v useradd >/dev/null 2>&1; then
  getent group lootarr >/dev/null 2>&1 || groupadd --system lootarr
  useradd --system --gid lootarr --home-dir /var/lib/lootarr --no-create-home \
    --shell /usr/sbin/nologin --comment "lootarr media automation" lootarr
elif command -v adduser >/dev/null 2>&1; then
  # BusyBox (Alpine)
  getent group lootarr >/dev/null 2>&1 || addgroup -S lootarr
  adduser -S -D -H -G lootarr -h /var/lib/lootarr -s /sbin/nologin -g "lootarr media automation" lootarr
else
  echo "lootarr: cannot create the lootarr user (no useradd or adduser)" >&2
  exit 1
fi
