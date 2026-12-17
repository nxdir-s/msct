---
title: "Architecture"
menuTitle: "Architecture"
description: "How msct is built as a hexagonal architecture: the ports, the core, and the adapters, the composition root in cmd/msct, a map of every subsystem, and how msct handles time and data."
keywords:
  - msct
  - architecture
  - hexagonal
  - ports
  - adapters
weight: 100
---

# Architecture

msct is a hexagonal architecture.
It has one `internal/ports` package, a core split into `entity / valobj / domain`, one package per adapter, and a `main.go` that wires outbound adapters → domains → inbound adapters.
Two choices are deliberate:

- There's no `core/service` layer: domain objects hold the secondary ports themselves.
- `pixel` lives at `internal/pixel`, outside the core.

This page is the short overview: the hexagon, the composition root, a map of the subsystems, time, and data.
Where things are is in [Project layout](../../reference/project-layout/index.md).
What each package may import is in [Dependency rule](../../reference/dependency-rule/index.md), and which goroutine owns what is in [Threading model](../threading-model/index.md).
How each part works is on its own page: [Subsystems at a glance](#subsystems-at-a-glance) is the map, and [msct documentation](../../_index.md) lists every page.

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

The flow is inbound adapter → domain → secondary port.
Nothing sits between the domain and a port.

A solid arrow is what `cmd/msct` wires.
A dotted one is what `tools/replay` wires in its place.
It takes the window list, the capture, and the clock from a folder of pictures, and the text from a file.
In production, the engine's `ports.Clock` is `engine.SystemClock`.
`headless.Printer`, for `msct -headless` and `tools/replay`, wraps the `ports.Watcher` between the engine and `adapters/watcher`.
`adapters/lockfile` stands behind no port, and only `cmd/msct` uses it.
[Ports](../../reference/ports/index.md) lists every interface, with who implements it and who calls it.

## The composition root

`cmd/msct/main.go` is the one place that wires the program.
It wires, in this order:

1. The outbound adapters.
2. The domain objects, each with `domain.DefaultRules()` as `internal/platformrules` adjusts it for the system.
3. The inbound adapters.
4. The runtime: the engine on a goroutine of its own, the hotkeys, and the overlay on the main thread.
   With `-headless`, it's the engine alone on the main goroutine.

[Engine and runtime](../engine/index.md) covers the start-up order and the reasons for it, the mailbox, commands, and shutdown.

What's the system's is in one file per system.
`cmd/msct/platform.go` is the `platform` struct: the six ports of the system, the hotkeys, the rules hook, the overlay's options for the system, and what's closed at the end.
`platform_mac.go` (`!windows`, so also the Linux stub build) builds it from the macOS adapters.
`platform_windows.go` builds it from the Windows ones:

- `win32` for the window list, the overlay's window, the clipboard, and Explorer.
- `gdi` over that window list for the capture.
- `winocr` for the text.
- `winhotkey` for the hotkeys, with the overlay calling the Option key Alt.

Each file has `alert`, a function of its own, because a refused copy shows it before any port is built.
`main.go` names no system.
On Windows, `main` first points standard output and standard error at the terminal's console when they go nowhere (`console.go`, `console_windows.go`).
Refer to [Console on Windows](../engine/index.md#console-on-windows).

## Subsystems at a glance

There's one page per part of the program.
Read [One look](../one-look/index.md) first, because the others start where it stops.

| Page | What it explains |
|---|---|
| [One look](../one-look/index.md) | What happens between two ticks, from finding the game's window to the published Snapshot, with the pacing of the reader parts |
| [The EXP line](../exp-line/index.md) | Finding and reading the line on the status bar, the filter watch, the level badge, and `ExpTracker` (gains, level-ups, deaths, rates) |
| [The session](../session/index.md) | `Session`, which holds the trackers, pauses by itself, keeps the numbers to one map and one character, and builds the Snapshot |
| [Mesos](../mesos/index.md) | The game's small fonts and the run reader, the mesos box, the money windows, `MesoTracker` and the net mesos |
| [Map name and class](../map-name-and-class/index.md) | The two texts read through the text recognizer, the list of maps, aliases, and how a replay gets its text |
| [Party and items](../party-and-items/index.md) | The party size, the items used from the quick slots and their prices, and the throwing stars |
| [The farming log](../farming-log/index.md) | `Journal`, which times stretches and writes lines, the log's commands, and `Logbook`, which reads the log for the overlay |
| [Pixel](../pixel/index.md) | The image maths under the readers, and its parity with OpenCV |
| [The engine](../engine/index.md) | Start-up, the look loop, the mailbox and the clock, commands, the API adapter, stored settings, headless, shutdown |
| [The overlay](../overlay/index.md) | From a Snapshot to the card, the panels, docking, the pill, hotkeys and click-through, idling |
| [Adapters](../adapters/_index.md) | Every package under `internal/adapters`, platform pairs and shims, what was measured on the owner's Mac, and msct on Windows with what is unverified there |

One look is one pass over the game: one capture, every reader part on it, the session's counting, the journal's step, and a new Snapshot.
[One look](../one-look/index.md) covers the pipeline, which window is the game, and what's an error and what's only a status.
The pacing of the parts is in [Reader part pacing](../../reference/reader-part-pacing/index.md).
What each part reads is on the feature pages: [the EXP line](../exp-line/index.md), [the session](../session/index.md) (the character check), [mesos](../mesos/index.md), [map name and class](../map-name-and-class/index.md), [party and items](../party-and-items/index.md), and [the farming log](../farming-log/index.md).

`internal/overlay` is the Ebitengine window msct shows on the game.
It talks to `ports.API` and `ports.OverlayWindow` and to nothing else.
[The overlay](../overlay/index.md) covers its layers, the kit, the card, the panels, the pill, hotkeys, idling, and `Script`.

The overlay docks on the game's window: in the free strip right of the game's interface, or above that interface when the strip is too narrow.
[Overlay docking](../overlay-docking/index.md) covers `Snapshot.Game`, `Windows.Bounds`, `Desktop.Dock`, the fields of `valobj.Dock`, and the docking machine.

What the user changes is stored through `domain.Settings`, and the engine never writes it: the API adapter stores first and then submits a command.
[Settings and the engine](../engine/index.md#settings-and-the-engine) says what `Watch` hands on from the stored settings on `CommandApplySettings`, and to whom.
The keys are in [Database](../../reference/database/index.md).

msct runs on macOS and, built as `msct.exe`, on Windows.
The core, the engine, the overlay, and the API adapter are plain Go and the same on both.
Windows has adapters of its own: `win32`, `gdi`, `winocr`, `winhotkey`, and the lock's `LockFileEx` side.
They're all pure Go with no cgo, wired in `cmd/msct/platform_windows.go`.
The core's one difference is a rule: `Window.MaxTitleBar` is 0, set by `internal/platformrules`, because a Windows frame is the client area.
`task exe` builds the exe on the Mac with its icon, version, and manifest (`tools/winres`).
[Windows support](../adapters/windows-support/index.md) covers which adapter serves which port and how the exe is built.
What hasn't been verified on Windows yet is in [Unverified Windows assumptions](../adapters/unverified-windows-assumptions/index.md).

## Time

The core takes time only as `now` arguments.
Nothing in `core/` calls `time.Now()`, so a replay is deterministic.
`ports.Clock` is injected into the engine and nowhere else:

- In production, it's `engine.SystemClock`.
- In a replay, it's `adapters/replay` itself, whose time is the one in the name of the picture the next capture will serve.

The engine's own waiting, the tick and the pause after a panic, is on the machine's clock, and a replay switches it off (`engine.WithoutPacing`).

## Data

Data lives in `os.UserConfigDir()/msct/` (`~/Library/Application Support/msct/`), or in `MSCT_DATA_DIR` when it's set.
The folder holds `overlay.db`, `backups/`, and `msct.lock`.
`cmd/msct` makes the folder on first run with mode 0700.

- The database's schema is versioned with `PRAGMA user_version` and the embedded `migrations/NNNN_*.sql`.
- `Database.Backup` writes `backups/overlay-YYYYMMDD.db` with `VACUUM INTO` and keeps the newest seven.
  `Journal` calls it before the first line it writes on a day, and before the first rename, note, or delete of a day, when the log has lines.
- The pill's place, the drawer, the opacity, and the other settings persist across launches, the picked application and the selected area among them.
- Session numbers and the places the readers remember start from zero each launch.

The old terminal's files under `~/.config/msct`, `~/.local/share/msct`, `~/.cache/msct`, and `~/.local/state/msct` are never opened or deleted.
[Database](../../reference/database/index.md) covers the schema, the `kv` keys, the migrations, and the backups.

## Related documentation

- [Project layout](../../reference/project-layout/index.md): where each package and file is.
- [Dependency rule](../../reference/dependency-rule/index.md): what each package may import, and the checks of `task arch`.
- [Threading model](../threading-model/index.md): which goroutine owns which object, and how start, shutdown, and containment work.
- [Ports](../../reference/ports/index.md): every interface, with who implements it and who calls it.
- [msct documentation](../../_index.md): the index of every page.

## Source files

- `cmd/msct/main.go`: the composition root
- `cmd/msct/platform.go`: the `platform` struct
- `cmd/msct/platform_mac.go`
- `cmd/msct/platform_windows.go`
- `cmd/msct/console.go`
- `cmd/msct/console_windows.go`
- `internal/ports/`
- `internal/platformrules/`
- `internal/engine/engine.go`: `SystemClock`, `WithoutPacing`
- `internal/headless/printer.go`: `Printer`
- `internal/adapters/lockfile/`
- `internal/adapters/replay/`
- `internal/adapters/sqlite/migrations/*.sql`
- `tools/replay/`
- `tools/winres/`
