-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- A second, read-only API key for assistants (MCP); absent until issued.
CREATE TABLE api_key_readonly (
    id         INTEGER PRIMARY KEY CHECK (id = 1),
    key_sealed TEXT NOT NULL,
    created_at INTEGER NOT NULL
) STRICT;
