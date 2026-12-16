# Adapters

Every package under `internal/adapters`, one section each: the port it implements, the system
call or library behind it, its files, which goroutine may call it, its errors and how it is
tested. After them: the platform pair pattern and the shim, what was measured on the owner's
Mac, and what a Windows backend would need.

Source: `internal/adapters/**` (the Go files, each `shim_darwin.h` and `shim_darwin.m`, and
the tests), `internal/ports/secondary.go`, `internal/core/valobj/errors.go`,
`cmd/msct/main.go`.

An adapter is `Adapter` and `NewAdapter` in `adapter.go`, with functional options. Only `cmd/`
and `tools/` import one; `task arch` fails when anything under `internal/` does. The method
lists of the ports are in [ports](../reference/ports.md), and the shared typed errors
(`*valobj.ErrNoWindow`, `*valobj.ErrTimeout`, `*valobj.ErrPlatform` and the rest) in
[errors](../reference/errors.md).

```mermaid
flowchart LR
    OV["internal/overlay"] --> PAPI["ports.API"]
    CARBON["adapters/carbon"] --> PAPI
    PAPI -.-> AAPI["adapters/api"]
    AAPI --> PMB["ports.Mailbox"]
    PMB -.-> ENG["internal/engine"]
    ENG --> PWAT["ports.Watcher"]
    PWAT -.-> AWAT["adapters/watcher"]
    AWAT --> DOM["core/domain"]
    AAPI --> DOM
    ENG --> PCLK["ports.Clock"]
    OV --> POW["ports.OverlayWindow"]
    CARBON --> PWIN["ports.Windows"]
    DOM --> PWIN
    DOM --> PCAP["ports.Capture"]
    DOM --> PTXT["ports.TextRecognizer"]
    DOM --> PDB["ports.Database"]
    DOM --> PDESK["ports.Clipboard and ports.Opener"]
    PWIN -.-> QUARTZ["adapters/quartz"]
    PWIN -.-> REPLAY["adapters/replay"]
    PCAP -.-> SCK["adapters/screencapturekit"]
    PCAP -.-> REPLAY
    PCLK -.-> REPLAY
    PCLK -.-> SYSCLK["engine.SystemClock"]
    PTXT -.-> VISION["adapters/vision"]
    PTXT -.-> TEXTFILE["adapters/textfile"]
    PDB -.-> SQLITE["adapters/sqlite"]
    PDESK -.-> APPKIT["adapters/appkit"]
    POW -.-> APPKIT
```

A solid arrow is a call, a dotted one "is implemented by". `adapters/lockfile` is not in the
picture: it stands behind no port, and only `cmd/msct` uses it.

## quartz

**Port:** `ports.Windows` (`List`, `Find`, `Bounds`, `Frontmost`, `ScreenAccess`). Two more
methods serve `tools/doctor` and are not part of the port: `Candidates` and `DisplayScale`.

**How.** `List` is `CGWindowListCopyWindowInfo` without the desktop's own elements: every
window the window server knows, minimised and hidden ones included (`OnScreen` false), those on
screen first, front to back. Off-screen windows are listed on purpose, so that the domain can
tell a hidden game from a missing one. `Bounds` is `CGWindowListCreateDescriptionFromArray`
for one window number: frame, layer, process and on-screen flag, no owner or title. It costs
far less than `List`, which is why the overlay may ask it every 100 ms (`dockEvery`).
`Frontmost` asks `NSWorkspace` for the frontmost application and returns its front window on
screen. `ScreenAccess` is `CGPreflightScreenCaptureAccess`, and with `request` also
`CGRequestScreenCaptureAccess`; the system shows its prompt the first time only, and a grant
reaches only processes started after it.

**`Find` and `match.go`.** `Find` lists the windows and applies a `valobj.WindowMatch` in plain
Go. `judge` gives one window a verdict with a reason: a rule with an `ID` takes that window and
no other; otherwise a window below layer 0, msct's own, or one whose owner is on the deny-list
is turned down; an owner that contains one of the rule's names is taken when its layer and
size allow; a title that does is taken only when the rule allows titles. `pick` then takes, of
the accepted windows, the largest on screen, or the largest of all when none is on screen; of
two equally large the earlier, which is the one in front. What the default rule is, and why a
title alone never picks the game, is in [one look](one-look.md).

