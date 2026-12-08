-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0410: prioritised downloads and their rescue (writer: the rescuer). A
-- priority keeps its id across switches; download_id moves to the
-- replacement. data is the rescue record as JSON.

CREATE TABLE priorities (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    download_id INTEGER NOT NULL UNIQUE,
    data        TEXT NOT NULL
) STRICT;

-- Racing groups: a download and the replacements grabbed for it; the first
-- one imported wins and the others are removed.
CREATE TABLE rescue_pairs (
    download_id INTEGER PRIMARY KEY,
    group_id    INTEGER NOT NULL,
    replaced_by INTEGER NOT NULL DEFAULT 0,
    created_at  INTEGER NOT NULL
) STRICT;
CREATE INDEX rescue_pairs_group ON rescue_pairs (group_id);

-- Rescue searches sent to the indexers anew, for the politeness budget.
CREATE TABLE rescue_searches (
    at          INTEGER NOT NULL,
    priority_id INTEGER NOT NULL,
    item        TEXT NOT NULL
) STRICT;
CREATE INDEX rescue_searches_at ON rescue_searches (at);
