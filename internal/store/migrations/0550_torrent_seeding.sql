-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- How far each archived torrent has seeded, as its client last reported it:
-- the share ratio and the seconds spent seeding. A tracker's minimum seeding
-- is checked against them before a repeat download leaves its client.
ALTER TABLE torrents ADD COLUMN ratio REAL NOT NULL DEFAULT 0;
ALTER TABLE torrents ADD COLUMN seeding_seconds INTEGER NOT NULL DEFAULT 0;