**Files:** `adapter.go`, `match.go`, the pair `windows.go` and `windows_other.go`, the shim.
**Threading.** No state but its own process id. It is called from the engine goroutine
(`GameWindow`), the hotkey goroutine (`Frontmost`, `Find`) and the overlay's goroutines
(`Bounds`, through `Desktop.Dock`). One caveat: `NSWorkspace` follows a change of the frontmost
application only in a process that runs the main run loop, as the overlay does.

**Errors:** `*valobj.ErrNoWindow` (no match, a window that is gone, no frontmost application),
`*valobj.ErrPlatform` when the window server gives no answer. **Tests:** `match_test.go` holds
the rule with tables of windows and no system call (`TestJudge`, `TestJudgeByTitle`,
`TestJudgeByID`, `TestPick`, `TestExplain`). `windows_test.go` asks the real window server
(`TestWindowServerSmoke`, `TestBoundsSmoke`) and skips without a GUI session.

## screencapturekit

**Port:** `ports.Capture`. `Window(ctx, id)` returns the whole window as a `valobj.Frame`,
title bar included; cutting it down to the client area is `GameWindow`'s job. `Shot` is
`Window` with what the system said kept, for `tools/doctor`. `Close` forgets the remembered
window.

**How.** One picture of one window alone, without what sits above it: an `SCContentFilter` for
a desktop-independent window, pictured by `SCScreenshotManager`. The configuration asks for no
cursor, no shadow, sRGB, BGRA, and a width and height that are exactly the window's own, so
the system has nothing to resample. The shim hands on the system's own bytes when they are
BGRA sRGB already and redraws them otherwise. The Go side packs the rows and sets
`Frame.Scale` to the picture's width over the window's width in points.

Before any of that the shim asks `CGPreflightScreenCaptureAccess`, so that a missing
permission never reaches ScreenCaptureKit, which would answer with a system prompt. The
`SCWindow` is found through `SCShareableContent` the first time and remembered; a window that
moved or resized, or a capture that returned no picture, is looked up again.

**Resolution.** `WithResolution` chooses `ResolutionBest` (the display's backing pixels, the
default) or `ResolutionNominal` (one pixel per point). Best is the default because the game
draws at backing pixels; see the measurements below. `WithMethod` can choose the older
`CGWindowListCreateImage` instead (`MethodWindowList`). The SDK marks that function obsoleted,
so the shim finds it with `dlsym`. `tools/doctor` uses it for comparison; the adapter never
falls back to it by itself.

**The semaphore and timeout bridge.** ScreenCaptureKit answers through completion handlers,
and the port is a plain blocking call. The shim makes an answer object that holds a dispatch
semaphore, starts the request, and waits on the semaphore for at most the timeout. The
handler's block holds the answer object, so a handler that runs after the wait gave up writes
into live memory that nobody reads. Each wait is bounded by `DefaultTimeout` (3 s,
`WithTimeout`), or by the context's deadline when that comes sooner.

**Files:** `adapter.go`, the pair `capture.go` and `capture_other.go`, the shim. **Threading.**
The engine goroutine calls it, once per look, and is blocked for the capture. A mutex guards
the remembered window, so the system calls are made one at a time.

**Errors:** `*valobj.ErrNoPermission` (no Screen Recording permission), `*valobj.ErrNoWindow`,
`*valobj.ErrTimeout`, and `*valobj.ErrPlatform` with the system's code and text for any other
refusal. **Tests:** `adapter_test.go` (options, a cancelled context) and
`TestWindowThatIsGone`, which skips without the permission. Real pictures are taken by the
smoke test of `tools/doctor`.

## vision

**Port:** `ports.TextRecognizer`. `ReadLines(ctx, images)` returns one string per grey
picture, in order, empty where nothing was read.

