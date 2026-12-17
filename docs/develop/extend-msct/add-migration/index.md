---
title: "Add a migration"
linkTitle: "Add a migration"
description: "How to change the shape of msct's SQLite database: the migration runner's rules, changing migration 0001 before the first release, adding 0002 after it, and the rest of the path for a new column."
keywords:
  - msct
  - sqlite
  - migration
  - schema
weight: 600
---

# Add a migration

Follow this task when the database's shape must change: a new column of the farming log, a new table.
A new setting isn't such a change.
Settings are rows of the `kv` table; refer to [Add a setting](../add-setting/index.md).

There are two regimes, and which one applies depends on a fact, not on taste: has msct been released?
As this page is written, it hasn't.
The repository has no git tag, and `migrations/0001_kv_entries.sql` is the only migration.
Check with `git tag` before you start, and read the header of `0001_kv_entries.sql`, which states the rule.

## Before you begin

- [Database](../../../reference/database/index.md): the tables, the columns, the pragmas, backups.
  This page doesn't repeat the schema.
- [Data model](../../../reference/data-model/index.md): `entity.Entry` field by field.
- [Farming log](../../../how-msct-works/farming-log/index.md): how a stretch becomes a row.

## The runner's rules

`adapters/sqlite` embeds `migrations/*.sql` and runs them when the adapter is built.

- `steps()` reads the embedded files.
  A name must be `NNNN_what.sql`: everything before the first `_` is the number, which must be above zero.
  The numbers must be 1, 2, 3 and so on, with no gap.
  Anything else is `*sqlite.ErrMigration` with the file's name and a reason ("the name must be NNNN_what.sql", "the name must start with its number", "expected number 2").
- `migrate()` reads `PRAGMA user_version` and applies every migration above it, in order.
  A database whose version is higher than the number of files is refused, not written to.
  The error is `*ErrMigration`, "the database is at schema 3, newer than this msct knows (2)" (`TestMigrationRefusesANewerDatabase`).
- `apply()` runs one file's SQL and sets `PRAGMA user_version` to its number in one transaction.
  A file that fails leaves the database at the version before it.
  The error is `*sqlite.ErrDatabase` with `Op: "migrate <file name>"`.
- A new file and an empty file both start at version 0 (`TestMigrationFromNothingAndFromAnEmptyFile`).

So a migration file is plain SQL with no `BEGIN` or `COMMIT` of its own.
A migration that has been applied anywhere must never change: the runner won't run it again.

## Change 0001 before the first release

This is the regime today.
The owner decided that while msct is in development there's one migration, and a schema change goes into it.

To change migration 0001, follow these steps:

1. **Edit `internal/adapters/sqlite/migrations/0001_kv_entries.sql`.**
   d60bae1 added two lines to `CREATE TABLE entries`:

   ```sql
   stars          INTEGER NOT NULL DEFAULT 0,
   star_seconds   REAL    NOT NULL DEFAULT 0,
   ```

   It also added a sentence to the file's header comment saying what they hold.
   Every column there is `NOT NULL`, and every one but `id`, `date`, and `map` has a `DEFAULT`.
2. **Update the schema test.**
   `TestSchemaIsAtVersionOne` in `entries_test.go` asks `pragma_table_info('entries')` for the columns by name.
   d60bae1 added the check for `stars` and `star_seconds`.
