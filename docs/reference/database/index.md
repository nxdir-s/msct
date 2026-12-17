---
title: "Database"
menuTitle: "Database"
description: "The SQLite database msct keeps in its data folder, documenting every table and column, the kv settings keys, schema migrations, connections, transactions, backups, and file locations."
keywords:
  - msct
  - sqlite
  - schema
  - backups
weight: 1100
---

# Database

msct keeps what must outlive a launch in one SQLite file, `overlay.db`: the settings and the farming log.
This page lists the data folder, the schema, every stored key, and how the file is opened, migrated and backed up.
To look at a database by hand, refer to [Inspect a copy of the database](../../troubleshoot/inspect-database-copy/index.md).

The adapter is `sqlite.Adapter`, which implements `ports.Database`.
It uses `modernc.org/sqlite`, a SQLite in pure Go, so the database also works in a build without cgo.

## The data folder

msct's data is in `~/Library/Application Support/msct` (`%AppData%\msct` on Windows, or in `MSCT_DATA_DIR`).
msct makes the folder on first run, for its owner alone.

| Path | What it is | Made by |
|---|---|---|
| `os.UserConfigDir()/msct`, on macOS `~/Library/Application Support/msct`, on Windows `%AppData%\msct` (the roaming profile) | The data folder, mode 0700 (on Windows the mode is not used: the folder takes the profile's permissions). `MSCT_DATA_DIR` names another | `cmd/msct`, at start |
| `overlay.db` | The database: the settings and the log. Beside it SQLite keeps its write-ahead files, `overlay.db-wal` and `overlay.db-shm`, while the database is open | The adapter, at first open |
| `backups/` | The daily copies, mode 0700: a copy of the database before the first log line of each day; the last seven | The adapter, at the first backup |
| `msct.lock` | The single-instance lock: an advisory `flock` (on Windows `LockFileEx` on one byte far past the content), with the holder's process id written in. It is never removed | `adapters/lockfile` |

**Settings** > **Data folder** opens it.
Nothing in it is ever sent anywhere.

`cmd/msct` takes the lock before it opens the database, so two copies of msct never write one file.
`tools/replay` keeps its own `replay.db` in a temporary folder and removes it afterwards; no tool opens the data folder.

## Schema

One migration makes the three tables.
The schema version is 1.

```mermaid
erDiagram
    kv {
        TEXT key PK
        TEXT value
    }
    entries {
        INTEGER id PK
        TEXT date
        TEXT map
        TEXT map_read
        INTEGER level
        TEXT job
        INTEGER party
        INTEGER exp
        REAL seconds
        INTEGER estimated
        INTEGER mesos
        REAL mesos_seconds
        INTEGER potion_cost
        TEXT potions
        REAL potion_seconds
        INTEGER stars
        REAL star_seconds
        TEXT note
        INTEGER updated_at
    }
    aliases {
        TEXT name PK
        TEXT shown
    }
    aliases }o..o{ entries : "renames the map of"
```

No foreign key joins the tables.
The dotted line is a relation by value: `aliases.shown` is a name that `entries.map` may hold.

### kv

One row per stored value, as text.
The table is `WITHOUT ROWID`.

| Column | Type | Meaning |
|---|---|---|
| `key` | `TEXT NOT NULL PRIMARY KEY` | The key: refer to [The kv keys](#the-kv-keys) |
| `value` | `TEXT NOT NULL` | The value in the key's own format |

### entries

The farming log, one row per line.
Every column but `id` is declared `NOT NULL`.
`Database.Entries` returns the rows `ORDER BY date DESC, id DESC`: the newest day first.

| Column | Type | Default | `entity.Entry` field | Meaning |
|---|---|---|---|---|
| `id` | `INTEGER PRIMARY KEY AUTOINCREMENT` | | `ID` | The line's identity. An id is never used twice |
| `date` | `TEXT` | | `Date` | The local day, `2006-01-02` |
| `map` | `TEXT` | | `Map` | The map's name as shown |
| `map_read` | `TEXT` | `''` | `MapRead` | The name as read from the screen |
| `level` | `INTEGER` | 0 | `Level` | The character's level |
| `job` | `TEXT` | `''` | `Job` | The class |
| `party` | `INTEGER` | 1 | `Party` | The party size, 1 alone |
| `exp` | `INTEGER` | 0 | `Exp` | EXP gained |
| `seconds` | `REAL` | 0 | `Seconds` | Counted time |
| `estimated` | `INTEGER` | 0 | `Estimated` | 1 when some of the EXP was estimated from a percent-only bar |
| `mesos` | `INTEGER` | 0 | `Mesos` | Mesos gained |
| `mesos_seconds` | `REAL` | 0 | `MesosSeconds` | The time the mesos were counted over |
| `potion_cost` | `INTEGER` | 0 | `PotionCost` | The price of the items used |
| `potions` | `TEXT` | `'{}'` | `Potions` | A JSON object, item name to count |
| `potion_seconds` | `REAL` | 0 | `PotionSeconds` | The time items were counted over |
| `stars` | `INTEGER` | 0 | `Stars` | Throwing stars used |
| `star_seconds` | `REAL` | 0 | `StarSeconds` | The time stars were counted over |
| `note` | `TEXT` | `''` | `Note` | The user's note |
| `updated_at` | `INTEGER` | 0 | `Updated` | Last written, in Unix milliseconds. Zero is "never" |

The index `entries_by_key` is on `(date, map, level, job, party)`.

The *key of a line* is those five columns: day, shown map name, level, class and party size.
A party size of zero ("not read") counts as 1.
The key isn't a constraint of the table: `Journal` holds it (`logKey` in `journal.go`).
A new stretch with the key of a line that exists is added to that line, and lines that come to share a key after a rename become one.
How a stretch becomes a line is in [Farming log](../../how-msct-works/farming-log/index.md).

### aliases

The map names the user renamed.
The table is `WITHOUT ROWID`.

| Column | Type | Meaning |
|---|---|---|
| `name` | `TEXT NOT NULL PRIMARY KEY` | The name as it was before the rename |
| `shown` | `TEXT NOT NULL` | The name the log shows instead |

A later read of `name` from the screen is logged as `shown`.
A rename of a line whose map is "Unknown map" writes no alias: it renames that line alone.

## The kv keys

Fourteen keys hold `entity.Settings`, and one belongs to the journal.
The constants are at the top of `domain/settings.go`.
A bool is stored as `1` or `0`.

| Key | Value format | Default | `entity.Settings` field | Written by |
|---|---|---|---|---|
| `gap_seconds` | A whole number, 1 to 3600 | `15` | `GapSeconds` | `Settings.Save` |
| `no_reset` | Bool | `0` | `NoReset` | `Settings.Save` |
| `opacity` | A whole number, 60 to 100 | `95` | `Opacity` | `Settings.Save` |
| `ui_scale` | One of `entity.UIScales()` | `100` | `UIScale` | `Settings.Save` |
| `position` | `x,y` in global points, each within 100000 of zero, or empty for "not placed" | empty | `X`, `Y`, `Placed` | `Settings.Save` |
| `click_through` | Bool | `0` | `ClickThrough` | `Settings.Save` |
| `log_open` | Bool | `0` | `LogOpen` | `Settings.Save` |
| `game_owner` | An application's name: one line, at most 200 bytes. Empty for the usual rule | empty | `GameOwner` | `Settings.Save` |
| `exp_area` | `x,y,w,h` in frame pixels, x and y not negative, w and h above zero, or empty for none | empty | `AreaX`, `AreaY`, `AreaW`, `AreaH` | `Settings.Save` |
| `hotkeys_on` | Bool | `1` | `HotkeysOn` | `Settings.Save` |
| `hotkeys` | A JSON object, action name to key (`"Shift+1"`), empty text for no key. Every action is written | `entity.DefaultHotkeys()` | `Hotkeys` | `Settings.Save` |
| `potions_on` | Bool | `1` | `PotionsOn` | `Settings.Save` |
| `potion_prices` | A JSON object, item name to mesos, none negative | `{}` | `PotionPrices` | `Settings.Save` |
| `stars_on` | Bool | `1` | `StarsOn` | `Settings.Save` |
| `journal.backup_day` | The day of the last backup, `2006-01-02` | not set | none | `Journal.backUp` |

What each setting means is in [Data model](../data-model/index.md).

- **Who writes**: `Settings.Save` writes all fourteen keys on every save, one statement each and not in a transaction.
  It runs on the goroutine of whoever called `API.SaveSettings`, `SelectArea`, `PickWindow` or `SetNoReset`; the engine only ever reads the settings.
  `journal.backup_day` is written on the engine goroutine.
- **Loading**: it never fails for a value.
  A key that's missing, doesn't parse or is out of range leaves its field at the default, field by field (`Settings.Load`).
- **Saving**: it checks first.
  Every value must load again as itself, or the save returns `*valobj.ErrBadSetting` and writes nothing.

### Legacy keys and stored values that are migrated in code

The schema has migrations; the values in `kv` don't.
Three things are handled in code:

- **The action name `compact`**: the hotkey that opens and shuts the log's drawer is stored under `compact` (`entity.HotkeyLog`).
  It took the place of the compact shape's key when the overlay was docked on the game, and kept the name so that a key the user chose stays theirs.
- **The old default hotkeys**: when "Save to log" got a key, the defaults moved up by one.
  This applies to stored keys that have no `save_log` entry, and in which every action that's stored still has its old default (`entity.LegacyDefaultHotkeys()`).
  Such keys move as a whole to the new defaults (`legacyHotkeys` and `storedHotkeys` in `settings.go`).
  Keys the user changed are kept.
  The move happens at load; the store is rewritten at the next save.
- **Repairs at load**: a stored key that isn't a valid hotkey becomes that action's default.
  Where two actions have the same key, the earlier one in `entity.HotkeyActions()` keeps it.
  An action name msct doesn't know is dropped, and an action that isn't stored gets its default if that key is free.

A key that no setting has any more is left in the table and never read.
The comment on `domain.Settings` says the overlay stored some before it docked on the game; the code no longer has their names.

## Migrations

The schema's version is SQLite's `PRAGMA user_version`.
The migrations are the files `migrations/NNNN_what.sql`, embedded in the binary.
At every open (`migrate` in `adapter.go`) the adapter does this, in order:

1. The files are listed in name order and checked.
   A name must be `NNNN_what.sql`, and the numbers must run 1, 2, 3 with no gap.
   Otherwise `*sqlite.ErrMigration` names the file.
2. A database whose version is higher than the last file's is refused, with `*sqlite.ErrMigration`: it was written by a newer msct, and this one won't touch it.
3. Every migration above the database's version runs, in order, each in one transaction that also sets `user_version` to its number.
   So a migration is applied whole or not at all.
   A failure is `*sqlite.ErrDatabase` with `Op` set to `migrate` and the file's name.
4. The log has one line, "database migrated", for each migration that ran.

`Adapter.SchemaVersion` reads the version back.
`0001_kv_entries.sql` is frozen: its head comment says that a schema change is a new file, `0002` next.
The steps for adding one are in [Add a migration](../../develop/extend-msct/add-migration/index.md).

## Connections and pragmas

The adapter opens the file twice.

| Pool | Connections | Used for | Transactions begin with |
|---|---|---|---|
| Write | 1 | Every write, the migrations, every `DatabaseTx` | `BEGIN IMMEDIATE` (`_txlock=immediate`) |
| Read | 4 | `Entries`, `Aliases`, `GetSetting`, and `Backup` | Not used for transactions |

One write connection means writers queue in Go and never meet `SQLITE_BUSY` in the file.
Every connection of both pools starts with the same four pragmas:

| Pragma | Value | Why |
|---|---|---|
| `journal_mode` | `WAL` | Readers do not block the writer, nor the writer them |
| `busy_timeout` | 5000 ms (`DefaultBusyTimeout`, `WithBusyTimeout`) | A statement waits for a lock before it gives up |
| `synchronous` | `NORMAL` | The usual setting with a write-ahead log |
| `foreign_keys` | `1` | On, though the schema has none yet |

The adapter is used from several goroutines at once:

- The engine goroutine: the journal, and the settings read again.
- The overlay's: `API.Entries`, `API.Settings`, `SaveSettings`.
- The hotkeys': `API.Settings`, `SaveSettings`.

Writes queue behind each other and reads never wait for a write.

## Transactions

`Database.NewTransactionAdapter` begins a transaction and returns a `ports.DatabaseTx` (`sqlite.TxAdapter`).
It has the same reads and writes of entries and aliases, then `Commit` or `Rollback`.
Any call on a transaction that's over, a second `Rollback` included, returns `*sqlite.ErrTxDone`.

One thing uses it: `Journal.Rename`.
Renaming a map changes every line of that map, writes the alias, repoints older aliases, and joins the lines that now share a key, adding their numbers and keeping both notes.
All of it commits together or not at all.
Every other write is one statement.

## Backups

`Database.Backup` writes a copy of the whole database with `VACUUM INTO`:

- The file is `backups/overlay-YYYYMMDD.db`, named by the local day.
  It's written as `overlay-YYYYMMDD.db.new` first and then renamed, so a copy is whole or not there.
  The statement runs on the read pool, so it doesn't hold the write connection.
- A second backup on the same day replaces the first.
- Afterwards only the newest copies are kept: 7 in production (`backupsKept` in `cmd/msct/main.go`, given to `sqlite.WithBackups`; `sqlite.DefaultKeep` is also 7).
  Files in the folder whose name isn't a backup's are left alone.
- An adapter built without `WithBackups` returns `*sqlite.ErrNoBackups`.

`Journal` asks for it before its first write of a day, and only when the log already has lines.
The day it last did is the key `journal.backup_day`, so restarting msct doesn't copy again.
A backup that fails doesn't stop the write: the journal returns `*valobj.ErrLogBackup` and tries again at the next write.
That behaviour and its tests are in [Farming log](../../how-msct-works/farming-log/index.md).

## Related documentation

- [Ports](../ports/index.md): `Database` and `DatabaseTx`, method by method.
- [Data model](../data-model/index.md): `entity.Entry` and `entity.Settings`.
- [Farming log](../../how-msct-works/farming-log/index.md): when a line is written, renamed, joined or backed up.
- [Add a setting](../../develop/extend-msct/add-setting/index.md) and [Add a migration](../../develop/extend-msct/add-migration/index.md).
- [Configuration](../configuration/index.md): `MSCT_DATA_DIR`.
- [Errors](../errors/index.md): the adapter's typed errors.
- [Inspect a copy of the database](../../troubleshoot/inspect-database-copy/index.md): reading a copy by hand.

## Source files

- `internal/adapters/sqlite/adapter.go`
- `internal/adapters/sqlite/migrations/0001_kv_entries.sql`
- `internal/core/domain/settings.go`
- `internal/core/domain/journal.go`
- `internal/adapters/lockfile/adapter.go`
- `cmd/msct/main.go`: the wiring, `backupsKept`
