-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0470: media files in root folders that no library file record holds
-- (writer: the library scan). One row per path; ignored rows stay so the
-- scan keeps skipping them.

CREATE TABLE unmapped_files (
    id          INTEGER PRIMARY KEY,
    root        TEXT NOT NULL,                 -- root folder path as configured
    kind        TEXT NOT NULL CHECK (kind IN ('tv', 'movie', 'music', 'book')),
    path        TEXT NOT NULL UNIQUE,          -- absolute
    size        INTEGER NOT NULL,
    modified_at INTEGER NOT NULL,              -- file mtime
    first_seen  INTEGER NOT NULL,
    last_seen   INTEGER NOT NULL,
    suggestions TEXT NOT NULL DEFAULT '[]',    -- JSON [Suggestion], at most 3, best first
    confidence  TEXT NOT NULL DEFAULT '' CHECK (confidence IN ('', 'high', 'medium', 'low')),
    ignored     INTEGER NOT NULL DEFAULT 0 CHECK (ignored IN (0, 1))
) STRICT;
CREATE INDEX unmapped_files_root ON unmapped_files (root, path);
CREATE INDEX unmapped_files_list ON unmapped_files (ignored, id);
