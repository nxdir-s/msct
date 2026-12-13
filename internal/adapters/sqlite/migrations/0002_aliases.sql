-- 0002: what the log of Phase 7 of docs/plan.md needs on top of 0001.
--
-- entries.estimated marks an entry some of whose EXP was estimated from a
-- bar that showed only its percentage (entity.Entry.Estimated). A row written
-- before this migration was counted exactly, so it starts at 0.
-- aliases holds the map names the user renamed, one row per name: the name
-- as it was before, and the name the log shows instead.

ALTER TABLE entries ADD COLUMN estimated INTEGER NOT NULL DEFAULT 0;

CREATE TABLE aliases (
    name  TEXT NOT NULL PRIMARY KEY,
    shown TEXT NOT NULL
) WITHOUT ROWID;
