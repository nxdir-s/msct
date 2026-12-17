---
title: "Windows adapters"
menuTitle: "Windows adapters"
description: "How msct's four Windows adapters, win32, gdi, winocr, and winhotkey, serve their ports in pure Go: the system calls behind them, their files, threading, errors, tests, and what's unverified."
keywords:
  - msct
  - windows
  - adapters
  - winrt
  - hotkeys
weight: 300
---

# Windows adapters

msct's Windows adapters are named after the Windows API they call, and they're pure Go, with no cgo.
Each section names the port the adapter implements and the system call behind it.
It then lists the adapter's files, which goroutine may call it, its errors, and how it's tested.

## win32

### Ports

On Windows, `win32` implements four ports:

- `ports.Windows` (`List`, `Find`, `Bounds`, `Frontmost`, `ScreenAccess`).
- `ports.OverlayWindow` (`Raise`, `SetActivation`, `Place`, `TopLeft`).
- `ports.Clipboard` (`SetText`).
- `ports.Opener` (`Open`).

Three more methods serve `tools/doctor` and aren't part of a port: `Candidates`, `DisplayScale`, and `Describe`.
`Alert`, as appkit's, serves the composition root.
`cmd/msct` (`platform_windows.go`), `tools/doctor`, and `tools/capture` take it on Windows since Phase 23.

### How it works

A window's ID is its `HWND` as a `uint32`.
Handles fit in 32 bits; one that comes back is sign-extended, as Windows does.