3. **Do the rest of the path**, in [Complete the path for a new column](#complete-the-path-for-a-new-column).
4. **Tell the owner to clear the development data.**
   A database made before the change has applied 0001 already and is at version 1.
   So the runner applies nothing, and the table lacks the column the entry queries now name.
   The owner deletes `overlay.db` with its `-wal` and `-shm` files and the `backups/` folder, in `os.UserConfigDir()/msct` and in any other `MSCT_DATA_DIR` in use.
   No agent touches those files; say it in your report and leave it to the owner.

66f21c2 is the same regime applied backwards.
It folded the then second migration (`0002_aliases.sql`: the `aliases` table and `entries.estimated`) into 0001 and deleted it, so a new file is at schema 1.
It renamed `TestSchemaIsAtVersionTwo` to `TestSchemaIsAtVersionOne`, and deleted the upgrade test with the file it tested.

## Add 0002 after the first release

From the first release on, 0001 is frozen.
Nobody has done this yet in the current history.
The steps follow the runner's rules and the test 66f21c2 deleted.

To add migration 0002, follow these steps:

1. **Write `migrations/0002_what.sql`** with only the change, for example `ALTER TABLE entries ADD COLUMN … NOT NULL DEFAULT …;`.
   The deleted `0002_aliases.sql` held an `ALTER TABLE … ADD COLUMN` and a `CREATE TABLE`.
   A column added this way needs a default, because the rows already there get it.
2. **Leave 0001 alone**, its header included.
3. **Bring back the upgrade test.**
   The owner's decision asks for it by name: a test like the deleted `TestMigrationFromVersionOne`.
   Read it with `git show 66f21c2 -- internal/adapters/sqlite/entries_test.go`.
   It does the following:
   - Builds a database file with the earlier migrations' SQL alone, through a plain `sql.Open`, not through the adapter.
   - Inserts an entry row and a `kv` row, and sets `PRAGMA user_version` to the old version.
   - Opens the file with the adapter, and asserts the new version and that the row and the setting are still there.
     It also asserts that the new column or table works, and that opening it once more migrates nothing twice.
4. **Update the tests that name the version**: `TestSchemaIsAtVersionOne` (its name, the `require.Len(t, all, 1)`, and the version) and the version in `TestBackupHoldsEntriesAndAliases`.
5. **Do the rest of the path**, in [Complete the path for a new column](#complete-the-path-for-a-new-column).
   Nobody clears any data in this regime; that's the point of it.

## Complete the path for a new column

The schema is the smallest part.
The steps for a column of `entries` are in the order that builds.

To complete the path for a new column, follow these steps:

1. `entity.Entry` in `internal/core/entity/entry.go`: the field.
2. `internal/adapters/sqlite/adapter.go`, four places that must agree:
   - The constant `entryColumns`.
   - The `rows.Scan` in `entries()`, in the same order.
   - `args` in `saveEntry()`, and the `?` list of its `INSERT` (d60bae1 took it from 16 to 18).
   - The `SET` list of its `UPDATE`.
3. The adapter's tests: `someEntry` in `adapter_test.go` gets a value for the field.
   `TestEntryRoundTrip` asserts it after an insert and after an update, and the zero value on a bare entry.
4. The journal, `internal/core/domain/journal.go`: where a stretch gets the value (`write`), where it's added to the day's entry (`add`), and where two entries merge on a rename (`rename`).
   Tests go beside `journal_stars_test.go`.
   The domain's database fakes (`fakeLogDatabase`, `fakeLogTx` in `journal_test.go`) keep whole entries and need no change.
5. The overlay: `merged` in `internal/overlay/logmodel.go` adds lines together and needs the field too.
   Showing it is [Show a new value](../show-new-value/index.md).
6. `EntryLine` in `logbook.go` if the copied line should carry it, and `tools/shot/fake.go` for a picture of it.
7. Update [Database](../../../reference/database/index.md) and [Data model](../../../reference/data-model/index.md).

## Verify the change

Run the checks and a drawn replay:

```sh
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=darwin go run ./tools/replay testdata/replay/maps-1x
```

The replay prints the log it wrote as `entry:` lines.
Check a column the journal fills there, or in a replay test (`tools/replay/maps_test.go`, `party_test.go`).
Never run a check against the owner's real data folder: the tests open their databases under `t.TempDir()`.

## Common mistakes

- **A new file during development**: it works, and it isn't what the owner decided.
  Until there's a release, the change goes into 0001.
- **Editing 0001 after a release**: nothing fails on your machine, because your database is fresh.
  Every user's database is already at version 1 and never runs the file again.
- **The four lists out of step**: `entryColumns`, the `Scan`, `args`, and the placeholders are matched by position.
  One column too few is an SQL error at run time, not at compile time.
  A swapped pair of the same type is no error at all.
  `TestEntryRoundTrip` catches both only if `someEntry` gives every field a different value.
- **Forgetting `merged`, `add` or `rename`**: the column is stored and read, and silently drops out when two lines are put together.
  None of the three fails to compile without it.
  `TestMergedAndGroupRow` in `internal/overlay/logmodel_test.go` is where the overlay's sum is held.
- **A gap or a repeat in the numbers**: `0003` without `0002`, or two files with the same number, stops msct at start with `*ErrMigration`.
- **Downgrades**: there are none.
  A database from a newer msct is refused.
  A test that needs an old schema builds it by hand, as the deleted upgrade test did.
- **Touching the owner's database**: not to look, not to "just clear it".
  Refer to the "Limits" section of [CLAUDE.md](../../../../CLAUDE.md).

## Next steps

- [Database](../../../reference/database/index.md) and [Data model](../../../reference/data-model/index.md).
- [Farming log](../../../how-msct-works/farming-log/index.md) and [Adapters](../../../how-msct-works/adapters/_index.md).
- [Errors](../../../reference/errors/index.md): `ErrMigration`, `ErrDatabase`.
- [Add a reader part](../add-reader-part/index.md): the change d60bae1 made the columns for.

## Source files

- `internal/adapters/sqlite/migrations/0001_kv_entries.sql`: commit d60bae1, two columns added inside migration 0001
- `internal/adapters/sqlite/adapter.go`: `steps`, `migrate`, `apply`, `entries`, `saveEntry`
- `internal/adapters/sqlite/adapter_test.go`
- `internal/adapters/sqlite/entries_test.go`: commit 66f21c2 ("refactor: squash two migrations into one"), which also shows what a second migration and its upgrade test looked like, in the lines it deleted
- `docs/plan.md`: the owner's two decisions
