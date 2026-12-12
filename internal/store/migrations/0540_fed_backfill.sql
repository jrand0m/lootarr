-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0540: the backfill list (wanted units a peer may hold, one row per peer
-- and unit) and the start of each (peer, kind) backfill experiment.

CREATE TABLE fed_backfill (
    peer      TEXT NOT NULL,
    item_key  TEXT NOT NULL,
    unit      TEXT NOT NULL DEFAULT '',
    kind      TEXT NOT NULL,
    state     TEXT NOT NULL CHECK (state IN ('pending', 'fetching', 'done', 'absent', 'failed')),
    size      INTEGER NOT NULL DEFAULT 0,
    retry_at  INTEGER NOT NULL DEFAULT 0,
    done_at   INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (peer, item_key, unit)
) STRICT;

CREATE INDEX fed_backfill_due ON fed_backfill (peer, state, retry_at);

CREATE TABLE fed_experiments (
    peer        TEXT NOT NULL,
    kind        TEXT NOT NULL,
    started_at  INTEGER NOT NULL,
    PRIMARY KEY (peer, kind)
) STRICT;
