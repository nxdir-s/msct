---
title: "Inspect a copy of the database"
menuTitle: "Inspect the database"
description: "How to look at msct's SQLite database by hand, safely: copy a backup or an open database read-only, then query the schema version, the stored settings, the log, and the aliases."
keywords:
  - msct
  - sqlite
  - database
  - inspect
weight: 400
---

# Inspect a copy of the database

Look at a database by hand when you need to check what msct stored: the schema version, the settings, the log's lines, or the renamed maps.

> [!WARNING]
> Never open the owner's live database, and never write to any database msct uses.
> Look at a copy, read-only.

## Before you begin

- Read [Database](../../reference/database/index.md) for the tables, the `kv` keys and the backups folder.

## Inspect a copy

The safest database to look at is one of your own.
Run msct with `MSCT_DATA_DIR` set to a scratch folder, as [Configuration](../../reference/configuration/index.md) describes, and copy from there.

To inspect a copy of the database, follow these steps:

1. Copy a database to a scratch file and open the copy read-only.

   A backup is already a copy in one file:

   ```sh
   cp "$MSCT_DATA_DIR/backups/overlay-20261213.db" /tmp/look.db
   sqlite3 -readonly /tmp/look.db
   ```

   To copy a database that's open, use `sqlite3 -readonly overlay.db ".backup /tmp/look.db"`, which takes the write-ahead file into account.
   A plain `cp` of `overlay.db` alone may miss the latest writes.

1. Run the statements you need.

   These are useful:

   ```sql
   PRAGMA user_version;                      -- the schema version
   SELECT key, value FROM kv ORDER BY key;   -- every stored value
   SELECT date, map, level, job, party, exp, seconds, round(exp * 3600.0 / seconds) AS exp_hr
     FROM entries WHERE seconds > 0 ORDER BY date DESC, id DESC LIMIT 20;
   SELECT name, shown FROM aliases ORDER BY name;
   ```

You now have the stored values in front of you without touching any database msct uses.

> [!CAUTION]
> The log shows a character's level and class and the maps played, and the notes are the owner's own words.
> Don't paste rows from a real database into an issue, a test or a page of this documentation.

## Next steps

- [Database](../../reference/database/index.md): what each table, column and key means.
- [Configuration](../../reference/configuration/index.md): `MSCT_DATA_DIR`.

## Source files

- `internal/adapters/sqlite/adapter.go`
- `internal/adapters/sqlite/migrations/0001_kv_entries.sql`
