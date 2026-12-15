# Add a port and an adapter

Use this recipe when the domain needs something from the outside world that no secondary port
gives it yet: a new operating-system call, a new store, a new device.

**This page is a walk through existing code, not through a change.** Every secondary port in
`internal/ports/secondary.go` arrived with the first commit, 4b6ada3, and no commit since has
added one. The steps below follow one small pair that is there today, `ports.Clipboard` and
`adapters/appkit`, in the order you would have to write it. Where a step is not something the
existing code proves, the page says so.

Source: `internal/ports/secondary.go` (`Clipboard`), `internal/ports/core.go` (`Desktop`),
`internal/adapters/appkit` (`adapter.go`, `desktop.go`, `desktop_other.go`,
`shim_darwin.h`, `shim_darwin.m`, `desktop_test.go`, `window_other_test.go`),
`internal/core/domain/desktop.go` and `desktop_test.go`, `internal/adapters/api/adapter.go`,
`cmd/msct/main.go`, `tools/arch.sh`. The port, the adapter and the domain object are as
4b6ada3 added them.

## Read first

- [The adapters](../subsystems/adapters.md): each adapter, "Platform pairs and the shim", and
  what a port to another system needs.
- [Ports](../reference/ports.md): the method list of every port.
- [Conventions](../guides/conventions.md): constructors, options, typed errors, platform
  pairs. They are stated there and in `CLAUDE.md`; this page only applies them.
- `docs/architecture.md`: the dependency rule and the threading model.

## Do you need a new port?

Most changes do not. A new reader of the picture is a core port and a domain object
([add a reader part](add-a-reader-part.md)); a new call that fits an existing port is a new
method on it (`ports.Windows` has five). A new port is for a new kind of thing outside.

## Steps

1. **The interface.** `internal/ports/secondary.go`. Keep it as small as the domain's need:

   ```go
   type Clipboard interface {
   	SetText(ctx context.Context, text string) error
   }
   ```

   It speaks only in `valobj`, `entity` and standard types, takes a `context.Context` first,
   and its comment says which adapter implements it. A method returns one value, plus an
   error or a comma-ok bool.
2. **The errors.** A failure the domain or another adapter must recognise is a typed struct
   in `internal/core/valobj/errors.go`: the clipboard uses `*valobj.ErrPlatform` (an
   operating-system call that failed) and `*valobj.ErrUnsupported` (the stub side). A failure
   only this adapter can produce lives in the adapter: `appkit.ErrBadText`,
   `appkit.ErrNoFolder`, `appkit.ErrNotMainThread`. List new ones in
   [errors](../reference/errors.md).
3. **The adapter.** A package `internal/adapters/<name>` with `Adapter`, `Option` and
   `NewAdapter` in `adapter.go`. `appkit.NewAdapter(logger, opts...)` returns one struct that
   implements three ports. `SetText` does everything that needs no system call in plain Go,
   on both sides of the pair: it checks the context, refuses a zero byte with `*ErrBadText`,
   then calls the one function the pair provides, `setPasteboard`.
4. **The platform pair.** Two files with the functions `adapter.go` calls (`setPasteboard`,
   `openFolder`):
   - `desktop.go`, `//go:build darwin && cgo`: includes `shim_darwin.h`, turns Go strings
     into C strings (`C.CString`, freed with `defer C.free`), calls the shim and turns its
     result code into a typed error with a `switch`. It also has three helpers that only
     its own darwin tests call (`pasteboard`, `uniquePasteboard`, `releasePasteboard`);
   - `desktop_other.go`, `//go:build !darwin || !cgo`: the same two function names, each
     returning `*valobj.ErrUnsupported` (`&valobj.ErrUnsupported{Feature: "clipboard"}` for
     `setPasteboard`).

   `adapter.go` has no build tag and is compiled on both sides, so the adapter's type, its
   constructor and its own errors exist everywhere.
5. **The shim.** `shim_darwin.h` is the whole surface Go sees: plain C types and an `enum`
   of result codes (`MSCT_DESKTOP_OK`, `MSCT_DESKTOP_REFUSED`, `MSCT_DESKTOP_BAD_TEXT`), with
   a comment on each function that says who frees what. `shim_darwin.m` holds the
   Objective-C: `msct_pasteboard_set` works inside an `@autoreleasepool` and returns a code,
   never an object. The `#cgo CFLAGS: -fobjc-arc` and `#cgo LDFLAGS: -framework AppKit` lines
   stand once per package, in `window.go`; a new adapter needs them in one of its darwin
   files, with only the frameworks it uses.
6. **The thread rule.** Decide which thread may call the adapter, and write it down in the
   adapter's doc comment. AppKit's window calls check for the main thread in the shim and
   answer `*appkit.ErrNotMainThread` elsewhere. The clipboard has no such check; the overlay
   still makes the call on the main thread: `logui.go` wraps it,
   `u.onMain(func() { err = u.api.CopyEntry(ctx, first.ID) })`, and the shell sets `onMain`
   to `ebiten.RunOnMainThread`. A port the engine's goroutine calls (`Windows`, `Capture`,
   `TextRecognizer`, `Database`) must work off the main thread instead.
