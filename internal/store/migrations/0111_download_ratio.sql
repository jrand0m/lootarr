-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0111: upload speed and share ratio of a download (writer: queue), recorded
-- from each client snapshot so queue reads show them without a live call.

ALTER TABLE downloads ADD COLUMN up_speed INTEGER NOT NULL DEFAULT 0;
ALTER TABLE downloads ADD COLUMN ratio REAL NOT NULL DEFAULT 0;
