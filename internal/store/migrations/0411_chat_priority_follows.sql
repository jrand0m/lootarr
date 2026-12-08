-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0411: who follows a priority in a chat bot (writer: the chat service):
-- the rescue's messages go to that chat and user.

CREATE TABLE chat_priority_follows (
    priority_id INTEGER PRIMARY KEY,
    instance    TEXT NOT NULL,
    chat_id     INTEGER NOT NULL,
    user_id     INTEGER NOT NULL,
    created_at  INTEGER NOT NULL
) STRICT;
