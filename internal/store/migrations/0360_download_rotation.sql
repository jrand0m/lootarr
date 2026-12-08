-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- Queue rotation state per active download: its phase in the client's
-- download band, trials, measured rate, wait and scraped swarm counts.
-- Times are unix milliseconds, 0 = never.
CREATE TABLE download_rotation (
    download_id    INTEGER PRIMARY KEY,
    phase          TEXT    NOT NULL,
    trials         INTEGER NOT NULL DEFAULT 0,
    trial_start    INTEGER NOT NULL DEFAULT 0,
    trial_bytes    INTEGER NOT NULL DEFAULT 0,
    rate           REAL    NOT NULL DEFAULT 0,
    measured       INTEGER NOT NULL DEFAULT 0,
    last_bytes     INTEGER NOT NULL DEFAULT 0,
    last_seen      INTEGER NOT NULL DEFAULT 0,
    first_seen     INTEGER NOT NULL DEFAULT 0,
    progress_at    INTEGER NOT NULL DEFAULT 0,
    wait_until     INTEGER NOT NULL DEFAULT 0,
    seeds_at_trial INTEGER NOT NULL DEFAULT 0,
    scrape_seeds   INTEGER NOT NULL DEFAULT 0,
    scrape_peers   INTEGER NOT NULL DEFAULT 0,
    scraped_at     INTEGER NOT NULL DEFAULT 0
);
