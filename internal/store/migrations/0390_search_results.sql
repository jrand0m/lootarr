-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0390: indexer answers kept for a while, so the same question is not asked
-- again (writer: the caching indexers). Download links are sealed, one per
-- release, in the order of the releases.

CREATE TABLE search_results (
    indexer       TEXT NOT NULL,
    key           TEXT NOT NULL,
    scope         TEXT NOT NULL,
    season        INTEGER NOT NULL,
    narrowed      INTEGER NOT NULL,
    complete      INTEGER NOT NULL,
    stored_at     INTEGER NOT NULL,
    swarm_at      INTEGER NOT NULL,
    releases      TEXT NOT NULL,
    links_sealed  TEXT NOT NULL,
    PRIMARY KEY (indexer, key)
) STRICT;
CREATE INDEX search_results_scope ON search_results (indexer, scope, season, stored_at);
CREATE INDEX search_results_stored ON search_results (stored_at);
