-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- What the outbound client learned about each service's rate limit (one
-- document per host or plugin instance), so a restart does not relearn it.
CREATE TABLE rate_limits (
    key        TEXT PRIMARY KEY,
    doc        TEXT NOT NULL,
    updated_at INTEGER NOT NULL
) STRICT;