**How.** Apple Vision: one `VNRecognizeTextRequest` per picture, at the accurate level, without
language correction. Each picture is taken for a single line: the pieces Vision finds are
sorted by their left edge and joined with spaces. The request runs on a global dispatch queue
and is bridged with a semaphore and a timeout, as the capture is; the pixels are copied first,
because a request that timed out may outlive the call. `DefaultTimeout` is 15 s per picture:
the first one of a process loads Vision's model and takes far longer than the rest.

**Files:** `adapter.go`, the pair `read.go` and `read_other.go`, the shim. **Threading.** No
state. The engine goroutine calls it through `TextReader`.

**Errors:** `*vision.ErrBadImage` (a picture whose size and pixels do not agree),
`*valobj.ErrTimeout`, `*valobj.ErrPlatform`. **Tests:** `adapter_test.go` without Vision;
`read_test.go` against the real framework, which needs no permission and no window:
`TestReadLinesReadsTheClassName` reads the class word cut from the `status_gh*` fixtures at 36,
48 and 60 pixels of height.

## appkit

**Ports:** `ports.OverlayWindow` (`Raise`, `SetActivation`, `Place`, `TopLeft`),
`ports.Clipboard` (`SetText`) and `ports.Opener` (`Open`). `Alert` is not part of a port: the
composition root uses it to say that msct is running already, before any overlay exists.

**How.**

- `Raise(aboveLayer)` sets the window's level to one above that layer and never below
  `NSFloatingWindowLevel` (`levelAbove`). It also makes the window join every Space, sit beside
  a full-screen window and stay put in Mission Control. Ebitengine's `SetWindowFloating` puts
  the level back to floating, so `Raise` is called again after it. The window is not asked
  whether it is visible, because Ebitengine shows it only after the first frame.
- `Place` and `TopLeft` work in global points from the main display's top left, the window
  server's coordinates and `valobj.Dock`'s. AppKit counts from the bottom left, so y is flipped
  against the first screen's frame.
- `SetActivation` chooses the accessory or the regular activation policy. Ebitengine sets
  regular when it starts, so this is called once the window exists.
- `SetText` replaces what is on the general pasteboard; `Open` checks that the path is a
  folder and shows it in the Finder through `NSWorkspace`.
- `Alert` is a modal `NSAlert` with an OK button that closes by itself after the wait given.

**The main-thread rule.** AppKit's windows may be touched on the main thread only. `Raise`,
`Place`, `TopLeft`, `SetActivation` and `Alert` check for it in the shim and answer
`*appkit.ErrNotMainThread` anywhere else, leaving AppKit untouched
(`TestCallsOffTheMainThreadAreRefused`). The overlay shell makes every call here through
`ebiten.RunOnMainThread`, the clipboard and the folder included.

**Files:** `adapter.go`, the pairs `window.go` with `window_other.go` and `desktop.go` with
`desktop_other.go`, the shim.

**Errors:** `*appkit.ErrNotMainThread`, `*appkit.ErrNoOverlayWindow` (a window call before the
application has a window), `*appkit.ErrNoFolder`, `*appkit.ErrBadText`, `*valobj.ErrPlatform`.
**Tests:** `TestSetTextOnAPasteboardOfItsOwn` writes to a pasteboard with a unique name, so the
owner's clipboard is left alone; the tests that touch the real clipboard or open a Finder
window run only with `MSCT_TEST_CLIPBOARD=1` or `MSCT_TEST_OPEN=1`.
`TestOverlayVisibilitySpike` opens a small window for a few seconds (skipped with `-short` and
without a GUI session) and checks `Place` and `TopLeft` on it.

## carbon

**Inbound.** It implements no port: it drives `ports.API` from global hotkeys, and asks
`ports.Windows` what is in front. `Start` begins a goroutine of its own; `Stop` ends it.

**The gate** (`gate.go`). A Carbon hotkey (`RegisterEventHotKey`) is system-wide: while it is
registered the key reaches no other application, so with Shift+1 registered "!" could not be
typed anywhere. The keys are therefore registered only while they are wanted. Every
`DefaultEvery` (250 ms) the goroutine takes one look:

