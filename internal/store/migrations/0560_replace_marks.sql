-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0560: a library file the owner chose to replace although it lies above its
-- profile (the "replace files over my limits" rule sets it; a new file starts clear).

ALTER TABLE library_files ADD COLUMN replace_selected INTEGER NOT NULL DEFAULT 0;
