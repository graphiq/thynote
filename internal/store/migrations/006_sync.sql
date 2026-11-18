-- Sync between a user's own computers (internal/syncer).

-- What this computer knows about every synced thing. key names the thing
-- ("note:<id>", "meta:<id>", "folder:<name>", …); vv is its version vector
-- (replica → edit count), which tells "newer" apart from "edited on both".
CREATE TABLE sync_records (
    key     TEXT PRIMARY KEY,
    vv      TEXT NOT NULL,
    mtime   INTEGER NOT NULL,            -- when it was edited, to pick a winner
    origin  TEXT NOT NULL,               -- the replica that made this version
    hash    TEXT NOT NULL,               -- of its content; '' once deleted
    deleted INTEGER NOT NULL DEFAULT 0,
    lost    TEXT NOT NULL DEFAULT '',    -- hashes that lost a conflict to this version
    seen    INTEGER NOT NULL DEFAULT 0,  -- the note's updated_at when last hashed
    pending TEXT                         -- content waiting for what it depends on
);

-- The computers this one trusts. Public keys only: private keys stay in the
-- OS credential store.
CREATE TABLE sync_peers (
    id        TEXT PRIMARY KEY,
    name      TEXT NOT NULL,
    sign_key  TEXT NOT NULL,
    box_key   TEXT NOT NULL,
    revoked   INTEGER NOT NULL DEFAULT 0,
    added_at  INTEGER NOT NULL,
    last_sync INTEGER NOT NULL DEFAULT 0,
    last_addr TEXT NOT NULL DEFAULT ''
);

CREATE TABLE sync_state (
    key   TEXT PRIMARY KEY,
    value TEXT NOT NULL
);