1. When `API.SettingsVersion` moved, it reads the settings again: the wanted keys (none while
   the hotkeys are switched off) and the game window rule for the picked application
   (`WithRule`, which `cmd/msct` wires to `domain.GameRule`, the rule the engine uses).
2. It reads the overlay's hold from `API.Hotkeys`.
3. The keys are on when there is a key to register, they are not held, and the frontmost
   application (`Windows.Frontmost`) is msct itself or the process of the window
   `Windows.Find` takes for the game. `Find` lists every window, so the answer is kept while
   the same application stays in front, and asked again after `recheck` (5 s). Anything that
   cannot be found out counts as "not in front".
4. `keys.apply` unregisters everything and registers the wanted keys anew whenever "on" or the
   wanted keys changed. A key another application has is `*carbon.ErrTaken` and goes on the
   failed list.

**Registering on the main dispatch queue.** Carbon is called on the main thread only. Every
shim call goes through `on_main`: directly when the caller is on the main thread, otherwise as
a block on the main dispatch queue, which Ebitengine's event loop serves, with a wait of at
most `MSCT_HOTKEY_WAIT_MS` (2000 ms). A call not answered in time is `*valobj.ErrTimeout`; the
key may yet be registered, so everything is done again at the next look
(`TestARegistrationNotAnsweredInTime`).

**A press** comes back on the main thread: Carbon calls the shim's one event handler, which
calls the exported Go function `msctCarbonPressed` with a `cgo.Handle` that leads to the
registrar. That function must not block the main thread, so it does a non-blocking send of the
key's id into a channel of `pressQueue` (8) and drops the press when there is no room. The
adapter's goroutine receives it and calls the API, as a click would.

**Actions** (`actions.go`, `TestWhatAPressDoes`). Start or Pause as the last Snapshot says the
session stands; "Save to log"; Reset; "Log this run" and "No Reset" switched to the opposite of
the Snapshot's. The log and click-through hotkeys change a stored setting (`LogOpen`,
`ClickThrough`) with a read, a change and `API.SaveSettings`; the overlay follows the stored
value.

**`ReportHotkeys` and the hold.** After each change the goroutine hands the API a
`valobj.HotkeyStatus`: `Supported`, `Active` (something is registered) and `Failed` (the
actions whose key is taken). The adapter and the overlay never call each other: the report and
the hold both live in the API adapter (see [the engine](engine.md) and
[the overlay](overlay.md)). Where there are no hotkeys (not macOS, or no window server
session), `Start` reports them unsupported and answers `*valobj.ErrUnsupported`.

**`Stop`** cancels the goroutine, which lets every key go and reports once more, then removes
the handler. A key that cannot be let go is logged; `Stop` returns the first failure of the
last let-go and the removal and logs the ones after it. It is called on the main thread once the overlay has ended, and the goroutine's
last calls need that very thread; so while it waits, `Stop` keeps the main run loop turning.

**Files:** `doc.go`, `adapter.go`, `gate.go`, `actions.go`, `keys.go` (the virtual key codes),
the pair `hotkeys_darwin.go` and `hotkeys_other.go`, the shim.

**Errors:** `*carbon.ErrTaken`, `*carbon.ErrUnknownAction`, `*valobj.ErrTimeout`,
`*valobj.ErrPlatform`, `*valobj.ErrUnsupported`. **Tests:** what decides is plain Go behind the
small `registrar` interface, so `gate_test.go` runs the whole adapter with a fake registrar, a
fake API and a fake window list (`TestHotkeysWhileTheGameIsInFront`,
`TestNoHotkeysWhileAnotherAppIsInFront`, `TestHeldOffSwitchedOffAndRebound`,
`TestStopUnregisters`). `TestCarbonRegistersAndUnregisters` registers a real key and skips
without a window server session.

## lockfile

