-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- When the user last downplayed a download (moved it to the bottom of the
-- client queue as stalled); unix milliseconds, 0 = not downplayed.
ALTER TABLE download_rotation ADD COLUMN downplayed_at INTEGER NOT NULL DEFAULT 0;
