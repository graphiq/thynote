-- Earlier versions of a note, so an edit (yours or the assistant's) can be
-- undone after the session. Bodies are deflate-compressed TipTap JSON; media
-- isn't copied, only referenced (media/ is content-addressed), so a version
-- costs a few KB. notes.Service keeps at most MaxVersions per note.
CREATE TABLE note_versions (
    id         TEXT PRIMARY KEY,
    note_id    TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    title      TEXT NOT NULL,
    body       BLOB NOT NULL,
    chars      INTEGER NOT NULL,
    reason     TEXT NOT NULL,   -- edit | assistant | restore
    created_at INTEGER NOT NULL
);
CREATE INDEX note_versions_by_note ON note_versions(note_id, created_at DESC);
