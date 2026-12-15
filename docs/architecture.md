# Architecture

msct is a hexagonal architecture: one `internal/ports` package, a core split into
`entity / valobj / domain`, one package per adapter, and a `main.go` that wires outbound
adapters → domains → inbound adapters. Two deliberate choices: there is **no `core/service`
layer** (domain objects hold the secondary ports themselves), and `pixel` lives at
`internal/pixel`, outside the core.

This page is the short overview: the hexagon, where things are, the dependency rule and the
threading model. How each part works is on its own page: "Subsystems" below is the map, and
[the index](README.md) lists every page.

## The hexagon

```mermaid
flowchart LR
    subgraph driving["Driving side (primary)"]
        overlay["internal/overlay"]
        carbon["adapters/carbon (hotkeys)"]
        api["adapters/api"]
        engine["internal/engine (one goroutine owns all core state)"]
        watcher["adapters/watcher"]
    end
    subgraph core["Core"]
        domain["core/domain: readers, trackers, journal, game window, text reader, logbook, settings, desktop"]
    end
    subgraph driven["Driven side (secondary)"]
        quartz["adapters/quartz"]
        sck["adapters/screencapturekit"]
        vision["adapters/vision"]
        sqlite["adapters/sqlite"]
        appkit["adapters/appkit"]
        replay["adapters/replay (a folder of PNGs)"]
        textfile["adapters/textfile (recorded answers, for a replay)"]
    end
    overlay -->|"ports.API"| api
    carbon -->|"ports.API"| api
    api -->|"ports.Mailbox: commands"| engine
    api -->|"reads: Board, Logbook, Settings, Desktop"| domain
    engine -->|"ports.Watcher"| watcher
    watcher -->|"ports.Watch"| domain
    domain -->|"ports.Windows"| quartz
    domain -->|"ports.Capture"| sck
    domain -->|"ports.TextRecognizer"| vision
    domain -->|"ports.Database"| sqlite
    domain -->|"ports.Clipboard, ports.Opener"| appkit
    overlay -->|"ports.OverlayWindow"| appkit
    carbon -->|"ports.Windows"| quartz
    domain -.->|"ports.Windows, ports.Capture"| replay
    domain -.->|"ports.TextRecognizer"| textfile
    engine -.->|"ports.Clock"| replay
```

Flow: inbound adapter → domain → secondary port. Nothing sits between the domain and a port.

A solid arrow is what `cmd/msct` wires. A dotted one is what `tools/replay` wires in its
place: the window list, the capture and the clock from a folder of pictures, the text from a
file. In production the engine's `ports.Clock` is `engine.SystemClock`. `headless.Printer`
(for `msct -headless` and `tools/replay`) wraps the `ports.Watcher` between the engine and
`adapters/watcher`. `adapters/lockfile` stands behind no port; only `cmd/msct` uses it. Every
interface, with who implements and who calls it, is in [ports](reference/ports.md).

## The composition root

`cmd/msct/main.go` is the one place that wires the program: outbound adapters, then domain
objects (each with `domain.DefaultRules()`), then inbound adapters, then the runtime: the
engine on a goroutine of its own, the hotkeys, and the overlay on the main thread, or with
`-headless` the engine alone on the main goroutine. The start-up order and the reasons for it,
the mailbox, commands and shutdown are in [the engine](subsystems/engine.md).

## Project layout

