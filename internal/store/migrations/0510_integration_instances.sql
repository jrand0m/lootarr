-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0510: download clients, notifiers, media servers and metadata providers
-- added from the web UI (writer: integrations). Entries from the config file
-- are not stored here; the config wins on a shared section and key. Secret
-- setting values are sealed with secret.key, each as its JSON text.

CREATE TABLE integration_instances (
    section    TEXT NOT NULL CHECK (section IN ('downloadClients', 'notifications', 'mediaServers', 'metadata')),
    key        TEXT NOT NULL,
    plugin_id  TEXT NOT NULL,
    name       TEXT NOT NULL DEFAULT '',
    enabled    INTEGER NOT NULL DEFAULT 1,
    settings   TEXT NOT NULL DEFAULT '{}',
    secrets    TEXT NOT NULL DEFAULT '{}',
    updated_by TEXT NOT NULL DEFAULT 'user',
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    PRIMARY KEY (section, key)
) STRICT;
