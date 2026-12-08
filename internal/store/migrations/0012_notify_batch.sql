-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0012: deliveries for one download are batched into one message per connection.

ALTER TABLE notify_outbox ADD COLUMN batch_key TEXT NOT NULL DEFAULT '';
CREATE INDEX notify_outbox_batch ON notify_outbox (connection, batch_key, status);