`List` is `EnumWindows`, front to back.
It keeps only `WS_VISIBLE` windows, and leaves out the shell's desktop window (`GetShellWindow`, Program Manager).
`OnScreen` is false for a minimised (iconic) window, and for one DWM cloaks (on another virtual desktop, or a suspended app's).
When DWM can't say, the window counts as not cloaked.
A window that goes away while it's listed is left out, and so is one the system won't describe (logged at debug level).

- **Frame = client area**: from `GetClientRect` and `ClientToScreen`.
  The Windows frame has no title bar above the game, which is why `internal/platformrules` sets `Window.MaxTitleBar = 0`.
  A minimised window has no client area.
  It reports the rectangle it comes back to (`GetWindowPlacement`'s `rcNormalPosition`), frame included.
  That rectangle is moved from workspace to screen coordinates by its display's work area (not for a tool window).
  When the window comes back maximised, it reports that work area.
  Only its size and `OnScreen` matter then.
- **Points**: Ebitengine's points, each display's top-left corner in pixels plus the offset from it divided by the display's scale.
  The scale is the display's effective DPI over 96 (`GetDpiForMonitor`).
  A window's frame is converted by the display it's mostly on.
  `toPoints` and `toPixels` (`points.go`) are pure; a point on no display uses the nearest one.
  Two displays of different scales leave a gap between them in points.
  That's harmless, as points go back to pixels only on the display they came from.
- **Layer**: 0, or `valobj.LayerTopmost` (19) for a `WS_EX_TOPMOST` window.
  That's below `DefaultWindowMatch`'s `OwnerMaxLayer`, so an "always on top" game is still taken.
- **Owner**: the program's `FileDescription`, else its file name without `.exe`.
  When the process can't be opened, as an elevated one, the owner is the window's class.
  The program is `QueryFullProcessImageNameW`'s path.
  Its version resource (`GetFileVersionInfoW`) is read in plain Go (`version.go`), preferring the language its `Translation` lists first.
  It's read once per path for the adapter's life.
- **Title**: `InternalGetWindowText`.
- **`Frontmost`**: `GetForegroundWindow`, with its owner and title.
  No window in front (the focus is moving) is `*valobj.ErrNoWindow`.
- **`ScreenAccess`**: always true, because Windows asks no permission.
- **`NewAdapter`**: makes the process per-monitor DPI aware (v2, `SetProcessDpiAwarenessContext`), so that every answer is in real pixels.
  `ERROR_ACCESS_DENIED`, which means the manifest or GLFW set an awareness already, counts as success.
  Any other refusal is logged at debug level.
- **Doctor extras**: `Candidates` is `windowmatch.Explain` over the same list.
  `DisplayScale` is the scale of the display a window (in points) is mostly on.
  `Describe` is a `Details`: class, program path and description, and the whole window, client area, and restored rectangle in pixels.
  It also holds the visible, iconic, cloaked, and topmost flags, the display and its scale, and the DPI awareness of the process and of the window.

### The overlay window, the clipboard, Explorer, and the alert

Phase 19 added these.

- **The overlay window**: Ebitengine's.
  It's this process's top-level window of class `GLFW30` (GLFW's) that isn't titled `GLFW message window` (GLFW's hidden helper window of the same class).
  It's looked for with `EnumWindows` among every top-level window, hidden ones included, because the shell places the window before it first shows it.
  The handle is remembered while `IsWindow` holds.
  Before the window exists, every window call is `*win32.ErrNoOverlayWindow`.
  `WithOverlayClass` names another class, for the tests.
- **`Raise`**: `SetWindowPos(HWND_TOPMOST)` with `SWP_NOMOVE|SWP_NOSIZE|SWP_NOACTIVATE`.
  Windows has no window levels, so the layer isn't used.
  An "always on top" game shares the topmost band, and the overlay, raised last, is above it.
- **`Place`**: turns the point into pixels (`toPixels`), and moves the window with `SWP_NOSIZE|SWP_NOZORDER|SWP_NOACTIVATE`.
  It reads its place back (`GetWindowRect`), and puts it down once more when it landed elsewhere.
  A move onto a display of another scale makes GLFW resize it.
  A second miss is logged at debug level and left.
- **`TopLeft`**: `GetWindowRect` turned into points.
- **`SetActivation(accessory)`**: sets `WS_EX_TOOLWINDOW` and clears `WS_EX_APPWINDOW` (which GLFW sets, and which would keep the taskbar button), or the reverse.
  It keeps every other bit: Ebitengine's click passthrough is `WS_EX_TRANSPARENT|WS_EX_LAYERED` on the same window.
  Ebitengine's `RunGameOptions.SkipTaskbar` takes the button away only until the window is shown again.
  The style keeps it away across a hide and a show.
- **`SetText`**: puts `CF_UNICODETEXT` on the clipboard.
  The text in UTF-16, with its ending zero, is copied (`RtlMoveMemory`) into a `GMEM_MOVEABLE` block.
  The clipboard is opened for the overlay window (for no window before it exists).
  It's tried up to ten times, 10 ms apart, while another program holds it.
  A block the clipboard didn't take is freed.
  Text with a zero byte is `*win32.ErrBadText`.
- **`Open`**: checks that the path is a folder (`*win32.ErrNoFolder`), then asks `ShellExecuteW` to `explore` it, with COM started on the calling thread for the call.
- **`Alert`**: `MessageBoxTimeoutW` (warning icon, topmost, in front), which closes by itself after the wait.
  On a system whose user32 lacks it, it's `MessageBoxW`.

### Files

- `adapter.go`: the `Adapter`, its methods, and the decisions that use more than one answer.
- `desktop.go`: the unexported `desktop` interface, the facts it answers, and the frame, layer, owner, and minimised-window rules.
- `points.go`.
- `version.go`.
- `overlay.go`: the overlay window.
- `clipboard.go`.
- `open.go`: `Open` and `Alert`.
- `layout.go`: `RECT`, `POINT`, `WINDOWPLACEMENT`, `MONITORINFO`, and the constants, untagged because `golang.org/x/sys/windows` builds on Windows only.
- `errors.go`: `callErr`, the one helper that turns a call's `(r1, errno)` into a typed error, and the adapter's own errors.
- The pairs `desktop_windows.go` with `desktop_other.go`, and `overlay_windows.go` with `overlay_other.go`: system calls only.

`desktop_windows.go` calls what `golang.org/x/sys/windows` has, and goes through `LazyProc` fields for the rest.
A procedure older systems lack is looked up before it's called.
The `EnumWindows` and `EnumDisplayMonitors` callbacks are made once, when the desktop is built.
They get their list through their last argument, a typed pointer, so no `uintptr` is turned into a pointer.

### Threading

win32 keeps no state but its own process id, the descriptions, and the overlay window's handle.
A mutex guards the handle, and it's never held across a system call.
It may be called from several goroutines at once, as quartz is.

The overlay window calls make no assumption about the goroutine.
The shell makes them on the main thread through `ebiten.RunOnMainThread`, which is the thread that owns the window.

### Errors

- **`*valobj.ErrNoWindow`**: no match, a window that's gone (including `ERROR_INVALID_WINDOW_HANDLE` from any call), or nothing in front.
- **`*valobj.ErrPlatform`**: with the Windows error code.
  The list or the display list fails, there's no display at all, or a window is on no display in `DisplayScale`.
  Or a window call, the clipboard, Explorer, or a message box fails.
- **`*win32.ErrNoOverlayWindow`**, **`*win32.ErrNoFolder`**, and **`*win32.ErrBadText`**: the adapter's own errors.
- **`*valobj.ErrUnsupported`**: everywhere but Windows.

### Tests

On every system:

- Over a `fakeDesktop`, `adapter_test.go` covers the order, the hidden and shell windows, and the owner chain and its cache.
  It also covers the client area in points, minimised, tool, and maximised windows, cloaking, and the layer.
  Then it covers `Find` through `windowmatch`, a window that's gone, the DPI awareness, `DisplayScale`, and `Describe`.
- Over the same fake, `overlay_test.go` covers the overlay window among hidden windows, the message window, and other processes' GLFW windows.
  It also covers the remembered handle, no window yet, `Raise`'s and `Place`'s flags, the read-back retry, and the extended style bits.
  Then it covers the clipboard's retries, owner, block, and close, a folder or not, and the timed alert.
- `points_test.go` covers the points: scales 1, 1.5, and 2, two displays of different scales, a negative origin, the round trip, and a point on no display.
- Other tests cover the version resource, the layouts' sizes, and `callErr`.

Off Windows, the stub's `TestEveryCallIsUnsupportedHere` runs.

On Windows only, `smoke_windows_test.go` and `overlay_windows_test.go` open real windows with `internal/wintest`.
The overlay calls run on a test window named by its class.
They skip where no window can be opened.
The tests that touch the clipboard, open an Explorer window, or show a message box run only with `MSCT_TEST_CLIPBOARD=1`, `MSCT_TEST_OPEN=1`, or `MSCT_TEST_ALERT=1`.

### `internal/wintest`

`internal/wintest` isn't an adapter; only tests import it.
It opens a real top-level window of a given size, position, and solid colour, optionally `WS_EX_TOPMOST`, and closes it.
The window lives on a locked thread of its own that pumps its messages.

It's a `WS_POPUP` window, so its client area is the whole window.
Its window procedure is `DefWindowProcW` itself, so it makes no Go callback.
`Minimize` and `Restore` wait until the window is iconic or not.
Its `doc.go` and its layouts (`WNDCLASSEXW`, `MSG`) are untagged; the window is in `window_windows.go`.

## gdi

### Port

On Windows, `gdi` implements `ports.Capture`.
`Window(ctx, id)` returns the window's client area as a `valobj.Frame`.
That's what `ports.Windows` (`adapters/win32`) reports as a window's frame on Windows.
So `GameWindow` has no title bar to cut (`Window.MaxTitleBar` is 0 there, through `internal/platformrules`).

`Shot` is `Window` with what the system said kept, for `tools/doctor`.
`Close` frees nothing, because no system object outlives a shot.
`cmd/msct`, `tools/doctor` (client area and whole window), and `tools/capture` take it on Windows since Phase 23.

### How it works

- **`NewAdapter(logger, windows ports.Windows, ...)`**: each shot asks `windows.Bounds` first.
  So a window that's gone is `*valobj.ErrNoWindow` straight from it.
  A window with no width or height in points is `*valobj.ErrPlatform`, with nothing asked of the system.
- **The picture**: `PrintWindow(hwnd, dc, PW_CLIENTONLY|PW_RENDERFULLCONTENT)` into a DIB section selected into a `CreateCompatibleDC(0)`.
  The section is top-down (negative height), 32-bit, and `BI_RGB`.
  After `GdiFlush`, the section's bytes are copied with `RtlMoveMemory` into Go memory, so the section's address stays a `uintptr` and is never made a Go pointer.
  Then the bitmap is selected out, and the bitmap and the DC are deleted.
  The rows are B, G, R, A, `width*4` bytes each with no padding, as screencapturekit's are.
  Every alpha is set to 255: `PrintWindow` leaves it 0, which `GameWindow` would take for an empty picture.
  A `PrintWindow` that answers `FALSE` is `*valobj.ErrPlatform`; a black picture is never taken for a failure.
- **Not pictured**: a minimised window (`IsIconic`), or a client area of 0×0, is `*valobj.ErrPlatform` without a `PrintWindow`.
  The messages are "the window is minimised" and "the window's client area is empty".
  `GameWindow.explain` then lists the windows again.
  win32 lists a minimised window off screen, so the player is told the game is minimised.
- **`Frame.Scale`**: the client area's width in pixels at capture time, over the window's width in points from `Bounds`.
  It's 1.5 for a DPI-aware window on a display at 150%, and 1 for a DPI-virtualised (unaware) one, which is pictured at its own size.
- **DPI**: the shot's goroutine locks its OS thread.
  Where user32 has `GetWindowDpiAwarenessContext` and `SetThreadDpiAwarenessContext` (Windows 10 1607 and later), it takes on the window's own awareness around `GetClientRect` and `PrintWindow`.
  It puts the old one back after.
  A context that can't be put back keeps the thread locked, so it ends with the goroutine.
  Without the calls, or when the system refuses (logged at debug level), the picture is taken in the process's own awareness.
  `Shot` also reports the window's DPI (`GetDpiForWindow`) and its display's (`GetDpiForMonitor`), read in the process's own awareness, each 0 where it isn't known.
- **The timeout bridge**: the system calls run on a goroutine of their own.
  The call waits `DefaultTimeout` (3 s, `WithTimeout`), or until the context's deadline when that comes sooner.
  Then it answers `*valobj.ErrTimeout` (a cancelled context answers its own error).
  A shot that answers late frees its own DC and bitmap, and puts its answer in a channel that has room for it.
  Only one shot runs at a time: a slot is held until the system answers.
  So a window that never answers ties up one thread.
  The looks after it time out waiting for the slot instead of starting threads of their own.
- **`WithClientOnly(false)`**: takes the whole window instead, frame and title bar included (`PW_RENDERFULLCONTENT` alone, at `GetWindowRect`'s size), for the doctor to compare.
  The scale is still the client area's.
  The default is the client area.

### Files

- `adapter.go`: the `Adapter`, `Shot`, the timeout bridge, and every decision: the order of the calls, the thread, and what isn't pictured.
- `shooter.go`: the unexported `shooter` interface and the sizes it answers.
- `frame.go`: `frameOf`, the alpha and the packing, and `scaleOf`.
- `layout.go`: `RECT`, `BITMAPINFOHEADER`, `BITMAPINFO`, and the flags, untagged.
- `errors.go`: `callErr`, the one helper that turns a call's `(r1, errno)` into a typed error.
- The pair `shooter_windows.go` (`windows`) with `shooter_other.go` (`!windows`).
  `shooter_windows.go` makes system calls only, through `LazyProc` fields built in the constructor.
  A procedure older systems lack is looked up before it's called.

gdi doesn't import `adapters/win32`: the window ID is the handle's low 32 bits, sign-extended, as win32 hands it out.

### Threading

The engine goroutine calls it, once per look.
It keeps no state but the slot, so it may be called from several goroutines; the shots themselves are taken one at a time.

### Errors

- **`*valobj.ErrNoWindow`**: from `Bounds`, or `ERROR_INVALID_WINDOW_HANDLE` from any call.
- **`*valobj.ErrTimeout`**: the wait ran past `DefaultTimeout` or the context's deadline.
- **`*valobj.ErrPlatform`**: with the Windows error code, for a minimised window, an empty client area, or `PrintWindow` or another call that fails.
- **`*valobj.ErrUnsupported`**: everywhere but Windows.

### Tests

On every system, over a `fakeShooter` and a `fakeWindows`, `adapter_test.go` covers:

- the options, a cancelled context, and `ErrNoWindow` passed through from `Bounds` and from the system
- a minimised window and empty client areas with no `PrintWindow`
- the frame and the flags, and the scale of plain and DPI-virtualised windows
- the order of the calls around the DPI awareness and its failures
- the whole window, the DPIs in `Shot`, and a failed and a black picture
- the timeout with a fake that blocks (released, and waited for, at the end), and the context's deadline and its cancel

Also on every system:

- `frame_test.go` covers the alpha, the stride, and a wrong size.
- `layout_test.go` covers the structure sizes and the top-down DIB.
- `errors_test.go` covers `callErr`.

Off Windows, the stub's `TestWindowIsUnsupportedHere` runs.

On Windows only, `smoke_windows_test.go` runs three tests, each with a `fakeWindows` that answers the test window's size, and skipped where no window can be opened:

- `TestPicturesAWindowOfItsOwn`: a 400×300 `internal/wintest` window of one colour.
  It checks its size, its colour in the middle, and an alpha of 255, as the client area and as the whole window.
- `TestWindowThatIsGone`.
- `TestAMinimisedTestWindowIsNotPictured`.

## winocr

### Port

On Windows, `winocr` implements `ports.TextRecognizer`, as [vision](../macos-adapters/index.md#vision) does on macOS, and it answers the same way.
`ReadLines(ctx, images)` returns one string per grey picture, in order, empty where nothing was read.
A picture whose size and pixels disagree is `*winocr.ErrBadImage`, and the system isn't asked.
`Close` lets go of what the adapter keeps.
`cmd/msct` and `tools/doctor -ocr` take it on Windows since Phase 23; msct closes it after the capture.

### How it works

The adapter uses `Windows.Media.Ocr`, the system's own recognizer, reached by hand over the Windows Runtime.
There's no go-ole and no cgo, and about as much combase plumbing as the plan said.

- **The apartment**: the first `ReadLines` calls `CoIncrementMTAUsage`, which keeps the process's multithreaded apartment alive.
  Every thread that has no apartment of its own is then in it, so no thread is initialised for COM (`RoInitialize` isn't used).
  `Close` calls `CoDecrementMTAUsage`.
- **The recognizer**: `OcrEngine`'s statics (`RoGetActivationFactory` for `IOcrEngineStatics`).
  It tries `TryCreateFromLanguage` with a `Windows.Globalization.Language` made by `ILanguageFactory.CreateLanguage("en-US")` (`WithLanguage`; an empty tag skips it).
  Else it tries `TryCreateFromUserProfileLanguages`.
  When both answer no engine, Windows has no OCR language the adapter can use, and the answer is `*winocr.ErrNoLanguage`.
  `TextReader` rests after it as after any failure: the map name and the class aren't read, and every other reader keeps working.
  The next try, a minute later, makes the recognizer again, so installing the language needs no restart.
  The recognizer comes with a language's optional "Optical character recognition" feature (**Settings** > **Time & language** > **Language & region**).
  English (United States) normally has it.
  The recognizer and the factories of `Buffer` and `SoftwareBitmap` are made once and kept until `Close`.
  When one can't be made, what was made is let go and the next call starts again.
- **The picture**: each grey picture becomes `Bgra8` pixels (the grey in B, G, and R, every alpha 255).
  It gets a margin of `DefaultPadding` (8, `WithPadding`) pixels round it, of the picture's own edge colour: the median grey of its outermost pixels.
  The domain's pictures already have a white border, so for them the margin is white and only makes the picture larger.
  A raw crop with a dark ground (`tools/doctor -ocr`, the smoke test) gets no bright frame the recognizer could take for a stroke.
  The pixels go into a `Windows.Storage.Streams.Buffer` (`IBufferFactory.Create`).
  The bytes are written through `IBufferByteAccess::Buffer` with `RtlMoveMemory`, then `put_Length`.
  The bitmap is `SoftwareBitmap.CreateCopyFromBuffer(buffer, Bgra8, width, height)`, which makes it premultiplied.
  With every alpha 255 that's the same pixels, so the overload that takes an alpha mode isn't needed.
- **The wait**: `IOcrEngine.RecognizeAsync` answers an `IAsyncOperation<OcrResult>`.
  Its `IAsyncInfo.get_Status` is polled every millisecond for up to `DefaultTimeout` (15 s, `WithTimeout`, the same as vision's), or until the context's deadline when that comes sooner.
  Then `Completed` is `GetResults`, `Error` is `*valobj.ErrPlatform` with the operation's `get_ErrorCode`, and `Canceled` is `*valobj.ErrPlatform`.
  A recognition still running is cancelled (`IAsyncInfo.Cancel`) and answers `*valobj.ErrTimeout` (a cancelled context answers its own error).
  The synchronous calls before it (making the recognizer and the bitmap) aren't bounded.
  They're expected to be quick, and the first `RecognizeAsync` is the one that loads the model.
- **The text**: `IOcrResult.get_Lines`, then each `IOcrLine.get_Words`, each an `IVectorView` (`get_Size`, `GetAt`).
  Then each `IOcrWord`'s `get_BoundingRect` and `get_Text` (an HSTRING, copied out with `WindowsGetStringRawBuffer` and `RtlMoveMemory`, then deleted).
  Every word of every line is sorted by its left edge, and the words are joined with spaces, as vision joins the pieces Vision finds.
  A picture is one line, so a line the recognizer splits in two is put back together left to right.
- **The plumbing**: a method is called through the object's vtable.
  The vtable's address and the method's are read with `RtlMoveMemory` into a local `uintptr` (never a Go pointer).
  The call is `syscall.SyscallN(method, object, args..., out)`, with each Go pointer made in the call expression itself.
  An HRESULT is the low 32 bits of the answer.
  Every object the adapter is given is released (`IUnknown::Release`) on every path, failures and timeouts included, and every HSTRING is deleted.
  The answers of `RecognizeAsync`, `get_Lines`, and `get_Words` are asked for (`QueryInterface`) as the parameterized interface they should be.
  So a slot that answers something else fails with `E_NOINTERFACE` instead of a call into the wrong method.
  A count past 1024 lines or words isn't believed.
  All the calls of one `ReadLines` run on the calling goroutine with its OS thread locked; one call runs at a time.
- **`com.go`**: holds every runtime class name, IID, and vtable slot, each citing the Windows SDK header it comes from.
  The SDK is 10.0.22621.0, and the headers are `windows.media.ocr.h`, `windows.globalization.h`, `windows.storage.streams.h`, `windows.graphics.imaging.h`, `windows.foundation.h`, `windows.foundation.collections.h`, `asyncinfo.h`, and `robuffer.h`.
  A slot counts IUnknown's three methods and IInspectable's three before an interface's own, in declaration order.
  `IBufferByteAccess` derives from IUnknown alone, so its one method is slot 3.

### Not yet verified on Windows

None of it has run.
The IIDs and slots were written from the published headers without the SDK at hand.
They're checked only on a Windows system, by the workflow or by the owner.

On the Mac, the parameterized IIDs are computed from their WinRT signatures, and match the ones the headers list.
That also checks the IIDs of `IOcrResult`, `IOcrLine`, and `IOcrWord`.
`IAsyncInfo`, `IBufferByteAccess`, `IUnknown`, `IInspectable`, `IAsyncOperation<T>`, and `IVectorView<T>` are fixed by the standard.

Marked `UNVERIFIED` in `com.go`, to check against the headers:

- the IIDs of `IOcrEngineStatics`, `ILanguageFactory`, `IBufferFactory`, and `ISoftwareBitmapStatics`
- the method order (so the slots) of `IOcrEngineStatics`, `ISoftwareBitmapStatics`, `IOcrEngine`, `IOcrResult`, `IOcrLine`, and `IOcrWord`

On Windows, `TestTheFactoriesAreThere` checks the four IIDs, and `TestTheSlotsAnswerWhatTheyShould` the slot of `CreateCopyFromBuffer`, both without any OCR language.
The slots of `IOcrEngineStatics`, and of the recognizer and its results, are checked only by the tests that read, which need one.

Also unverified: that the CI runner, or the player's Windows, has the en-US OCR language (the reading tests skip without it).
And how well Windows.Media.Ocr reads the domain's 36 to 60 pixel lines, which vision reads at every height on the owner's Mac.

### Files

- `doc.go`.
- `adapter.go`: the `Adapter`, its options, `ReadLines`, and `Close`.
- `read.go`: every decision: the session, the order of the calls, what's released when, the polling, and the text.
- `picture.go`: `bgraOf`, the margin, and `valid`.
- `words.go`: `lineOf`.
- `com.go`: the classes, IIDs, slots, and enumerations, untagged.
- `layout.go`: `GUID` and `Windows.Foundation.Rect`, untagged.
- `errors.go`: `ErrBadImage`, `ErrNoLanguage`, and `callErr`, the one helper that turns an HRESULT into a typed error.
- `system.go`: the small `system` interface.
- The pair `system_windows.go` (`windows`) with `system_other.go` (`!windows`).
  `system_windows.go` reaches combase and kernel32 through `LazyProc` fields built in the constructor, and makes the vtable calls; it makes system calls only.

### Threading

The engine goroutine calls it through `TextReader`.
A mutex holds one `ReadLines` or `Close` at a time.
The objects kept between calls are agile and live in the multithreaded apartment, so the next call may run on another thread.

### Errors

- **`*winocr.ErrBadImage`**: a picture whose size and pixels disagree.
- **`*winocr.ErrNoLanguage`**: Windows has no OCR language the adapter can use.
- **`*valobj.ErrTimeout`**: a recognition still running when the wait ends.
- **`*valobj.ErrPlatform`**: with the HRESULT in `Code`, and in hexadecimal in `Detail`.
  It covers a call that fails, a recognition that fails or that the system cancels, a call that answers no object, and a count past belief.
- **`*valobj.ErrUnsupported`**: everywhere but Windows.

### Tests

On every system, `read_test.go` runs over a `fakeSystem` that keeps a reference count per object and a list of live HSTRINGs.
It covers:

- the order and the blanks, and the words of several lines sorted
- the bitmap's exact bytes and format, and the session made once and closed
- the language then the profile, and `ErrNoLanguage` and the try after it
- every step failing in turn and every object call answering none, each with nothing left once closed
- the polling, the timeout and the cancel, and the context's deadline and its cancel
- a recognition that fails with or without a code, one the system cancelled, and an unknown status
- a count past belief, and an answer of the wrong interface

Also on every system:

- `adapter_test.go` covers the options, no pictures, malformed pictures, and a cancelled context, none of which calls the system.
- `picture_test.go` covers the padded bytes, the edge colour, and a short last row.
- `words_test.go`.
- `errors_test.go` covers `callErr`, the low 32 bits, and the named HRESULTs.
- `com_test.go` checks that every IID parses and none is used twice.
  It computes the parameterized IIDs from their signatures, with the algorithm checked on IIDs of the standard types, and checks the slots' shape.
- `layout_test.go` covers the sizes of `GUID` and `Rect`.

Off Windows, `TestReadLinesIsUnsupportedHere` runs.

On Windows only, `smoke_windows_test.go` runs two groups of tests:

- `TestReadLinesReadsTheClassName` (vision's crops of the `status_gh*` fixtures at 36, 48, and 60 pixels), `TestReadLinesKeepsOrderAndLeavesBlanksEmpty`, and `TestReadLinesAcceptsAShortLastRow`.
  These skip on `*winocr.ErrNoLanguage`.
- `TestStringsRoundTrip`, `TestTheFactoriesAreThere` (each factory by its IID), and `TestTheSlotsAnswerWhatTheyShould`.
  The last checks the runtime class of the language, the buffer, the bitmap, and, with a language, the recognizer each slot made.
  These need no OCR language.

## winhotkey

### Inbound adapter

winhotkey is inbound, on Windows: the global hotkeys, behind the same `hotkeys.Gate` as [carbon](../macos-adapters/index.md#carbon).
It implements no port.
It drives `ports.API` from the hotkeys, and the gate asks `ports.Windows.Frontmost` (`adapters/win32`) what's in front.
`cmd/msct` takes it on Windows since Phase 23, with `WithRule` and `WithOwnPID`.

The `Adapter` is the same thin wrapper as carbon's.
`NewAdapter(logger, api, windows, ...)` gives the gate the Windows registrar as its factory.
`WithEvery`, `WithOwnPID`, and `WithRule` are passed on to the gate.
`Stop` waits for the gate's goroutine the plain way (no `hotkeys.WithWait`).
No call needs the main thread, so it may be called from any goroutine.

### How it works

- **The keys** (`keys.go`): `RegisterHotKey` takes a virtual-key code and modifier flags.
  `0` to `9` and `A` to `Z` are their characters' codes (`0x30` to `0x39`, `0x41` to `0x5A`), and `F1` to `F12` are `0x70` to `0x7B`.
  Ctrl is `MOD_CONTROL`, Option (the stored name; the overlay says Alt) is `MOD_ALT`, and Shift is `MOD_SHIFT`.
  Every key also has `MOD_NOREPEAT`, so a key held down is one press.
  A virtual-key code names the key, not its place, so on a layout other than the American one a letter's hotkey follows the letter.
- **One thread owns the hotkeys** (`registrar.go`): a hotkey registered with no window belongs to the thread that registered it.
  Its presses come to that thread's message queue as `WM_HOTKEY`, and only that thread can let it go.
  So the registrar starts one goroutine that locks its OS thread for its whole life.
  It makes the thread's queue (`PeekMessageW` with `PM_NOREMOVE`), and only then says it's ready, so nothing is posted to a thread without a queue.
  It then waits on `GetMessageW`.
- **Requests**: `Register` and `Unregister` put a request on a channel, and wake the thread with `PostThreadMessageW` and a private message, `WM_APP`.
  The thread runs every waiting request in order, and answers each through a channel that has room for the answer.
  A caller waits at most two seconds (`waitFor`), then gets `*valobj.ErrTimeout`.
  The request stays queued and is run at the next wake, before the request of that wake.
  So the gate's let-go after a timeout finds the key registered (the gate does everything again after a timeout, as with carbon).
  `Register` lets an id go before registering it again, because `RegisterHotKey` would keep the old key beside the new one.
  What's registered is known exactly: only the thread changes it.
  An id with nothing registered is `*valobj.ErrPlatform`, without a system call.
- **Errors**: `ERROR_HOTKEY_ALREADY_REGISTERED` (1409) is `*hotkeys.ErrTaken`, which puts the action on the failed list.
  It means another hotkey has the keys, of any application, or of another registrar in this process.
  Every other failure is `*valobj.ErrPlatform` with the Windows error code.
  The one helper is `callErr` (`errors.go`).
- **A press**: `WM_HOTKEY`'s `wParam` is the id.
  One that's registered is a non-blocking send into a channel of `pressQueue` (8), as carbon's.
  The thread never waits on the gate, and a press with no room is dropped.
  An id that isn't registered (let go a moment before, or the system's own negative ids) is dropped too.
- **`Close`**: posts `WM_QUIT`.
  The thread lets every key go, refuses the requests still waiting (they're never run), and ends with its OS thread.
  `Close` waits at most two seconds.
  It answers the first key that wouldn't go (the ones after it are logged).
  Or it answers why the thread ended before (`GetMessageW` failing ends it, keys let go).
  A registrar whose thread doesn't start within two seconds is `*valobj.ErrTimeout` from `Start`; if it starts later, it's told to end at once.

### Not yet verified on Windows

Nobody has run it against the game.
It's wired since Phase 23; the owner's run on Windows is still to come.

- A game that reads the keyboard through DirectInput or raw input may still receive a key that's registered as a hotkey.
- A hotkey doesn't fire while the game runs elevated (as administrator) and msct doesn't.
- Plain `F12` is reserved for the debugger (`RegisterHotKey` documents it), so a user who picks `F12` with no modifier may find it refused (no default uses it).

### Files

- `doc.go`.
- `adapter.go`: the wrapper over the gate.
- `keys.go`: the virtual-key codes and the modifier flags.
- `registrar.go`: the thread's loop and every decision, behind the small `queue` interface.
- `layout.go`: `MSG`, `POINT`, and the messages and constants, untagged.
- `errors.go`: `callErr`.
- The pair `hotkeys_windows.go` (`windows`) with `hotkeys_other.go` (`!windows`, `*valobj.ErrUnsupported`).
  `hotkeys_windows.go` is the `queue` over `LazyProc` fields built in the constructor, and makes system calls only.

### Threading

The gate's goroutine calls `Register`, `Unregister`, and `Close`.
The registrar's own thread makes every system call.
The two share only channels.

### Errors

winhotkey answers `*hotkeys.ErrTaken` and `*hotkeys.ErrUnknownAction` (from the gate), `*valobj.ErrTimeout`, `*valobj.ErrPlatform`, and `*valobj.ErrUnsupported` off Windows.

### Tests

On every system:

- `keys_test.go`: `TestKeyCodes` checks that every key the settings offer has a code of its own, and the SDK's values; and `TestModifiers`.
- `errors_test.go`: 1409 to `*hotkeys.ErrTaken` through `callErr`, and the codes.
- `layout_test.go`: the `MSG` layout and the constants.
- `registrar_test.go`: the thread over a `fakeQueue`.
  It covers the queue made before any post, a late start, an id let go before it's registered again, a taken key, and keys and ids that can't be registered.
  It also covers presses and the full press queue, a request not answered in time and run at the next wake, and requests from several goroutines.
  Then it covers `Close`, a key that wouldn't go, a `Close` not answered in time, a request left at the end never run, and a queue that can't be read.
- `adapter_test.go`: `TestTheAdapterForwardsToTheGate` with a fake registrar, and `TestTheGateOverTheRegistrar`, the gate over the real registrar and a `fakeQueue`.

Off Windows, `TestStartIsUnsupportedHere` runs.

On Windows only, `smoke_windows_test.go` runs these tests:

- `TestRegistersReplacesAndUnregisters`: Ctrl+Alt+Shift+F11 registered, registered again under the same id, and let go.
- `TestASecondRegistrarFindsTheKeyTaken`.
- `TestAPostedPressArrivesOnPresses`: a `WM_HOTKEY` posted to the thread.
- `TestCloseEndsTheThread`.

They press no key, skip when the registrar's thread can't start, and skip when another application has the key.

## Related documentation

- [macOS adapters](../macos-adapters/index.md): the adapters that serve the same ports on macOS.
- [Windows support](../windows-support/index.md): which adapter serves which port on Windows, and how the exe is built.
- [Unverified Windows assumptions](../unverified-windows-assumptions/index.md): what the code assumes until a run on Windows checks it.

## Source files

- `internal/adapters/win32/*`
- `internal/adapters/gdi/*`
- `internal/adapters/winocr/*`
- `internal/adapters/winhotkey/*`
- `internal/wintest/*`
- `internal/windowmatch/*.go`: `Explain`
- `internal/hotkeys/*.go`: the gate that winhotkey wraps
- `internal/platformrules/*.go`: `Window.MaxTitleBar`
- `internal/ports/secondary.go`
- `internal/core/valobj/errors.go`
- `cmd/msct/platform_windows.go`
