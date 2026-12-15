# Add a migration

Use this recipe when the database's shape must change: a new column of the farming log, a new
table. A new **setting** is not such a change; settings are rows of the `kv` table, see
[add a setting](add-a-setting.md).

There are two regimes, and which one applies depends on a fact, not on taste: **has msct been
released?** As this page is written it has not. The repository has no git tag, and
`migrations/0001_kv_entries.sql` is the only migration. Check with `git tag` before you start,
and read the header of `0001_kv_entries.sql`, which states the rule.

Source: commit d60bae1 (two columns added inside migration 0001) and commit 66f21c2
("refactor: squash two migrations into one", which also shows what a second migration and its
upgrade test looked like, in the lines it deleted); `internal/adapters/sqlite/adapter.go`
(`steps`, `migrate`, `apply`, `entries`, `saveEntry`), `adapter_test.go`, `entries_test.go`;
the owner's two decisions recorded in `docs/plan.md`.

## Read first

- [The database](../reference/database.md): the tables, the columns, the pragmas, backups.
  This page does not repeat the schema.
- [Data model](../reference/data-model.md): `entity.Entry` field by field.
- [The farming log](../subsystems/journal.md): how a stretch becomes a row.

## The runner's rules

`adapters/sqlite` embeds `migrations/*.sql` and runs them when the adapter is built.

- `steps()` reads the embedded files. A name must be `NNNN_what.sql`: everything before the
  first `_` is the number, which must be above zero, and the numbers must be 1, 2, 3 and so
  on with no gap. Anything else is `*sqlite.ErrMigration` with the file's name and a reason
  ("the name must be NNNN_what.sql", "the name must start with its number",
  "expected number 2").
- `migrate()` reads `PRAGMA user_version` and applies every migration above it, in order. A
  database whose version is higher than the number of files is refused, not written to:
  `*ErrMigration`, "the database is at schema 3, newer than this msct knows (2)"
  (`TestMigrationRefusesANewerDatabase`).
- `apply()` runs one file's SQL and sets `PRAGMA user_version` to its number **in one
  transaction**. A file that fails leaves the database at the version before it; the error is
  `*sqlite.ErrDatabase` with `Op: "migrate <file name>"`.
- A new file and an empty file both start at version 0
  (`TestMigrationFromNothingAndFromAnEmptyFile`).

So a migration file is plain SQL with no `BEGIN` or `COMMIT` of its own, and a migration that
has been applied anywhere must never change: the runner will not run it again.

## Before the first release: change 0001

This is the regime today. The owner decided that while msct is in development there is one
migration, and a schema change goes into it.

1. **Edit `internal/adapters/sqlite/migrations/0001_kv_entries.sql`.** d60bae1 added two
   lines to `CREATE TABLE entries`:

   ```sql
   stars          INTEGER NOT NULL DEFAULT 0,
   star_seconds   REAL    NOT NULL DEFAULT 0,
   ```

   and a sentence to the file's header comment saying what they hold. Every column there is
   `NOT NULL`, and every one but `id`, `date` and `map` has a `DEFAULT`.
2. **Update the schema test.** `TestSchemaIsAtVersionOne` in `entries_test.go` asks
   `pragma_table_info('entries')` for the columns by name; d60bae1 added the check for
   `stars` and `star_seconds`.
3. **Do the rest of the path**, below.
4. **Tell the owner to clear the development data.** A database made before the change has
   applied 0001 already and is at version 1, so the runner applies nothing, and the table
   lacks the column the entry queries now name. The owner deletes `overlay.db` with its
   `-wal` and `-shm` files and the `backups/` folder, in `os.UserConfigDir()/msct` and in
   any other `MSCT_DATA_DIR` in use. **No agent touches those files**; say it in your report
   and leave it to the owner.

66f21c2 is the same regime applied backwards: it folded the then second migration
(`0002_aliases.sql`: the `aliases` table and `entries.estimated`) into 0001 and deleted it,
so a new file is at schema 1. It renamed `TestSchemaIsAtVersionTwo` to
`TestSchemaIsAtVersionOne` and deleted the upgrade test with the file it tested.

## After the first release: add 0002

From the first release on, 0001 is frozen. Nobody has done this yet in the current history;
the steps follow the runner's rules and the test 66f21c2 deleted.

1. **Write `migrations/0002_what.sql`** with only the change, for example
   `ALTER TABLE entries ADD COLUMN … NOT NULL DEFAULT …;`. The deleted `0002_aliases.sql`
   held an `ALTER TABLE … ADD COLUMN` and a `CREATE TABLE`. A column added this way needs a
   default, because the rows already there get it.
