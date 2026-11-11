-- Folders are flat on purpose: context (schedule) does the organising,
-- not deep hierarchies.
CREATE TABLE folders (
    id         TEXT PRIMARY KEY,
    name       TEXT NOT NULL UNIQUE COLLATE NOCASE,
    created_at INTEGER NOT NULL
);

CREATE TABLE notes (
    id         TEXT PRIMARY KEY,
    title      TEXT NOT NULL DEFAULT '',
    body       TEXT NOT NULL DEFAULT '',  -- TipTap JSON document
    plain      TEXT NOT NULL DEFAULT '',  -- derived plain text, used by search/tasks/agent
    folder_id  TEXT REFERENCES folders(id) ON DELETE SET NULL,
    context    TEXT NOT NULL DEFAULT '',  -- schedule block active when the note was created
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL,
    deleted_at INTEGER                     -- soft delete: every delete is undoable
);
CREATE INDEX notes_updated ON notes(updated_at DESC) WHERE deleted_at IS NULL;

CREATE VIRTUAL TABLE notes_fts USING fts5(
    title, plain,
    content = 'notes', content_rowid = 'rowid',
    tokenize = 'porter unicode61 remove_diacritics 2'
);
CREATE TRIGGER notes_ai AFTER INSERT ON notes BEGIN
    INSERT INTO notes_fts(rowid, title, plain) VALUES (new.rowid, new.title, new.plain);
END;
CREATE TRIGGER notes_ad AFTER DELETE ON notes BEGIN
    INSERT INTO notes_fts(notes_fts, rowid, title, plain) VALUES ('delete', old.rowid, old.title, old.plain);
END;
CREATE TRIGGER notes_au AFTER UPDATE OF title, plain ON notes BEGIN
    INSERT INTO notes_fts(notes_fts, rowid, title, plain) VALUES ('delete', old.rowid, old.title, old.plain);
    INSERT INTO notes_fts(rowid, title, plain) VALUES (new.rowid, new.title, new.plain);
END;

-- Semantic index. Vectors are tagged with the embedder that produced them so
-- switching models never mixes incompatible spaces.
CREATE TABLE chunks (
    id       INTEGER PRIMARY KEY,
    note_id  TEXT NOT NULL REFERENCES notes(id) ON DELETE CASCADE,
    ord      INTEGER NOT NULL,
    text     TEXT NOT NULL,
    hash     TEXT NOT NULL,
    embedder TEXT NOT NULL,
    vector   BLOB NOT NULL
);
CREATE INDEX chunks_note ON chunks(note_id);
CREATE INDEX chunks_embedder ON chunks(embedder);

-- Weekly recurring blocks, optionally bounded ("for the next 12 weeks").
CREATE TABLE schedule_blocks (
    id          TEXT PRIMARY KEY,
    title       TEXT NOT NULL,
    weekday     INTEGER NOT NULL,          -- 0 = Sunday
    start_min   INTEGER NOT NULL,          -- minutes since midnight
    end_min     INTEGER NOT NULL,
    folder      TEXT NOT NULL DEFAULT '',  -- folder name notes are filed into
    valid_from  INTEGER,
    valid_until INTEGER
);

-- Dated occurrences imported from calendars (.ics). Recurring events are
-- expanded at import time; re-importing a source replaces its rows.
CREATE TABLE calendar_events (
    id       TEXT PRIMARY KEY,
    source   TEXT NOT NULL,              -- calendar name (X-WR-CALNAME or file name)
    uid      TEXT NOT NULL,
    title    TEXT NOT NULL,
    start_at INTEGER NOT NULL,
    end_at   INTEGER NOT NULL,
    folder   TEXT NOT NULL DEFAULT ''
);
CREATE INDEX calendar_events_time ON calendar_events(start_at, end_at);
CREATE INDEX calendar_events_source ON calendar_events(source);

CREATE TABLE tasks (
    id          TEXT PRIMARY KEY,
    note_id     TEXT REFERENCES notes(id) ON DELETE CASCADE,
    fingerprint TEXT NOT NULL,
    text        TEXT NOT NULL,
    due_at      INTEGER,
    has_time    INTEGER NOT NULL DEFAULT 0,
    done        INTEGER NOT NULL DEFAULT 0,
    source      TEXT NOT NULL,             -- extracted | agent | manual
    created_at  INTEGER NOT NULL,
    updated_at  INTEGER NOT NULL,
    UNIQUE (note_id, fingerprint)
);
CREATE INDEX tasks_open ON tasks(done, due_at);

CREATE TABLE settings (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);

-- Decision log: every agent run and every step inside it.
CREATE TABLE agent_runs (
    id         TEXT PRIMARY KEY,
    started_at INTEGER NOT NULL,
    ended_at   INTEGER,
    provider   TEXT NOT NULL,
    model      TEXT NOT NULL,
    locality   TEXT NOT NULL,
    prompt     TEXT NOT NULL,
    status     TEXT NOT NULL DEFAULT 'running',
    outcome    TEXT NOT NULL DEFAULT '',
    steps      INTEGER NOT NULL DEFAULT 0,
    tokens_in  INTEGER NOT NULL DEFAULT 0,
    tokens_out INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX agent_runs_started ON agent_runs(started_at DESC);

CREATE TABLE agent_events (
    run_id TEXT NOT NULL REFERENCES agent_runs(id) ON DELETE CASCADE,
    seq    INTEGER NOT NULL,
    at     INTEGER NOT NULL,
    kind   TEXT NOT NULL,
    data   TEXT NOT NULL,
    PRIMARY KEY (run_id, seq)
);

-- Local-only usage and performance metrics. Never leaves the device.
CREATE TABLE metrics (
    id    INTEGER PRIMARY KEY,
    at    INTEGER NOT NULL,
    name  TEXT NOT NULL,
    value REAL NOT NULL,
    attrs TEXT NOT NULL DEFAULT ''
);
CREATE INDEX metrics_name_at ON metrics(name, at);
