-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0010: metadata cache, one record per (source, kind, external id) (writer: the media-kind module).

CREATE TABLE metadata_cache (
    source       TEXT NOT NULL,
    kind         TEXT NOT NULL,
    external_id  TEXT NOT NULL,
    title        TEXT NOT NULL DEFAULT '',
    record       TEXT NOT NULL,
    fetched_at   INTEGER NOT NULL,
    next_refresh INTEGER NOT NULL,
    PRIMARY KEY (source, kind, external_id)
) STRICT;
