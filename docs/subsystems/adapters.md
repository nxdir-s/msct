# Adapters

Every package under `internal/adapters`, one section each: the port it implements, the system
call or library behind it, its files, which goroutine may call it, its errors and how it is
tested. After them: the platform pair pattern and the shim, what was measured on the owner's
Mac, and msct on Windows: which adapter serves which port there, how the exe is built, and
what has not been verified on a Windows machine yet.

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
    WINHOTKEY["adapters/winhotkey"] --> PAPI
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
    WINHOTKEY --> PWIN
    DOM --> PWIN
    DOM --> PCAP["ports.Capture"]
    DOM --> PTXT["ports.TextRecognizer"]
    DOM --> PDB["ports.Database"]
    DOM --> PDESK["ports.Clipboard and ports.Opener"]
    PWIN -.-> QUARTZ["adapters/quartz"]
    PWIN -.-> WIN32["adapters/win32"]
    PWIN -.-> REPLAY["adapters/replay"]
    PCAP -.-> SCK["adapters/screencapturekit"]
    PCAP -.-> GDI["adapters/gdi"]
    GDI --> PWIN
    PCAP -.-> REPLAY
    PCLK -.-> REPLAY
    PCLK -.-> SYSCLK["engine.SystemClock"]
    PTXT -.-> VISION["adapters/vision"]
    PTXT -.-> WINOCR["adapters/winocr"]
    PTXT -.-> TEXTFILE["adapters/textfile"]
    PDB -.-> SQLITE["adapters/sqlite"]
    PDESK -.-> APPKIT["adapters/appkit"]
    POW -.-> APPKIT
    PDESK -.-> WIN32
    POW -.-> WIN32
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

**`Find` and `internal/windowmatch`.** `Find` lists the windows and applies a
`valobj.WindowMatch` through `internal/windowmatch`, plain Go that every system's window list
shares (it moved out of quartz in Phase 17). `judge` gives one window a verdict with a reason: a rule with an `ID` takes that window and
no other; otherwise a window below layer 0, msct's own, or one whose owner is on the deny-list
is turned down; an owner that contains one of the rule's names is taken when its layer and
size allow; a title that does is taken only when the rule allows titles. `windowmatch.Pick` then takes, of
the accepted windows, the largest on screen, or the largest of all when none is on screen; of
two equally large the earlier, which is the one in front. What the default rule is, and why a
title alone never picks the game, is in [one look](one-look.md).

**Files:** `adapter.go`, the pair `windows.go` and `windows_other.go`, the shim.
`Candidates` (for `tools/doctor`) is `windowmatch.Explain` over the same list.
**Threading.** No state but its own process id. It is called from the engine goroutine
(`GameWindow`), the hotkey goroutine (`Frontmost`, `Find`) and the overlay's goroutines
(`Bounds`, through `Desktop.Dock`). One caveat: `NSWorkspace` follows a change of the frontmost
application only in a process that runs the main run loop, as the overlay does.

**Errors:** `*valobj.ErrNoWindow` (no match, a window that is gone, no frontmost application),
`*valobj.ErrPlatform` when the window server gives no answer. **Tests:** `match_test.go` holds
the rule with tables of windows and no system call (`TestJudge`, `TestJudgeByTitle`,
`TestJudgeByID`, `TestPick`, `TestExplain`). `windows_test.go` asks the real window server
(`TestWindowServerSmoke`, `TestBoundsSmoke`) and skips without a GUI session.

## win32

**Ports:** on Windows, `ports.Windows` (`List`, `Find`, `Bounds`, `Frontmost`,
`ScreenAccess`), `ports.OverlayWindow` (`Raise`, `SetActivation`, `Place`, `TopLeft`),
`ports.Clipboard` (`SetText`) and `ports.Opener` (`Open`). Three more methods serve
`tools/doctor` and are not part of a port: `Candidates`, `DisplayScale` and `Describe`; and
`Alert`, as appkit's, serves the composition root. `cmd/msct` (`platform_windows.go`),
`tools/doctor` and `tools/capture` take it on Windows since Phase 23.