2. **Leave 0001 alone**, its header included.
3. **Bring back the upgrade test.** The owner's decision asks for it by name: a test like the
   deleted `TestMigrationFromVersionOne`. Read it with
   `git show 66f21c2 -- internal/adapters/sqlite/entries_test.go`. It:
   - builds a database file with the earlier migrations' SQL alone, through a plain
     `sql.Open`, not through the adapter;
   - inserts an entry row and a `kv` row and sets `PRAGMA user_version` to the old version;
   - opens the file with the adapter and asserts the new version, that the row and the
     setting are still there, that the new column or table works, and that opening it once
     more migrates nothing twice.
4. **Update the tests that name the version**: `TestSchemaIsAtVersionOne` (its name, the
   `require.Len(t, all, 1)` and the version) and the version in
   `TestBackupHoldsEntriesAndAliases`.
5. **Do the rest of the path**, below. Nobody clears any data in this regime; that is the
   point of it.

## The rest of the path for a new column

The schema is the smallest part. For a column of `entries`, in the order that builds:

1. `entity.Entry` in `internal/core/entity/entry.go`: the field.
2. `internal/adapters/sqlite/adapter.go`, four places that must agree:
   - the constant `entryColumns`;
   - the `rows.Scan` in `entries()`, in the same order;
   - `args` in `saveEntry()`, and the `?` list of its `INSERT` (d60bae1 took it from 16 to
     18);
   - the `SET` list of its `UPDATE`.
3. The adapter's tests: `someEntry` in `adapter_test.go` gets a value for the field, and
   `TestEntryRoundTrip` asserts it after an insert and after an update, and the zero value
   on a bare entry.
4. The journal, `internal/core/domain/journal.go`: where a stretch gets the value (`write`),
   where it is added to the day's entry (`add`) and where two entries merge on a rename
   (`rename`). Tests beside `journal_stars_test.go`. The domain's database fakes
   (`fakeLogDatabase`, `fakeLogTx` in `journal_test.go`) keep whole entries and need no
   change.
5. The overlay: `merged` in `internal/overlay/logmodel.go` adds lines together and needs the
   field too. Showing it is [show a new value](show-a-new-value.md).
6. `EntryLine` in `logbook.go` if the copied line should carry it, and `tools/shot/fake.go`
   for a picture of it.
7. [The database](../reference/database.md) and [data model](../reference/data-model.md).

## Checks

```
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=darwin go run ./tools/replay testdata/replay/maps-1x
```

The replay
prints the log it wrote as `entry:` lines; a column the journal fills should be checked there
or in a replay test (`tools/replay/maps_test.go`, `party_test.go`). Never run a check against
the owner's real data folder: the tests open their databases under `t.TempDir()`.

## Mistakes this code base makes easy

- **A new file during development.** It works, and it is not what the owner decided. Until
  there is a release, the change goes into 0001.
- **Editing 0001 after a release.** Nothing fails on your machine: your database is fresh.
  Every user's database is already at version 1 and never runs the file again.
- **The four lists out of step.** `entryColumns`, the `Scan`, `args` and the placeholders
  are matched by position. One column too few is an SQL error at run time, not at compile
  time; a swapped pair of the same type is no error at all. `TestEntryRoundTrip` catches
  both only if `someEntry` gives every field a different value.
- **Forgetting `merged`, `add` or `rename`.** The column is stored and read, and silently
  drops out when two lines are put together: none of the three fails to compile without it.
  `TestMergedAndGroupRow` in `internal/overlay/logmodel_test.go` is where the overlay's sum
  is held.
- **A gap or a repeat in the numbers.** `0003` without `0002`, or two files with the same
  number, stops msct at start with `*ErrMigration`.
- **Downgrades.** There are none. A database from a newer msct is refused. A test that needs
  an old schema builds it by hand, as the deleted upgrade test did.
- **Touching the owner's database.** Not to look, not to "just clear it". See `CLAUDE.md`,
  "Limits".

## See also

- [The database](../reference/database.md) and [data model](../reference/data-model.md).
- [The farming log](../subsystems/journal.md) and [the adapters](../subsystems/adapters.md).
- [Errors](../reference/errors.md): `ErrMigration`, `ErrDatabase`.
- [Add a reader part](add-a-reader-part.md): the change d60bae1 made the columns for.
