-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0590: waiting for storage: the folders lootarr watches, the torrents it
-- paused while their storage was away, and the outage it told the user about.

CREATE TABLE storage_folders (
  path        TEXT PRIMARY KEY,
  clients     TEXT NOT NULL DEFAULT '',  -- download clients that save there, comma-separated
  phase       TEXT NOT NULL DEFAULT 'ready',
  reason      TEXT NOT NULL DEFAULT '',
  mount       TEXT NOT NULL DEFAULT '',  -- mount point it was last good on
  since       INTEGER NOT NULL DEFAULT 0,
  good_since  INTEGER NOT NULL DEFAULT 0,
  returned_at INTEGER NOT NULL DEFAULT 0,
  flaps       INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE storage_paused (
  downloader TEXT NOT NULL,
  client_id  TEXT NOT NULL,
  name       TEXT NOT NULL DEFAULT '',
  paused_at  INTEGER NOT NULL,
  tries      INTEGER NOT NULL DEFAULT 0, -- resumes sent
  PRIMARY KEY (downloader, client_id)
);

CREATE TABLE storage_outage (
  id    INTEGER PRIMARY KEY CHECK (id = 1),
  since INTEGER NOT NULL
);
