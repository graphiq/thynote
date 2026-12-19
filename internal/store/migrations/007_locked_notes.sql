-- Locked notes (internal/vault). A locked note's row in notes stays, but
-- empty: its title, text and history live here, encrypted, and nowhere else.
-- Everything that reads notes (search, tasks, the assistant, sync) then has
-- nothing to leak, without knowing that locking exists.

-- The vault key, sealed twice: with the password and with the recovery key.
CREATE TABLE vault (
    id          INTEGER PRIMARY KEY CHECK (id = 1),
    format      INTEGER NOT NULL,
    salt        BLOB    NOT NULL,
    kdf_time    INTEGER NOT NULL,            -- Argon2id cost
    kdf_memory  INTEGER NOT NULL,            -- KiB
    kdf_threads INTEGER NOT NULL,
    by_password BLOB    NOT NULL,
    by_recovery BLOB    NOT NULL,
    scrub       INTEGER NOT NULL DEFAULT 0,  -- old text still to be wiped from free space
    created_at  INTEGER NOT NULL
);

CREATE TABLE locked_notes (
    note_id   TEXT PRIMARY KEY REFERENCES notes(id) ON DELETE CASCADE,
    key       BLOB NOT NULL,                 -- this note's own key, sealed with the vault key
    content   BLOB NOT NULL,                 -- title and text
    locked_at INTEGER NOT NULL
);

CREATE TABLE locked_versions (
    id         TEXT PRIMARY KEY,
    note_id    TEXT NOT NULL REFERENCES locked_notes(note_id) ON DELETE CASCADE,
    content    BLOB NOT NULL,
    reason     TEXT NOT NULL,
    created_at INTEGER NOT NULL
);
CREATE INDEX locked_versions_by_note ON locked_versions(note_id, created_at DESC);

-- Encrypted files, kept in locked/ beside media/, which the media clean-up
-- never looks into. The name is random: it says nothing about the file.
CREATE TABLE locked_files (
    name    TEXT PRIMARY KEY,
    note_id TEXT NOT NULL REFERENCES locked_notes(note_id) ON DELETE CASCADE
);
CREATE INDEX locked_files_by_note ON locked_files(note_id);

-- The rule, enforced by the database itself so that no code path, however
-- late or however new, can put a locked note's text back in the clear.
CREATE TRIGGER locked_note_stays_empty BEFORE UPDATE OF title, body, plain ON notes
WHEN (new.title != '' OR new.body != '' OR new.plain != '')
     AND EXISTS (SELECT 1 FROM locked_notes WHERE note_id = new.id)
BEGIN
    SELECT RAISE(ABORT, 'this note is locked');
END;

-- Background work that read the note just before it was locked may still try
-- to store what it found. That is dropped, quietly: it isn't an error.
CREATE TRIGGER locked_note_no_chunks BEFORE INSERT ON chunks
WHEN EXISTS (SELECT 1 FROM locked_notes WHERE note_id = new.note_id)
BEGIN
    SELECT RAISE(IGNORE);
END;
CREATE TRIGGER locked_note_no_versions BEFORE INSERT ON note_versions
WHEN EXISTS (SELECT 1 FROM locked_notes WHERE note_id = new.note_id)
BEGIN
    SELECT RAISE(IGNORE);
END;
CREATE TRIGGER locked_note_no_scans BEFORE INSERT ON task_scans
WHEN EXISTS (SELECT 1 FROM locked_notes WHERE note_id = new.note_id)
BEGIN
    SELECT RAISE(IGNORE);
END;
-- Only tasks found in the note's text; ones made by hand are the user's own.
CREATE TRIGGER locked_note_no_tasks BEFORE INSERT ON tasks
WHEN new.source IN ('extracted', 'suggested', 'dismissed')
     AND EXISTS (SELECT 1 FROM locked_notes WHERE note_id = new.note_id)
BEGIN
    SELECT RAISE(IGNORE);
END;
