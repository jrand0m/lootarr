-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- Replication between lootarr nodes: one CRDT document per replicated item,
-- the delta log, version vectors and compaction floors, plus the local-side
-- bookkeeping (observed projections, paced searches, checksum cache, peer
-- transfers, manual offers).

CREATE TABLE fed_node (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    node_id     TEXT NOT NULL,
    mode        TEXT NOT NULL CHECK (mode IN ('observed-remove', 'grow-only')),
    hlc         TEXT NOT NULL,
    join_stamp  TEXT NOT NULL,
    enabled_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE fed_items (
    item_key    TEXT PRIMARY KEY,
    kind        TEXT NOT NULL,
    present     INTEGER NOT NULL,
    intent      TEXT NOT NULL,
    doc         TEXT NOT NULL
) STRICT;
CREATE INDEX fed_items_kind ON fed_items (kind, item_key);

CREATE TABLE fed_changes (
    origin      TEXT NOT NULL,
    kind        TEXT NOT NULL,
    counter     INTEGER NOT NULL,
    stamp       TEXT NOT NULL,
    item_key    TEXT NOT NULL,
    delta       TEXT NOT NULL,
    received_at INTEGER NOT NULL,
    applied     TEXT NOT NULL DEFAULT '',
    PRIMARY KEY (origin, kind, counter)
) STRICT;
CREATE INDEX fed_changes_recent ON fed_changes (received_at);

CREATE TABLE fed_vectors (
    peer        TEXT NOT NULL,
    origin      TEXT NOT NULL,
    kind        TEXT NOT NULL,
    counter     INTEGER NOT NULL,
    PRIMARY KEY (peer, origin, kind)
) STRICT;

CREATE TABLE fed_floor (
    origin      TEXT NOT NULL,
    kind        TEXT NOT NULL,
    counter     INTEGER NOT NULL,
    PRIMARY KEY (origin, kind)
) STRICT;

CREATE TABLE fed_peers (
    node_id       TEXT PRIMARY KEY,
    first_hello   TEXT NOT NULL,
    last_sync_at  INTEGER,
    last_error    TEXT NOT NULL DEFAULT '',
    mode          TEXT NOT NULL DEFAULT '',
    protocol      TEXT NOT NULL DEFAULT '',
    kinds         TEXT NOT NULL DEFAULT '[]',
    paused        TEXT NOT NULL DEFAULT '',
    forgotten     INTEGER NOT NULL DEFAULT 0
) STRICT;

CREATE TABLE fed_observed (
    item_key    TEXT PRIMARY KEY,
    local_kind  TEXT NOT NULL,
    local_id    INTEGER NOT NULL,
    projection  TEXT NOT NULL,
    dots        TEXT NOT NULL DEFAULT '[]',
    pending     TEXT NOT NULL DEFAULT '{}',
    suppressed  INTEGER NOT NULL DEFAULT 0,
    apply_error TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE UNIQUE INDEX fed_observed_local ON fed_observed (local_kind, local_id) WHERE local_id <> 0;

CREATE TABLE fed_search_queue (
    item_key    TEXT PRIMARY KEY,
    due_at      INTEGER NOT NULL,
    reason      TEXT NOT NULL CHECK (reason IN ('hint-wait', 'bootstrap', 'hint-retry'))
) STRICT;
CREATE INDEX fed_search_queue_due ON fed_search_queue (due_at);

CREATE TABLE fed_file_sums (
    file_id     INTEGER PRIMARY KEY,
    size        INTEGER NOT NULL,
    mtime_ns    INTEGER NOT NULL,
    sha256      TEXT NOT NULL,
    computed_at INTEGER NOT NULL
) STRICT;

CREATE TABLE fed_transfers (
    id          INTEGER PRIMARY KEY,
    client_id   TEXT NOT NULL UNIQUE,
    item_key    TEXT NOT NULL,
    unit        TEXT NOT NULL DEFAULT '',
    peer        TEXT NOT NULL,
    category    TEXT NOT NULL,
    folder      TEXT NOT NULL,
    manifest    TEXT NOT NULL DEFAULT '{}',
    state       TEXT NOT NULL CHECK (state IN ('queued', 'downloading', 'stalled', 'completed', 'failed')),
    size        INTEGER NOT NULL DEFAULT 0,
    done        INTEGER NOT NULL DEFAULT 0,
    attempts    INTEGER NOT NULL DEFAULT 0,
    replaces    INTEGER NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL
) STRICT;

CREATE TABLE fed_offers (
    item_key    TEXT NOT NULL,
    unit        TEXT NOT NULL DEFAULT '',
    peer        TEXT NOT NULL,
    reason      TEXT NOT NULL CHECK (reason IN ('stalled', 'not-found')),
    quality     TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL,
    PRIMARY KEY (item_key, unit, peer)
) STRICT;
