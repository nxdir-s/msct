---
title: "Engine and runtime"
linkTitle: "Engine"
description: "How msct starts, what runs on which goroutine, and how it stops: the composition root, the look engine with its mailbox and clock, the API adapter, settings, headless runs, and shutdown."
keywords:
  - msct
  - engine
  - runtime
  - mailbox
  - shutdown
weight: 1100
---

# Engine and runtime

This page is for you if you need to know how msct starts, what runs on which goroutine, how a click becomes a change in the core, and how the program stops.
It covers the composition root, the look engine with its mailbox and clock, and the API adapter.
It also covers how stored settings reach the engine side, the headless printer, and shutdown.

What happens inside a look is in [One look](../one-look/index.md).
Who owns which object, and which goroutine may call what, is in [Threading model](../threading-model/index.md).
This page adds the detail that page leaves out, and doesn't repeat it.

## Start-up

`cmd/msct/main.go` is the composition root.
`main` first calls `useConsole`.
On Windows, it points standard output and standard error at the terminal's console when they go nowhere (refer to [Console on Windows](#console-on-windows)).
Then `main` calls `run` and exits with its code, so that every deferred close has run before the process ends.
`run` prepares what needs no lock, `withLock` takes the single-instance lock, and `serve` wires and runs msct while the lock is held.

```mermaid
flowchart TD
    A["flags parsed, context ended by SIGINT or SIGTERM"] --> B["logger: slog text handler in logs.NewHandler"]
    B --> C["config.New: data directory, tick, log level"]
    C --> D["embedded assets parsed: fonts, filter bar, party shape, potion table, star table"]
    D --> E["data directory made, mode 0700"]
    E --> F{"lockfile Acquire"}
    F -- "refused" --> X["logged, alert unless -headless, exit code 1"]
    F -- "taken" --> G["outbound adapters: the system's (newPlatform), then sqlite"]
    G --> H["domain objects, each with DefaultRules"]
    H --> I["inbound adapter: watcher over Watch"]
    I --> J{"-headless"}
    J -- "yes" --> K["headless.Printer and the engine on the main goroutine"]
    J -- "no" --> L["engine and API adapter built, ApplySettings submitted"]
    L --> M["engine.Run on a goroutine of its own"]
    M --> N["hotkeys started: carbon on the main thread, winhotkey on a thread of its own"]
    N --> O["overlay.Run owns the main thread"]
```

Some of that order is there for a reason:

- **The logger comes before the configuration**, at the default level, so that a bad environment variable can be logged.
  The level is a `slog.LevelVar`, set once `config.New` has answered.
  With `-headless`, the log goes to standard error, because the looks are printed on standard output.
- **The lock comes before the database.**
  A second copy is refused before it has opened anything (`TestARefusedCopyOpensNothing` in `cmd/msct/main_test.go`).
  Without `-headless`, it also shows an alert, because an application opened from the Finder or Explorer has nobody reading standard error.
  The alert is `appkit.Adapter.Alert` on macOS, and `win32.Adapter.Alert`, a `MessageBoxTimeoutW`, on Windows.
  It stays up for `alertFor`, one minute, when nobody closes it.
- **`sqlite.NewAdapter` opens the file and brings the schema up to date** before any domain object exists.
  A database that can't be opened ends the start with exit code 1.
- **Domain objects are built in dependency order**: `Rules` and `Levels`, `GameWindow` over the window list and the capture, and the readers.
  Then `Screen` over the EXP reader, with one option for each other reader part.
  Then `Session`, `Journal`, `Board`, `Settings`, then `Watch` over all of them.
  Then come the two stateless ones the overlay reads through, `Logbook` and `Desktop`.
- **The engine exists before the API adapter**, because the adapter needs it as its `ports.Mailbox`.
  `CommandApplySettings` is submitted before `Run` starts.
  It waits in the mailbox and is run before the first look, so what was stored (the picked application, the selected area, the pause-after seconds) is in force from the first picture.
- **The hotkeys start before the overlay**, on the main thread.
  On macOS, Carbon's handler is installed there, and what the adapter registers later runs on that thread while the overlay's loop turns.
  On Windows, `winhotkey` registers on a locked thread of its own.
  A failed start is a warning ("no hotkeys"), not an error.