7. **The adapter's tests.** In the adapter's package:
   - `TestAdapterIsThePorts` assigns the adapter to a variable of each port's type, so a
     drifted method fails at compile time;
   - a test through the real system code that harms nothing:
     `TestSetTextOnAPasteboardOfItsOwn` writes to a pasteboard with a unique name;
   - a test of the real thing behind a switch: `TestSetTextOnTheClipboard` runs only with
     `MSCT_TEST_CLIPBOARD=1`;
   - on the stub side, `TestEveryCallIsUnsupportedHere` in `window_other_test.go`.
8. **The domain holder.** Nothing sits between the domain and a port: a domain object holds
   it. `domain.Desktop` takes the clipboard in its constructor
   (`NewDesktop(rules, windows, clipboard, opener, dataDir, opts...)`) and `Desktop.Copy`
   calls `d.clipboard.SetText`. What other packages see is the core port `ports.Desktop`
   in `internal/ports/core.go`. A port every production run needs is a constructor argument;
   an optional one is a `WithX` option.
9. **The domain's fake.** `fakeClipboard` in `internal/core/domain/desktop_test.go` keeps
   the texts it was given and returns the error it was told to. Hand-written, in the
   package's own test file; no mocking library.
10. **The inbound side.** If the overlay or a hotkey must reach it, that is a method on
    `ports.API` and on `adapters/api` (`CopyEntry` builds the line through `ports.Logbook`
    and calls `desktop.Copy`; it answers `*valobj.ErrNilDomain` when the desktop was not
    wired). The list of places is in [add a command](add-a-command.md), steps 2 to 4.
11. **Wiring.** `cmd/msct/main.go` is the only place that names the adapter. It builds the
    outbound adapters first and gives each to a variable of the port's type:

    ```go
    appkitAdapter := appkit.NewAdapter(logger)
    var clipboard ports.Clipboard = appkitAdapter
    ```

    then the domain (`domain.NewDesktop(rules, windows, clipboard, opener, cfg.DataDir, …)`),
    then the inbound adapter (`api.WithDesktop(desktop)`).
12. **The stand-in for the tools.** A tool that runs the engine without the real system needs
    another implementation of the port. `adapters/replay` stands in for `Windows`, `Capture`
    and `Clock`, and `adapters/textfile` for `TextRecognizer`. The clipboard has none,
    because no tool wires a `Desktop`: `tools/shot` fakes the whole `ports.API` instead. A
    port the look itself uses will need one, or `tools/replay` cannot run.
13. **The documents.** The port in [ports](../reference/ports.md), the adapter in
    [the adapters](../subsystems/adapters.md), and the port lists in `CLAUDE.md` and
    `docs/architecture.md`.

## Checks

```
task build && task vet && task test && task fmt
task arch                  # the dependency rule
GOOS=linux go vet ./...    # the stub side of every pair
```

The last two are the ones this change is most likely to fail.

- `task arch` runs `tools/arch.sh`. It fails when `internal/core` reaches an adapter, the
  overlay, the engine, Ebitengine or cgo; when `entity` or `valobj` import anything but the
  standard library; when `internal/pixel` does more than it may; and when anything under
  `internal/` imports an adapter. Only `cmd/` and `tools/` may.
- `GOOS=linux go vet ./...` compiles the `!darwin || !cgo` side. A function added to
  `desktop.go` and not to `desktop_other.go` passes every test on the Mac and fails here.

## Mistakes this code base makes easy

- **A bare `go build`.** The owner's Go env file pins `GOOS=linux`, which also switches cgo
  off: the build succeeds and contains no macOS adapter at all. Use the tasks, or prefix
  `GOOS=darwin`.
- **A sentinel error.** `errors.New` and `fmt.Errorf` are not used anywhere. Callers match
  with `errors.As` on the struct type.
- **Returning the system's object.** The shim returns codes and `malloc`'d C strings; the Go
  side frees them. Nothing from Objective-C crosses the header.
- **A test that touches the owner's machine.** The clipboard test and the Finder test are
  off unless `MSCT_TEST_CLIPBOARD=1` or `MSCT_TEST_OPEN=1` is set, and the default test
  writes to a pasteboard of its own. Follow that for anything a user would notice.
- **Importing the adapter where it is convenient.** `internal/overlay` and `internal/engine`
  see ports only. If the overlay needs the new thing, it gets it through `ports.API`.
- **A network call.** msct makes none, and no adapter may add one. See `CLAUDE.md`, "Limits".
- **A shared shim.** Each macOS adapter owns its `shim_darwin.h` and `shim_darwin.m`, so it
  links only its own frameworks. Do not reach into another adapter's shim.

## See also

- [The adapters](../subsystems/adapters.md) and `docs/architecture.md`.
- [Ports](../reference/ports.md) and [errors](../reference/errors.md).
- [Conventions](../guides/conventions.md) and [testing](../guides/testing.md), which lists
  the tests that need the game or a permission.
- [Add a command](add-a-command.md): the inbound half.
