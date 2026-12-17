---
title: "Ports"
menuTitle: "Ports"
description: "Every interface in msct's internal/ports package, primary, secondary, and core, with its methods, its errors, who implements it, who calls it, and on which goroutine."
keywords:
  - msct
  - ports
  - interfaces
  - hexagonal
weight: 400
---

# Ports

This page lists every interface in `internal/ports`, with its methods, who implements it, who calls it and on which goroutine.
It's a lookup page.
How the pieces work together is in [Architecture](../../how-msct-works/architecture/index.md) and the concept pages linked from each section.

The package has three files, and this page has three sections to match: the driving side (primary), the driven side (secondary), and one interface per domain object (core).

On this page, "Engine goroutine" means the one goroutine inside `engine.LookEngine.Run`.
"Main thread" means the thread Ebitengine owns, reached through `ebiten.RunOnMainThread`.
Tests write their own `fakeXxx` types for these interfaces; those aren't listed.

## Primary ports

### API

Everything the overlay and the hotkeys may do.
No call waits for a look.

| | |
|---|---|
| Implemented by | `adapters/api.Adapter`; `fakeAPI` in `tools/shot/fake.go`, which hands the real overlay fixed snapshots |
| Called by | `internal/overlay` and `adapters/carbon` (the hotkeys). They never call each other |
| Goroutine | Any. `CopyEntry` and `OpenDataFolder` reach AppKit, so the overlay calls them on the main thread |

The writes follow.
Each becomes a `valobj.Command` in the engine's mailbox; a nil error means it was queued, not that it worked.

| Method | What it does | Command sent |
|---|---|---|
| `Start(ctx) error` | Starts or resumes counting | `CommandStart` |
| `Pause(ctx) error` | Stops counting until the next Start | `CommandPause` |
| `Reset(ctx) error` | Clears the session's numbers | `CommandReset` |
| `SaveLog(ctx) error` | Writes the log's open stretch, even a short one, then clears the session when it was saved. What came of it is `Snapshot.Journal.Note` | `CommandSaveLog` |
| `SetNoReset(ctx, on bool) error` | Stores "No Reset", then switches it | `CommandSetNoReset` |
| `SetLogRun(ctx, on bool) error` | Switches "Log this run" | `CommandSetLogRun` |
| `SetLevel(ctx, level int) error` | Types in the character's level, for a bar that shows only a percentage | `CommandSetLevel` |
| `SelectArea(ctx, area valobj.Rect) error` | Stores the area, in frame pixels, the EXP bar is read inside. An empty area goes back to searching | `CommandSelectArea` |
| `PickWindow(ctx, window entity.Window) error` | Stores the window's application as the game's, then takes that window. The zero `Window` goes back to the usual rule | `CommandApplySettings`, then `CommandPickWindow` when `window.ID` is not zero |
| `RenameMap(ctx, id int64, name string) error` | Renames the map of log entry `id` | `CommandRenameMap` |
| `SetNote(ctx, id int64, note string) error` | Sets the note of log entry `id` | `CommandSetNote` |
| `DeleteEntry(ctx, id int64) error` | Deletes log entry `id` | `CommandDeleteEntry` |
| `SaveSettings(ctx, s *entity.Settings) error` | Stores every setting, then tells the engine to apply what it owns | `CommandApplySettings` |

The reads and the rest follow.

| Method | What it does | Goes through |
|---|---|---|
| `Snapshot(ctx) (*valobj.Snapshot, error)` | The session as last published. Nil, no error, before the first look | `Board` |
| `LastCapture(ctx) (*valobj.CaptureView, error)` | The picture behind "View capture". Nil before the first | `Board` |
| `Entries(ctx) ([]entity.Entry, error)` | The log's lines | `Logbook` |
| `Settings(ctx) (*entity.Settings, error)` | The stored settings, defaults where nothing usable is stored | `Settings` |
| `PotionItems(ctx) ([]entity.PotionItem, error)` | The counted items of the potion table, in its order, each with its shipped price (zero) | the `entity.PotionTable` given with `api.WithPotionTable` |
| `SettingsVersion(ctx) (uint64, error)` | Counts the stores made through the API since it started (`SaveSettings`, `SelectArea`, `PickWindow`, `SetNoReset`). A caller that keeps a copy of the settings reads them again when it moves | the adapter's own counter |
| `Hotkeys(ctx) (*valobj.HotkeyStatus, error)` | The hotkey adapter's last report, with `Held` as the overlay last set it | the adapter's own state |
| `ReportHotkeys(ctx, status valobj.HotkeyStatus) error` | The hotkey adapter saying what it registered. Its `Held` is not taken | the adapter's own state |
| `HoldHotkeys(ctx, hold bool) error` | Holds the hotkeys off while a text field has the keyboard or a key is being chosen | the adapter's own state |
| `Windows(ctx) ([]entity.Window, error)` | The windows that could be picked as the game | `Desktop` |
| `Dock(ctx) (*valobj.Dock, error)` | Where the overlay docks, from the window's live bounds and the board's `Snapshot.Game`. Reads no setting, cheap enough for several calls a second | `Board`, `Desktop` |
| `CopyEntry(ctx, id int64) error` | Puts log entry `id` on the clipboard as one line of text | `Logbook`, `Desktop` |
| `OpenDataFolder(ctx) error` | Shows the data folder in the Finder | `Desktop` |

