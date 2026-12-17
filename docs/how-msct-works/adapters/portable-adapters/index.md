---
title: "Portable adapters"
menuTitle: "Portable adapters"
description: "How msct's plain Go adapters that run on every system work: the lockfile that keeps one copy running, the SQLite database, the replay and textfile adapters, and the api and watcher adapters."
keywords:
  - msct
  - adapters
  - sqlite
  - replay
  - lockfile
weight: 400
---

# Portable adapters

These adapters are plain Go with no platform pair, apart from the lockfile's three sides.
Apart from the lockfile's system lock, they run the same way on macOS and on Windows.
Each section names the port the adapter implements, how it works, its errors, and which goroutine may call it.

## lockfile

### No port

`cmd/msct` uses lockfile directly to keep msct to one copy per data directory.
Two copies would each keep their own log and settings in the same database.

### How it works

`Acquire` opens `msct.lock` (`FileName`, mode 0600 on Unix) in the data directory and takes the system's lock on it, exclusive and without waiting.
On Unix that's `flock`.
On Windows it's `LockFileEx` on one byte far past the content.
A Windows lock keeps other processes from reading the bytes it covers, and the second copy reads the process id at the start.

When another open file holds the lock, `Acquire` answers `*lockfile.ErrRunning` with the process id read from the file.
Otherwise it writes its own.

`Release` empties the file, unlocks it, and closes it.
A file that can't be emptied is the error only when the unlock and the close worked.
Otherwise it's logged, and the failure after it is returned.

### A stale lock

The lock is the operating system's, not the file: the system lets go of it when the process ends, however it ends.
A lock left by a copy that crashed or was killed is taken by the next one (`TestTheLockOfAKilledCopyIsTakenOver`).
So is a leftover file (`TestALeftoverFileIsTakenOver`).

The file only says who holds the lock, for the second copy's message.
It's never removed: a copy that opened it a moment before it was removed could then lock a file nobody else sees.

### Files

The files are `adapter.go` and three sides:

- `lock_unix.go` (build tag `unix`)
- `lock_windows.go` (`windows`)
- `lock_other.go` (`!unix && !windows`)

The tests run on Unix and Windows; the 0600 check is Unix only.

### Errors

lockfile answers `*lockfile.ErrRunning` and `*lockfile.ErrLock`.

### Threading

The main goroutine alone calls it, first thing and last thing.

## sqlite

### Port

`sqlite` implements `ports.Database`, and `ports.DatabaseTx` for a rename that makes two lines one.

### How it works

The adapter uses `modernc.org/sqlite`, a pure Go driver, so there's no cgo, no shim, and no platform pair.
The file is in WAL mode with a busy timeout (`DefaultBusyTimeout`, 5 s).

There's one write connection, whose transactions begin with `BEGIN IMMEDIATE`, and a small pool of read connections (`readers`, 4).
More than one goroutine writes: the engine (log lines), and the overlay's game loop and the hotkey goroutine (settings).
With one connection, their writes queue behind each other in Go instead of meeting `SQLITE_BUSY` in the file (`TestTwoGoroutinesWritingAtOnce`).
Reads never wait for a write.

The schema, the migrations, the pragmas, the `kv` keys, and the backups are in [Database](../../../reference/database/index.md).

### Errors

sqlite answers `*sqlite.ErrDatabase`, `*sqlite.ErrNoPath`, `*sqlite.ErrNoBackups`, `*sqlite.ErrMigration`, and `*sqlite.ErrTxDone`.
For what isn't there, it answers `*valobj.ErrNoSetting` and `*valobj.ErrNoEntry`.

### Tests

`adapter_test.go` and `entries_test.go` run against real files in a temporary folder.

## replay

### Ports

`replay` implements `ports.Windows`, `ports.Capture`, and `ports.Clock`, all three from one folder of PNGs.
A session captured once is looked at again, as fast as the machine goes and the same way every time.
`tools/replay` and the tests use it.

### How it works

The pictures are whole-window captures named `frame-20060102-150405.000.png`, as `tools/capture` writes them, served oldest first.
`Window` serves the next one at each call.
After the last, it answers `*valobj.ErrNoWindow`, as if the game were gone.

`Now` is the time in the name of the picture the next capture will serve.
So each look is stamped with the moment its picture was taken (`TestAdapterServesTheFramesInStepWithItsClock`).

There's one window, and `Find` returns it to any rule but one that names another window's number.

A PNG doesn't say how many pixels a point of its window was, so `WithScale` tells the adapter (2 for a capture from a Retina display).
That's what lets `GameWindow` measure the title bar.

### Threading

replay isn't safe for several goroutines: the engine goroutine owns it.
It's plain Go, with no platform pair.

### Errors

replay answers `*replay.ErrNoFrames` and `*replay.ErrRead`.

## textfile

### Port

`textfile` implements `ports.TextRecognizer`, answered from a file of recorded answers instead of Vision.
That way a replayed session reads the same map names and classes every time, on any system.

### How it works

The file is JSON: an `about` line and `answers`, a map from a picture's fingerprint to its text.
`Fingerprint` is a SHA-256 over the picture's size and every pixel, of which 12 bytes are kept.
A picture the file doesn't know reads as nothing and is counted (`Missed`).

`WithRecorder` puts a real recognizer behind the file: an unknown picture is shown to it, and its answer added.
`Save` writes the file back.
That's how `tools/replay -record-text` makes one (`TestRecordThenAnswer`).

Because the fingerprint covers every pixel, the answers hold on the kind of processor they were recorded on.
Where floating-point rounding differs, a picture can differ in one grey level and miss.

### Threading

The engine goroutine owns it.

### Errors

textfile answers `*textfile.ErrFile` and `*textfile.ErrBadImage`.

## api and watcher

These are the two inbound adapters of the core.

- **`adapters/api`**: the `ports.API` over the mailbox, the board, and the stateless domain objects.
- **`adapters/watcher`**: the `ports.Watcher` over `ports.Watch`, called only by the engine.

Both are plain Go, and both answer `*valobj.ErrNilDomain` when a dependency wasn't wired.
[Engine and runtime](../../engine/index.md) describes them.

## Related documentation

- [Platform pairs and shims](../platform-pairs/index.md): the lockfile's three sides beside the macOS and Windows pairs.
- [Windows support](../windows-support/index.md): which of these adapters run as they are on Windows.

## Source files

- `internal/adapters/lockfile/*`
- `internal/adapters/sqlite/*`
- `internal/adapters/replay/*`
- `internal/adapters/textfile/*`
- `internal/adapters/api/*`
- `internal/adapters/watcher/*`
- `internal/ports/secondary.go`
- `internal/core/valobj/errors.go`
- `cmd/msct/main.go`: the lockfile's caller
