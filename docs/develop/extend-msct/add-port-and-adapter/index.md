---
title: "Add a port and an adapter"
menuTitle: "Add a port and an adapter"
description: "How to give msct's domain something new from the outside world: a secondary port, a macOS adapter with its platform pair and shim, the Windows side, the domain holder, the wiring, and the checks."
keywords:
  - msct
  - port
  - adapter
  - platform pair
  - shim
weight: 500
---

# Add a port and an adapter

Follow this task when the domain needs something from the outside world that no secondary port gives it yet.
That's a new operating-system call, a new store, or a new device.

> [!NOTE]
> This page is a walk through existing code, not through a change.
> Every secondary port in `internal/ports/secondary.go` arrived with the first commit, 4b6ada3, and no commit since has added one.
> The steps follow one small pair that's there today, `ports.Clipboard` and `adapters/appkit`, in the order you'd have to write it.
> Where a step isn't something the existing code proves, the page says so.

## Before you begin

- [Adapters](../../../how-msct-works/adapters/_index.md): each adapter.
- [Platform pairs and shims](../../../how-msct-works/adapters/platform-pairs/index.md): platform pairs and the shim.
- [Windows support](../../../how-msct-works/adapters/windows-support/index.md): what a port to another system needs.
- [Ports](../../../reference/ports/index.md): the method list of every port.
- [Code conventions](../../conventions/index.md): constructors, options, typed errors, platform pairs.
  They're stated there and in `CLAUDE.md`; this page only applies them.
- [Dependency rule](../../../reference/dependency-rule/index.md) and [Threading model](../../../how-msct-works/threading-model/index.md).

## Do you need a new port?

Most changes don't.
A new reader of the picture is a core port and a domain object ([Add a reader part](../add-reader-part/index.md)).
A new call that fits an existing port is a new method on it (`ports.Windows` has five).
A new port is for a new kind of thing outside.

## Add the port and the adapter

To add a port and an adapter, follow these steps:

1. **The interface.**
   Add it to `internal/ports/secondary.go`, and keep it as small as the domain's need:

   ```go
   type Clipboard interface {
   	SetText(ctx context.Context, text string) error
   }
   ```

   It speaks only in `valobj`, `entity`, and standard types, takes a `context.Context` first, and its comment says which adapter implements it.
   A method returns one value, plus an error or a comma-ok bool.
2. **The errors.**
   A failure the domain or another adapter must recognise is a typed struct in `internal/core/valobj/errors.go`.
   The clipboard uses `*valobj.ErrPlatform` (an operating-system call that failed) and `*valobj.ErrUnsupported` (the stub side).
   A failure only this adapter can produce lives in the adapter: `appkit.ErrBadText`, `appkit.ErrNoFolder`, `appkit.ErrNotMainThread`.
   List new ones in [Errors](../../../reference/errors/index.md).
3. **The adapter.**
   Write a package `internal/adapters/<name>` with `Adapter`, `Option`, and `NewAdapter` in `adapter.go`.
   `appkit.NewAdapter(logger, opts...)` returns one struct that implements three ports.
   `SetText` does everything that needs no system call in plain Go, on both sides of the pair.
   It checks the context, refuses a zero byte with `*ErrBadText`, then calls the one function the pair provides, `setPasteboard`.
4. **The platform pair.**
   Write two files with the functions `adapter.go` calls (`setPasteboard`, `openFolder`):
   - `desktop.go`, `//go:build darwin && cgo`: includes `shim_darwin.h`, turns Go strings into C strings (`C.CString`, freed with `defer C.free`), calls the shim, and turns its result code into a typed error with a `switch`.
     It also has three helpers that only its own darwin tests call (`pasteboard`, `uniquePasteboard`, `releasePasteboard`).
   - `desktop_other.go`, `//go:build !darwin || !cgo`: the same two function names, each returning `*valobj.ErrUnsupported` (`&valobj.ErrUnsupported{Feature: "clipboard"}` for `setPasteboard`).

   `adapter.go` has no build tag and is compiled on both sides, so the adapter's type, its constructor, and its own errors exist everywhere.
