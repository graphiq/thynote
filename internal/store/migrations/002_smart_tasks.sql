-- Smarter task extraction remembers which lines of a note a model has
-- already read, so it only ever sends new or changed text.
CREATE TABLE task_scans (
    note_id   TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    line_hash TEXT NOT NULL,
    PRIMARY KEY (note_id, line_hash)
);