### Per system

What msct takes from the system it runs on is one `platform` value (`cmd/msct/platform.go`).
It holds the six ports the domain and the overlay hold, a builder for the global hotkeys, and the domain's rules for this system (`internal/platformrules.Adjust`).
It also holds the overlay's options for this system, and the closers run once the engine has stopped, before the database.
`newPlatform(logger)` builds it, in one file per system.
`alert` is beside it, because `refused` needs it before any port exists.
`main.go` itself names no system.

| | `platform_mac.go` (`!windows`) | `platform_windows.go` (`windows`) |
|---|---|---|
| `ports.Windows` | `quartz` | `win32`, made first: it makes the process per-monitor DPI aware (in `msct.exe` the manifest has already, so the call is refused and that counts as done) |
| `ports.Capture` | `screencapturekit` | `gdi`, over the same `win32` window list |
| `ports.TextRecognizer` | `vision` | `winocr` |
| `ports.OverlayWindow`, `Clipboard`, `Opener` | `appkit` | `win32`, with `WithOwnPID(os.Getpid())` |
| hotkeys | `carbon`, `WithRule` | `winhotkey`, `WithRule` and `WithOwnPID` |
| rules | unchanged | `Window.MaxTitleBar = 0`: the frame is the client area |
| overlay options | none | `overlay.WithOptionKeyName("Alt")` |
| closers | the capture's `Close` | `gdi`'s `Close`, then `winocr`'s |
| `alert` | `appkit.Adapter.Alert` | `win32.Adapter.Alert` |

`platform_mac.go` is also what Linux and a macOS build without cgo compile.
Every port is then its adapter's stub, which answers `*valobj.ErrUnsupported`.

`platform_windows.go` is what `task exe` builds into `build/msct.exe`, for amd64, with the icon, the version, and the manifest (refer to [Build the Windows exe](../../develop/build-windows-exe/index.md)).
None of it has run on Windows yet.
[Unverified Windows assumptions](../adapters/unverified-windows-assumptions/index.md) lists what is unverified.

### Console on Windows

`task exe` builds `msct.exe` as a GUI program, so that no console window opens beside the overlay.
Windows gives such a program no console.
Started from a terminal, its standard output and standard error go nowhere, and a `-headless` run would print nothing.
`useConsole` runs first in `main`, before anything reads `os.Stdout` or `os.Stderr`:

- A stream whose handle is NULL or invalid, or one the system can't tell the kind of (`GetFileType`), goes nowhere.
- When one does, msct attaches to the console of the process that started it (`AttachConsole(ATTACH_PARENT_PROCESS)`), opens `CONOUT$`, and points that stream at it.
- A stream that writes somewhere (a console, a file, a pipe) is left as it is, so `msct.exe -headless > looks.txt` still writes the file.

Started from Explorer, there's no console to attach to, and nothing changes.
A failure is silent: there's nowhere to say it.
The decision is plain Go in `console.go`, tested on every system with a fake.
`console_windows.go` makes the three system calls, and `console_other.go` does nothing.

