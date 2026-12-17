---
title: "Errors"
linkTitle: "Errors"
description: "Every typed error in msct, shared and package-local, with its fields, what it means, who returns it, and what becomes of it on the card, in the log, or for the caller."
keywords:
  - msct
  - errors
  - valobj
  - handling
weight: 900
---

# Errors

This page lists every typed error in msct: its fields, what it means, who returns it and what becomes of it.
Most of them never reach the user as an error.
A look that couldn't read something says so in the snapshot, and only what's worth a line goes to the program's log.

## The pattern

An error is a struct named `ErrXxx` with an `Error()` method, and an `Unwrap()` method when it wraps a cause.
There's no `errors.New`, no `fmt.Errorf` and no sentinel variable.
A caller tells errors apart with `errors.As` and reads the fields.
Why, with examples, is in [Code conventions](../../develop/conventions/index.md).

## Where an error ends up

| Place | What gets there |
|---|---|
| `Snapshot.State`, `Status`, `Detail` | A look without a picture (`Watch.lookProblem`), an EXP line that was not read (`expProblem` in `session.go`), a frame that is not the client area, a log that cannot be written (`Snapshot.Journal.Problem`) |
| `Reading.ExpErr`, `FrameErr`, `PartErrs` | What one part of a look could not do. The look itself returns no error for these |
| The program's log, "the look failed" | What `Watch.HandleLook` returns: a capture error that is not a state of the world, a journal write that failed, or the look's first `*ErrPartFailed`; with `-headless` or in `tools/replay`, also a line the printer could not write (`*headless.ErrLine`). The engine logs a repeated error once |
| The program's log, "the command failed" | What `Watch.HandleCommand` returns. The API's caller never sees it: the command was queued long before |
| The caller of `ports.API` | `*ErrNilDomain`, `*ErrBadSetting`, `*ErrNoEntry` (from `CopyEntry`), `*engine.ErrStopped` |
| The program's log, then exit code 1 | A start that failed: configuration, an asset, the data folder, the lock, the database |

Three errors are "expected": `*ErrNoPermission`, `*ErrNoWindow` and `*ErrMinimized` from a look are a state of the world.
They're shown on the card and not logged (`expected` in `watch.go`).
The exact words the card shows for each error are in [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md).
The lines the engine writes to the program's log are in [Log messages](../log-messages/index.md).

### What is not a typed error

- **A cancelled context**: `ctx.Err()` is passed along as it is.
  A look cut short by shutdown isn't logged at all.
- **The cause inside a typed error**: an error from the system or the standard library (a file that can't be opened, a database driver's error) is kept as it is.
  It's in the `Err` field of the typed error that wraps it, and `Unwrap` gives it back.

## Shared errors: valobj

These are the errors the domain and the adapters share.
All are in package `valobj`.

