-- 0001: the two tables msct starts with.
--
-- kv holds the settings, one row per setting, as text (domain.Settings).
-- entries holds the farming log, one row per day, map, level, class and
-- party size (entity.Entry); Phase 7 of docs/plan.md writes it. stars and
-- star_seconds are the throwing stars thrown and the time they were counted
-- over (Phase 14); they were put here, not in a migration of their own, by
-- the owner's decision, before any database outside development held a log.

CREATE TABLE kv (
    key   TEXT NOT NULL PRIMARY KEY,
    value TEXT NOT NULL
) WITHOUT ROWID;

CREATE TABLE entries (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    date           TEXT    NOT NULL,              -- the local day, 2006-01-02
    map            TEXT    NOT NULL,              -- the map's name as shown
    map_read       TEXT    NOT NULL DEFAULT '',   -- the name as read from the screen
    level          INTEGER NOT NULL DEFAULT 0,
    job            TEXT    NOT NULL DEFAULT '',
    party          INTEGER NOT NULL DEFAULT 1,
    exp            INTEGER NOT NULL DEFAULT 0,
    seconds        REAL    NOT NULL DEFAULT 0,
    mesos          INTEGER NOT NULL DEFAULT 0,
    mesos_seconds  REAL    NOT NULL DEFAULT 0,
    potion_cost    INTEGER NOT NULL DEFAULT 0,
    potions        TEXT    NOT NULL DEFAULT '{}', -- JSON object: item name to count
    potion_seconds REAL    NOT NULL DEFAULT 0,
    stars          INTEGER NOT NULL DEFAULT 0,
    star_seconds   REAL    NOT NULL DEFAULT 0,
    note           TEXT    NOT NULL DEFAULT '',
    updated_at     INTEGER NOT NULL DEFAULT 0     -- unix milliseconds
);

CREATE INDEX entries_by_key ON entries (date, map, level, job, party);
