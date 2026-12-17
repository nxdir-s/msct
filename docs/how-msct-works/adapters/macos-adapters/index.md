---
title: "macOS adapters"
menuTitle: "macOS adapters"
description: "How msct's five macOS adapters, quartz, screencapturekit, vision, appkit, and carbon, serve their ports: the system calls behind them, their files, threading, errors, and tests."
keywords:
  - msct
  - macos
  - adapters
  - cgo
  - hotkeys
weight: 200
---

# macOS adapters

msct's macOS adapters are named after the Apple frameworks they call.
Each section names the port the adapter implements and the system call or library behind it.
It then lists the adapter's files, which goroutine may call it, its errors, and how it's tested.

## quartz

### Port

`quartz` implements `ports.Windows` (`List`, `Find`, `Bounds`, `Frontmost`, `ScreenAccess`).
Two more methods serve `tools/doctor` and aren't part of the port: `Candidates` and `DisplayScale`.

### How it works

`List` is `CGWindowListCopyWindowInfo` without the desktop's own elements.
It returns every window the window server knows, minimised and hidden ones included (`OnScreen` false), those on screen first, front to back.
Off-screen windows are listed on purpose, so that the domain can tell a hidden game from a missing one.

`Bounds` is `CGWindowListCreateDescriptionFromArray` for one window number.
It returns the frame, layer, process, and on-screen flag, with no owner or title.
It costs far less than `List`, which is why the overlay may ask it every 100 ms (`dockEvery`).

`Frontmost` asks `NSWorkspace` for the frontmost application and returns its front window on screen.

`ScreenAccess` is `CGPreflightScreenCaptureAccess`, and with `request` also `CGRequestScreenCaptureAccess`.
The system shows its prompt the first time only, and a grant reaches only processes started after it.

### `Find` and `internal/windowmatch`

`Find` lists the windows and applies a `valobj.WindowMatch` through `internal/windowmatch`.
That package is plain Go that every system's window list shares; it moved out of quartz in Phase 17.

`judge` gives one window a verdict with a reason:

- A rule with an `ID` takes that window and no other.
- Otherwise, a window below layer 0, msct's own, or one whose owner is on the deny-list is turned down.
- An owner that contains one of the rule's names is taken when its layer and size allow.
- A title that contains one is taken only when the rule allows titles.

`windowmatch.Pick` then takes, of the accepted windows, the largest on screen, or the largest of all when none is on screen.
Of two equally large windows, it takes the earlier, which is the one in front.
[One look](../../one-look/index.md) says what the default rule is, and why a title alone never picks the game.

### Files

The files are `adapter.go`, the pair `windows.go` and `windows_other.go`, and the shim.
`Candidates` (for `tools/doctor`) is `windowmatch.Explain` over the same list.

### Threading

quartz keeps no state but its own process id.
It's called from the engine goroutine (`GameWindow`), the hotkey goroutine (`Frontmost`, `Find`), and the overlay's goroutines (`Bounds`, through `Desktop.Dock`).

One caveat: `NSWorkspace` follows a change of the frontmost application only in a process that runs the main run loop, as the overlay does.

### Errors

- **`*valobj.ErrNoWindow`**: no match, a window that's gone, or no frontmost application.
- **`*valobj.ErrPlatform`**: the window server gives no answer.

### Tests

`match_test.go` holds the rule with tables of windows and no system call (`TestJudge`, `TestJudgeByTitle`, `TestJudgeByID`, `TestPick`, `TestExplain`).
`windows_test.go` asks the real window server (`TestWindowServerSmoke`, `TestBoundsSmoke`) and skips without a GUI session.

## screencapturekit

### Port

`screencapturekit` implements `ports.Capture`.
`Window(ctx, id)` returns the whole window as a `valobj.Frame`, title bar included; cutting it down to the client area is `GameWindow`'s job.
`Shot` is `Window` with what the system said kept, for `tools/doctor`.
`Close` forgets the remembered window.

### How it works

