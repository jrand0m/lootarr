-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0008: root-folder check results (writer: rootfolders).

ALTER TABLE root_folders ADD COLUMN writable INTEGER NOT NULL DEFAULT 0;
ALTER TABLE root_folders ADD COLUMN problem TEXT NOT NULL DEFAULT '';
