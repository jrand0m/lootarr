-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- The torrent archive (writer: the torrent keeper). One row per torrent a
-- download client has listed; rows outlive the torrent and its download and
-- go only by an explicit forget.
CREATE TABLE torrents (
    id             INTEGER PRIMARY KEY,
    client         TEXT    NOT NULL,              -- downloader instance key
    info_hash      TEXT    NOT NULL,              -- lower case, as the client names it
    name           TEXT    NOT NULL DEFAULT '',
    size           INTEGER NOT NULL DEFAULT 0,
    category       TEXT    NOT NULL DEFAULT '',
    magnet         TEXT    NOT NULL DEFAULT '',   -- sealed ("v1:…") when private
    private        INTEGER NOT NULL DEFAULT 0,
    trackers       TEXT    NOT NULL DEFAULT '[]', -- JSON array of tracker origins (scheme://host)
    files          TEXT    NOT NULL DEFAULT '[]', -- JSON [{"p": path, "s": size}], relative to the save path
    save_path      TEXT    NOT NULL DEFAULT '',   -- lootarr's view, last seen
    phase          TEXT    NOT NULL DEFAULT '',   -- where the torrent stands in its client
    completed_on   INTEGER,                       -- ms, as the client reports it
    download_id    INTEGER,                       -- latest lootarr download of this hash (NULL = not grabbed)
    first_seen     INTEGER NOT NULL,
    last_seen      INTEGER NOT NULL,
    in_client      INTEGER NOT NULL DEFAULT 1,
    metadata       TEXT    NOT NULL DEFAULT 'none', -- none | stored | too-large | unsupported
    verdict        TEXT    NOT NULL DEFAULT '',   -- '' | in-library | only-copy | unknown | checking
    verdict_files  TEXT    NOT NULL DEFAULT '[]', -- JSON per-file identity verdicts (cache)
    verdict_at     INTEGER,
    plan           TEXT,                          -- JSON removal plan while a removal is in progress
    removed_at     INTEGER,
    removed_reason TEXT    NOT NULL DEFAULT '',
    removed_cause  TEXT    NOT NULL DEFAULT '',   -- imported_stopped | seed_queue_expired | given_up | cleanup | user | external
    removed_by     TEXT    NOT NULL DEFAULT '',   -- automation | user | client
    files_removed  INTEGER NOT NULL DEFAULT 0,
    files_kept     INTEGER NOT NULL DEFAULT 0,
    UNIQUE (client, info_hash)
) STRICT;
CREATE INDEX torrents_download ON torrents (download_id) WHERE download_id IS NOT NULL;
CREATE INDEX torrents_in_client ON torrents (client, in_client);

-- The .torrent bytes, apart so record scans never read them.
CREATE TABLE torrent_metadata (
    torrent_id INTEGER PRIMARY KEY REFERENCES torrents (id) ON DELETE CASCADE,
    bytes      BLOB    NOT NULL,                  -- sealed when the torrent is private
    sealed     INTEGER NOT NULL DEFAULT 0,
    stored_at  INTEGER NOT NULL
) STRICT;

-- Re-download offers for library files that went missing.
CREATE TABLE torrent_offers (
    id         INTEGER PRIMARY KEY,
    torrent_id INTEGER NOT NULL REFERENCES torrents (id) ON DELETE CASCADE,
    item_kind  TEXT    NOT NULL,
    item_id    INTEGER NOT NULL,
    file_path  TEXT    NOT NULL,                  -- the missing library file
    state      TEXT    NOT NULL DEFAULT 'open',   -- open | accepted | dismissed | superseded
    offered_at INTEGER NOT NULL,
    closed_at  INTEGER
) STRICT;
CREATE UNIQUE INDEX torrent_offers_open ON torrent_offers (torrent_id, item_kind, item_id) WHERE state = 'open';

CREATE INDEX library_files_size ON library_files (size);
