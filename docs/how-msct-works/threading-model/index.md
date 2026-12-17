---
title: "Threading model"
linkTitle: "Threading model"
description: "Which goroutine and which thread owns each part of msct: the engine goroutine, the mailbox and the board, the main thread, the hotkeys, SQLite, and how start, shutdown, and containment work."
keywords:
  - msct
  - threading
  - goroutines
  - concurrency
  - engine
weight: 200
---

# Threading model

msct keeps its state safe without locks in the core.
One goroutine owns every stateful domain object.
The UI sends its commands through a mailbox and reads published copies.
This page explains who owns what, which calls need the main thread, and what happens at start, at shutdown, and when a part panics.

## The engine goroutine

The engine goroutine is the only owner of the stateful domain objects:

- `Screen`, with the readers it holds, which keep working memory between looks.
- `GameWindow`.
- `TextReader`.
- `Session`, with its `ExpTracker`, `MesoTracker`, `PotionTracker`, and `StarTracker`.
- `Journal`.
- `Watch`.

There are no mutexes in the core, and no lock is ever held across a port call.

## Stateless domain objects

Three domain objects are stateless: they hold only a port.
That makes them safe to call beside the engine, from the overlay's goroutines and the hotkeys':

- `Logbook`: reads log rows.
- `Settings`: typed get/save.
- `Desktop`: lists windows, gives the dock from a window's live bounds and a published `GameGeometry`, copies text, and opens the data folder.

## Writes go through the mailbox

The UI never touches a domain object.
Writes are `valobj.Command` values submitted to the engine's mailbox: `Start`, `Pause`, `Reset`, `SaveLog`, `SetNoReset`, `SetLogRun`, `SetLevel`, `SelectArea`, `PickWindow`, `RenameMap`, `SetNote`, `DeleteEntry`, and `ApplySettings`.

The engine runs them between looks, stamped with its own clock, so they take effect within one frame, not one look:

- While it waits for the next tick, it runs each command the moment it arrives.
- The ones sent during a look run in the order they were sent, as soon as the look is over.

## Reads come from the board

Reads are immutable copies that the engine publishes after every look and command, through an atomic pointer (`Board`): the `Snapshot` and the last capture view.
Log rows are read from SQLite through `Logbook`.

## The main thread

Ebitengine owns the main thread.
AppKit calls run through `ebiten.RunOnMainThread`: the window level, the place and activation policy, the pasteboard, and opening the data folder.
ScreenCaptureKit and Vision completion handlers are bridged with a semaphore and a timeout on the engine goroutine.

On Windows (`adapters/winocr`, wired in Phase 23), the engine goroutine locks its OS thread for one text read and makes every Windows Runtime call on it.
It polls the recognition's status every millisecond, up to the same kind of timeout.
The process's multithreaded apartment, kept alive by the adapter, needs no thread of its own.

## Hotkeys

Hotkeys run on a goroutine of their own (`adapters/carbon`).
Every 250 ms, it asks `ports.Windows.Frontmost` what's in front, and registers or lets go of the keys.

Carbon is called on the main thread only.
The shim hands each call to the main dispatch queue and waits for it, two seconds at most.
A call that isn't answered in time is made again at the next look.
Ebitengine's event loop serves that queue.
A press comes back on the main thread, through a `cgo.Handle`, as a non-blocking send to the goroutine, which calls `ports.API` like a click would.

On Windows (`adapters/winhotkey`, wired in Phase 23), the same gate hands its calls instead to one goroutine locked to its OS thread, which owns that thread's message queue.
It's woken with a posted message, and makes each call in two seconds at most, as on macOS.
A press comes to it as `WM_HOTKEY`, a non-blocking send to the gate's goroutine.
Nothing needs the main thread.

The adapter and the overlay share their state (the reported status, the hold) only through the API adapter.

## SQLite

SQLite runs with WAL, `busy_timeout`, one write connection, and a few read connections.
Writes queue behind each other in Go and begin with `BEGIN IMMEDIATE`.
The engine goroutine writes log rows, and the day of the last backup.
Settings are written on the goroutine that calls the API: the overlay's game loop, or the hotkey goroutine.

## Start

`cmd/msct` takes the single-instance lock (`adapters/lockfile`, `msct.lock` in the data directory) before it opens the database.
A second copy says so, and shows an alert when it would have opened the overlay.
It then exits, having opened nothing.
A lock left by a copy that's gone is the system's to release, so the next copy takes it.

## Shutdown

`Update` returns `ebiten.Termination` when the context is cancelled or the user quits, and the system closing the window ends the loop too.
Shutdown then runs in this order:

1. Before it returns `ebiten.Termination`, `Update` stores what's left to store: what's in a field, and the pill's place while the pill shows.
2. The hotkeys are let go, on the main thread, which pumps its run loop while it waits.
3. The engine's own context is cancelled.
   It outlives the overlay's, so what the overlay stores on its way out still reaches it.
4. msct waits for the engine.
5. The engine flushes the open log stretch through `Watcher.ProcessStop`.
6. The capture is closed.
7. The database is closed.
8. The lock is released.

The engine runs the commands still in its mailbox, then calls `ProcessStop` exactly once, with a context that isn't the cancelled one.
It has five seconds.
After that, `Submit` answers `*engine.ErrStopped`.

## Containment

Each reader part runs under a `recover` that turns a panic into `*valobj.ErrPartFailed{Part}` and pauses that part.
The engine also recovers around a whole look and retries after 5 s.

## Related documentation

- [Engine and runtime](../engine/index.md): the detail this page leaves out.
- [Ports](../../reference/ports/index.md): who calls each port on which goroutine.
- [Architecture](../architecture/index.md): the hexagon and the composition root.

## Source files

- `cmd/msct/`
- `internal/adapters/carbon/`
- `internal/adapters/winhotkey/`
- `internal/adapters/winocr/`
- `internal/adapters/lockfile/`