The adapter takes one picture of one window alone, without what sits above it: an `SCContentFilter` for a desktop-independent window, pictured by `SCScreenshotManager`.
The configuration asks for no cursor, no shadow, sRGB, and BGRA.
It asks for a width and height that are exactly the window's own, so the system has nothing to resample.
The shim hands on the system's own bytes when they're BGRA sRGB already, and redraws them otherwise.
The Go side packs the rows and sets `Frame.Scale` to the picture's width over the window's width in points.

Before any of that, the shim asks `CGPreflightScreenCaptureAccess`.
That way a missing permission never reaches ScreenCaptureKit, which would answer with a system prompt.

The `SCWindow` is found through `SCShareableContent` the first time and remembered.
A window that moved or resized, or a capture that returned no picture, is looked up again.

### Resolution

`WithResolution` chooses `ResolutionBest` (the display's backing pixels, the default) or `ResolutionNominal` (one pixel per point).
Best is the default because the game draws at backing pixels.
For the figures, refer to [Measurements on the owner's Mac](../mac-measurements/index.md).

`WithMethod` can choose the older `CGWindowListCreateImage` instead (`MethodWindowList`).
The SDK marks that function obsoleted, so the shim finds it with `dlsym`.
`tools/doctor` uses it for comparison; the adapter never falls back to it by itself.

### The semaphore and timeout bridge

ScreenCaptureKit answers through completion handlers, and the port is a plain blocking call.
The shim makes an answer object that holds a dispatch semaphore, starts the request, and waits on the semaphore for at most the timeout.
The handler's block holds the answer object, so a handler that runs after the wait gave up writes into live memory that nobody reads.
Each wait is bounded by `DefaultTimeout` (3 s, `WithTimeout`), or by the context's deadline when that comes sooner.

### Files

The files are `adapter.go`, the pair `capture.go` and `capture_other.go`, and the shim.

### Threading

The engine goroutine calls it, once per look, and is blocked for the capture.
A mutex guards the remembered window, so the system calls are made one at a time.

### Errors

screencapturekit answers `*valobj.ErrNoPermission` when there's no Screen Recording permission, `*valobj.ErrNoWindow`, and `*valobj.ErrTimeout`.
Any other refusal is `*valobj.ErrPlatform`, with the system's code and text.

### Tests

`adapter_test.go` covers the options and a cancelled context.
`TestWindowThatIsGone` skips without the permission.
Real pictures are taken by the smoke test of `tools/doctor`.

## vision

### Port

`vision` implements `ports.TextRecognizer`.
`ReadLines(ctx, images)` returns one string per grey picture, in order, empty where nothing was read.

### How it works

The adapter uses Apple Vision: one `VNRecognizeTextRequest` per picture, at the accurate level, without language correction.
Each picture is taken for a single line: the pieces Vision finds are sorted by their left edge and joined with spaces.

The request runs on a global dispatch queue and is bridged with a semaphore and a timeout, as the capture is.
The pixels are copied first, because a request that timed out may outlive the call.
`DefaultTimeout` is 15 s per picture: the first one of a process loads Vision's model and takes far longer than the rest.

### Files

The files are `adapter.go`, the pair `read.go` and `read_other.go`, and the shim.

### Threading

vision keeps no state.
The engine goroutine calls it through `TextReader`.

### Errors

vision answers `*vision.ErrBadImage` for a picture whose size and pixels don't agree, `*valobj.ErrTimeout`, and `*valobj.ErrPlatform`.

### Tests

`adapter_test.go` runs without Vision.
`read_test.go` runs against the real framework, which needs no permission and no window.
`TestReadLinesReadsTheClassName` reads the class word cut from the `status_gh*` fixtures at 36, 48, and 60 pixels of height.

## appkit

### Ports

`appkit` implements `ports.OverlayWindow` (`Raise`, `SetActivation`, `Place`, `TopLeft`), `ports.Clipboard` (`SetText`), and `ports.Opener` (`Open`).
`Alert` isn't part of a port.
The composition root uses it to say that msct is running already, before any overlay exists.

### How it works

- **`Raise(aboveLayer)`**: sets the window's level to one above that layer and never below `NSFloatingWindowLevel` (`levelAbove`).
  It also makes the window join every Space, sit beside a full-screen window, and stay put in Mission Control.
  Ebitengine's `SetWindowFloating` puts the level back to floating, so `Raise` is called again after it.
  The window isn't asked whether it's visible, because Ebitengine shows it only after the first frame.
- **`Place` and `TopLeft`**: work in global points from the main display's top left, the window server's coordinates and `valobj.Dock`'s.
  AppKit counts from the bottom left, so y is flipped against the first screen's frame.
- **`SetActivation`**: chooses the accessory or the regular activation policy.
  Ebitengine sets regular when it starts, so this is called once the window exists.
- **`SetText` and `Open`**: `SetText` replaces what's on the general pasteboard.
  `Open` checks that the path is a folder and shows it in the Finder through `NSWorkspace`.
- **`Alert`**: a modal `NSAlert` with an OK button that closes by itself after the wait given.

### The main-thread rule

AppKit's windows may be touched on the main thread only.
`Raise`, `Place`, `TopLeft`, `SetActivation`, and `Alert` check for it in the shim.
Anywhere else they answer `*appkit.ErrNotMainThread`, leaving AppKit untouched (`TestCallsOffTheMainThreadAreRefused`).
The overlay shell makes every call here through `ebiten.RunOnMainThread`, the clipboard and the folder included.

### Files

The files are `adapter.go`, the pairs `window.go` with `window_other.go` and `desktop.go` with `desktop_other.go`, and the shim.

### Errors

appkit answers `*appkit.ErrNotMainThread`, `*appkit.ErrNoOverlayWindow` (a window call before the application has a window), `*appkit.ErrNoFolder`, `*appkit.ErrBadText`, and `*valobj.ErrPlatform`.

### Tests

`TestSetTextOnAPasteboardOfItsOwn` writes to a pasteboard with a unique name, so the owner's clipboard is left alone.
The tests that touch the real clipboard or open a Finder window run only with `MSCT_TEST_CLIPBOARD=1` or `MSCT_TEST_OPEN=1`.
`TestOverlayVisibilitySpike` opens a small window for a few seconds (skipped with `-short` and without a GUI session) and checks `Place` and `TopLeft` on it.

## carbon

### Inbound adapter

carbon is inbound.
It implements no port: it drives `ports.API` from global hotkeys, and asks `ports.Windows` what's in front.
`Start` begins a goroutine of its own; `Stop` ends it.

Since Phase 17, what decides isn't in this package but in `internal/hotkeys`.
That's plain Go that the Windows hotkeys ([winhotkey](../windows-adapters/index.md#winhotkey)) share: the `Gate` and the actions.
The `Gate` holds the looks that [The gate](#the-gate) describes, the keys, and the report.

The `Adapter` is a thin wrapper over a `*hotkeys.Gate`.
It gives the gate Carbon's registrar as a factory that the gate calls at `Start`, and `hotkeys.WithWait` with the wait that `Stop` needs on the main thread.
`WithEvery`, `WithOwnPID`, and `WithRule` are passed on to the gate.

### The gate

The gate lives in `internal/hotkeys/gate.go` and `keys.go`.
A Carbon hotkey (`RegisterEventHotKey`) is system-wide: while it's registered, the key reaches no other application.
With Shift+1 registered, "!" couldn't be typed anywhere.
The keys are therefore registered only while they're wanted.

Every `DefaultEvery` (250 ms), the goroutine takes one look:

1. When `API.SettingsVersion` moved, it reads the settings again.
   It reads the wanted keys (none while the hotkeys are switched off) and the game window rule for the picked application.
   The rule comes from `WithRule`, which `cmd/msct` wires to `domain.GameRule`, the rule the engine uses.
2. It reads the overlay's hold from `API.Hotkeys`.
3. The keys are on when there's a key to register, they aren't held, and the frontmost application (`Windows.Frontmost`) is the right one.
   That's msct itself, or the process of the window `Windows.Find` takes for the game.
   `Find` lists every window, so the answer is kept while the same application stays in front, and asked again after `recheck` (5 s).
   Anything that can't be found out counts as "not in front".
4. `keys.apply` unregisters everything and registers the wanted keys anew whenever "on" or the wanted keys changed.
   A key another application has is `*hotkeys.ErrTaken` and goes on the failed list.

### Registering on the main dispatch queue

Carbon is called on the main thread only.
Every shim call goes through `on_main`.
It runs directly when the caller is on the main thread.
Otherwise it runs as a block on the main dispatch queue, which Ebitengine's event loop serves.
The wait is at most `MSCT_HOTKEY_WAIT_MS` (2000 ms).

A call not answered in time is `*valobj.ErrTimeout`.
The key may yet be registered, so everything is done again at the next look (`TestARegistrationNotAnsweredInTime`).

### A press

A press comes back on the main thread.
Carbon calls the shim's one event handler, which calls the exported Go function `msctCarbonPressed` with a `cgo.Handle` that leads to the registrar.
That function mustn't block the main thread.
So it does a non-blocking send of the key's id into a channel of `pressQueue` (8), and drops the press when there's no room.
The adapter's goroutine receives it and calls the API, as a click would.

### Actions

The actions are in `internal/hotkeys/actions.go`, tested by `TestWhatAPressDoes`:

- Start or Pause, as the last Snapshot says the session stands.
- "Save to log".
- Reset.
- "Log this run" and "No Reset", switched to the opposite of the Snapshot's.

The log and click-through hotkeys change a stored setting (`LogOpen`, `ClickThrough`) with a read, a change, and `API.SaveSettings`.
The overlay follows the stored value.

### `ReportHotkeys` and the hold

After each change, the goroutine hands the API a `valobj.HotkeyStatus`: `Supported`, `Active` (something is registered), and `Failed` (the actions whose key is taken).
The adapter and the overlay never call each other: the report and the hold both live in the API adapter.
Refer to [Engine and runtime](../../engine/index.md) and [Overlay](../../overlay/index.md).

Where there are no hotkeys (not macOS, or no window server session), `Start` reports them unsupported and answers `*valobj.ErrUnsupported`.

### `Stop`

`Stop` cancels the goroutine, which lets every key go and reports once more, then removes the handler.
A key that can't be let go is logged.
`Stop` returns the first failure of the last let-go and the removal, and logs the ones after it.

It's called on the main thread once the overlay has ended, and the goroutine's last calls need that very thread.
So while it waits, `Stop` keeps the main run loop turning.

### Files

- `doc.go`
- `adapter.go`: the wrapper over the gate.
- `keys.go`: the virtual key codes.
- The pair `hotkeys_darwin.go` and `hotkeys_other.go`.
- The shim.

The gate is `internal/hotkeys`: `doc.go`, `gate.go`, `keys.go`, and `actions.go`.

### Errors

carbon answers `*hotkeys.ErrTaken`, `*hotkeys.ErrUnknownAction`, `*valobj.ErrTimeout`, `*valobj.ErrPlatform`, and `*valobj.ErrUnsupported`.

### Tests

What decides is plain Go behind the small `hotkeys.Registrar` interface.
So `internal/hotkeys/gate_test.go` runs the whole gate with a fake registrar, a fake API, and a fake window list (`TestHotkeysWhileTheGameIsInFront`, `TestNoHotkeysWhileAnotherAppIsInFront`, `TestHeldOffSwitchedOffAndRebound`, `TestStopUnregisters`).

In carbon:

- `TestTheAdapterForwardsToTheGate` checks that the options reach the gate and that `Stop` lets everything go.
- `TestKeyCodes` checks the key codes.
- `TestCarbonRegistersAndUnregisters` registers a real key and skips without a window server session.

## Related documentation

- [Windows adapters](../windows-adapters/index.md): the adapters that serve the same ports on Windows.
- [Platform pairs and shims](../platform-pairs/index.md): the build tags and the shim each macOS adapter owns.
- [Measurements on the owner's Mac](../mac-measurements/index.md): the figures several of these defaults rest on.

## Source files

- `internal/adapters/quartz/*`
- `internal/adapters/screencapturekit/*`
- `internal/adapters/vision/*`
- `internal/adapters/appkit/*`
- `internal/adapters/carbon/*`
- `internal/windowmatch/*.go`: `judge`, `Pick`, and `Explain`
- `internal/hotkeys/*.go`: the gate and the actions
- `internal/ports/secondary.go`
- `internal/core/valobj/errors.go`
- `cmd/msct/main.go`