The API returns these errors:

- `*valobj.ErrNilDomain` from any call whose dependency wasn't wired.
- From a write: what `Mailbox.Submit` returns (`*engine.ErrStopped`, or the context's error).
- From the four writes that store first (`SaveSettings`, `SelectArea`, `PickWindow`, `SetNoReset`): `*valobj.ErrBadSetting`, or the database's error.
- `CopyEntry`: `*valobj.ErrNoEntry`.
- What the command itself runs into (`*valobj.ErrBadLevel`, `*valobj.ErrNoEntry`, `*valobj.ErrBadMapName`, `*valobj.ErrLogBackup`) never reaches the API's caller.
  The engine logs it as "the command failed", and the next snapshot says what the user needs to know.

`SaveSettings` has the engine apply these (`Watch.applySettings`):

- The pause-after seconds.
- No Reset.
- The counting of quick-slot items with their prices.
- The counting of throwing stars.
- The game window.
- The selected area.

The table is in [Settings and the engine](../../how-msct-works/engine/index.md#settings-and-the-engine).

### Watcher

Drives the core: one look, one command, the last flush.
`now` is the engine clock's time.

| | |
|---|---|
| Implemented by | `adapters/watcher.Adapter`, over `ports.Watch`. Two decorators stand in front of it: `headless.Printer` (`msct -headless`, `tools/replay`) and `saver` in `tools/replay/main.go` (`-save-at`) |
| Called by | `engine.LookEngine`, and nothing else |
| Goroutine | Engine goroutine only |

| Method | What it does | Errors |
|---|---|---|
| `ProcessLook(ctx, now time.Time) error` | Takes one look and publishes what came of it | `Watch.HandleLook`'s; `*valobj.ErrNilDomain` without a `Watch` |
| `ProcessCommand(ctx, cmd valobj.Command, now time.Time) error` | Runs one command and publishes | `Watch.HandleCommand`'s; `*valobj.ErrNilDomain` |
| `ProcessStop(ctx, now time.Time) error` | Flushes the open log stretch before shutdown. Called exactly once | `Watch.HandleStop`'s; `*valobj.ErrNilDomain` |

### Mailbox

Takes commands for the engine goroutine.

| | |
|---|---|
| Implemented by | `engine.LookEngine` |
| Called by | `adapters/api` (through `api.WithMailbox`). `cmd/msct` and `tools/replay` also call `Submit` on the engine itself, before `Run`: `cmd/msct` for `CommandApplySettings` and, with `-headless`, `CommandStart`; `tools/replay` for `CommandStart` alone |
| Goroutine | Any |

| Method | What it does | Errors |
|---|---|---|
| `Submit(ctx, cmd valobj.Command) error` | Queues `cmd` and returns. The mailbox holds 64 commands; `Submit` waits when it is full | `*engine.ErrStopped` once `Run` is over; the context's error when it ends while the mailbox is full |

## Secondary ports

### Windows

Lists the desktop's windows and answers for the Screen Recording permission.

| | |
|---|---|
| Implemented by | `adapters/quartz.Adapter` (macOS; elsewhere every method returns `*valobj.ErrUnsupported`); `adapters/win32.Adapter` (Windows, where a window's frame is its client area in Ebitengine's points; wired on Windows since Phase 23); `adapters/replay.Adapter`, whose one window is the folder of pictures |
| Called by | `domain.GameWindow` (`Find`, `ScreenAccess`), `domain.Desktop` (`List`, `Bounds`), `adapters/carbon` and `adapters/winhotkey` (`Frontmost`, `Find`), `adapters/gdi` (`Bounds`, before each picture), `tools/capture` (`Find`), `tools/shot` (`List`). `tools/doctor` uses the quartz adapter directly, and the win32 adapter on Windows |
| Goroutine | The quartz adapter (win32 on Windows) is called from three in production: the engine goroutine (`GameWindow`), the overlay's (`Desktop`) and the hotkeys' own. The replay adapter belongs to the engine goroutine alone |

| Method | What it does | Errors |
|---|---|---|
| `List(ctx) ([]entity.Window, error)` | Every window, minimised and hidden ones included (`OnScreen` false) | `*valobj.ErrPlatform` |
| `Find(ctx, match valobj.WindowMatch) (*entity.Window, error)` | The window the rule picks. One that is not on screen is picked only when no matching one is | `*valobj.ErrNoWindow` |
| `Bounds(ctx, id uint32) (*entity.Window, error)` | Window `id` as it is now: frame, layer, `OnScreen`, PID; no owner, no title. Cheap enough for several calls a second | `*valobj.ErrNoWindow` when it is gone; `*valobj.ErrPlatform` |
| `Frontmost(ctx) (*entity.Window, error)` | The frontmost application's front window, or only PID and owner when it has none on screen | `*valobj.ErrNoWindow` when no application is in front |
| `ScreenAccess(ctx, request bool) (bool, error)` | Whether the screen may be captured. With `request` it asks the system, which may show a prompt | none of its own on macOS; on Windows always true, as Windows asks no permission |

### Capture

Takes a picture of one window alone: no windows above it, no cursor, no shadow, in sRGB.
The frame is the window as `ports.Windows` reports its frame.
On macOS that's the whole window, title bar included, which `domain.GameWindow` cuts to the client area; on Windows it's the client area.

| | |
|---|---|
| Implemented by | `adapters/screencapturekit.Adapter` (macOS; elsewhere `*valobj.ErrUnsupported`); `adapters/gdi.Adapter` (Windows: `PrintWindow` of the client area, measured against `ports.Windows.Bounds`; elsewhere `*valobj.ErrUnsupported`; wired on Windows since Phase 23); `adapters/replay.Adapter`, which serves the next picture of its folder |
| Called by | `domain.GameWindow`; `tools/capture` and `tools/shot` |
| Goroutine | Engine goroutine in production. The ScreenCaptureKit adapter makes its system calls one at a time under a mutex; the gdi adapter takes each picture on a goroutine of its own with its thread locked, one at a time |

| Method | What it does | Errors |
|---|---|---|
| `Window(ctx, id uint32) (*valobj.Frame, error)` | One picture of window `id`. `Frame.Scale` is its pixels per point | `*valobj.ErrNoPermission`, `*valobj.ErrNoWindow`, `*valobj.ErrTimeout`, `*valobj.ErrPlatform` (on Windows also a minimised window or an empty client area, without a picture). The replay adapter: `*valobj.ErrNoWindow` after its last picture, `*replay.ErrRead` |

### TextRecognizer

Reads free text from pictures: the map name and the class.

| | |
|---|---|
| Implemented by | `adapters/vision.Adapter` (macOS; elsewhere `*valobj.ErrUnsupported`); `adapters/winocr.Adapter` (Windows: Windows.Media.Ocr over hand-bound WinRT; elsewhere `*valobj.ErrUnsupported`; wired on Windows since Phase 23); `adapters/textfile.Adapter`, which answers from a recorded `text.json` and can record through a real recognizer behind it |
| Called by | `domain.TextReader`; `adapters/textfile`, which asks the recognizer behind it (`WithRecorder`) for a picture it has no answer for. `tools/doctor -ocr` uses the vision adapter directly |
| Goroutine | Engine goroutine only |

| Method | What it does | Errors |
|---|---|---|
| `ReadLines(ctx, images []valobj.Gray) ([]string, error)` | One string per image, in order, empty where nothing was read | `*vision.ErrBadImage` (`*winocr.ErrBadImage`), `*valobj.ErrTimeout`, `*valobj.ErrPlatform`; on Windows `*winocr.ErrNoLanguage` when there is no OCR language; from the text file `*textfile.ErrBadImage`, `*valobj.ErrTextCount` |

### OverlayWindow

The parts of msct's own window that Ebitengine doesn't reach.
Hiding and showing the window is Ebitengine's own (`ebiten.SetWindowVisible`).

| | |
|---|---|
| Implemented by | `adapters/appkit.Adapter` (macOS; elsewhere `*valobj.ErrUnsupported`); `adapters/win32.Adapter` (Windows, where the overlay is the process's `GLFW30` window; wired on Windows since Phase 23). `tools/shot` wraps it in a `recorder` that remembers where the window was put |
| Called by | The overlay's shell (`internal/overlay/shell.go`) |
| Goroutine | The main thread: the shell makes every call through `ebiten.RunOnMainThread`. Off it appkit returns `*appkit.ErrNotMainThread`; win32 may be called on any goroutine |

| Method | What it does | Errors |
|---|---|---|
| `Raise(aboveLayer int) error` | Puts the overlay above the windows on `aboveLayer`, never below an "always on top" window. Called again after every `ebiten.SetWindowFloating`. On Windows, which has no levels, it is `HWND_TOPMOST` and `aboveLayer` is not used | `*appkit.ErrNotMainThread`, `*appkit.ErrNoOverlayWindow`; `*win32.ErrNoOverlayWindow`, `*valobj.ErrPlatform` |
| `SetActivation(accessory bool) error` | Accessory (no Dock icon, a click does not activate msct; on Windows no taskbar button, through `WS_EX_TOOLWINDOW`) or regular | `*appkit.ErrNotMainThread`, `*valobj.ErrPlatform`; `*win32.ErrNoOverlayWindow` |
| `Place(topLeft valobj.PointF) error` | Puts the window's top-left corner at `topLeft`, in global points | `*appkit.ErrNotMainThread`, `*appkit.ErrNoOverlayWindow`; `*win32.ErrNoOverlayWindow`, `*valobj.ErrPlatform` |
| `TopLeft() (valobj.PointF, error)` | Where that corner is, in the same points | the same |

### Database

Stores the log, the renamed map names and the settings.
The file is described in [Database](../database/index.md).

| | |
|---|---|
| Implemented by | `adapters/sqlite.Adapter`. `tools/replay` wires the same adapter over a file in a temporary folder |
| Called by | `domain.Journal` (entries, aliases, `Backup`, one `kv` key), `domain.Settings` (`GetSetting`, `SetSetting`), `domain.Logbook` (`Entries`). `cmd/msct` calls `Close` |
| Goroutine | Any. The engine goroutine writes the log and the caller of `API.SaveSettings` writes settings; one write connection queues them |

| Method | What it does | Errors |
|---|---|---|
| `NewTransactionAdapter(ctx) (DatabaseTx, error)` | Begins a write transaction. It holds the one write connection until it ends | `*sqlite.ErrDatabase` |
| `Entries(ctx) ([]entity.Entry, error)` | Every log entry, newest day first, then newest id first | `*sqlite.ErrDatabase` |
| `SaveEntry(ctx, e *entity.Entry) error` | Inserts `e` when its `ID` is zero, setting the `ID`; updates it otherwise | `*valobj.ErrNoEntry` for an update that touched no row; `*sqlite.ErrDatabase` |
| `DeleteEntry(ctx, id int64) error` | Deletes entry `id` | `*valobj.ErrNoEntry`, `*sqlite.ErrDatabase` |
| `Aliases(ctx) (map[string]string, error)` | The renamed map names: the name as it was to the name shown. Never nil | `*sqlite.ErrDatabase` |
| `SetAlias(ctx, name, shown string) error` | Stores one alias, in place of any earlier one for `name` | `*sqlite.ErrDatabase` |
| `GetSetting(ctx, key string) (string, error)` | The value stored under `key` | `*valobj.ErrNoSetting` for a key never set; `*sqlite.ErrDatabase` |
| `SetSetting(ctx, key, value string) error` | Stores `value`, replacing what was there | `*sqlite.ErrDatabase` |
| `Backup(ctx) error` | Writes a copy to the backup folder and prunes old copies | `*sqlite.ErrNoBackups`, `*sqlite.ErrDatabase` |
| `Close() error` | Closes the read connections, then the write connection | `*sqlite.ErrDatabase` |

### DatabaseTx

The entry and alias reads and writes inside one transaction.
It ends with exactly one `Commit` or `Rollback`.

| | |
|---|---|
| Implemented by | `adapters/sqlite.TxAdapter` |
| Called by | `domain.Journal.Rename`, and nothing else |
| Goroutine | The one that began it: the engine goroutine |

| Method | What it does |
|---|---|
| `Entries`, `SaveEntry`, `DeleteEntry`, `Aliases`, `SetAlias` | As on `Database`, seen and written inside the transaction |
| `Commit(ctx) error` | Makes the writes final |
| `Rollback(ctx) error` | Drops them |

Every method returns `*sqlite.ErrTxDone` after the transaction ended.

### Clipboard, Opener, Clock

| Port | Method | Implemented by | Called by | Goroutine | Errors |
|---|---|---|---|---|---|
| `Clipboard` | `SetText(ctx, text string) error` | `adapters/appkit.Adapter`; `adapters/win32.Adapter` on Windows (`CF_UNICODETEXT`, wired since Phase 23) | `domain.Desktop.Copy` | Main thread (it reaches AppKit; the overlay calls `API.CopyEntry` there). win32's may be called on any goroutine | `*appkit.ErrBadText` or `*win32.ErrBadText` for text with a zero byte, `*valobj.ErrPlatform`, `*valobj.ErrUnsupported` on a system without an adapter |
| `Opener` | `Open(ctx, path string) error` | `adapters/appkit.Adapter`; `adapters/win32.Adapter` on Windows (Explorer) | `domain.Desktop.OpenDataFolder` | Main thread, for the same reason | `*appkit.ErrNoFolder` or `*win32.ErrNoFolder`, `*valobj.ErrPlatform`, `*valobj.ErrUnsupported` on a system without an adapter |
| `Clock` | `Now() time.Time` | `engine.SystemClock` (the default); `adapters/replay.Adapter`, whose time is the one in the name of the next picture | `engine.LookEngine`, and nothing else | Engine goroutine | none |

`Clock` is injected into the engine alone (`engine.WithClock`).
The core takes time as `now` arguments and never holds a clock.

## Core ports

One interface per domain object, so that an adapter, a tool or a test can stand in for it.
All implementations are in `internal/core/domain`; the methods and their comments are in `internal/ports/core.go`.

In the following table, "Draws" means the object keeps a bank of the glyphs or shapes it has drawn between calls.
That's state, so the object belongs to one goroutine, though its answer depends only on the picture.

| Port | Implemented by | Held by | State | Goroutine |
|---|---|---|---|---|
| `ExpReader` | `ExpReader` | `Screen`; `tools/readframe` | Draws | Engine |
| `Levels` | `Levels` | `Screen`, `Session`, `ExpTracker`; `tools/readframe` | None | Any |
| `LevelBadge` | `LevelBadge` | `Screen` (`WithLevelBadge`); `tools/readframe` | None | Engine, as part of `Screen` |
| `GlyphReader` | `GlyphRun` | Nothing through the port: `PotionBar` and `UseTab` hold a `*GlyphRun` of their own | Draws | Engine |
| `MesosReader` | `MesosBox` | `Screen` (`WithMesos`); `tools/readframe` | Keeps its working pictures | Engine |
| `PartyReader` | `PartyBars` | `Screen` (`WithParty`); `tools/readframe` | Draws | Engine |
| `PotionReader` | `PotionBar` | `Screen` (`WithPotions`); `tools/readframe` | Draws | Engine |
| `StarReader` | `UseTab` | `Screen` (`WithStars`); `tools/readframe` | Draws | Engine |
| `FilterWatch` | `FilterWatch` | `Screen` (`WithFilterWatch`) | The answer so far and its votes | Engine |
| `GameWindow` | `GameWindow` | `Screen` | The window picked, the permission seen, the last bands | Engine |
| `TextReader` | `TextReader` | `MapName`, `JobName` | Until when the recognizer rests | Engine |
| `Maps` | `Maps` | `MapName`, `Session` (`WithMaps`) | None after construction | Any |
| `MapName` | `MapName` | `Screen` (`WithMapName`); `tools/readframe -vision` | None of its own; its `TextReader` has | Engine |
| `JobName` | `JobName` | `Screen` (`WithJobName`); `tools/readframe -vision` | None of its own; its `TextReader` has | Engine |
| `Logbook` | `Logbook` | `adapters/api`; `tools/replay` reads the log through it at the end | None: only `ports.Database` | Any |
| `Settings` | `Settings` | `adapters/api`, `Watch` | None: only `ports.Database` | Any |
| `Desktop` | `Desktop` | `adapters/api` | None: `ports.Windows`, `ports.Clipboard`, `ports.Opener` | Any; `Copy` and `OpenDataFolder` on the main thread |
| `Screen` | `Screen` | `Watch` | Where everything was, each part's pacing | Engine |
| `Session` | `Session` | `Watch` | Everything counted since Start | Engine |
| `Journal` | `Journal`; `NoJournal`, which keeps no log | `Watch` | The open stretch | Engine |
| `Board` | `Board` | `Watch` (writes); `adapters/api`, `headless.Printer`, `tools/replay`'s `saver` (read) | One atomic pointer | Written by the engine goroutine, read by any |
| `Watch` | `Watch` | `adapters/watcher` | The last views, the settings last applied | Engine |

Notes on the table:

- `cmd/msct` and `tools/replay` both wire the real `Journal`.
  `NoJournal` is wired only by tests today.
- `Watch` takes a nil `Settings` in `tools/replay`: a replay has no stored settings, and `CommandApplySettings` then returns `*valobj.ErrNilDomain`.
- `tools/readframe` holds the readers through their ports and calls them itself, without a `Screen`.
- `Session` holds its trackers (`ExpTracker`, `MesoTracker`, `PotionTracker`, `StarTracker`) as concrete types; they have no port.

### Errors the core ports return

Most core methods return a value with a status in it, not an error.
The following table lists the ones that return typed errors.

| Method | Errors |
|---|---|
| `GameWindow.Frame`, and so `Screen.Look` | `*valobj.ErrNoPermission`, `*valobj.ErrNoWindow`, `*valobj.ErrMinimized`; anything else is the capture's own |
| `TextReader.ReadLines`, and so `MapName.Read` and `JobName.Read` | `*valobj.ErrTextPaused`, `*valobj.ErrTextFailed`, `*valobj.ErrTextCount`, `*valobj.ErrUnsupported` |
| `Logbook.Line` | `*valobj.ErrNoEntry` |
| `Settings.Save` | `*valobj.ErrBadSetting`; nothing is stored |
| `Session.SetLevel` | `*valobj.ErrBadLevel` |
| `Journal.Rename` | `*valobj.ErrNoEntry`, `*valobj.ErrBadMapName`, `*valobj.ErrLogBackup` (the rename was made) |
| `Journal.SetNote`, `Journal.Delete` | `*valobj.ErrNoEntry`, `*valobj.ErrLogBackup` (the write was made) |
| `Journal.Tick`, `Flush`, `Save` | The database's error for a write that failed; `*valobj.ErrLogBackup` when the line was written and only the day's copy failed |
| `Watch.HandleCommand` | The ones in this table, passed on; `*valobj.ErrBadCommand` for a kind it does not know; `*valobj.ErrNilDomain` for `CommandApplySettings` without `Settings` |
| `Watch.HandleLook` | A capture error that is not one of the three expected ones, a journal write that failed, or the first `*valobj.ErrPartFailed` of the look |

Each type is described in [Errors](../errors/index.md).

## Related documentation

- [Architecture](../../how-msct-works/architecture/index.md): the hexagon these ports form.
- [Dependency rule](../dependency-rule/index.md) and [Threading model](../../how-msct-works/threading-model/index.md): the rule and the threads the goroutine rows come from.
- [Engine and runtime](../../how-msct-works/engine/index.md): the mailbox and the API adapter.
- [Commands](../commands/index.md): what each command does.
- [Adapters](../../how-msct-works/adapters/_index.md): each outbound adapter, its platform pair and what was measured.
- [One look](../../how-msct-works/one-look/index.md): how `Screen` calls the reader ports.
- [Data model](../data-model/index.md): the types these signatures name.
- [Add a port and an adapter](../../develop/extend-msct/add-port-and-adapter/index.md).

## Source files

- `internal/ports/primary.go`
- `internal/ports/secondary.go`
- `internal/ports/core.go`
- `cmd/msct/main.go`: the wiring
- `tools/replay/main.go`
- `tools/readframe/main.go`
- `tools/capture/main.go`
- `tools/doctor/main.go`
- `tools/shot/main.go`
- `internal/adapters`: the implementations
- `internal/core/domain`
- `internal/engine`
- `internal/headless`