**No port.** `cmd/msct` uses it directly to keep msct to one copy per data directory: two
copies would each keep their own log and settings in the same database.

**How.** `Acquire` opens `msct.lock` (`FileName`, mode 0600) in the data directory and takes
`flock` on it, exclusive and without waiting. When another open file holds the lock it answers
`*lockfile.ErrRunning` with the process id read from the file; otherwise it writes its own.
`Release` empties the file, unlocks and closes it. A file that cannot be emptied is the error
only when the unlock and the close worked; otherwise it is logged, and the failure after it
is returned.

**A stale lock.** The lock is the operating system's, not the file: the system lets go of it
when the process ends, however it ends. A lock left by a copy that crashed or was killed is
simply taken by the next one (`TestTheLockOfAKilledCopyIsTakenOver`), and so is a leftover
file (`TestALeftoverFileIsTakenOver`). The file only says who holds the lock, for the second
copy's message. It is never removed: a copy that opened it just before it was removed could
then lock a file nobody else sees.

**Files:** `adapter.go`, the pair `lock_unix.go` (build tag `unix`) and `lock_other.go`.
**Errors:** `*lockfile.ErrRunning`, `*lockfile.ErrLock`. **Threading:** the main goroutine
alone, first thing and last thing.

## sqlite

**Port:** `ports.Database`, and `ports.DatabaseTx` for a rename that makes two lines one.

In brief: `modernc.org/sqlite`, a pure Go driver, so there is no cgo, no shim and no platform
pair. The file is in WAL mode with a busy timeout (`DefaultBusyTimeout`, 5 s). There is **one
write connection**, whose transactions begin with `BEGIN IMMEDIATE`, and a small pool of read
connections (`readers`, 4). More than one goroutine writes: the engine (log lines), and the
overlay's game loop and the hotkey goroutine (settings). With one connection their writes
queue behind each other in Go instead of meeting
`SQLITE_BUSY` in the file (`TestTwoGoroutinesWritingAtOnce`), and reads never wait for a
write.

The schema, the migrations, the pragmas, the `kv` keys and the backups are in
[the database reference](../reference/database.md).

**Errors:** `*sqlite.ErrDatabase`, `*sqlite.ErrNoPath`, `*sqlite.ErrNoBackups`,
`*sqlite.ErrMigration`, `*sqlite.ErrTxDone`; `*valobj.ErrNoSetting` and `*valobj.ErrNoEntry`
for what is not there. **Tests:** `adapter_test.go` and `entries_test.go`, against real files
in a temporary folder.

## replay

**Ports:** `ports.Windows`, `ports.Capture` and `ports.Clock`, all three from one folder of
PNGs: a session captured once is looked at again, as fast as the machine goes and the same way
every time. `tools/replay` and the tests use it.

**How.** The pictures are whole-window captures named `frame-20060102-150405.000.png`, as
`tools/capture` writes them, served oldest first. `Window` serves the next one at each call;
after the last it answers `*valobj.ErrNoWindow`, as if the game were gone. `Now` is the time in
the name of the picture the next capture will serve, so each look is stamped with the moment
its picture was taken (`TestAdapterServesTheFramesInStepWithItsClock`). There is one window,
and `Find` returns it to any rule but one that names another window's number. A PNG does not
say how many pixels a point of its window was, so `WithScale` tells the adapter (2 for a
capture from a Retina display), which is what lets `GameWindow` measure the title bar.

**Threading.** Not safe for several goroutines: the engine goroutine owns it. It is plain Go,
with no platform pair. **Errors:** `*replay.ErrNoFrames`, `*replay.ErrRead`.

## textfile

**Port:** `ports.TextRecognizer`, answered from a file of recorded answers instead of Vision,
so that a replayed session reads the same map names and classes every time, on any system.

