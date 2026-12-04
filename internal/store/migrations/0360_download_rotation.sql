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