| Type | Fields | Meaning | Returned by | Handled by, and how it shows |
|---|---|---|---|---|
| `ErrNoWindow` | none | No window matches the game window rule, or a window asked for by number is gone | `Windows.Find`, `Bounds`, `Frontmost` (quartz, win32, replay), and win32's `Describe` (and `ERROR_INVALID_WINDOW_HANDLE` from any Windows call); `Capture.Window` (screencapturekit, gdi, replay); `GameWindow.Frame` | `GameWindow` looks for the game once more when the capture says so. `Watch`: state `StateWaiting`, status "Looking for the game", `GameMissing` true. `Desktop.Dock`: a dock with `Found` false. The hotkeys' gate: the game is not in front |
| `ErrMinimized` | `Title` | The game's window is there, not on screen, and gives no picture | `GameWindow.Frame` | `Watch`: `StateWaiting`, "Game minimized" |
| `ErrNoPermission` | `Permission` | The system refuses until the user grants something, such as "Screen Recording" | `Capture.Window` (ScreenCaptureKit); `GameWindow.Frame` | `Watch`: `StateAlert`, "No permission", with where to allow it. `GameWindow` checks the permission again at the next look |
| `ErrBarNotFound` | `InArea` | A frame with no EXP bar in it. `InArea`: only the selected area was searched | `Screen`, as `Reading.ExpErr` with `LookNotFound` | `Session`: the detail says the bar cannot be found, and with `InArea` points at "Follow game" |
| `ErrFrameGeometry` | `Width`, `Height`, `Scale`, `Nearest` | The frame is not the game's exact client area: the EXP digits were read at a UI scale its height does not allow | `Screen` (`checkScale`), as `Reading.FrameErr` | `Screen` keeps the parts that take their scale from the frame's height from running. `Session` adds "The picture is not the game's exact area" to the detail |
| `ErrUnclear` | `Part` | A part is on screen but could not be read with certainty | `Screen`, as `Reading.ExpErr` with `LookUnclear` (`Part` is `"exp"`) | `Session`: "Found the EXP bar, but can't read its numbers clearly." The look waits for the next frame |
| `ErrPartFailed` | `Part`, `Err`, `Detail`, `Stack` | A reader part panicked or broke. Unwraps to `Err` | `Screen` (`guardPart`, `textFailed`), as `Reading.ExpErr` or in `Reading.PartErrs` | The part rests for `ScreenRules.PartPauseSeconds`, the rest of the look carries on. `Watch.HandleLook` returns the first one, so the log has it. `Stack` is for the log and not part of `Error()` |
| `ErrNoSetting` | `Key` | A settings key with no stored value | `Database.GetSetting` | `Settings.Load` keeps the field's default. `Journal` takes it as "no backup made today" |
| `ErrUnsupported` | `Feature` | This build does not have the feature | The `!darwin \|\| !cgo` side of every macOS platform pair and the `!windows` side of every Windows one; `adapters/lockfile` off Unix and Windows (inside `*lockfile.ErrLock`); `TextReader` without a recognizer; the hotkeys without a window server session | The hotkeys report `HotkeyStatus.Supported` false and the overlay says so. `cmd/msct` logs "no hotkeys" and goes on |
| `ErrTimeout` | `Op`, `After` | The system did not answer in time | `Capture.Window` (screencapturekit; gdi after `DefaultTimeout`, 3 s, or the context's deadline), `TextRecognizer.ReadLines` (Vision; winocr after `DefaultTimeout`, 15 s, or the context's deadline, when it has cancelled the recognition), a hotkey registration (Carbon's main thread, or winhotkey's thread, not answering within 2 s), winhotkey's thread not starting or not ending within 2 s | A capture: `StateAlert`, "Can't read the screen", and the log. Text: `TextReader` wraps it in `*ErrTextFailed`. A hotkey: kept and asked for again at the next look |
| `ErrPlatform` | `Op`, `Code`, `Detail` | A system call failed for a reason the domain has no better name for | quartz, ScreenCaptureKit, Vision, AppKit, Carbon; win32, with the Windows error code in `Code` (a whole list or a display list that fails, a window on no display in `DisplayScale`, a window call, the clipboard, Explorer or an alert that fails); gdi, for a `PrintWindow` that answers `FALSE` or another capture call that fails, and, without a picture, for a minimised window or an empty client area; winhotkey, for a key with no virtual-key code, an id past `0xBFFF` or with nothing registered under it, a request to its thread once it has ended, and a hotkey call or a message call that fails; winocr, with the HRESULT in `Code` and in hexadecimal in `Detail`, for a Windows Runtime call that fails or answers no object, a recognition that fails (its `get_ErrorCode`) or that the system cancels, and a count of lines or words past belief | From a look: `StateAlert`, "Can't read the screen", and the log; but a capture error for a window `Find` lists off screen (gdi's minimised window) is `*valobj.ErrMinimized`. From the overlay window: a warning in the log |
| `ErrNilDomain` | `Domain` | An inbound adapter was asked to work without the object it drives: the composition root did not wire it | `adapters/api`, `adapters/watcher`, the hotkeys' gate (`internal/hotkeys`, behind `adapters/carbon` and `adapters/winhotkey`; also a gate without a registrar factory), `Watch` (`CommandApplySettings` without `Settings`), `overlay.Run` | A wiring mistake. It goes to the log; `tools/replay` wires no `Settings` on purpose and sends no such command |
| `ErrBadCommand` | `Kind` | A command the core cannot run: a kind it does not know, `CommandNone` included | `Watch.HandleCommand` | The log |
| `ErrNoEntry` | `ID` | A log entry that is not in the log | `Database.SaveEntry` (an update), `DeleteEntry`; `Journal.Rename`, `SetNote`; `Logbook.Line`; `Rename`, `SetNote` and `Delete` of `NoJournal` | From a command: the log. From `API.CopyEntry`: the caller |
| `ErrBadSetting` | `Key`, `Value` | A value the setting does not allow | `Settings.Save`, before anything is written | The caller of `API.SaveSettings`, `SelectArea`, `PickWindow` or `SetNoReset` |
| `ErrBadLevel` | `Level`, `NotNeeded` | A level typed in that cannot be used. `NotNeeded`: the level is read from the game right now; otherwise the EXP table has no such level | `Session.SetLevel` | Nothing changes, except that for a level the table does not have the status line says which. The log has the error |
| `ErrTextPaused` | `Until` | A picture not shown to the text recognizer, because it failed a little while ago | `TextReader.ReadLines` | `Screen` waits until `Until` and does not report it again |
| `ErrTextFailed` | `Timeout`, `Err` | The text recognizer failed on a batch. Unwraps to `Err` | `TextReader.ReadLines` | `Screen` wraps it in `*ErrPartFailed` for the map or the class part; the recognizer rests for `TextRules.PauseSeconds` |
| `ErrTextCount` | `Want`, `Got` | The recognizer answered for another number of pictures than it was shown | `TextReader.ReadLines`; `adapters/textfile` for its recorder | As `ErrTextFailed` |
| `ErrLogBackup` | `Err` | The daily copy of the log failed. The log itself was written. Unwraps to `Err` | Every write of `Journal`: a line, a rename, a note, a delete | `Watch` treats the write as made (a rename still renames the session's maps, a save still resets). The log has it, and the copy is tried again at the next write |
| `ErrBadMapName` | `Name` | A name a map cannot be renamed to: empty, too long, or with the sign that joins several maps (`/`) | `Journal.Rename` | The log; nothing is renamed |
| `ErrCleanup` | `Err`, `Cleanup` | A failure, then a cleanup after it that failed too, such as a rollback. Code without a logger returns it so that its caller logs both. Unwraps to both, so `errors.As` finds either | `Journal.Rename` (a write whose rollback failed); `tools/internal/frames` (`SavePNG`, `LoadPNG`: a close that failed after the write or the read did) | From the journal: the log, "the command failed". From a tool: standard error. A package with a `*slog.Logger` logs its own cleanup failures and does not return this |

## Shared errors: entity

| Type | Fields | Meaning | Returned by | Handled by |
|---|---|---|---|---|
| `ErrBadAsset` | `Asset`, `Reason`, `Err` | An asset file that cannot be used: it does not parse, or something a reader needs is missing or has the wrong shape. Unwraps to `Err` | `ParseExpFont`, `ParseBadgeFont`, `ParseGlyphFont`, `ParseFilterBar`, `ParsePartyShape`, `ParsePotionTable`, `ParseStarTable` | `cmd/msct` and the tools log it and exit with code 1 |

## Package-local errors

An error only one package returns lives in that package.

### The runtime

| Type | Package | Fields | Meaning |
|---|---|---|---|
| `ErrStopped` | `internal/engine` | none | A command sent to an engine that has stopped. `Mailbox.Submit` returns it |
| `ErrAlreadyRun` | `internal/engine` | none | A second `Run` of the same engine |
| `ErrStopPanicked` | `internal/engine` | `Cause` | The last flush panicked: the open log stretch may not have been written |
| `ErrInvalidEnv` | `internal/config` | unexported: the variable, the cause | An environment variable whose value does not parse. Unwraps |
| `ErrNonPositiveEnv` | `internal/config` | unexported: the variable | A duration variable that is zero or below |
| `ErrNoConfigDir` | `internal/config` | unexported: the cause | The user's config directory is not known, so the default data folder cannot be named. Unwraps |
| `ErrLine` | `internal/headless` | `Look`, `Err` | A look's line that `headless.Printer` could not write. `Look` is the look's own error, nil when the look went well. Unwraps to both, the look's first. The engine logs it as "the look failed"; the run goes on and `failed` in the summary does not count it |
| `ErrAsset` | `cmd/msct` | `Name`, `Err` | An embedded asset that could not be read. Unwraps |
| `ErrDataDir` | `cmd/msct` | `Path`, `Err` | The data folder could not be made. Unwraps |
| `ErrFont` | `internal/overlay/kit` | `Weight`, `Err` | A font file of the overlay's typeface that could not be used. Unwraps |

### The adapters

| Type | Package | Fields | Meaning |
|---|---|---|---|
| `ErrDatabase` | `adapters/sqlite` | `Op`, `Err` | A database call that failed. Unwraps |
| `ErrNoPath` | `adapters/sqlite` | none | `NewAdapter` called without `WithPath` |
| `ErrNoBackups` | `adapters/sqlite` | none | `Backup` called on an adapter built without `WithBackups` |
| `ErrMigration` | `adapters/sqlite` | `Name`, `Reason` | A migration file that cannot be used, or a database newer than this build knows |
| `ErrTxDone` | `adapters/sqlite` | none | A call on a transaction that was already committed or rolled back |
| `ErrNotMainThread` | `adapters/appkit` | `Op` | A window call made off the main thread |
| `ErrNoOverlayWindow` | `adapters/appkit` | none | `Raise`, `Place` or `TopLeft` before the application has a window |
| `ErrNoFolder` | `adapters/appkit` | `Path`, `Err` | `Open` asked for a path that is not a folder. Unwraps |
| `ErrBadText` | `adapters/appkit` | none | Text with a zero byte in it, which the clipboard cannot hold |
| `ErrNoOverlayWindow` | `adapters/win32` | none | `Raise`, `Place`, `TopLeft` or `SetActivation` before the process has its overlay window (its top-level `GLFW30` window that is not GLFW's message window) |
| `ErrNoFolder` | `adapters/win32` | `Path`, `Err` | `Open` asked for a path that is not a folder. Unwraps |
| `ErrBadText` | `adapters/win32` | none | Text with a zero byte in it, which the clipboard or an alert cannot hold |
| `ErrBadImage` | `adapters/vision` | `Index` | A picture whose size and pixels do not agree |
| `ErrBadImage` | `adapters/winocr` | `Index` | A picture whose size and pixels do not agree; the system is not asked |
| `ErrNoLanguage` | `adapters/winocr` | `Language` | Windows has no OCR language for the tag asked for (`WithLanguage`, en-US by default; empty when only the profile was tried) or for any of the user's profile languages. `TextReader` wraps it in `*ErrTextFailed` and rests, as after any failure: the map name and the class are not read, every other reader keeps working, and the next try makes the recognizer again |
| `ErrUnknownAction` | `internal/hotkeys` (in `adapters/carbon` until Phase 17) | `Action` | A hotkey press for an action msct does not have |
| `ErrTaken` | `internal/hotkeys` (in `adapters/carbon` until Phase 17) | `Key` | A hotkey another application has registered already: a registrar answers it (Carbon's on macOS; on Windows `adapters/winhotkey`'s, for `ERROR_HOTKEY_ALREADY_REGISTERED`, 1409, which another registrar in the same process gets too). The action is listed in `HotkeyStatus.Failed` |
| `ErrRunning` | `adapters/lockfile` | `PID`, `Path` | Another copy of msct holds the lock. `cmd/msct` says "msct is already running", in an alert too unless `-headless` |
| `ErrLock` | `adapters/lockfile` | `Op`, `Path`, `Err` | The lock file could not be opened, locked, written, cleared, unlocked or closed. Unwraps. A file that cannot be cleared at `Release` is the error only when the unlock and the close worked; otherwise it is logged |
| `ErrNoFrames` | `adapters/replay` | `Dir` | A folder without a single frame to replay |
| `ErrRead` | `adapters/replay` | `Path`, `Err` | A folder or a picture that could not be read. Unwraps |
| `ErrFile` | `adapters/textfile` | `Path`, `Err` | An answers file that could not be read, understood or written. Unwraps |
| `ErrBadImage` | `adapters/textfile` | `Index` | A picture whose size and pixels do not fit together |

### The tools

A tool prints its error on standard error, with the tool's name in front, and exits with code 1.

| Type | Package | Fields | Meaning |
|---|---|---|---|
| `ErrBadFlag` | `tools/capture`, `tools/doctor` | `Flag`, `Value` | A flag value the tool does not know, such as an unknown `-resolution` |
| `ErrUsage` | `tools/readframe`, `tools/replay` | `Reason` | A command line the tool cannot run. `Error()` adds the usage line |
| `ErrAsset` | `tools/readframe`, `tools/replay`, `tools/shot` | `Name`, `Err` | An asset that could not be read. Unwraps |
| `ErrScratch` | `tools/replay` | `Err` | The temporary folder of the replay's log could not be made or removed. Unwraps |
| `ErrNoOwnWindow` | `tools/shot` | none | The tool does not find its own window in the window list |
| `ErrNoWidget` | `tools/shot` | `Scene`, `ID` | A scene asks for a click on something that is not on screen |
| `ErrNoPicture` | `tools/shot` | `Scene` | The overlay painted no picture of a scene |
| `ErrWrite`, `ErrRead` | `tools/internal/frames` | `Path`, `Err` | A PNG that could not be written or read. Both unwrap |
| `ErrOpen`, `ErrBadNpy`, `ErrUnsupportedArray`, `ErrWrite` | `tools/npz2png` | unexported | An `.npz` or one of its arrays that could not be read, parsed, converted or written |

The flags the two usage lines list are in [Single-frame reader tool](../tools/readframe-tool/index.md) and [Session replay tool](../tools/replay-tool/index.md).

## Where a new error goes

- Returned by one package and matched nowhere else: in that package, next to the code that returns it.
- Returned by an adapter and matched by the domain, or the other way round: in `valobj`, so that neither imports the other.
- A build without the feature returns `*valobj.ErrUnsupported`, never a new type.
- Give it fields a caller can act on, not only a sentence.
  Add `Unwrap` when it holds a cause.

## Related documentation

- [Code conventions](../../develop/conventions/index.md): why errors are typed structs.
- [One look](../../how-msct-works/one-look/index.md): an error or only a status, and what happens when a part breaks.
- [Engine and runtime](../../how-msct-works/engine/index.md): what the engine does with a look or a command that fails.
- [Log messages](../log-messages/index.md): the lines the engine writes for a look or a command that fails.
- [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md): from what the card says to the cause.
- [Ports](../ports/index.md): which method returns which error.
- [Data model](../data-model/index.md): `Reading`, where a look keeps its errors.

## Source files

- `internal/core/valobj/errors.go`
- `internal/core/entity/errors.go`
- `internal/core/domain/watch.go`: the handling, `expected`, `lookProblem`
- `internal/core/domain/session.go`: `expProblem`
- `internal/core/domain/screen.go`
- `internal/engine/engine.go`
- `internal/`: every `type Err...` in it
- `cmd/`: every `type Err...` in it
- `tools/`: every `type Err...` in it