**How.** The file is JSON: an `about` line and `answers`, a map from a picture's fingerprint
to its text. `Fingerprint` is a SHA-256 over the picture's size and every pixel, of which 12
bytes are kept. A picture the file does not know reads as nothing and is counted (`Missed`).
`WithRecorder` puts a real recognizer behind the file: an unknown picture is shown to it and
its answer added, and `Save` writes the file back; that is how `tools/replay -record-text`
makes one (`TestRecordThenAnswer`). Because the fingerprint covers every pixel, the answers
hold on the kind of processor they were recorded on: where floating-point rounding differs, a
picture can differ in one grey level and miss.

**Threading.** The engine goroutine owns it. **Errors:** `*textfile.ErrFile`,
`*textfile.ErrBadImage`.

## api and watcher

The two inbound adapters of the core. `adapters/api` is the `ports.API` over the mailbox, the
board and the stateless domain objects; `adapters/watcher` is the `ports.Watcher` over
`ports.Watch`, called only by the engine. Both are plain Go, and both answer
`*valobj.ErrNilDomain` when a dependency was not wired. [The engine](engine.md) describes them.

## Platform pairs and the shim

msct must build where there is no macOS and no cgo. The owner's Go env file pins `GOOS=linux`,
and cross-compiling switches cgo off; that build has to compile all the same. So every piece
of platform code is a **platform pair**: `x.go` with `//go:build darwin && cgo`, the real
thing, and `x_other.go` with `//go:build !darwin || !cgo`, the same unexported functions, each
returning `*valobj.ErrUnsupported`. `adapter.go` has no build tag: it holds the `Adapter`, its
options and everything that is plain Go, and calls the functions the pair defines. From
`adapters/quartz`, the macOS side in `windows.go`:

```go
//go:build darwin && cgo

func windowBounds(id uint32) (*entity.Window, error) {
	var w C.msct_window

	switch C.msct_window_bounds(C.uint32_t(id), &w) {
	case 1:
	case 0:
		return nil, &valobj.ErrNoWindow{}
	default:
		return nil, &valobj.ErrPlatform{Op: "window bounds"}
	}
	// ... the C struct becomes an entity.Window ...
}
```

and the other side in `windows_other.go`:

```go
//go:build !darwin || !cgo

func windowBounds(uint32) (*entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window bounds"}
}
```

| Adapter | macOS side | Other side |
|---|---|---|
| `quartz` | `windows.go` | `windows_other.go` |
| `screencapturekit` | `capture.go` | `capture_other.go` |
| `vision` | `read.go` | `read_other.go` |
| `appkit` | `window.go`, `desktop.go` | `window_other.go`, `desktop_other.go` |
| `carbon` | `hotkeys_darwin.go` | `hotkeys_other.go` |
| `lockfile` | `lock_unix.go` (`unix`) | `lock_other.go` (`!unix`) |

**The shim.** Each macOS adapter owns its own `shim_darwin.h` and `shim_darwin.m`; none is
shared. The header is the C face: plain C types, a status enum, a struct for the answer, and a
comment per function that says who frees what. The `.m` file is the Objective-C that calls the
framework. The Go file of the pair names the frameworks (`#cgo LDFLAGS: -framework ...`) and
switches ARC on (`#cgo CFLAGS: -fobjc-arc`). A shim returns a status and data, never an error
object: the Go side turns the status into a typed error, which keeps the Objective-C small
and puts the decisions where the tests can reach them.

**Why `GOOS=linux go vet ./...` must pass.** It is the only check that compiles the other side
of every pair. A function added to `x.go` and forgotten in `x_other.go` builds on the Mac, and
only this check catches it. The stub sides have tests of their own under the same build tag
(`TestEveryCallIsUnsupportedHere` in `quartz` and `appkit`, `TestWindowIsUnsupportedHere`,
`TestReadLinesIsUnsupportedHere`), which the vet compiles too.

## What was measured on the owner's Mac

These figures were measured once, with `tools/doctor`, on the owner's Mac: macOS 26.7, a 2x
Retina display, Nexon's own client in a 1366x768 window. That was when the four macOS adapters
were first built (Phase 1 of [the build plan](../plan.md), which records the same figures);
the second idle figure was added when the overlay learnt to idle. The repository's history
does not carry the dates. They cannot be measured again without that machine and the game, so
they are carried here as recorded.