**How.** A window's ID is its `HWND` as a `uint32` (handles fit in 32 bits; one that comes
back is sign-extended, as Windows does). `List` is `EnumWindows`, front to back, keeping
only `WS_VISIBLE` windows and leaving out the shell's desktop window (`GetShellWindow`,
Program Manager). `OnScreen` is false for a minimised (iconic) window and for one DWM
cloaks (on another virtual desktop, or a suspended app's); when DWM cannot say, the window
counts as not cloaked. A window that goes away while it is listed is left out, and so is one
the system will not describe (logged at debug level).

- **Frame = client area**, from `GetClientRect` and `ClientToScreen`: the Windows frame has
  no title bar above the game, which is why `internal/platformrules` sets
  `Window.MaxTitleBar = 0`. A minimised window has no client area; it reports the rectangle
  it comes back to (`GetWindowPlacement`'s `rcNormalPosition`), frame included, moved from
  workspace to screen coordinates by its display's work area (not for a tool window), or
  that work area when it comes back maximised. Only its size and `OnScreen` matter then.
- **Points** are Ebitengine's: each display's top-left corner in pixels plus the offset from
  it divided by the display's scale (its effective DPI over 96, `GetDpiForMonitor`). A
  window's frame is converted by the display it is mostly on. `toPoints` and `toPixels`
  (`points.go`) are pure; a point on no display uses the nearest one. Two displays of
  different scales leave a gap between them in points, which is harmless, as points go
  back to pixels only on the display they came from.
- **Layer** is 0, or `valobj.LayerTopmost` (19) for a `WS_EX_TOPMOST` window, which is
  below `DefaultWindowMatch`'s `OwnerMaxLayer`, so an "always on top" game is still taken.
- **Owner** is the program's `FileDescription`, else its file name without `.exe`, else
  (when the process cannot be opened, as an elevated one) the window's class. The program
  is `QueryFullProcessImageNameW`'s path; its version resource (`GetFileVersionInfoW`) is
  read in plain Go (`version.go`), preferring the language its `Translation` lists first,
  and is read once per path for the adapter's life. **Title** is `InternalGetWindowText`.
- **`Frontmost`** is `GetForegroundWindow`, with its owner and title; no window in front
  (the focus is moving) is `*valobj.ErrNoWindow`. **`ScreenAccess`** is always true:
  Windows asks no permission.
- **`NewAdapter`** makes the process per-monitor DPI aware (v2,
  `SetProcessDpiAwarenessContext`), so that every answer is in real pixels.
  `ERROR_ACCESS_DENIED`, which means the manifest or GLFW set an awareness already, counts as
  success; any other refusal is logged at debug level.
- **Doctor extras:** `Candidates` is `windowmatch.Explain` over the same list,
  `DisplayScale` the scale of the display a window (in points) is mostly on, and `Describe`
  a `Details`: class, program path and description, the whole window, client area and
  restored rectangle in pixels, the visible, iconic, cloaked and topmost flags, the display
  and its scale, and the DPI awareness of the process and of the window.

**The overlay window, the clipboard, Explorer and the alert** (Phase 19).

- **The overlay window** is Ebitengine's: this process's top-level window of class `GLFW30`
  (GLFW's) that is not titled `GLFW message window` (GLFW's hidden helper window of the same
  class). It is looked for with `EnumWindows` among every top-level window, hidden ones
  included, because the shell places the window before it first shows it; the handle is
  remembered while `IsWindow` holds. Before it exists every window call is
  `*win32.ErrNoOverlayWindow`. `WithOverlayClass` names another class, for the tests.
- **`Raise`** is `SetWindowPos(HWND_TOPMOST)` with `SWP_NOMOVE|SWP_NOSIZE|SWP_NOACTIVATE`.
  Windows has no window levels, so the layer is not used: an "always on top" game shares the
  topmost band, and the overlay, raised last, is above it.
- **`Place`** turns the point into pixels (`toPixels`), moves the window with
  `SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE`, reads its place back (`GetWindowRect`) and puts
  it down once more when it landed elsewhere (a move onto a display of another scale makes
  GLFW resize it). A second miss is logged at debug level and left. **`TopLeft`** is
  `GetWindowRect` turned into points.
- **`SetActivation(accessory)`** sets `WS_EX_TOOLWINDOW` and clears `WS_EX_APPWINDOW` (which
  GLFW sets, and which would keep the taskbar button), or the reverse, and keeps every other
  bit: Ebitengine's click passthrough is `WS_EX_TRANSPARENT|WS_EX_LAYERED` on the same window.
  Ebitengine's `RunGameOptions.SkipTaskbar` takes the button away only until the window is
  shown again; the style keeps it away across a hide and a show.
- **`SetText`** puts `CF_UNICODETEXT` on the clipboard: the text in UTF-16 with its ending
  zero is copied (`RtlMoveMemory`) into a `GMEM_MOVEABLE` block, and the clipboard is opened
  for the overlay window (for no window before it exists), tried up to ten times 10 ms apart
  while another program holds it. A block the clipboard did not take is freed. Text with a
  zero byte is `*win32.ErrBadText`.
- **`Open`** checks that the path is a folder (`*win32.ErrNoFolder`), then asks
  `ShellExecuteW` to `explore` it, with COM started on the calling thread for the call.
- **`Alert`** is `MessageBoxTimeoutW` (warning icon, topmost, in front), which closes by
  itself after the wait; on a system whose user32 lacks it, `MessageBoxW`.

**Files:** `adapter.go` (the `Adapter`, its methods and the decisions that use more than
one answer), `desktop.go` (the unexported `desktop` interface, the facts it answers, and the
frame, layer, owner and minimised-window rules), `points.go`, `version.go`, `overlay.go`
(the overlay window), `clipboard.go`, `open.go` (`Open` and `Alert`), `layout.go` (`RECT`,
`POINT`, `WINDOWPLACEMENT`, `MONITORINFO` and the constants, untagged because
`golang.org/x/sys/windows` builds on Windows only), `errors.go` (`callErr`, the one helper
that turns a call's `(r1, errno)` into a typed error, and the adapter's own errors), and the
pairs `desktop_windows.go` with `desktop_other.go` and `overlay_windows.go` with
`overlay_other.go` (system calls only). `desktop_windows.go` calls what
`golang.org/x/sys/windows` has and goes through `LazyProc` fields for the rest; a procedure
older systems lack is looked up before it is called. The `EnumWindows` and
`EnumDisplayMonitors` callbacks are made once, when the desktop is built, and get their list
through their last argument, a typed pointer, so no `uintptr` is turned into a pointer.

**Threading.** No state but its own process id, the descriptions and the overlay window's
handle, which a mutex guards and which is never held across a system call. It may be called
from several goroutines at once, as quartz is. The overlay window calls make no assumption
about the goroutine; the shell makes them on the main thread through
`ebiten.RunOnMainThread`, which is the thread that owns the window.

**Errors:** `*valobj.ErrNoWindow` (no match, a window that is gone, including
`ERROR_INVALID_WINDOW_HANDLE` from any call, nothing in front), `*valobj.ErrPlatform` with
the Windows error code (the list or the display list fails, no display at all, a window on
no display in `DisplayScale`, a window call, the clipboard, Explorer or a message box that
fails), `*win32.ErrNoOverlayWindow`, `*win32.ErrNoFolder`, `*win32.ErrBadText`, and
`*valobj.ErrUnsupported` everywhere but Windows.
**Tests:** on every system, over a `fakeDesktop` (`adapter_test.go`: the order, the hidden
and shell windows, the owner chain and its cache, the client area in points, minimised,
tool and maximised windows, cloaking, the layer, `Find` through `windowmatch`, a window
that is gone, the DPI awareness, `DisplayScale`, `Describe`; `overlay_test.go`: the overlay
window among hidden windows, the message window and other processes' GLFW windows, the
remembered handle, no window yet, `Raise`'s and `Place`'s flags, the read-back retry, the
extended style bits, the clipboard's retries, owner, block and close, a folder or not, and
the timed alert), the points (`points_test.go`:
scales 1, 1.5 and 2, two displays of different scales, a negative origin, the round trip, a
point on no display), the version resource, the layouts' sizes and `callErr`; the stub's
`TestEveryCallIsUnsupportedHere` off Windows; and on Windows only,
`smoke_windows_test.go` and `overlay_windows_test.go`, which open real windows with
`internal/wintest` (the overlay calls run on a test window named by its class) and skip
where none can be opened. The tests that touch the clipboard, open an Explorer window or
show a message box run only with `MSCT_TEST_CLIPBOARD=1`, `MSCT_TEST_OPEN=1` or
`MSCT_TEST_ALERT=1`.

**`internal/wintest`** (not an adapter; only tests import it) opens a real top-level window
of a given size, position and solid colour, optionally `WS_EX_TOPMOST`, on a locked thread
of its own that pumps its messages, and closes it. It is a `WS_POPUP` window, so its client
area is the whole window, and its window procedure is `DefWindowProcW` itself, so it makes
no Go callback. `Minimize` and `Restore` wait until the window is iconic or not. Its
`doc.go` and its layouts (`WNDCLASSEXW`, `MSG`) are untagged; the window is in
`window_windows.go`.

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

## gdi

**Port:** on Windows, `ports.Capture`. `Window(ctx, id)` returns the window's **client area**
as a `valobj.Frame`, which is what `ports.Windows` (`adapters/win32`) reports as a window's
frame on Windows, so `GameWindow` has no title bar to cut (`Window.MaxTitleBar` is 0 there,
through `internal/platformrules`). `Shot` is `Window` with what the system said kept, for
`tools/doctor`; `Close` frees nothing, because no system object outlives a shot. `cmd/msct`,
`tools/doctor` (client area and whole window) and `tools/capture` take it on Windows since
Phase 23.

**How.**

- **`NewAdapter(logger, windows ports.Windows, ...)`.** Each shot asks `windows.Bounds` first,
  so a window that is gone is `*valobj.ErrNoWindow` straight from it, and a window with no
  width or height in points is `*valobj.ErrPlatform` with nothing asked of the system.
- **The picture.** `PrintWindow(hwnd, dc, PW_CLIENTONLY|PW_RENDERFULLCONTENT)` into a top-down
  (negative height) 32-bit `BI_RGB` DIB section selected into a `CreateCompatibleDC(0)`. After
  `GdiFlush` the section's bytes are copied with `RtlMoveMemory` into Go memory, so the
  section's address stays a `uintptr` and is never made a Go pointer; then the bitmap is
  selected out, and the bitmap and the DC are deleted. The rows are B, G, R, A, `width*4`
  bytes each with no padding, as screencapturekit's are, and every alpha is set to 255:
  `PrintWindow` leaves it 0, which `GameWindow` would take for an empty picture. A
  `PrintWindow` that answers `FALSE` is `*valobj.ErrPlatform`; a black picture is never taken
  for a failure.
- **Not pictured.** A minimised window (`IsIconic`), or a client area of 0×0, is
  `*valobj.ErrPlatform` ("the window is minimised", "the window's client area is empty")
  without a `PrintWindow`. `GameWindow.explain` then lists the windows again; win32 lists a
  minimised window off screen, so the player is told the game is minimised.
- **`Frame.Scale`** is the client area's width in pixels at capture time over the window's
  width in points from `Bounds`: 1.5 for a DPI-aware window on a display at 150%, and 1 for a
  DPI-virtualised (unaware) one, which is pictured at its own size.
- **DPI.** The shot's goroutine locks its OS thread. Where user32 has
  `GetWindowDpiAwarenessContext` and `SetThreadDpiAwarenessContext` (Windows 10 1607 and
  later), it takes on the window's own awareness around `GetClientRect` and `PrintWindow`, and
  puts the old one back after; a context that cannot be put back keeps the thread locked, so
  it ends with the goroutine. Without the calls, or when the system refuses (logged at debug
  level), the picture is taken in the process's own awareness. `Shot` also reports the
  window's DPI (`GetDpiForWindow`) and its display's (`GetDpiForMonitor`), read in the
  process's own awareness, each 0 where it is not known.
- **The timeout bridge.** The system calls run on a goroutine of their own; the call waits
  `DefaultTimeout` (3 s, `WithTimeout`), or until the context's deadline when that comes
  sooner, and then answers `*valobj.ErrTimeout` (a cancelled context answers its own error).
  A shot that answers late frees its own DC and bitmap and puts its answer in a channel that
  has room for it. Only one shot runs at a time: a slot is held until the system answers, so
  a window that never answers ties up one thread, and the looks after it time out waiting for
  the slot instead of starting threads of their own.
- **`WithClientOnly(false)`** takes the whole window instead, frame and title bar included
  (`PW_RENDERFULLCONTENT` alone, at `GetWindowRect`'s size), for the doctor to compare; the
  scale is still the client area's. The default is the client area.

**Files:** `adapter.go` (the `Adapter`, `Shot`, the timeout bridge and every decision: the
order of the calls, the thread, what is not pictured), `shooter.go` (the unexported `shooter`
interface and the sizes it answers), `frame.go` (`frameOf`, the alpha and the packing, and
`scaleOf`), `layout.go` (`RECT`, `BITMAPINFOHEADER`, `BITMAPINFO`, the flags, untagged),
`errors.go` (`callErr`, the one helper that turns a call's `(r1, errno)` into a typed error),
and the pair `shooter_windows.go` (`windows`: system calls only, through `LazyProc` fields
built in the constructor; a procedure older systems lack is looked up before it is called)
with `shooter_other.go` (`!windows`). It does not import `adapters/win32`: the window ID is
the handle's low 32 bits, sign-extended, as win32 hands it out.

**Threading.** The engine goroutine calls it, once per look. It keeps no state but the slot,
so it may be called from several goroutines; the shots themselves are taken one at a time.

**Errors:** `*valobj.ErrNoWindow` (from `Bounds`, or `ERROR_INVALID_WINDOW_HANDLE` from any
call), `*valobj.ErrTimeout`, `*valobj.ErrPlatform` with the Windows error code (a minimised
window, an empty client area, `PrintWindow` or another call that fails), and
`*valobj.ErrUnsupported` everywhere but Windows. **Tests:** on every system, over a
`fakeShooter` and a `fakeWindows` (`adapter_test.go`: the options, a cancelled context,
`ErrNoWindow` passed through from `Bounds` and from the system, a minimised window and empty
client areas with no `PrintWindow`, the frame and the flags, the scale of plain and
DPI-virtualised windows, the order of the calls around the DPI awareness and its failures,
the whole window, the DPIs in `Shot`, a failed and a black picture, the timeout with a fake
that blocks (released, and waited for, at the end), the context's deadline and its cancel),
`frame_test.go` (the alpha, the stride, a wrong size), `layout_test.go` (the structure sizes,
the top-down DIB) and `errors_test.go` (`callErr`); the stub's `TestWindowIsUnsupportedHere`
off Windows; and on Windows only, `smoke_windows_test.go`: `TestPicturesAWindowOfItsOwn`
(a 400×300 `internal/wintest` window of one colour: its size, its colour in the middle, an
alpha of 255, as the client area and as the whole window), `TestWindowThatIsGone` and
`TestAMinimisedTestWindowIsNotPictured`, each with a `fakeWindows` that answers the test
window's size, and skipped where no window can be opened.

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

## winocr

**Port:** on Windows, `ports.TextRecognizer`, as [vision](#vision) on macOS, and answering the
same way: `ReadLines(ctx, images)` returns one string per grey picture, in order, empty where
nothing was read; a picture whose size and pixels disagree is `*winocr.ErrBadImage`, and the
system is not asked. `Close` lets go of what the adapter keeps. `cmd/msct` and
`tools/doctor -ocr` take it on Windows since Phase 23; msct closes it after the capture.

**How.** `Windows.Media.Ocr`, the system's own recognizer, reached by hand over the Windows
Runtime: no go-ole, no cgo, about as much combase plumbing as the plan said.

- **The apartment.** The first `ReadLines` calls `CoIncrementMTAUsage`, which keeps the
  process's multithreaded apartment alive; every thread that has no apartment of its own is
  then in it, so no thread is initialised for COM (`RoInitialize` is not used). `Close` calls
  `CoDecrementMTAUsage`.
- **The recognizer.** `OcrEngine`'s statics (`RoGetActivationFactory` for
  `IOcrEngineStatics`): `TryCreateFromLanguage` with a `Windows.Globalization.Language` made by
  `ILanguageFactory.CreateLanguage("en-US")` (`WithLanguage`; an empty tag skips it), else
  `TryCreateFromUserProfileLanguages`. When both answer no engine, Windows has no OCR language
  the adapter can use, and the answer is `*winocr.ErrNoLanguage`. `TextReader` rests after it
  as after any failure: the map name and the class are not read, every other reader keeps
  working, and the next try, a minute later, makes the recognizer again, so installing the
  language needs no restart. The recognizer comes with a language's optional "Optical
  character recognition" feature (Settings, Time & language, Language & region); English
  (United States) normally has it. The recognizer and the factories of `Buffer` and
  `SoftwareBitmap` are made once and kept until `Close`; when one cannot be made, what was
  made is let go and the next call starts again.
- **The picture.** Each grey picture becomes `Bgra8` pixels (the grey in B, G and R, every
  alpha 255) with a margin of `DefaultPadding` (8, `WithPadding`) pixels round it, of the
  picture's own edge colour: the median grey of its outermost pixels. The domain's pictures
  already have a white border, so for them the margin is white and only makes the picture
  larger; a raw crop with a dark ground (`tools/doctor -ocr`, the smoke test) gets no bright
  frame the recognizer could take for a stroke. The pixels go into a
  `Windows.Storage.Streams.Buffer` (`IBufferFactory.Create`, the bytes written through
  `IBufferByteAccess::Buffer` with `RtlMoveMemory`, then `put_Length`), and the bitmap is
  `SoftwareBitmap.CreateCopyFromBuffer(buffer, Bgra8, width, height)`, which makes it
  premultiplied; with every alpha 255 that is the same pixels, so the overload that takes an
  alpha mode is not needed.
- **The wait.** `IOcrEngine.RecognizeAsync` answers an `IAsyncOperation<OcrResult>`; its
  `IAsyncInfo.get_Status` is polled every millisecond for up to `DefaultTimeout` (15 s,
  `WithTimeout`, the same as vision's), or until the context's deadline when that comes
  sooner. Then `Completed` is `GetResults`, `Error` is `*valobj.ErrPlatform` with the
  operation's `get_ErrorCode`, `Canceled` is `*valobj.ErrPlatform`, and a recognition still
  running is cancelled (`IAsyncInfo.Cancel`) and answers `*valobj.ErrTimeout` (a cancelled
  context answers its own error). The synchronous calls before it (making the recognizer and
  the bitmap) are not bounded: they are expected to be quick, and the first `RecognizeAsync`
  is the one that loads the model.
- **The text.** `IOcrResult.get_Lines`, then each `IOcrLine.get_Words`, each an
  `IVectorView` (`get_Size`, `GetAt`); each `IOcrWord`'s `get_BoundingRect` and `get_Text`
  (an HSTRING, copied out with `WindowsGetStringRawBuffer` and `RtlMoveMemory`, then deleted).
  Every word of every line is sorted by its left edge and the words are joined with spaces,
  as vision joins the pieces Vision finds: a picture is one line, so a line the recognizer
  splits in two is put back together left to right.
- **The plumbing.** A method is called through the object's vtable: the vtable's address and
  the method's are read with `RtlMoveMemory` into a local `uintptr` (never a Go pointer), and
  the call is `syscall.SyscallN(method, object, args..., out)`, with each Go pointer made in
  the call expression itself. An HRESULT is the low 32 bits of the answer. Every object the
  adapter is given is released (`IUnknown::Release`) on every path, failures and timeouts
  included, and every HSTRING is deleted. The answers of `RecognizeAsync`, `get_Lines` and
  `get_Words` are asked for (`QueryInterface`) as the parameterized interface they should be,
  so a slot that answers something else fails with `E_NOINTERFACE` instead of a call into the
  wrong method. A count past 1024 lines or words is not believed. All the calls of one
  `ReadLines` run on the calling goroutine with its OS thread locked; one call runs at a time.
- **`com.go`** holds every runtime class name, IID and vtable slot, each citing the Windows
  SDK header it comes from (10.0.22621.0: `windows.media.ocr.h`, `windows.globalization.h`,
  `windows.storage.streams.h`, `windows.graphics.imaging.h`, `windows.foundation.h`,
  `windows.foundation.collections.h`, `asyncinfo.h`, `robuffer.h`). A slot counts IUnknown's
  three methods and IInspectable's three before an interface's own, in declaration order
  (`IBufferByteAccess` derives from IUnknown alone, so its one method is slot 3).

**Not yet verified on Windows.** None of it has run: the IIDs and slots were written from the
published headers without the SDK at hand, and are checked only on a Windows system, by the
workflow or by the owner. On the Mac, the parameterized IIDs are computed from their WinRT
signatures and match the ones the headers list, which also checks the IIDs of `IOcrResult`,
`IOcrLine` and `IOcrWord`; `IAsyncInfo`, `IBufferByteAccess`, `IUnknown`, `IInspectable`,
`IAsyncOperation<T>` and `IVectorView<T>` are fixed by the standard. Marked `UNVERIFIED` in
`com.go`, to check against the headers: the IIDs of `IOcrEngineStatics`, `ILanguageFactory`,
`IBufferFactory` and `ISoftwareBitmapStatics`, and the method order (so the slots) of
`IOcrEngineStatics`, `ISoftwareBitmapStatics`, `IOcrEngine`, `IOcrResult`, `IOcrLine` and
`IOcrWord`. On Windows, `TestTheFactoriesAreThere` checks the four IIDs and
`TestTheSlotsAnswerWhatTheyShould` the slot of `CreateCopyFromBuffer`, both without any OCR
language; the slots of `IOcrEngineStatics` and of the recognizer and its results are checked
only by the tests that read, which need one. Also unverified: that the CI runner, or the player's
Windows, has the en-US OCR language (the reading tests skip without it), and how well
Windows.Media.Ocr reads the domain's 36 to 60 pixel lines, which vision reads at every height
on the owner's Mac.

**Files:** `doc.go`, `adapter.go` (the `Adapter`, its options, `ReadLines` and `Close`),
`read.go` (every decision: the session, the order of the calls, what is released when, the
polling, the text), `picture.go` (`bgraOf`, the margin, `valid`), `words.go` (`lineOf`),
`com.go` (the classes, IIDs, slots and enumerations, untagged), `layout.go` (`GUID` and
`Windows.Foundation.Rect`, untagged), `errors.go` (`ErrBadImage`, `ErrNoLanguage`, and
`callErr`, the one helper that turns an HRESULT into a typed error), `system.go` (the small
`system` interface), and the pair `system_windows.go` (`windows`: combase and kernel32 through
`LazyProc` fields built in the constructor, and the vtable calls; system calls only) with
`system_other.go` (`!windows`).

**Threading.** The engine goroutine calls it through `TextReader`. A mutex holds one
`ReadLines` or `Close` at a time; the objects kept between calls are agile and live in the
multithreaded apartment, so the next call may run on another thread.

**Errors:** `*winocr.ErrBadImage`, `*winocr.ErrNoLanguage`, `*valobj.ErrTimeout`,
`*valobj.ErrPlatform` with the HRESULT in `Code` and in hexadecimal in `Detail` (a call that
fails, a recognition that fails or that the system cancels, a call that answers no object, a
count past belief), and `*valobj.ErrUnsupported` everywhere but Windows. **Tests:** on every
system, over a `fakeSystem` that keeps a reference count per object and a list of live
HSTRINGs (`read_test.go`: the order and the blanks, the words of several lines sorted, the
bitmap's exact bytes and format, the session made once and closed, the language then the
profile, `ErrNoLanguage` and the try after it, every step failing in turn and every object
call answering none, each with nothing left once closed, the polling, the timeout and the
cancel, the context's deadline and its cancel, a recognition that fails with or without a
code, one the system cancelled, an unknown status, a count past belief, an answer of the wrong
interface), `adapter_test.go` (the options, no pictures, malformed pictures, a cancelled
context, none of which calls the system), `picture_test.go` (the padded bytes, the edge
colour, a short last row), `words_test.go`, `errors_test.go` (`callErr`, the low 32 bits, the
named HRESULTs), `com_test.go` (every IID parses and none is used twice; the parameterized IIDs
computed from their signatures, the algorithm checked on IIDs of the standard types; the slots'
shape) and `layout_test.go` (the sizes of `GUID` and `Rect`); off Windows,
`TestReadLinesIsUnsupportedHere`; and on Windows only, `smoke_windows_test.go`:
`TestReadLinesReadsTheClassName` (vision's crops of the `status_gh*` fixtures at 36, 48 and 60
pixels), `TestReadLinesKeepsOrderAndLeavesBlanksEmpty` and `TestReadLinesAcceptsAShortLastRow`,
which skip on `*winocr.ErrNoLanguage`, and `TestStringsRoundTrip`, `TestTheFactoriesAreThere`
(each factory by its IID) and `TestTheSlotsAnswerWhatTheyShould` (the runtime class of the
language, the buffer, the bitmap and, with a language, the recognizer each slot made), which
need no OCR language.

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

Since Phase 17 what decides is not in this package but in `internal/hotkeys`, plain Go that
the Windows hotkeys ([winhotkey](#winhotkey)) share: the `Gate` (the looks below, the keys,
the report) and the actions. The `Adapter` is a thin wrapper over a `*hotkeys.Gate`: it gives the gate Carbon's
registrar as a factory the gate calls at `Start`, and `hotkeys.WithWait` with the wait `Stop`
needs on the main thread; `WithEvery`, `WithOwnPID` and `WithRule` are passed on to the gate.

**The gate** (`internal/hotkeys/gate.go` and `keys.go`). A Carbon hotkey (`RegisterEventHotKey`) is system-wide: while it is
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
   wanted keys changed. A key another application has is `*hotkeys.ErrTaken` and goes on the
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

**Actions** (`internal/hotkeys/actions.go`, `TestWhatAPressDoes`). Start or Pause as the last Snapshot says the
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

**Files:** `doc.go`, `adapter.go` (the wrapper over the gate), `keys.go` (the virtual key
codes), the pair `hotkeys_darwin.go` and `hotkeys_other.go`, the shim. The gate is
`internal/hotkeys`: `doc.go`, `gate.go`, `keys.go`, `actions.go`.

**Errors:** `*hotkeys.ErrTaken`, `*hotkeys.ErrUnknownAction`, `*valobj.ErrTimeout`,
`*valobj.ErrPlatform`, `*valobj.ErrUnsupported`. **Tests:** what decides is plain Go behind the
small `hotkeys.Registrar` interface, so `internal/hotkeys/gate_test.go` runs the whole gate
with a fake registrar, a fake API and a fake window list (`TestHotkeysWhileTheGameIsInFront`,
`TestNoHotkeysWhileAnotherAppIsInFront`, `TestHeldOffSwitchedOffAndRebound`,
`TestStopUnregisters`). In carbon, `TestTheAdapterForwardsToTheGate` checks the options reach
the gate and that `Stop` lets everything go, `TestKeyCodes` the key codes, and
`TestCarbonRegistersAndUnregisters` registers a real key and skips without a window server
session.

## winhotkey

**Inbound**, on Windows: the global hotkeys, behind the same `hotkeys.Gate` as
[carbon](#carbon). It implements no port: it drives `ports.API` from the hotkeys, and the gate
asks `ports.Windows.Frontmost` (`adapters/win32`) what is in front. `cmd/msct` takes it on
Windows since Phase 23, with `WithRule` and `WithOwnPID`.

The `Adapter` is the same thin wrapper as carbon's: `NewAdapter(logger, api, windows, ...)`
gives the gate the Windows registrar as its factory, and `WithEvery`, `WithOwnPID` and
`WithRule` are passed on to the gate. `Stop` waits for the gate's goroutine the plain way
(no `hotkeys.WithWait`): no call needs the main thread, so it may be called from any
goroutine.

**How.**

- **The keys** (`keys.go`). `RegisterHotKey` takes a virtual-key code and modifier flags.
  `0` to `9` and `A` to `Z` are their characters' codes (`0x30` to `0x39`, `0x41` to `0x5A`),
  and `F1` to `F12` are `0x70` to `0x7B`. Ctrl is `MOD_CONTROL`, Option (the stored name; the
  overlay says Alt) is `MOD_ALT`, Shift is `MOD_SHIFT`, and every key also has `MOD_NOREPEAT`,
  so a key held down is one press. A virtual-key code names the key, not its place, so on a
  layout other than the American one a letter's hotkey follows the letter.
- **One thread owns the hotkeys** (`registrar.go`). A hotkey registered with no window
  belongs to the thread that registered it: its presses come to that thread's message queue
  as `WM_HOTKEY`, and only that thread can let it go. So the registrar starts one goroutine
  that locks its OS thread for its whole life, makes the thread's queue (`PeekMessageW` with
  `PM_NOREMOVE`) and only then says it is ready, so nothing is posted to a thread without a
  queue. It then waits on `GetMessageW`.
- **Requests.** `Register` and `Unregister` put a request on a channel and wake the thread
  with `PostThreadMessageW` and a private message, `WM_APP`; the thread runs every waiting
  request in order and answers each through a channel that has room for the answer. A caller
  waits at most two seconds (`waitFor`), then gets `*valobj.ErrTimeout`; the request stays
  queued and is run at the next wake, before the request of that wake, so the gate's let-go
  after a timeout finds the key registered (the gate does everything again after a timeout,
  as with carbon). `Register` lets an id go before registering it again, because
  `RegisterHotKey` would keep the old key beside the new one. What is registered is known
  exactly: only the thread changes it. An id with nothing registered is `*valobj.ErrPlatform`
  without a system call.
- **Errors.** `ERROR_HOTKEY_ALREADY_REGISTERED` (1409: another hotkey, of any application, or
  of another registrar in this process, has the keys) is `*hotkeys.ErrTaken`, which puts the
  action on the failed list. Every other failure is `*valobj.ErrPlatform` with the Windows
  error code. The one helper is `callErr` (`errors.go`).
- **A press.** `WM_HOTKEY`'s `wParam` is the id. One that is registered is a non-blocking send
  into a channel of `pressQueue` (8), as carbon's: the thread never waits on the gate, and a
  press with no room is dropped. An id that is not registered (just let go, or the system's
  own negative ids) is dropped too.
- **`Close`** posts `WM_QUIT`; the thread lets every key go, refuses the requests still
  waiting (they are never run), and ends with its OS thread. `Close` waits at most two seconds
  and answers the first key that would not go (the ones after it are logged), or why the
  thread ended before (`GetMessageW` failing ends it, keys let go). A registrar whose thread
  does not start within two seconds is `*valobj.ErrTimeout` from `Start`; if it starts later,
  it is told to end at once.

**Not yet verified on Windows.** Nobody has run it against the game (it is wired since
Phase 23; the owner's run on Windows is still to come). A game that reads the keyboard through DirectInput or raw input
may still see a key that is registered as a hotkey; a hotkey does not fire while the game runs
elevated (as administrator) and msct does not; and plain `F12` is reserved for the debugger
(`RegisterHotKey` documents it), so a user who picks `F12` with no modifier may find it refused
(no default uses it).

**Files:** `doc.go`, `adapter.go` (the wrapper over the gate), `keys.go` (the virtual-key
codes and the modifier flags), `registrar.go` (the thread's loop and every decision, behind
the small `queue` interface), `layout.go` (`MSG`, `POINT`, the messages and constants,
untagged), `errors.go` (`callErr`), and the pair `hotkeys_windows.go` (`windows`: the
`queue` over `LazyProc` fields built in the constructor, system calls only) with
`hotkeys_other.go` (`!windows`, `*valobj.ErrUnsupported`).

**Threading.** The gate's goroutine calls `Register`, `Unregister` and `Close`; the
registrar's own thread makes every system call. The two share only channels.

**Errors:** `*hotkeys.ErrTaken`, `*hotkeys.ErrUnknownAction` (from the gate),
`*valobj.ErrTimeout`, `*valobj.ErrPlatform`, `*valobj.ErrUnsupported` off Windows.
**Tests:** on every system, `keys_test.go` (`TestKeyCodes`: every key the settings offer has a
code of its own, and the SDK's values; `TestModifiers`), `errors_test.go` (1409 to
`*hotkeys.ErrTaken` through `callErr`, and the codes), `layout_test.go` (the `MSG` layout and
the constants), `registrar_test.go` (the thread over a `fakeQueue`: the queue made before any
post, a late start, an id let go before it is registered again, a taken key, keys and ids that
cannot be registered, presses and the full press queue, a request not answered in time and
run at the next wake, requests from several goroutines, `Close`, a key that would not go, a
`Close` not answered in time, a request left at the end never run, a queue that cannot be
read) and `adapter_test.go` (`TestTheAdapterForwardsToTheGate` with a fake registrar, and
`TestTheGateOverTheRegistrar`, the gate over the real registrar and a `fakeQueue`); off
Windows, `TestStartIsUnsupportedHere`; and on Windows only, `smoke_windows_test.go`:
`TestRegistersReplacesAndUnregisters` (Ctrl+Alt+Shift+F11 registered, registered again under
the same id, let go), `TestASecondRegistrarFindsTheKeyTaken`,
`TestAPostedPressArrivesOnPresses` (a `WM_HOTKEY` posted to the thread) and
`TestCloseEndsTheThread`. They press no key, skip when the registrar's thread cannot start,
and skip when another application has the key.

## lockfile

**No port.** `cmd/msct` uses it directly to keep msct to one copy per data directory: two
copies would each keep their own log and settings in the same database.

**How.** `Acquire` opens `msct.lock` (`FileName`, mode 0600 on Unix) in the data directory and
takes the system's lock on it, exclusive and without waiting: `flock` on Unix, and on Windows
`LockFileEx` on one byte far past the content, because a Windows lock keeps other processes
from reading the bytes it covers and the second copy reads the process id at the start. When another open file holds the lock it answers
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

**Files:** `adapter.go` and three sides: `lock_unix.go` (build tag `unix`), `lock_windows.go`
(`windows`) and `lock_other.go` (`!unix && !windows`). The tests run on Unix and Windows; the
0600 check is Unix only.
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
| `lockfile` | `lock_unix.go` (`unix`) | `lock_windows.go` (`windows`), `lock_other.go` (`!unix && !windows`) |
| `win32` | none (Windows only: `desktop_windows.go`, `overlay_windows.go`, `windows`) | `desktop_other.go`, `overlay_other.go` (`!windows`) |
| `gdi` | none (Windows only: `shooter_windows.go`, `windows`) | `shooter_other.go` (`!windows`) |
| `winhotkey` | none (Windows only: `hotkeys_windows.go`, `windows`) | `hotkeys_other.go` (`!windows`) |
| `winocr` | none (Windows only: `system_windows.go`, `windows`) | `system_other.go` (`!windows`) |

**The Windows side** (from Phase 17). A Windows adapter is pure Go, with no cgo, and its pair
is `x_windows.go` with `//go:build windows` and `x_other.go` with `//go:build !windows`,
returning `*valobj.ErrUnsupported`. The decisions live in untagged Go behind a small interface
and are tested on the Mac with fakes. The plain Go that both systems share is not in an
adapter at all: `internal/hotkeys` (the hotkeys' gate and actions), `internal/windowmatch` (the
game window rule) and `internal/platformrules` (the domain's rules for the system, a pair of
its own: `adjust_windows.go` and `adjust_other.go`). `cmd/msct` builds the system's ports in
`platform_mac.go` (`!windows`) and `platform_windows.go` (`windows`, since Phase 23).

**The shim.** Each macOS adapter owns its own `shim_darwin.h` and `shim_darwin.m`; none is
shared. The header is the C face: plain C types, a status enum, a struct for the answer, and a
comment per function that says who frees what. The `.m` file is the Objective-C that calls the
framework. The Go file of the pair names the frameworks (`#cgo LDFLAGS: -framework ...`) and
switches ARC on (`#cgo CFLAGS: -fobjc-arc`). A shim returns a status and data, never an error
object: the Go side turns the status into a typed error, which keeps the Objective-C small
and puts the decisions where the tests can reach them.

**Why `GOOS=linux go vet ./...` must pass.** It is the only check that compiles the other side
of every macOS pair (`GOOS=windows go vet ./...`, also part of `task check`, compiles the
Windows side). A function added to `x.go` and forgotten in `x_other.go` builds on the Mac, and
only this check catches it. The stub sides have tests of their own under the same build tag
(`TestEveryCallIsUnsupportedHere` in `quartz`, `appkit` and `win32`, `TestWindowIsUnsupportedHere`
in `screencapturekit` and `gdi`, `TestReadLinesIsUnsupportedHere` in `vision` and `winocr`,
`TestStartIsUnsupportedHere` in `winhotkey`), which the vet compiles too.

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
screen, to which `windowmatch.Pick` falls back.

## Windows

The core, the engine, the overlay and the API adapter are plain Go, so msct on Windows is new
adapters and their wiring, and nothing else changed in the core but one rule
(`Window.MaxTitleBar` is 0, through `internal/platformrules`, because the Windows frame is the
client area). Phases 17 to 24 of [the build plan](../plan.md) built it; [history](../history.md)
says which phase built what.

| Port | What it does | macOS | Windows |
|---|---|---|---|
| `ports.Windows` | list the windows, find the game's, one window's live bounds, say which application is in front, check the capture permission | [`quartz`](#quartz) | [`win32`](#win32): client areas in Ebitengine's points; `ScreenAccess` is always true |
| `ports.Capture` | a picture of one window alone, at the game's own pixels | [`screencapturekit`](#screencapturekit) | [`gdi`](#gdi): `PrintWindow` of the client area |
| `ports.TextRecognizer` | read the map name and the class from small pictures | [`vision`](#vision) | [`winocr`](#winocr): Windows.Media.Ocr over hand-bound WinRT |
| `ports.OverlayWindow` | keep msct's window above the game's, place it in global points, the activation policy | [`appkit`](#appkit) | [`win32`](#win32): the process's `GLFW30` window, `HWND_TOPMOST`, `WS_EX_TOOLWINDOW` |
| `ports.Clipboard` | copy a log line | [`appkit`](#appkit) | [`win32`](#win32): `CF_UNICODETEXT` |
| `ports.Opener` | show the data folder | [`appkit`](#appkit) | [`win32`](#win32): Explorer |
| the hotkeys | drive `ports.API` from global hotkeys while the game or msct is in front | [`carbon`](#carbon) | [`winhotkey`](#winhotkey): `RegisterHotKey` on a thread of its own |
| the single-instance lock | one copy per data folder | [`lockfile`](#lockfile): `flock` | [`lockfile`](#lockfile): `LockFileEx` |

`ports.Database` (`adapters/sqlite`, pure Go), `adapters/replay` and `adapters/textfile` run as
they are. The wiring is one file per system, `cmd/msct/platform_mac.go` and
`platform_windows.go` ([the engine](engine.md#per-system)); `tools/doctor` and `tools/capture`
have a Windows side of their own ([dev tools](../guides/dev-tools.md#on-windows)). On Windows
the data folder is `%AppData%\msct` (`os.UserConfigDir()`).

**The exe.** `task exe` builds `build/msct.exe` on the Mac for Windows on amd64: a GUI program
(`-H=windowsgui`, no console window; [the console on Windows](engine.md#the-console-on-windows)
says how a terminal still gets its output), with the icon, a version resource and
`packaging/windows/msct.exe.manifest` linked in from a `.syso` that msct's own
[`tools/winres`](../guides/dev-tools.md#toolswinres) writes, and checks in the exe afterwards.
The manifest asks for per-monitor DPI awareness v2 (with `true/pm` before Windows 10 1607),
names Windows 10 and 11, runs as the user who starts it (`asInvoker`) and uses Common Controls
6. The same build runs in `.github/workflows/windows.yml`, which is started by hand.

### Unverified on Windows

Nobody has run msct on Windows yet: everything Windows-specific was cross-compiled and vetted
from the Mac, and the Windows-only tests run only in the workflow, which is started by hand.
Each line below is an assumption until the workflow or the owner's run on Windows (with
`tools/doctor` first) says otherwise. They sit beside [what was measured on the owner's
Mac](#what-was-measured-on-the-owners-mac), which has no Windows counterpart yet.

| What | What the code assumes | What checks it |
|---|---|---|
| `PrintWindow` on the game | `PW_CLIENTONLY\|PW_RENDERFULLCONTENT` gives a live picture of the game's client area, also while another window is in front. A DirectX game may give a black or a stale picture instead; then Phase 25 ([the build plan](../plan.md)) brings Windows.Graphics.Capture | `tools/doctor` on Windows with the game open: its two PNGs |
| The game's window and owner | the owner is the game's `FileDescription` (else its file name, else, when the process cannot be opened, the window's class), and the client area is one of the `Window.Resolutions` | `tools/doctor`'s window list and candidates |
| Hotkeys against the game | `RegisterHotKey` presses arrive while the game is in front. A game reading the keyboard through DirectInput or raw input (`RIDEV_NOHOTKEYS`) may keep them from msct. A game run as administrator is untried too: whether the hotkeys arrive while it is in front, and whether a msct that is not elevated can open its process (the owner) and picture its window | the owner, pressing a hotkey with the game in front |
| No taskbar button | `RunGameOptions.SkipTaskbar` at start and `WS_EX_TOOLWINDOW` (with `WS_EX_APPWINDOW` cleared) keep the button away across a hide and a show | the owner, with `-accessory`, docking and undocking |
| OpenGL 3.2 | a transparent Ebitengine window opens on OpenGL 3.2. The CI runner has no GPU driver (the overlay's smoke test skips there), and Windows on arm64 has OpenGL only through a compatibility layer | the owner's machine; arm64 is vetted, never built into an exe |
| The text | an en-US OCR language is installed (on the runner and on the player's Windows; the reading tests skip without one), and Windows.Media.Ocr reads the domain's 36 to 60 px lines as well as Vision does on the Mac | the workflow's `winocr` tests, then `tools/doctor` and a session on Windows |
| `winocr`'s bindings | the IIDs and vtable slots marked `UNVERIFIED` in `internal/adapters/winocr/com.go` (four IIDs, the method order of six interfaces) match the Windows SDK headers ([winocr](#winocr)) | `TestTheFactoriesAreThere` and `TestTheSlotsAnswerWhatTheyShould` in the workflow; the reading tests for the rest |
| Placement across displays | points are each display's origin in pixels plus pixels over its scale; a window moved onto a display of another scale lands where `Place` put it, after one retry | the owner, with displays of mixed DPI |
| The console | `AttachConsole(ATTACH_PARENT_PROCESS)` and `CONOUT$` give a GUI `msct.exe` started from a terminal its output, with edge cases untried: one stream redirected and the other not, `> NUL`, a terminal closed meanwhile, Windows Terminal against the old console host | the owner, from cmd.exe and PowerShell |
| The lock | `LockFileEx` on one byte at offset 2^62 works on the file system that holds `%AppData%`, and a second copy can still read the process id | `lockfile`'s tests in the workflow (NTFS); other file systems untried |
| The exe itself | Windows starts `msct.exe` with its manifest (a mistake in it is a side-by-side error before `main`), Explorer shows the icon, and Properties shows the version. `tools/winres -check` reads all three back on the Mac, but no Windows loader has read them | the workflow's exe step builds it; only a start on Windows proves it |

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
