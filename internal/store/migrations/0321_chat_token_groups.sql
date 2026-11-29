-- Buttons of one confirmation share a group: pressing one uses up all of them.
ALTER TABLE chat_tokens ADD COLUMN grp TEXT NOT NULL DEFAULT '';