| | |
|---|---|
| Game window | owner `MapleStory Classic World`, title `MapleStory`, **layer 26** (above the menu bar's 24), 1366x796 points |
| Title bar | 28 points; the client area is the rest, 1366x768 points |
| What the game draws at | **backing pixels**: the client area is 2732x1536 game pixels, with one-pixel glyph strokes. A capture at one pixel per point is a blurred half-size copy |
| Capture | ScreenCaptureKit at `SCCaptureResolutionBest`, 2732x1592 pixels for 1366x796 points (exactly 2.0 x 2.0, nothing resampled), sRGB, BGRA, the system's own bytes; no cursor, no shadow margin, nothing that sits above the game |
| Capture time | median 17 ms, worst 21 ms of 20 (first one about 65 ms, which includes finding the window) |
| Plain CLI | `doctor` and `capture` need no `NSApplication` and no run loop |
| Idle overlay | about 3.6% of one core (0.54 s of CPU in 15 s); Ebitengine runs its loop at 60 Hz even when nothing is drawn. Since Phase 9 an idle overlay runs only when woken, a few times a second: 0.5 to 1.2% |
| Overlay window | layer 27 when the game is on 26, on every Space, regular or accessory |
| Vision | the class name of every `status_gh*` fixture at 36, 48 and 60 px; a live map name from a 15 px line at all three sizes |
| While another app is in front | the client's window is listed as not on screen, and is still captured, animating |

The window's corners are rounded: a few pixels at each corner of a capture are transparent
(black in a PNG), and the leftmost pixel column is the window's border.

Several defaults rest on these figures: `ResolutionBest` is the capture's default, `Raise`
puts the overlay one layer above the game's, and `List` includes windows that are not on
screen, to which `pick` falls back.

## A Windows backend

The core, the engine, the overlay and the API adapter are plain Go. A port of msct to Windows
needs these adapters, and nothing else:

| Port | What it does | macOS adapter |
|---|---|---|
| `ports.Windows` | list the windows, find the game's, one window's live bounds, say which application is in front, check the capture permission | `adapters/quartz` |
| `ports.Capture` | a picture of one window alone, at the game's own pixels | `adapters/screencapturekit` |
| `ports.TextRecognizer` | read the map name and the class from small pictures | `adapters/vision` |
| `ports.OverlayWindow` | keep msct's window above the game's, place it in global points, the activation policy | `adapters/appkit` |
| `ports.Clipboard` | copy a log line | `adapters/appkit` |
| `ports.Opener` | show the data folder | `adapters/appkit` |
| a hotkey adapter | drive `ports.API` from global hotkeys while the game or msct is in front | `adapters/carbon` |

`ports.Database` (`adapters/sqlite`, pure Go) and the single-instance lock
(`adapters/lockfile`, `flock` on Unix) are not platform code in that sense: SQLite runs as is,
and the lock needs a Windows twin of `lock_unix.go` (`LockFileEx`), not a new port. Ebitengine
draws the overlay on Windows already; the shell's `SetWindowMousePassthrough` and
`FPSModeVsyncOffMinimum` work there too. `adapters/replay` and `adapters/textfile` are plain
Go as well. What is not there yet is the wiring: `cmd/msct/main.go` names the macOS adapters
directly, and the pairs' stub side covers everything that is not `darwin && cgo`.

## See also

- [The engine](engine.md): start-up order, the mailbox, the API adapter, shutdown.
- [One look](one-look.md): which window is the game, and what the domain does with a frame.
- [The overlay](overlay.md): the caller of `ports.OverlayWindow`, and its side of the hotkeys.
- [Ports](../reference/ports.md), [errors](../reference/errors.md),
  [the database](../reference/database.md).
- [Add a port and an adapter](../howto/add-a-port-and-adapter.md).
- [Dev tools](../guides/dev-tools.md): `tools/doctor`, `tools/capture` and `tools/replay`,
  which use these adapters directly.
- [The architecture overview](../architecture.md): the dependency rule and the threading
  model.
