-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- Formats and profiles a profile-provider module maintains carry origin
-- 'plugin' with the module id, the local key from its declaration and the
-- hash of the document last applied; everything else stays 'db'.
ALTER TABLE custom_formats ADD COLUMN origin TEXT NOT NULL DEFAULT 'db' CHECK (origin IN ('db', 'plugin'));
ALTER TABLE custom_formats ADD COLUMN origin_module TEXT;
ALTER TABLE custom_formats ADD COLUMN origin_key TEXT;
ALTER TABLE custom_formats ADD COLUMN origin_hash TEXT;
ALTER TABLE quality_profiles ADD COLUMN origin TEXT NOT NULL DEFAULT 'db' CHECK (origin IN ('db', 'plugin'));
ALTER TABLE quality_profiles ADD COLUMN origin_module TEXT;
ALTER TABLE quality_profiles ADD COLUMN origin_key TEXT;
ALTER TABLE quality_profiles ADD COLUMN origin_hash TEXT;

-- One row per profile-provider module: its settings, what was last applied,
-- the plan waiting for the owner and the keys it no longer maintains
-- (writer: the provider service).
CREATE TABLE profile_providers (
    module_id              TEXT PRIMARY KEY,
    settings               TEXT NOT NULL DEFAULT '{}',
    apply_updates          TEXT NOT NULL DEFAULT 'ask' CHECK (apply_updates IN ('ask', 'auto')),
    applied_hash           TEXT,
    applied_module_version TEXT,
    applied_data_version   TEXT,
    applied_host_hash      TEXT,
    applied_at             INTEGER,
    pending                TEXT,
    detached               TEXT NOT NULL DEFAULT '[]',
    orphaned               TEXT NOT NULL DEFAULT '{}',
    adopted                TEXT NOT NULL DEFAULT '{}',
    error                  TEXT,
    updated_at             INTEGER NOT NULL
) STRICT;
