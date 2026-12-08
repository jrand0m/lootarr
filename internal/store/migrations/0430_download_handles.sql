-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0430: a short handle names each download in chat messages while it is in
-- its client (writer: the queue). Rows from before get one at start; a
-- removed row keeps its handle for its history, and the handle is free again.

ALTER TABLE downloads ADD COLUMN handle TEXT;

CREATE UNIQUE INDEX downloads_handle ON downloads (handle) WHERE handle IS NOT NULL AND state <> 'removed';