5. **The shim.**
   `shim_darwin.h` is the whole surface Go sees: plain C types and an `enum` of result codes (`MSCT_DESKTOP_OK`, `MSCT_DESKTOP_REFUSED`, `MSCT_DESKTOP_BAD_TEXT`).
   A comment on each function says who frees what.
   `shim_darwin.m` holds the Objective-C: `msct_pasteboard_set` works inside an `@autoreleasepool` and returns a code, never an object.
   The `#cgo CFLAGS: -fobjc-arc` and `#cgo LDFLAGS: -framework AppKit` lines stand once per package, in `window.go`.
   A new adapter needs them in one of its darwin files, with only the frameworks it uses.
6. **The thread rule.**
   Decide which thread may call the adapter, and write it down in the adapter's doc comment.
   AppKit's window calls check for the main thread in the shim, and answer `*appkit.ErrNotMainThread` elsewhere.
   The clipboard has no such check, but the overlay still makes the call on the main thread.
   `logui.go` wraps it, `u.onMain(func() { err = u.api.CopyEntry(ctx, first.ID) })`, and the shell sets `onMain` to `ebiten.RunOnMainThread`.
   A port the engine's goroutine calls (`Windows`, `Capture`, `TextRecognizer`, `Database`) must work off the main thread instead.
7. **The adapter's tests.**
   In the adapter's package, write the following:
   - `TestAdapterIsThePorts` assigns the adapter to a variable of each port's type, so a drifted method fails at compile time.
   - A test through the real system code that harms nothing: `TestSetTextOnAPasteboardOfItsOwn` writes to a pasteboard with a unique name.
   - A test of the real thing behind a switch: `TestSetTextOnTheClipboard` runs only with `MSCT_TEST_CLIPBOARD=1`.
   - On the stub side, `TestEveryCallIsUnsupportedHere` in `window_other_test.go`.
8. **The domain holder.**
   Nothing sits between the domain and a port: a domain object holds it.
   `domain.Desktop` takes the clipboard in its constructor (`NewDesktop(rules, windows, clipboard, opener, dataDir, opts...)`), and `Desktop.Copy` calls `d.clipboard.SetText`.
   What other packages see is the core port `ports.Desktop` in `internal/ports/core.go`.
   A port every production run needs is a constructor argument; an optional one is a `WithX` option.
9. **The domain's fake.**
   `fakeClipboard` in `internal/core/domain/desktop_test.go` keeps the texts it was given and returns the error it was told to.
   It's hand-written, in the package's own test file; no mocking library.
10. **The inbound side.**
    If the overlay or a hotkey must reach it, that's a method on `ports.API` and on `adapters/api`.
    `CopyEntry` builds the line through `ports.Logbook` and calls `desktop.Copy`.
    It answers `*valobj.ErrNilDomain` when the desktop wasn't wired.
    [Add a command](../add-command/index.md), steps 2 to 4, lists the places.
11. **Wiring.**
    `cmd/msct` is the only place that names the adapter, in the file of its system.
    `platform_mac.go` builds the macOS adapters and `platform_windows.go` the Windows ones.
    Each fills the `platform` struct (`platform.go`) with variables of the ports' types:

    ```go
    appkitAdapter := appkit.NewAdapter(logger)

    return &platform{
    	// ...
    	clipboard: appkitAdapter,
    	opener:    appkitAdapter,
    }
    ```

    `main.go` names no system.
    It builds the domain from the platform's ports (`domain.NewDesktop(rules, windows, clipboard, opener, cfg.DataDir, …)`), then the inbound adapter (`api.WithDesktop(desktop)`).
