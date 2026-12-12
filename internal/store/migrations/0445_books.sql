-- Copyright (c) 2026 jrand0m. All rights reserved.
-- Licensed under the PolyForm Strict License 1.0.0 (see LICENSE).
-- Copying this code or making clean-room copies of this product is forbidden.

-- 0445: book authors, works, the wanted units (a work in one format), editions,
-- the links from library files to units, metadata profiles and blocked
-- imports waiting for the owner (single writer: the books module).
-- Times are unix milliseconds UTC; JSON lists as TEXT.

CREATE TABLE book_authors (
    id                INTEGER PRIMARY KEY,
    ol_id             TEXT NOT NULL UNIQUE,
    name              TEXT NOT NULL,
    sort_name         TEXT NOT NULL DEFAULT '',
    root_folder       TEXT NOT NULL,
    path              TEXT NOT NULL,
    ebook_profile     TEXT NOT NULL,
    audiobook_profile TEXT NOT NULL,
    metadata_profile  TEXT NOT NULL,
    new_works         TEXT NOT NULL DEFAULT 'all' CHECK (new_works IN ('all', 'new', 'none')),
    monitored         INTEGER NOT NULL DEFAULT 1,
    tags              TEXT NOT NULL DEFAULT '[]',
    added_at          INTEGER NOT NULL,
    refreshed_at      INTEGER NOT NULL DEFAULT 0,
    next_refresh      INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE INDEX book_authors_next_refresh ON book_authors (next_refresh);

CREATE TABLE book_works (
    id                  INTEGER PRIMARY KEY,
    author_id           INTEGER NOT NULL REFERENCES book_authors (id) ON DELETE CASCADE,
    ol_id               TEXT NOT NULL DEFAULT '',          -- '' for a local work
    local               INTEGER NOT NULL DEFAULT 0,
    title               TEXT NOT NULL,
    sort_title          TEXT NOT NULL DEFAULT '',
    first_year          INTEGER NOT NULL DEFAULT 0,
    publish_date        INTEGER,
    series              TEXT NOT NULL DEFAULT '',
    series_position     TEXT NOT NULL DEFAULT '',
    collection          INTEGER NOT NULL DEFAULT 0,
    languages           TEXT NOT NULL DEFAULT '[]',
    pages               INTEGER NOT NULL DEFAULT 0,
    cover_id            TEXT NOT NULL DEFAULT '',
    other_authors       TEXT NOT NULL DEFAULT '[]',
    alias_of            INTEGER NOT NULL DEFAULT 0,        -- merged into this work id
    editions_fetched_at INTEGER NOT NULL DEFAULT 0
) STRICT;
CREATE UNIQUE INDEX book_works_ol ON book_works (author_id, ol_id) WHERE ol_id <> '';
CREATE INDEX book_works_author_year ON book_works (author_id, first_year);
CREATE INDEX book_works_publish ON book_works (publish_date);

CREATE TABLE book_units (
    id                  INTEGER PRIMARY KEY,
    work_id             INTEGER NOT NULL REFERENCES book_works (id) ON DELETE CASCADE,
    format              TEXT NOT NULL CHECK (format IN ('ebook', 'audiobook')),
    wanted              INTEGER NOT NULL DEFAULT 1,
    monitored           INTEGER NOT NULL DEFAULT 0,
    pin_reason          TEXT NOT NULL DEFAULT '' CHECK (pin_reason IN ('', 'owner', 'list', 'import')),
    edition_id          INTEGER NOT NULL DEFAULT 0,
    available_published INTEGER NOT NULL DEFAULT 0,
    UNIQUE (work_id, format)
) STRICT;
CREATE INDEX book_units_pending_available ON book_units (available_published, monitored);

CREATE TABLE book_editions (
    id           INTEGER PRIMARY KEY,
    work_id      INTEGER NOT NULL REFERENCES book_works (id) ON DELETE CASCADE,
    ol_id        TEXT NOT NULL DEFAULT '',
    local        INTEGER NOT NULL DEFAULT 0,
    isbn10       TEXT NOT NULL DEFAULT '',
    isbn13       TEXT NOT NULL DEFAULT '',
    asin         TEXT NOT NULL DEFAULT '',
    format       TEXT NOT NULL CHECK (format IN ('ebook', 'audiobook', '')), -- '' = print / unknown
    language     TEXT NOT NULL DEFAULT '',
    publisher    TEXT NOT NULL DEFAULT '',
    publish_date INTEGER,
    pages        INTEGER NOT NULL DEFAULT 0,
    duration_sec INTEGER NOT NULL DEFAULT 0,
    narrator     TEXT NOT NULL DEFAULT ''
) STRICT;
CREATE UNIQUE INDEX book_editions_ol ON book_editions (work_id, ol_id) WHERE ol_id <> '';
CREATE INDEX book_editions_isbn13 ON book_editions (isbn13) WHERE isbn13 <> '';
CREATE INDEX book_editions_isbn10 ON book_editions (isbn10) WHERE isbn10 <> '';

CREATE TABLE book_files (
    file_id    INTEGER PRIMARY KEY,                      -- library_files.id
    unit_id    INTEGER NOT NULL REFERENCES book_units (id) ON DELETE CASCADE,
    edition_id INTEGER NOT NULL DEFAULT 0,
    part       INTEGER NOT NULL DEFAULT 0,
    UNIQUE (unit_id, part)
) STRICT;

CREATE TABLE book_metadata_profiles (
    key                 TEXT PRIMARY KEY,
    name                TEXT NOT NULL,
    min_pages           INTEGER NOT NULL DEFAULT 0,
    languages           TEXT NOT NULL DEFAULT '[]',
    exclude_collections INTEGER NOT NULL DEFAULT 1,
    builtin             INTEGER NOT NULL DEFAULT 0
) STRICT;
INSERT INTO book_metadata_profiles (key, name, min_pages, languages, exclude_collections, builtin)
VALUES ('standard', 'Standard', 0, '[]', 1, 1), ('none', 'None', 0, '[]', 1, 1);

CREATE TABLE book_pending_imports (
    download_id INTEGER PRIMARY KEY,                     -- downloads.id
    unit_id     INTEGER NOT NULL,
    reason      TEXT NOT NULL,                           -- low-confidence | different-book | no-files
    candidates  TEXT NOT NULL,                           -- JSON: editions, scores, evidence
    files       TEXT NOT NULL,                           -- JSON: payload files in proposed part order
    created_at  INTEGER NOT NULL
) STRICT;
