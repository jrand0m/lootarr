-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- Chat-bot state, per instance key (writer: the chat service).
-- next update id to ask the platform for
CREATE TABLE chat_cursors (
    instance   TEXT PRIMARY KEY,
    next_id    INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);

-- every update id handled, so a redelivered update never runs twice
CREATE TABLE chat_updates (
    instance  TEXT NOT NULL,
    update_id INTEGER NOT NULL,
    state     TEXT NOT NULL CHECK (state IN ('started', 'done')),
    at        INTEGER NOT NULL,
    PRIMARY KEY (instance, update_id)
);

-- replies and notifications waiting to be sent (retries, expiry, coalescing)
CREATE TABLE chat_outbox (
    id          INTEGER PRIMARY KEY AUTOINCREMENT,
    instance    TEXT NOT NULL,
    chat_id     INTEGER NOT NULL,
    edit_id     INTEGER NOT NULL DEFAULT 0,
    coalesce_key TEXT NOT NULL DEFAULT '',
    message     TEXT NOT NULL,
    attempts    INTEGER NOT NULL DEFAULT 0,
    next_at     INTEGER NOT NULL,
    expires_at  INTEGER NOT NULL,
    state       TEXT NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'sent', 'dropped')),
    message_id  INTEGER NOT NULL DEFAULT 0,
    error       TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);
CREATE INDEX chat_outbox_due ON chat_outbox (instance, state, next_at);

-- users paired through a one-time code (config-listed users live in the config)
CREATE TABLE chat_users (
    instance  TEXT NOT NULL,
    user_id   INTEGER NOT NULL,
    paired_at INTEGER NOT NULL,
    PRIMARY KEY (instance, user_id)
);

-- the one live pairing code of an instance, stored as a hash
CREATE TABLE chat_pairing (
    instance   TEXT PRIMARY KEY,
    code_hash  TEXT NOT NULL,
    expires_at INTEGER NOT NULL,
    failures   INTEGER NOT NULL DEFAULT 0
);

-- what an inline button does, behind the opaque token it carries
CREATE TABLE chat_tokens (
    instance   TEXT NOT NULL,
    token      TEXT NOT NULL,
    chat_id    INTEGER NOT NULL,
    user_id    INTEGER NOT NULL,
    action     TEXT NOT NULL,
    once       INTEGER NOT NULL DEFAULT 0,
    expires_at INTEGER NOT NULL,
    used_at    INTEGER,
    PRIMARY KEY (instance, token)
);