12. **The stand-in for the tools.**
    A tool that runs the engine without the real system needs another implementation of the port.
    `adapters/replay` stands in for `Windows`, `Capture`, and `Clock`, and `adapters/textfile` for `TextRecognizer`.
    The clipboard has none, because no tool wires a `Desktop`: `tools/shot` fakes the whole `ports.API` instead.
    A port the look itself uses will need one, or `tools/replay` can't run.
13. **The documents.**
    Add the port in [Ports](../../../reference/ports/index.md), and the adapter in [Adapters](../../../how-msct-works/adapters/_index.md).
    Update the port lists in `CLAUDE.md`, [Architecture](../../../how-msct-works/architecture/index.md), and [Project layout](../../../reference/project-layout/index.md).

## Add the Windows side

A port that the program needs on both systems needs a Windows adapter too, or a Windows side in the same adapter.
It follows the same steps, with a different pair.
`ports.Clipboard` on Windows is `adapters/win32`.

To add the Windows side, follow these steps:

1. **The decisions in plain Go.**
   `clipboard.go` has no build tag.
   `SetText` checks the context and the zero byte, and opens the clipboard for the overlay window.
   It tries again while another program holds it, frees a block the clipboard didn't take, and logs a close that fails after another error.
   Each system call it needs is a method of a small unexported interface, `desktop` (`desktop.go`): `openClipboard`, `closeClipboard`, `emptyClipboard`, `allocText`, `setClipboardText`, `freeBlock`.
   Each method is a few calls and decides nothing.
2. **The pair.**
   `overlay_windows.go` (`//go:build windows`) makes the calls, through `LazyProc` fields built once in `newDesktop` (`desktop_windows.go`).
   `desktop_other.go` (`//go:build !windows`) answers `*valobj.ErrUnsupported` for each.
   No cgo: the Windows side is pure Go, built and vetted from the Mac with `GOOS=windows`.
3. **One error helper.**
   `LazyProc.Call`'s third result is never nil, so it's never tested against nil.
   `errors.go`'s `callErr(op, r1, err)` turns `(r1, errno)` into `*valobj.ErrNoWindow` or `*valobj.ErrPlatform` with the code, and is tested on every system.
4. **Layouts in an untagged file.**
   Struct layouts, constants, GUIDs, and `RECT` live in `layout.go` with no build tag (`golang.org/x/sys/windows` builds on Windows only).
   A test on every system checks their `unsafe.Sizeof`.
5. **The tests.**
   On every system, the decisions run over a `fakeDesktop` (`TestSetTextTriesTheClipboardAgain`, `TestSetTextFreesTheBlockTheClipboardDidNotTake`, and the rest in `overlay_test.go`).
   Off Windows, `TestEveryCallIsUnsupportedHere` runs.
   On Windows only, `TestSetTextOnTheClipboard` (`overlay_windows_test.go`) runs, behind `MSCT_TEST_CLIPBOARD=1`.
   A test that needs a window opens one with `internal/wintest`, and skips without a desktop.
   Nothing Windows-only runs on the Mac: the Windows vet compiles those tests, and the workflow (`.github/workflows/windows.yml`) runs them.
