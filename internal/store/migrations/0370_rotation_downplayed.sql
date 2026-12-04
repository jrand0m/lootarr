-- When the user last downplayed a download (moved it to the bottom of the
-- client queue as stalled); unix milliseconds, 0 = not downplayed.
ALTER TABLE download_rotation ADD COLUMN downplayed_at INTEGER NOT NULL DEFAULT 0;