```
cmd/msct/main.go                    composition root: the overlay app (-headless prints instead of drawing)
internal/
  ports/
    core.go                         domain interfaces
    primary.go                      API, Watcher, Mailbox
    secondary.go                    Windows, Capture, TextRecognizer, Database, DatabaseTx, OverlayWindow, Clipboard, Opener, Clock
  core/
    entity/                         things with identity or catalogue data
    valobj/                         value objects (incl. raw image types), commands, results, typed errors
    domain/                         the rules: readers, trackers, journal, and the objects that hold the secondary ports
  pixel/                            pure image maths over valobj image types (used by the domain; no I/O, no cgo)
  adapters/
    api/adapter.go                  inbound: ports.API (commands to the mailbox, reads from the board)
    watcher/adapter.go              inbound: ports.Watcher (look, command, stop)
    carbon/                         inbound: global hotkeys calling ports.API, registered while the game or msct is in front
    lockfile/                       one copy of msct per data directory (flock on msct.lock); used by cmd/msct only
    quartz/                         outbound: window list, one window's bounds, frontmost app, Screen Recording permission
    screencapturekit/               outbound: window-alone capture
    vision/                         outbound: text recognition
    appkit/                         outbound: overlay window level, place and activation, pasteboard, open folder; an alert for cmd/msct
    sqlite/                         outbound: log and settings; migrations/*.sql
    replay/                         outbound: Windows + Capture + Clock served from a folder of PNGs
    textfile/                       outbound: text recognition answered from a file of recorded answers (tools/replay)
  engine/                           look loop + mailbox; drives ports.Watcher; owns the clock
  headless/                         a ports.Watcher that prints one line per look, for msct -headless and tools/replay
  overlay/                          Ebitengine delivery: views + kit/ (widgets); uses ports.API and ports.OverlayWindow
  config/                           config.New(config.WithX()...) from env, typed errors
  logs/                             slog handler
assets/                             embed.go + game font JSON, potion table, star table, party shapes, filter bar, Manrope, README.md, NOTICE.md
tools/{doctor,capture,readframe,replay,shot,npz2png}/main.go   Go dev tools; tools/internal/frames is what several of them share
tools/arch.sh                       the dependency rule below, run by `task arch`
tools/parity/                       dev-only Python: msct's own scripts calling OpenCV, write goldens and drawn scenes (not part of the build; nothing downloaded is ever run, except the pinned test-scene generators and readers, in a network-blocked sandbox, to write test data)
docs/README.md                      the index of the documentation: start there
docs/architecture.md                this page
docs/rules.md                       the tracking rules in plain words
docs/plan.md, docs/history.md       the build plan, and what each phase built
docs/{guides,subsystems,howto,reference}/   how to work here, how each part works, recipes for common changes, lookup pages
packaging/Info.plist                the bundle's Info.plist; `task app` builds build/msct.app (git-ignored) and signs it ad hoc
packaging/icon/                     the app icon: two SVGs and the checked-in AppIcon.icns that `task icon` renders from them
testdata/{frames,synth,golden,replay}/   test frames; scenes drawn by tools/parity (with OpenCV, and by the pinned test-scene generators); OpenCV's outputs and the recorded answers; drawn sessions to replay
Taskfile.yml                        the tasks; every go command with GOOS=darwin
```

Which phase of the build plan built which of these is in [history](history.md).

## Subsystems

One page per part of the program. Read [one look](subsystems/one-look.md) first; the others
start where it stops.

| Page | What it explains |
|---|---|
| [One look](subsystems/one-look.md) | What happens between two ticks, from finding the game's window to the published Snapshot, with the pacing of the reader parts |
| [The EXP line](subsystems/exp.md) | Finding and reading the line on the status bar, the filter watch, the level badge, and `ExpTracker` (gains, level-ups, deaths, rates) |
| [The session](subsystems/session.md) | `Session`, which holds the trackers, pauses by itself, keeps the numbers to one map and one character, and builds the Snapshot |
| [Mesos](subsystems/mesos.md) | The game's small fonts and the run reader, the mesos box, the money windows, `MesoTracker` and the net mesos |
| [Map name and class](subsystems/map-and-class.md) | The two texts read through the text recognizer, the list of maps, aliases, and how a replay gets its text |
| [Party and items](subsystems/party-and-items.md) | The party size, the items used from the quick slots and their prices, and the throwing stars |
| [The farming log](subsystems/journal.md) | `Journal`, which times stretches and writes lines, the log's commands, and `Logbook`, which reads the log for the overlay |
| [Pixel](subsystems/pixel.md) | The image maths under the readers, and its parity with OpenCV |
| [The engine](subsystems/engine.md) | Start-up, the look loop, the mailbox and the clock, commands, the API adapter, stored settings, headless, shutdown |
| [The overlay](subsystems/overlay.md) | From a Snapshot to the card, the panels, docking, the pill, hotkeys and click-through, idling |
| [Adapters](subsystems/adapters.md) | Every package under `internal/adapters`, platform pairs and shims, what was measured on the owner's Mac, and a Windows backend |

## One look