A terminal doesn't wait for a GUI program, so its prompt comes back at once and the printed lines land after it.
[Output on Windows](../../reference/tools/msct-command/index.md#output-on-windows) says why a redirect to a file is the reliable way.

### Flags, configuration, and the log

These are the three flags, in one line each.
[msct command-line options](../../reference/tools/msct-command/index.md) has the full reference, and [Configuration](../../reference/configuration/index.md) has the environment variables.

- `-headless`: no overlay; the engine runs on the main goroutine and every look is printed.
- `-exit-after DURATION`: the context ends by itself after this long (0, the default: never).
- `-accessory`: run as an accessory application, with no Dock icon and no menu bar on macOS, and no taskbar button on Windows.

`internal/config` builds a `Config` from the environment with functional options, each reading one variable: `config.New(config.WithDataDir(), config.WithTick(), config.WithLogLevel())`.
An option that can't parse its variable answers a typed error (`*config.ErrInvalidEnv`, `*config.ErrNonPositiveEnv`, `*config.ErrNoConfigDir`), and `New` stops at the first one.
These are start-up settings only.
What the user changes in the overlay goes through `domain.Settings`.

`internal/logs` is one small `slog.Handler` wrapper.
`logs.AddCtxAttr` puts an attribute on a context, and `ContextHandler.Handle` adds every attribute the context carries to each record logged with it.
The parent's list is copied, so two children of one context never share a backing array.

## Look engine

`engine.NewLookEngine(watcher, logger, opts...)` returns a `*LookEngine` that drives one `ports.Watcher`.
Nothing runs until `Run`.
Its options:

| Option | What it sets | Default |
|---|---|---|
| `WithTick(d)` | the time from the start of one look to the start of the next | `DefaultTick`, 1.5 s |
| `WithClock(c)` | the `ports.Clock` every look and command is stamped with | `engine.SystemClock` |
| `WithRetry(d)` | the pause after a look that panicked | `DefaultRetry`, 5 s |
| `WithoutPacing()` | one look straight after the other, with no waiting at all | paced |

`Run(ctx)` is the loop, and the goroutine that calls it is the engine goroutine: everything the `Watcher` is asked happens there.
An engine runs once.
A second `Run` answers `*engine.ErrAlreadyRun`, because its domain objects have one owner.
One turn of the loop:

1. `runWaiting`: every command already in the mailbox is run, in the order it was sent.
2. If the context is cancelled, the loop ends.
3. `look`: `Watcher.ProcessLook(ctx, clock.Now())`.
4. `pauseAfter`: what is left of the tick, but never less than `MinPause` (100 ms, or the tick when that is shorter).
   So a look slower than the tick doesn't turn the loop into a busy one (`TestEnginePauseAfterALook`).
5. `wait`: until that time has passed, each command that arrives is run at once.

The tick is measured from the start of a look, so a look that takes 20 ms is followed by a wait of 1.48 s, not 1.5 s.
That waiting is on the machine's clock (`time.Now`, a `time.Timer`), not on the engine's `ports.Clock`: the clock stamps, it doesn't pace.

### Mailbox

The engine implements `ports.Mailbox`.
`Submit(ctx, cmd)` is safe from any goroutine, and returns once the command is queued, not once it has run, because the mailbox is a buffered channel of `mailboxSize` (64) commands.
When it's full, `Submit` waits, and gives up with the context's error when the context ends first (`TestEngineSubmitGivesUpWithItsContext`).
A command may be submitted before `Run`; it's run before the first look.

When a command runs depends on what the engine is doing:

- **While it waits for the tick**, the command is run the moment it arrives (`TestEngineRunsACommandPromptly`).
  That's most of the time, which is why a click takes effect within a frame and not within a look.
- **During a look**, commands queue up, and are run in the order they were sent as soon as the look is over, before the next look (`TestEngineRunsCommandsBetweenLooksInOrder`).

A command never runs inside a look, so no domain object needs a lock.
A command's error doesn't travel back to whoever submitted it: `Submit` returning nil means "queued".
The engine logs a command that fails ("the command failed", a warning) or panics ("the command panicked", with the stack), and carries on (`TestEngineRecoversFromAPanicInACommand`).
What came of a command is read from the next published `Snapshot`.

Once `Run` has returned, `Submit` answers `*engine.ErrStopped`: nothing will run the command (`TestEngineAfterItStopped`).

### Clock

`ports.Clock` has one method, `Now`.
The engine asks it once for every look, every command, and the last flush, and hands the answer to the `Watcher` as `now`.
Nothing in `core/` reads the time itself.
Production uses `engine.SystemClock`, the machine's time.

A replay passes `adapters/replay` itself with `WithClock`.
Its `Now` is the time in the name of the picture the next capture will serve.
So each look is stamped with the moment its picture was taken, and a replayed session comes out the same every time.
Such a run also passes `WithoutPacing`, because its clock isn't the machine's and there's nothing to wait for (`TestEngineWithoutPacing`).

### A look that breaks

Three things can go wrong with a look, and none of them ends the loop.

- **It panics.**
  `look` recovers, logs "the look panicked" with the stack, and the loop waits `DefaultRetry` (5 s) rather than the tick before it tries again (`TestEngineRecoversFromAPanicInALook`).
  Commands are still run during that wait (`TestEngineTakesCommandsWhileItWaitsAfterAPanic`).
  This is the outer net.
  Each reader part has its own `recover` inside the look, described in [One look](../one-look/index.md), so a panic reaching the engine means something outside the parts broke.
- **It returns an error.**
  `Watch.HandleLook` does that only for what is worth a line in the log.
  The engine logs it as a warning ("the look failed") only when its text differs from the error of the look before.
  So a capture the system refuses at every tick is one line, and not one every 1.5 s.
  When looks work again, it says so once ("looking works again") (`TestEngineLogsARepeatedLookErrorOnce`).
- **Shutdown cuts it short.**
  An error from a look whose context is cancelled isn't logged.

## A command, from a click to the Snapshot

```mermaid
sequenceDiagram
    participant U as User
    participant O as Overlay
    participant A as API adapter
    participant E as Engine goroutine
    participant WA as Watcher adapter
    participant W as Watch
    participant B as Board
    U->>O: click on Pause
    O->>A: Pause
    A->>E: Submit the pause command
    E-->>A: nil once it is queued
    A-->>O: nil
    Note over E: waiting for the tick or finishing a look
    E->>WA: ProcessCommand stamped with the engine clock
    WA->>W: HandleCommand
    W->>W: Session.Pause then Session.Snapshot
    W->>B: Publish
    O->>A: Snapshot at its next frame
    A->>B: Snapshot
    B-->>O: the new Snapshot
```

The overlay never waits for the engine.
`Pause` returns as soon as the command is queued, and the card changes when a later frame reads a `Snapshot` that says "paused".
A hotkey travels the same road from the second arrow on.

Every command, who sends it, and what `Watch.HandleCommand` does with it are in [Commands](../../reference/commands/index.md).

## API adapter

`adapters/api` is the `ports.API` the overlay and the hotkeys call, from any goroutine.
It's where the two meet, as they never call each other.
No call waits for a look.
Every dependency is an option (`WithMailbox`, `WithBoard`, `WithLogbook`, `WithSettings`, `WithDesktop`, `WithPotionTable`).
A call that needs one that wasn't wired answers `*valobj.ErrNilDomain` (`TestNilDependencies`).

- **Writes become commands.**
  Each write method builds a `valobj.Command` and hands it to `Mailbox.Submit` (`TestWritesBecomeCommands`).
- **Reads of the session come from the `Board`.**
  `Snapshot` and `LastCapture` return what the engine last published.
  `domain.Board` keeps both behind one `atomic.Pointer`, replaced together by `Publish`.
  So a reader never sees a snapshot with another look's capture view, and never blocks the engine.
  What is published is never changed afterwards.
  Both are nil before the first look (`TestReadsComeFromTheBoard`).
- **Other reads go through the stateless domain objects**, on the caller's goroutine: `Entries` through `Logbook`, `Settings` through `Settings`, and `Windows`, `Dock`, `CopyEntry`, and `OpenDataFolder` through `Desktop`.
  Each of these holds only a port and no state, which is what makes them safe to call beside the engine.
  `Dock` is `Desktop.Dock` over the Board's last `Snapshot.Game`.
  It reads no setting, so it's cheap enough to be asked several times a second (`TestDock`).
  `PotionItems` answers from the potion table the adapter was given.

**Store, then submit.**
Four writes also store something, so that it's there at the next launch: `SaveSettings` (everything), `SelectArea` (the selected area), `PickWindow` (the application whose window was picked, `Settings.GameOwner`), and `SetNoReset` (the switch).
The last three are a read-modify-write: load the settings, change the one field, save.
Only then is the command submitted.
`PickWindow` submits two:

1. `CommandApplySettings`, which puts the application's rule in force.
2. `CommandPickWindow` with the window's number, which narrows it to that one window while it lives.

A window with no number (the zero `Window`, which goes back to the default rule) gets only the first (`TestPickWindow`, `TestSelectArea`, `TestSetNoResetIsRemembered`).

**What the adapter keeps itself** is small, and safe from any goroutine:

- `SettingsVersion`: an `atomic.Uint64` that counts every store made through the adapter.
  A caller that keeps a copy of the settings (the overlay, the hotkey adapter) reads them again when the count moved, so what one stores reaches the other (`TestSettingsVersionCountsStores`).
- The hotkeys' status and hold, under a mutex.
  `ReportHotkeys` keeps what the hotkey adapter last registered, and `HoldHotkeys` keeps the overlay's hold.
  `Hotkeys` returns a copy of the report with `Held` as the overlay last set it.
  A report's own `Held` isn't taken: the hold is the overlay's alone (`TestHotkeysAreReportedAndHeld`).
  The two sides are described in [Adapters](../adapters/_index.md) and [Overlay](../overlay/index.md).

`adapters/watcher` is the other inbound adapter: `ProcessLook`, `ProcessCommand`, and `ProcessStop` passed on to `ports.Watch`.
It holds no state, and only the engine calls it.

## Settings and the engine

What the user changes is stored through `domain.Settings` as text in the `kv` table, one row per setting.
`Settings` holds only `ports.Database` and no state.
`Load` gives its default to each field that is missing, doesn't parse, or is out of range, alone.
So a setting added later, or a value damaged by hand, costs only itself (`TestSettingsDamagedValuesFallBackFieldByField`).
`Save` refuses a value it couldn't load again with `*valobj.ErrBadSetting`, before anything is written.
The keys and their formats are in [Database](../../reference/database/index.md).

**The engine never writes settings.**
The API adapter stores on the caller's goroutine and then tells the engine; the engine only ever reads.
So nothing the engine does can overwrite a newer value with a stale copy, and no lock is needed between the two.
The one `kv` row written on the engine goroutine isn't a setting: `Journal` keeps the day of the last backup there, under `journal.backup_day`.

Three callers load the settings:

- The overlay, for its own reads and read-modify-writes.
- The hotkey adapter, when `SettingsVersion` moved, and before the log and click-through hotkeys store theirs.
- `Watch`, on `CommandApplySettings`.

`API.Dock`, which the overlay asks often, loads none: the window layer it needs comes from the window the engine found, not from a stored application.

`CommandApplySettings` is sent by `API.SaveSettings` and `API.PickWindow` after they store, and once at start.
`API.SelectArea` and `API.SetNoReset` store and send their own command instead.
On `CommandApplySettings`, `Watch.applySettings` loads the settings and hands the engine side what it owns (`TestWatchApplySettings`):

| Stored setting | Goes to |
|---|---|
| `GapSeconds`, the pause-after seconds | `Session.SetGap` |
| `NoReset` | `Session.SetNoReset` |
| `PotionsOn` and `PotionPrices` | `Session.SetPotions` |
| `StarsOn` | `Session.SetStars` |
| `GameOwner`, the picked application | `Screen.PickWindow(GameRule(rules, owner, 0))`, only when it changed |
| the selected area | `Screen.SelectArea`, only when it changed |

The last two are applied only when they differ from what `Watch` applied before (its `owner` and `area` fields).
That's because applying either makes the screen forget where the EXP line was, and saving an unrelated setting mustn't cost a search.
Without a `Settings` object (a replay has none), the command answers `*valobj.ErrNilDomain`.

A selected area replaces the search: `Screen` looks for the EXP line inside it alone.
When the line isn't there, the Snapshot's detail says so (`*valobj.ErrBarNotFound` with `InArea`).
An area that lies outside the picture, because the game's window changed size, is dropped.
When no EXP line is found at all, the capture view is the whole frame, shrunk, so that there's something to select an area on (`TestScreenShowsTheWholeFrameWhenThereIsNoLine`).

## Headless

`internal/headless` is msct without its overlay.
`headless.Printer` is a `ports.Watcher` decorator: it stands between the engine and the watcher adapter and passes every call on.
After each look, it writes what the `Board` then holds as one line (`TestPrinterWritesOneLinePerLook`).
A look that shutdown cut short writes nothing.

A line that can't be written is returned as a `*headless.ErrLine`, which carries the look's own error first when the look failed too.
The engine logs it as "the look failed", like any look's error, and the run goes on as it would have (`TestPrinterReturnsALineItCouldNotWrite`).
The fields of the line are in [Headless output](../../reference/headless-output/index.md).

Because it wraps the port, nothing else changes: the same engine, the same `Watch`.
`cmd/msct -headless` runs the engine on the main goroutine, and submits `CommandApplySettings` and then `CommandStart`, because nobody is there to press Start.
It prints `Printer.Summary` when the engine has stopped.

`tools/replay` uses the same printer with `headless.WithEnd`.
After each look, the printer asks whether the run has ended (the replay adapter's `Ended`), and then calls `stop` (the cancel of the engine's context).
So a replay is as long as its folder (`TestPrinterStopsTheRunWhenItHasEnded`).

## Shutdown

The context ends on SIGINT, SIGTERM, or `-exit-after`, and the user can also quit or close the window.
With the overlay, things then stop in this order:

1. **The overlay ends**, and `overlay.Run` returns.
   [Overlay](../overlay/index.md) says what it stores first.
2. **The hotkeys are let go** (`carbon.Adapter.Stop`), on the main thread.
3. **The engine's context is cancelled.**
   It isn't the overlay's context: `runOverlay` makes it with `context.WithCancel(context.WithoutCancel(ctx))`.
   So it outlives the overlay and the hotkeys, and what either stores or submits on its way out still reaches a running engine.
4. **The engine finishes.**
   `Run` leaves its loop, runs the commands still in the mailbox, and calls `Watcher.ProcessStop` exactly once.
   `Watch.HandleStop` flushes the journal's open stretch.
   `runOverlay` waits for this.
5. **The capture is closed**, then **the database**.
6. **The lock is released**, last.

The order follows from who still needs what.
The flush writes to the database, so the database closes after the engine.
The lock goes last, so that a second copy can't open the database while this one is still writing it.

The flush can't use the context that was just cancelled, or the write would be refused.
`Run` makes a new one, `context.WithTimeout(context.WithoutCancel(ctx), StopTimeout)`.
It has the old context's values without its cancellation, and five seconds (`StopTimeout`) for the waiting commands and the flush together.
A command taken from the mailbox just as shutdown began gets a working context the same way.

`TestEngineFlushesExactlyOnce` holds this for every way of stopping: cancelled before the first look, in the middle of a look, while waiting for the tick, and while waiting after a panic.
It also holds it when the flush itself fails or panics.
A flush that fails is `Run`'s error.
One that panics is `*engine.ErrStopPanicked`, and `Run` still returns.

With `-headless`, there are no hotkeys and no second context.
`Run` returns on the main goroutine after its flush, the summary is printed, and steps 5 and 6 follow.

## Related documentation

- [One look](../one-look/index.md): what `Watch.HandleLook` does with a picture, and the containment of each reader part.
- [Farming log](../farming-log/index.md): stretches, and what Start, Pause, Reset, and Save do to them.
- [Overlay](../overlay/index.md): the other side of the API, and the overlay's side of the hotkeys.
- [Overlay docking](../overlay-docking/index.md): how the overlay docks on the game's window.
- [Adapters](../adapters/_index.md): every package under `internal/adapters`.
- [Commands](../../reference/commands/index.md): every `valobj.Command`, who sends it, and what `Watch.HandleCommand` does with it.
- [Ports](../../reference/ports/index.md): the method lists of `API`, `Watcher`, `Mailbox`, and `Clock`.
- [msct command-line options](../../reference/tools/msct-command/index.md), [Configuration](../../reference/configuration/index.md), and [Headless output](../../reference/headless-output/index.md): the flags, the environment variables, and the headless line.
- [Add a command](../../develop/extend-msct/add-command/index.md) and [Add a setting](../../develop/extend-msct/add-setting/index.md).
- [Threading model](../threading-model/index.md).

## Source files

- `cmd/msct/main.go`: `main`, `run`, `withLock`, `serve`, and `runOverlay`
- `cmd/msct/platform.go`: `platform`
- `cmd/msct/platform_mac.go`
- `cmd/msct/platform_windows.go`
- `cmd/msct/console.go`: the decision
- `cmd/msct/console_windows.go`: `useConsole`
- `cmd/msct/console_other.go`
- `internal/engine/engine.go`
- `internal/headless/printer.go`
- `internal/config/config.go`
- `internal/logs/handler.go`
- `internal/adapters/api/adapter.go`
- `internal/adapters/watcher/adapter.go`
- `internal/core/domain/watch.go`
- `internal/core/domain/board.go`
- `internal/core/domain/settings.go`
- `internal/ports/primary.go`