6. **The wiring** is `platform_windows.go`, as in step 11 of [Add the port and the adapter](#add-the-port-and-the-adapter).

A callback (`windows.NewCallback`) is made once, in the constructor, and kept: the runtime allows only so many.
Memory a call returns is copied out with `RtlMoveMemory`.
A `uintptr` is never made a Go pointer, which `go vet` would flag.

## Verify the change

Run every check:

```sh
task check                 # all of the below, and the amd64 tests
task build && task vet && task test && task fmt
task arch                  # the dependency rule, for macOS and Windows
GOOS=linux go vet ./...    # the stub side of every macOS pair
GOOS=windows GOARCH=amd64 go build ./... && GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=arm64 go vet ./...    # the Windows side
```

The arch check and the cross vets are the ones this change is most likely to fail.

- `task arch` runs `tools/arch.sh`.
  It fails when `internal/core` reaches an adapter, the overlay, the engine, Ebitengine, or cgo.
  It fails when `entity` or `valobj` import anything but the standard library, and when `internal/pixel` does more than it may.
  It fails when anything under `internal/` imports an adapter; only `cmd/` and `tools/` may.
- `GOOS=linux go vet ./...` compiles the `!darwin || !cgo` side.
  A function added to `desktop.go` and not to `desktop_other.go` passes every test on the Mac and fails here.
- The Windows vets compile the `windows` side, the only check of it on the Mac.
  A method added to a Windows adapter's interface and forgotten in its `_windows.go` or `_other.go` file fails one of them.

## Common mistakes

- **A bare `go build`**: the owner's Go env file pins `GOOS=linux`, which also switches cgo off.
  The build succeeds and contains no macOS adapter at all.
  Use the tasks, or prefix `GOOS=darwin`.
- **A sentinel error**: `errors.New` and `fmt.Errorf` aren't used anywhere.
  Callers match with `errors.As` on the struct type.
- **Returning the system's object**: the shim returns codes and `malloc`'d C strings, and the Go side frees them.
  Nothing from Objective-C crosses the header.
- **A test that touches the owner's machine**: the clipboard test and the Finder test are off unless `MSCT_TEST_CLIPBOARD=1` or `MSCT_TEST_OPEN=1` is set.
  The default test writes to a pasteboard of its own.
  Follow that for anything a user would notice.
- **Importing the adapter where it's convenient**: `internal/overlay` and `internal/engine` see ports only.
  If the overlay needs the new thing, it gets it through `ports.API`.
- **A network call**: msct makes none, and no adapter may add one.
  Refer to the "Limits" section of [CLAUDE.md](../../../../CLAUDE.md).
- **A shared shim**: each macOS adapter owns its `shim_darwin.h` and `shim_darwin.m`, so it links only its own frameworks.
  Don't reach into another adapter's shim.

## Next steps

- [Adapters](../../../how-msct-works/adapters/_index.md) and [Architecture](../../../how-msct-works/architecture/index.md).
- [Ports](../../../reference/ports/index.md) and [Errors](../../../reference/errors/index.md).
- [Code conventions](../../conventions/index.md).
- [Test suites](../../../reference/test-suites/index.md), which lists the tests that need the game or a permission.
- [Add a command](../add-command/index.md): the inbound half.

## Source files

- `internal/ports/secondary.go`: `Clipboard`, as 4b6ada3 added it
- `internal/ports/core.go`: `Desktop`
- `internal/adapters/appkit/adapter.go`: the macOS adapter, as 4b6ada3 added it
- `internal/adapters/appkit/desktop.go`
- `internal/adapters/appkit/desktop_other.go`
- `internal/adapters/appkit/shim_darwin.h`
- `internal/adapters/appkit/shim_darwin.m`
- `internal/adapters/appkit/desktop_test.go`
- `internal/adapters/appkit/window_other_test.go`
- `internal/core/domain/desktop.go`: the domain object, as 4b6ada3 added it
- `internal/core/domain/desktop_test.go`
- `internal/adapters/api/adapter.go`
- `cmd/msct/main.go`
- `cmd/msct/platform_mac.go`
- `cmd/msct/platform_windows.go`
- `tools/arch.sh`
- `internal/adapters/win32/desktop.go`: the Windows adapter, which came with the Windows port (Phases 17 to 24)
- `internal/adapters/win32/clipboard.go`
- `internal/adapters/win32/errors.go`
- `internal/adapters/win32/overlay_windows.go`
- `internal/adapters/win32/desktop_windows.go`
- `internal/adapters/win32/desktop_other.go`
- `internal/adapters/win32/overlay_test.go`
- `internal/adapters/win32/overlay_windows_test.go`