One look is one pass over the game: one capture, every reader part on it, the session's
counting, the journal's step and a new Snapshot. The pipeline, which window is the game, the
pacing, and what is an error and what only a status are in
[one look](subsystems/one-look.md). What each part reads is on the feature pages:
[the EXP line](subsystems/exp.md), [the session](subsystems/session.md) (the character check),
[mesos](subsystems/mesos.md), [map name and class](subsystems/map-and-class.md),
[party and items](subsystems/party-and-items.md) and [the farming log](subsystems/journal.md).

## The overlay

`internal/overlay` is the Ebitengine window msct shows on the game. It talks to `ports.API`
and `ports.OverlayWindow` and to nothing else. Its layers, the kit, the card, the panels, the
pill, hotkeys, idling and `Script` are in [the overlay](subsystems/overlay.md).

## Docking on the game

The overlay docks on the game's window: in the free strip right of the game's interface, or
above that interface when the strip is too narrow. `Snapshot.Game`, `Windows.Bounds`,
`Desktop.Dock`, the fields of `valobj.Dock` and the docking machine are in the section
"Docking" of [the overlay](subsystems/overlay.md#docking).

## Settings and the engine

What the user changes is stored through `domain.Settings`, and the engine never writes it:
the API adapter stores first and then submits a command. What `Watch` hands on from the
stored settings on `CommandApplySettings`, and to whom, is in "Settings and the engine" of
[the engine](subsystems/engine.md#settings-and-the-engine); the keys are in
[database](reference/database.md).

## A Windows backend

The core, the engine, the overlay and the API adapter are plain Go, so a port of msct to
Windows needs new adapters and nothing else. Which ports they implement is in the section
"A Windows backend" of [adapters](subsystems/adapters.md#a-windows-backend).

## Dependency rule

Checked by `task arch` in every phase.

- `core/entity` and `core/valobj` import only the standard library.
- `internal/pixel` is a pure helper library outside the core. It imports only the standard
  library and `core/valobj` (the image types it operates on), and has no cgo.
- `core/domain` imports only the standard library, `ports`, `entity`, `valobj` and
  `internal/pixel`, the one sibling package the core may use. No cgo anywhere in core.
- Adapters import `ports`, `core/entity` and `core/valobj` (and `internal/pixel` if they need
  image maths). Nothing imports an adapter except `cmd/` and `tools/`.

`task arch` (`tools/arch.sh`) turns this into four checks over `GOOS=darwin go list`: the
first three over everything a package depends on (`-deps`), the fourth over what each package
imports itself.

1. `./internal/core/...` lists no `internal/adapters`, `internal/overlay`, `internal/engine`,
   `ebiten` or cgo (`C`, `runtime/cgo`), and outside the standard library only
   `internal/core/...`, `internal/ports` and `internal/pixel`.
2. `core/entity` and `core/valobj` each list nothing outside the standard library but
   themselves (so no `internal/ports`, and neither imports the other).
3. `internal/pixel` lists nothing outside the standard library but itself and `core/valobj`,
   and no cgo.
4. No package under `internal/` imports `internal/adapters/...`.

That the overlay does not import `core/domain` is true of its imports (of msct's own
packages only `core/entity`, `core/valobj`, `ports` and `overlay/kit`), but it is not one of
the four checks.

## Threading model

- **The engine goroutine is the only owner of the stateful domain objects**: `Screen` (with
  the readers it holds, which keep working memory between looks), `GameWindow`, `TextReader`,
  `Session` (with its `ExpTracker`, `MesoTracker`, `PotionTracker` and `StarTracker`),
  `Journal` and `Watch`. No mutexes in the core, and no lock is ever held across a port call.
- **Three domain objects are stateless** (they hold only a port) and are therefore safe to
  call beside the engine, from the overlay's goroutines and the hotkeys': `Logbook` (read log
  rows), `Settings` (typed get/save) and `Desktop` (list windows, the dock from a window's
  live bounds and a published `GameGeometry`, copy text, open the data folder).
- The UI never touches a domain object. Writes are `valobj.Command` values submitted to the
  engine's mailbox (`Start`, `Pause`, `Reset`, `SaveLog`, `SetNoReset`, `SetLogRun`,
  `SetLevel`, `SelectArea`, `PickWindow`, `RenameMap`, `SetNote`, `DeleteEntry`,
  `ApplySettings`). The engine runs them between looks, stamped with its own clock, so they
  take effect within one frame, not one look: while it waits for the next tick it runs each
  command the moment it arrives, and the ones sent during a look run in the order they were
  sent as soon as the look is over.
- Reads are immutable copies the engine publishes after every look and command through an
  atomic pointer (`Board`): the `Snapshot` and the last capture view. Log rows are read from
  SQLite through `Logbook`.
- Ebitengine owns the main thread. AppKit calls (window level, place and activation policy,
  pasteboard, opening the data folder) run through `ebiten.RunOnMainThread`. ScreenCaptureKit
  and Vision completion handlers are bridged with a semaphore and a timeout on the engine
  goroutine.
- **Hotkeys** run on a goroutine of their own (`adapters/carbon`): every 250 ms it asks
  `ports.Windows.Frontmost` what is in front and registers or lets go of the keys. Carbon is
  called on the main thread only: the shim hands each call to the main dispatch queue and
  waits for it (two seconds at most; a call not answered in time is made again at the next
  look), and Ebitengine's event loop serves that queue. A press comes back on the main
  thread, through a `cgo.Handle`, as a non-blocking send to the goroutine, which calls
  `ports.API` like a click would. The adapter and the overlay share their state (the
  reported status, the hold) only through the API adapter.
- SQLite: WAL, `busy_timeout`, one write connection (writes queue behind each other in Go
  and begin with `BEGIN IMMEDIATE`) and a few read connections. The engine goroutine writes
  log rows, and the day of the last backup. Settings are written on the goroutine that calls
  the API: the overlay's game loop, or the hotkey goroutine.
- **Start:** `cmd/msct` takes the single-instance lock (`adapters/lockfile`, `msct.lock` in
  the data directory) before it opens the database; a second copy says so (and shows an
  alert when it would have opened the overlay) and exits having opened nothing. A lock left
  by a copy that is gone is the system's to release, so the next copy simply takes it.
- **Shutdown:** `Update` returns `ebiten.Termination` when the context is cancelled or the
  user quits (the system closing the window ends the loop too), after storing what is left to
  store: what is in a field, and the pill's place while the pill shows → the hotkeys are let
  go (on the main thread, which pumps its run loop while it waits) → the engine's own
  context is cancelled (it outlives the overlay's, so what the overlay stores on its way
  out still reaches it) → wait for the engine → the engine flushes the open log stretch
  through `Watcher.ProcessStop` → close the capture → close the database → release the
  lock. The engine runs the commands still in its mailbox, then calls `ProcessStop` exactly
  once, with a context that is not the cancelled one (it has five seconds); `Submit` after
  that answers `*engine.ErrStopped`.
- **Containment:** each reader part runs under a `recover` that turns a panic into
  `*valobj.ErrPartFailed{Part}` and pauses that part; the engine also recovers around a
  whole look and retries after 5 s.

The detail this section leaves out is in [the engine](subsystems/engine.md); who calls each
port on which goroutine is in [ports](reference/ports.md).

## Time

The core takes time only as `now` arguments; nothing in `core/` calls `time.Now()`, so
replay is deterministic. `ports.Clock` is injected into the engine and nowhere else:
`engine.SystemClock` in production, and in a replay `adapters/replay` itself, whose time is
the one in the name of the picture the next capture will serve. The engine's own waiting
(the tick, the pause after a panic) is on the machine's clock, and a replay switches it off
(`engine.WithoutPacing`).

## Data

Data lives in `os.UserConfigDir()/msct/` (`~/Library/Application Support/msct/`), or in
`MSCT_DATA_DIR` when set: `overlay.db`, `backups/` and `msct.lock`. `cmd/msct`
makes the folder on first run with mode 0700. The database's schema is versioned with
`PRAGMA user_version` and the embedded `migrations/NNNN_*.sql`; `Database.Backup` writes
`backups/overlay-YYYYMMDD.db` with `VACUUM INTO` and keeps the newest seven (`Journal` calls
it before the first line it writes on a day, and before the first rename, note or delete of a
day, when the log has lines). The pill's place, the drawer, the opacity and the other
settings (the picked application and the selected area among them) persist across launches;
session numbers and the places the readers remember start from zero each launch. The old
terminal's files under `~/.config/msct`, `~/.local/share/msct`, `~/.cache/msct` and
`~/.local/state/msct` are never opened or deleted. The schema, the `kv` keys, the migrations
and the backups are in [database](reference/database.md).
