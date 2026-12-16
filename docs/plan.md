# msct → MapleStory Classic EXP tracker overlay (Go, macOS first, hexagonal)

## Context

msct is being repurposed. Today the repo holds an uncommitted Go/Bubble Tea terminal for
Free Market prices. It will be removed, and `msct` becomes a standalone always-on-top
overlay that reads the game screen and shows EXP/hr, mesos/hr, time to level and a per-map
farming log.

The code is organised as a **hexagonal architecture**: one `internal/ports` package, a core
split into `entity / valobj / domain`, one package per adapter, and a `main.go` that wires
outbound adapters → domains → inbound adapters. **There is no `core/service` layer**.
Domain objects hold the secondary ports themselves.

Decisions already made with the owner:

| Topic | Decision |
|---|---|
| Existing code | Delete `cmd/ internal/ docs/ go.mod go.sum` with **no copy** (it is untracked, so this is permanent) |
| Architecture | Hexagonal, without `core/service` (its work lives in the domain) |
| Display | Native overlay window only, no TUI |
| Platform | macOS first; Windows next (Phases 17 to 25): new pure-Go adapters, shared plain-Go packages moved out of the macOS adapters, and per-system wiring |
| GUI toolkit | Ebitengine |
| Text OCR (map name, class) | Apple Vision on macOS; Windows.Media.Ocr on Windows (Phase 22) |
| Readers | EXP (number and %-only bars with the level badge), mesos, map name + per-map log, party size, potions |

Out of scope, each with what the user loses:

- Every network feature (run sharing, health reports, update check, bug-report upload).
  msct sends nothing anywhere.
- 15-minute "runs", which exist only to be shared with a website. The 5-minute log lines
  stay.
- Shadow mode (two readers compared side by side) and the legacy template readers for EXP
  digits and mesos (`digits.npz`, learned mesos digits). Effect: no second opinion when the
  font-drawing reader is unsure; it waits instead.
- Tesseract. Text is read by Apple Vision on macOS and Windows.Media.Ocr on Windows
  (Phase 22).

## Facts the plan rests on

- **This machine:** macOS 26.7.3, SDK 26.5, Command Line Tools clang 21. ScreenCaptureKit,
  Vision, AppKit and Carbon are present. Go 1.27; the Go env file sets `GOOS=linux`, which
  also turns cgo off. `GOOS=darwin` restores `CGO_ENABLED=1`. **Every go command here is
  prefixed `GOOS=darwin`**.
- **The game window has not been inspected yet.** Only Nexon's `MapleStory Launcher.app` and
  its bundled Wine processes have been seen running. The first rule to try matches the
  window by owner or title containing "maplestory" minus a deny-list, and expects Nexon's
  client to sit above the menu bar's window layer. Phase 1 confirms or replaces that rule on
  this machine.
- **Capture:** the simple call is `CGWindowListCreateImage`, which the SDK marks obsoleted
  in macOS 15, so cgo cannot call it. The symbol is still exported, so it stays available as
  a `dlsym` fallback. The plan's main path is ScreenCaptureKit.
- **The readers are pure functions over a picture.** The game draws its UI on a 1024×768
  design area in bitmap fonts and scales it bilinearly; numbers are read by
  rendering the game's own font at the window's scale and correlating with the pixels. That
  is domain logic with no I/O and needs no OpenCV. Only map name and class are free text.
- **Only the EXP digit reader fits its own scale.** Mesos, party, badge and potion readers
  take the UI scale from the *client area's height* (`max(1, h/768)`), so a title bar or
  window shadow in the picture breaks them. The picture must be exact client-area pixels.
- **The real test frames mostly prove the legacy readers.** `inventory_gh*.png` suits the
  legacy mesos reader, the `party_row_*` cut-outs make the party reader answer "unclear"
  by design, and `status_gh*.png` tests the class name, not the level badge. The newer
  readers are proven on synthetic scenes made by test-scene generators.
- **Ebitengine v2.10.7:** `SetWindowFloating`, `SetWindowDecorated`,
  `SetWindowMousePassthrough`, `SetWindowPosition/Size`, `SetRunnableOnUnfocused`,
  `RunOnMainThread`, `RunGameOptions{ScreenTransparent, InitUnfocused}`. One window only.
  On macOS it sets a regular activation policy, its window can become key (a click
  activates msct), `SetWindowFloating` always resets the level to 3, `SkipTaskbar` is
  Windows-only, and `Update`/`Draw` run off the main thread. Pixels cannot be read back
  without a running game loop.
- **Licences:** this repo is AGPL-3.0. MIT-licensed material carries the MIT notice;
  Manrope is OFL. The EXP table is public game information; `maps.txt` and the potion
  prices come from meowdb. Outcome (see "Decisions and corrections since approval"): the
  EXP table is included; `maps.txt` and the potion prices are not shipped.

## Architecture

### The hexagon

```
        DRIVING (primary)                       CORE                       DRIVEN (secondary)

 internal/overlay ─► ports.API ─────► adapters/api ──┐ commands
 adapters/carbon  ─► ports.API (hotkeys)             ▼
                                              internal/engine  (one goroutine owns all core state)
                                                     │ ports.Watcher
                                              adapters/watcher
                                                     ▼
                                               core/domain ──────────► ports.Windows        ──► adapters/quartz
                                               (readers, trackers,     ports.Capture        ──► adapters/screencapturekit
                                                journal, game window,  ports.TextRecognizer ──► adapters/vision
                                                text reader, logbook,  ports.Database       ──► adapters/sqlite
                                                settings, desktop)     ports.Clipboard/Opener ► adapters/appkit
 internal/overlay ─► ports.OverlayWindow ────────────────────────────────────────────────────► adapters/appkit
                                                                       (Windows+Capture)    ──► adapters/replay (PNG folder)
```

Flow: inbound adapter → domain → secondary port. Nothing sits between the domain and a port.

Dependency rule, checked every phase:

- `core/entity` and `core/valobj` import only the standard library.
- `internal/pixel` is a pure helper library outside the core. It imports only the standard
  library and `core/valobj` (the image types it operates on), and has no cgo.
- `core/domain` imports only the standard library, `ports`, `entity`, `valobj` and
  `internal/pixel`, the one sibling package the core may use. No cgo anywhere in core.
- Adapters import `ports`, `core/entity` and `core/valobj` (and `internal/pixel` if they need
  image maths). Nothing imports an adapter except `cmd/` and `tools/`.

### Threading model

- **The engine goroutine is the only owner of the stateful domain objects**: `Screen`,
  `GameWindow`, `TextReader`, `Session` and `Journal`. No mutexes in the core, and no lock
  is ever held across a port call.
- **Three domain objects are stateless** (they hold only a port) and are therefore safe to
  call from the UI thread: `Logbook` (read log rows), `Settings` (typed get/save) and
  `Desktop` (list windows, copy text, open the data folder).
- The UI never touches a domain object. Writes are `valobj.Command` values submitted to the
  engine's mailbox (`Start`, `Pause`, `Reset`, `SetLevel`, `SelectArea`, `RenameMap`,
  `SetNote`, `DeleteEntry`, `ApplySettings`). The engine runs them between looks, stamped
  with its own clock, so they take effect within one frame, not one look.
- Reads are immutable copies the engine publishes after every look and command through an
  atomic pointer (`Board`): the `Snapshot` and the last capture view. Log rows are read from
  SQLite through `Logbook`.
- Ebitengine owns the main thread. AppKit calls (window level, activation policy,
  pasteboard) run through `ebiten.RunOnMainThread`. ScreenCaptureKit and Vision completion
  handlers are bridged with a semaphore and a timeout on the engine goroutine.
- SQLite: WAL, `busy_timeout`, one write connection. The engine writes log rows; the UI
  thread writes settings.
- **Shutdown:** `Update` returns `ebiten.Termination` when the context is cancelled or the
  window closes → cancel the context → wait for the engine → the engine flushes the open
  log stretch through `Watcher.ProcessStop` → close the database.
- **Containment:** each reader part runs under a `recover` that turns a panic into
  `*valobj.ErrPartFailed{Part}` and pauses that part; the engine also recovers around a
  whole look and retries after 5 s.

### Project layout

```
cmd/msct/main.go                    composition root: the overlay app (-headless prints instead of drawing)
internal/
  ports/
    core.go                         domain interfaces
    primary.go                      API, Watcher, Mailbox
    secondary.go                    Windows, Capture, TextRecognizer, Database, DatabaseTx, OverlayWindow, Clipboard, Opener, Clock
  core/
    entity/                         things with identity or catalogue data
    valobj/                         value objects (incl. raw image types), commands, results, typed errors
    domain/                         the rules: readers, trackers, journal, and the objects that hold the secondary ports
  pixel/                            pure image maths over valobj image types (used by the domain; no I/O, no cgo)
  adapters/
    api/adapter.go                  inbound: ports.API (commands to the mailbox, reads from the board)
    watcher/adapter.go              inbound: ports.Watcher (look, command, stop)
    carbon/                         inbound: global hotkeys calling ports.API (Phase 9)
    quartz/                         outbound: window list, frontmost app, Screen Recording permission
    screencapturekit/               outbound: window-alone capture
    vision/                         outbound: text recognition
    appkit/                         outbound: overlay window level and activation, pasteboard, open folder
    sqlite/                         outbound: log and settings; migrations/*.sql
    replay/                         outbound: Windows + Capture served from a folder of PNGs
  engine/                           look loop + mailbox; drives ports.Watcher; owns the clock
  overlay/                          Ebitengine delivery: views + kit/ (widgets); uses ports.API and ports.OverlayWindow
  config/                           config.New(config.WithX()...) from env, typed errors
  logs/                             slog handler
assets/                             embed.go + game font JSON, maps.txt, potion table, party shapes, filter bar, Manrope, NOTICE.md
tools/{doctor,capture,readframe,replay,npz2png}/main.go     Go dev tools
tools/parity/                       dev-only Python: writes goldens and test scenes (not part of the build)
docs/                               architecture.md, reading.md, rules.md
testdata/{frames,synth,golden}/     test frames, generated scenes, recorded answers
```

### What goes where

| Package | Contents |
|---|---|
| `core/entity` | `Window`, `Entry` (log line), `Settings`, `Level` table (`DefaultLevels()`), `GameMap`, `Job` (`DefaultJobs()`), `PotionItem`, `ExpFont`, `GlyphFont`, `BadgeFont`, `PartyShape`, each with a `Parse…([]byte)` constructor |
| `core/valobj` | Images: `Frame` (**client-area game pixels, sRGB, BGRA**, with capture scale), `Gray`, `Plane`. `Rect`, `Layout`, `ExpReading`, `MesosLook`, `PartyLook`, `BarLook`, `PotionLook`, `FilterState`, `Reading` (one look), `Snapshot`, `CaptureView`, `Command`, `ObserveResult`. Errors: `ErrNoWindow`, `ErrMinimized`, `ErrNoPermission`, `ErrBarNotFound`, `ErrUnclear`, `ErrPartFailed`, `ErrNoSetting`, `ErrUnsupported` |
| `internal/pixel` | HSV/value; 8-connected components with stats; bilinear sample/remap; area and cubic resize; Gaussian blur; integral image; unit-row correlation |
| `core/domain` | **Readers:** `ExpFinder`, `ExpDigits`, `LevelBadge`, `MesosBox`, `GlyphRun`, `MapName`, `JobName`, `PartyBars`, `PotionBar`, `FilterWatch`, `UILayout`, `Screen` (one look: spots, cadence, part guards). **Tracking:** `ExpTracker`, `MesoTracker`, `PotionTracker`, `Session`, `Journal`, `Levels`, `Maps`. **Composition:** `Watch` (screen → session → journal → board), `Board`, `Rules` + `DefaultRules()` for every threshold |
| `core/domain` (port holders) | `GameWindow` over `Windows` + `Capture`: find the window, **one capture per look**, crop title bar and shadow to the client area, normalise units, cache permission state. `TextReader` over `TextRecognizer`: batch images, timeout, 60 s pause after a failure. `Journal` over `Database`: writes entries, with transactions for rename/merge. `Logbook` over `Database`: reads entries. `Settings` over `Database`: typed key/value. `Desktop` over `Windows`, `Clipboard`, `Opener` |
| `adapters/api` | `Start`, `Pause`, `Reset`, `SetNoReset`, `SetLogRun`, `SetLevel`, `SelectArea`, `PickWindow`, `RenameMap`, `SetNote`, `DeleteEntry` → mailbox. `Snapshot`, `LastCapture` → `Board`. `Entries` → `Logbook`. `Settings`, `SaveSettings` → `Settings`. `Windows`, `CopyEntry`, `OpenDataFolder` → `Desktop` |
| `adapters/watcher` | `ProcessLook`, `ProcessCommand`, `ProcessStop` over `ports.Watch` |
| `adapters/quartz` | `CGWindowListCopyWindowInfo` (list, match, frontmost), `CGPreflight/RequestScreenCaptureAccess` |
| `adapters/screencapturekit` | `SCContentFilter(desktopIndependentWindow)` + `SCScreenshotManager`, configured `showsCursor=NO`, `ignoreShadowsSingleWindow=YES`, `colorSpaceName=sRGB`, BGRA, explicit `captureResolution` |
| `adapters/vision` | `VNRecognizeTextRequest` (accurate, no language correction) |
| `adapters/appkit` | `NSWindow` level and collection behaviour, activation policy, `NSPasteboard`, open folder |
| `adapters/sqlite` | `modernc.org/sqlite`; `entries`, `aliases`, `kv`; `PRAGMA user_version` migrations; `Backup(ctx)` with directory and keep-7 as adapter options |
| `engine` | `NewLookEngine(watcher, logger, WithTick(1500ms), WithClock(c))`; `Run(ctx)`; implements `ports.Mailbox` |
| `overlay` | `NewOverlay(api, window, logger, opts...)`; views full/square/wide/bar, log panel, settings, capture viewer |

### Ports (first cut; each phase lists the ones it makes real)

```go
// primary.go
type API interface {            // adapters/api; called by internal/overlay and adapters/carbon
    Start(ctx context.Context) error
    Pause(ctx context.Context) error
    Reset(ctx context.Context) error
    Snapshot(ctx context.Context) (*valobj.Snapshot, error)
    Entries(ctx context.Context) ([]entity.Entry, error)
    // … the rest of the table above
}
type Watcher interface {        // adapters/watcher; called only by internal/engine
    ProcessLook(ctx context.Context, now time.Time) error
    ProcessCommand(ctx context.Context, cmd valobj.Command, now time.Time) error
    ProcessStop(ctx context.Context, now time.Time) error
}
type Mailbox interface {        // internal/engine; used by adapters/api
    Submit(ctx context.Context, cmd valobj.Command) error
}

// secondary.go
type Windows interface {
    List(ctx context.Context) ([]entity.Window, error)
    Find(ctx context.Context, match valobj.WindowMatch) (*entity.Window, error)   // *valobj.ErrNoWindow
    Frontmost(ctx context.Context) (*entity.Window, error)
    ScreenAccess(ctx context.Context, request bool) (bool, error)
}
type Capture interface {
    Window(ctx context.Context, id uint32) (*valobj.Frame, error)
}
type TextRecognizer interface {
    ReadLines(ctx context.Context, images []valobj.Gray) ([]string, error)
}
type OverlayWindow interface {  // main thread only; called by the overlay shell
    Raise(aboveLayer int) error
    SetActivation(accessory bool) error
}
type Database interface {
    NewTransactionAdapter(ctx context.Context) (DatabaseTx, error)
    Entries(ctx context.Context) ([]entity.Entry, error)
    SaveEntry(ctx context.Context, e *entity.Entry) error
    DeleteEntry(ctx context.Context, id int64) error
    GetSetting(ctx context.Context, key string) (string, error)   // *valobj.ErrNoSetting
    SetSetting(ctx context.Context, key, value string) error
    Backup(ctx context.Context) error
    Close() error
}
type Clock interface { Now() time.Time }   // injected into the engine only

// core.go: one interface per domain object, e.g.
type ExpReader interface {
    Find(frame *valobj.Frame, hint valobj.Rect) (valobj.Layout, bool)
    Read(frame *valobj.Frame, lay valobj.Layout) (valobj.ExpReading, bool)
}
type GameWindow interface { Frame(ctx context.Context) (*valobj.Frame, error); Pick(match valobj.WindowMatch) }
type TextReader interface { ReadLines(ctx context.Context, images []valobj.Gray, now time.Time) ([]string, error) }
type Logbook    interface { Entries(ctx context.Context) ([]entity.Entry, error) }
type Settings   interface { Load(ctx context.Context) (*entity.Settings, error); Save(ctx context.Context, s *entity.Settings) error }
type Desktop    interface { Windows(ctx context.Context) ([]entity.Window, error); Copy(ctx context.Context, text string) error; OpenDataFolder(ctx context.Context) error }
type Screen  interface { Look(ctx context.Context, now time.Time) (*valobj.Reading, error) }
type Session interface { Observe(r *valobj.Reading, now time.Time) valobj.ObserveResult; Start(now time.Time); Pause(now time.Time); Reset(); Snapshot(now time.Time) valobj.Snapshot }
type Journal interface { Tick(ctx context.Context, s valobj.Snapshot, now time.Time) error; Flush(ctx context.Context, now time.Time) error }
type Board   interface { Publish(s *valobj.Snapshot, c *valobj.CaptureView); Snapshot() *valobj.Snapshot; Capture() *valobj.CaptureView }
type Watch   interface { HandleLook(ctx context.Context, now time.Time) error; HandleCommand(ctx context.Context, cmd valobj.Command, now time.Time) error; HandleStop(ctx context.Context, now time.Time) error }
```

The core takes time only as `now` arguments; nothing in `core/` calls `time.Now()`, so
replay is deterministic.

### Composition root (`cmd/msct/main.go`: outbound adapters, domains, inbound adapters, runtime + delivery)

```go
// outbound adapters
var windows ports.Windows          // quartz.NewAdapter(logger)
var capture ports.Capture          // screencapturekit.NewAdapter(logger)
var text ports.TextRecognizer      // vision.NewAdapter(logger)
var database ports.Database        // sqlite.NewAdapter(ctx, logger, sqlite.WithPath(…), sqlite.WithBackups(dir, 7))
appkitAdapter := appkit.NewAdapter(logger)   // ports.OverlayWindow, ports.Clipboard, ports.Opener

// domains
rules := domain.DefaultRules()
levels := domain.NewLevels(entity.DefaultLevels())
gameWindow := domain.NewGameWindow(rules, windows, capture)
textReader := domain.NewTextReader(rules, text)
exp := domain.NewExpReader(rules, expFont)                 // fonts parsed from assets.FS, injected
mapName := domain.NewMapName(rules, textReader, domain.NewMaps(maps))
screen := domain.NewScreen(rules, gameWindow, exp, mapName /* level, mesos, party, potions, filter */)
session := domain.NewSession(rules, levels)
journal := domain.NewJournal(rules, database)
board := domain.NewBoard()
watch := domain.NewWatch(screen, session, journal, board)
logbook := domain.NewLogbook(database)
settings := domain.NewSettings(database)
desktop := domain.NewDesktop(windows, appkitAdapter, appkitAdapter, cfg.DataDir)

// inbound adapters
var watcher ports.Watcher = watcherad.NewAdapter(logger, watcherad.WithWatch(watch))
ngin := engine.NewLookEngine(watcher, logger, engine.WithTick(cfg.Tick))
var api ports.API = apiad.NewAdapter(logger, apiad.WithMailbox(ngin), apiad.WithBoard(board), apiad.WithLogbook(logbook), apiad.WithSettings(settings), apiad.WithDesktop(desktop))

// runtime + delivery
done := make(chan struct{}); go func() { defer close(done); ngin.Run(ctx) }()
err := overlay.NewOverlay(api, appkitAdapter, logger).Run(ctx)   // Ebitengine owns the main thread
cancel(); <-done; database.Close()
```

### Conventions

- Constructors are plain functions; optional dependencies are functional options
  (`type Option func(*Adapter)`, `WithX`). Adapters are `Adapter` + `NewAdapter` in `adapter.go`.
- Every error is a typed struct (`ErrXxx` with `Error()` and `Unwrap()`); no `errors.New`,
  `fmt.Errorf` or sentinel variables. Domain-visible ones live in `valobj`.
- Tunables live in `domain.Rules`; production wires `DefaultRules()`. Catalogues and fonts
  are injected (`domain.NewLevels(entity.DefaultLevels())`), never looked up globally.
- Go style: range by index (`for i := range xs`); no package-level variables except
  `//go:embed`; one return value plus an optional `error` or comma-ok `bool`, anything more
  in a result struct. Exempt: methods whose signature a third-party interface fixes
  (`ebiten.Game.Layout`).
- Platform pairs: `x.go` with `//go:build darwin && cgo` and `x_other.go` with
  `//go:build !darwin || !cgo` returning `*valobj.ErrUnsupported`. Each macOS adapter owns
  its own small `shim_darwin.{h,m}`.
- Tests: `testify` `assert`/`require`; hand-written `fakeXxx` types in the package's own
  `_test.go` files.
- Config comes from env through `config.New(config.WithDataDir(), config.WithTick(), …)`
  (`MSCT_DATA_DIR`, `MSCT_TICK`, `MSCT_LOG_LEVEL`). User settings are stored through
  `domain.Settings`.
- There is no `core/service`: a domain object takes the secondary ports it
  needs in its constructor (`domain.NewJournal(rules, database)`), and tests fake the port.
- No commits are made unless the owner asks.

Data lives in `os.UserConfigDir()/msct/` (`~/Library/Application Support/msct/`):
`overlay.db`, `overlay.log`, `frames/`, `backups/`. Window position, shape, opacity,
settings and remembered reader spots persist across launches; session numbers start from
zero each launch. The old terminal's files under `~/.config/msct` and
`~/.local/share/msct` are never opened or deleted.

### Proving the readers: parity (mandatory from Phase 2)

The thresholds only mean something if the Go maths matches OpenCV's, and the real test
frames do not exercise the newer readers. So a dev-only script, `tools/parity/` (Python,
run from a throwaway virtualenv against a pinned checkout; never part of the Go build or
CI), writes three kinds of committed test data:

1. `testdata/golden/pixel/`: inputs and OpenCV outputs for every `pixel` operation
   (`INTER_AREA`, `INTER_LINEAR` remap, cubic resize, HSV, Gaussian blur, connected components).
2. `testdata/synth/`: scenes from the pinned test-scene generators (the mesos box, the
   party list, the potion slot, the level badge, the bar with only a percentage) as PNG
   plus the recorded answer. These are the acceptance suite for the mesos, party, badge and
   potion readers, and they are not drawn by msct's own renderer.
3. `testdata/golden/readers.json`: the recorded answer of each pinned reader on each real
   fixture in `testdata/frames/`, used as the expected value (including "unclear").

Go tests then run hermetically from the committed files.

---

## How the plan is executed: one sub-agent per phase

The owner asked for each phase to be implemented by a sub-agent. The main session
orchestrates and verifies; it does not write the phase's code itself.

- **One phase, one sub-agent, in order.** Phases build on each other, so they run
  sequentially, never in parallel. The next one starts only after the current phase's exit
  criteria have been checked.
- **The brief** each sub-agent gets is self-contained: the plan file path and the phase to
  build, the phase's exit criteria, the architecture sections that bind it (dependency
  rule, threading model, conventions), the `GOOS=darwin` rule, and the limits: work only
  inside this repo, no commits, no network calls from the built program, nothing sent
  anywhere, no changes to files outside the repo.
- **The sub-agent reports** the files it changed, the commands it ran with their output,
  each exit criterion as met / not met / needs the owner, and anything it deviated from or
  could not verify.
- **The main session then verifies independently**: reruns `vet`, the tests and `task arch`,
  reads the diff against the plan, and sends defects back to the same sub-agent before moving on.
- **Gates that need the owner** stop the run with a short report, because no agent can do
  them: granting Screen Recording permission, having the game open for `tools/doctor`,
  harvesting and hand-labelling frames, the live sessions in the Phase 1, 3, 4 and 6–9
  exits, and any Phase 1 stop condition or fallback decision.
- **Phase 0's deletion** is already confirmed by the owner (delete with no copy). It is the
  only destructive step in the plan. Phase 0 also copies this plan to `docs/plan.md` so
  every later sub-agent reads it from the repo.
- Running `tools/parity` needs a Python virtualenv with the pinned checkout's
  requirements. The Phase 2 sub-agent sets it up in the session scratch directory, not in
  the repo.

## Decisions and corrections since approval

This section wins over any older wording elsewhere in the plan.

**Phase 0 is done** (verified by the main session: build, vet, tests, fmt, arch, Linux vet).

Owner decisions:

- **The EXP table is included** as `entity.DefaultLevels()`. It is public game information
  and carries no meowdb credit.
- **`assets/maps.txt` is not shipped** and **potion prices are zeroed** in
  `assets/potion_table.json`, because meowdb's reuse policy asks for permission before a
  whole catalogue is republished. Consequences for later phases:
  - Phase 7: `Maps` works with an empty list (names are used as read; an unlisted name is
    accepted only when every image variant agrees; towns are unknown). Its tests use a
    small list written in the test, not `maps.txt`.
  - Phase 8: table default prices are 0; the user types prices in through settings.

Corrections found while building Phase 0:

- **`entity` and `valobj` cannot import each other** (both are standard-library only).
  `entity.Window` carries its bounds as plain numbers; `valobj.Command` carries no entity.
  `CommandApplySettings` has no payload: it tells the engine to re-read settings through
  `domain.Settings`.
- **Commands:** the full set is the union of the threading-model list and the API table
  (12 kinds, in `valobj/command.go`). `ports/core.go` cannot execute most of them yet;
  each phase adds the methods its commands need (`Session.SetLevel`, `Screen.SelectArea`,
  the `Journal` rename/note/delete/log-run methods).
- **API signatures in `ports/primary.go` beyond the plan's sketch are first guesses**
  (`RenameMap`, `SetNote`, `CopyEntry`, `PickWindow`, …), as are `DatabaseTx`,
  `Clipboard.SetText` and `Opener.Open`. The phase that makes one real may change it.
- **`ports.Capture.Window` returns the whole captured window** as a `valobj.Frame`. Only
  `domain.GameWindow.Frame` promises client-area pixels: it crops what the adapter returns.
  Phase 1 measures the inset and records it; Phase 3 builds the crop.
- **`TextRecognizer.ReadLines` returns one string per image**, in order, empty when nothing
  was read.
- **`task arch` detects cgo as `runtime/cgo`**, since `go list -deps` never prints `C`.
- **Dependencies are added by the phase that first imports them**: Ebitengine in Phase 1,
  `modernc.org/sqlite` in Phase 4.
- `exp_win-1024x768.png` and `exp_win-1280x720.png` are byte-identical.

**Phase 1 is built** (verified by the main session: all checks, plus `doctor` on the live
game). What it measured on the owner's machine, which later phases must build on:

- **The game window:** owner `MapleStory Classic World`, title `MapleStory`, **layer 26**,
  a normal 28 pt macOS title bar. The match rule finds it;
  `maplestory launcher` was added to the deny-list. The overlay is raised to layer 27.
- **The client draws at backing pixels.** On the 2x display a 1366x768 pt client area is
  captured as **2732x1536 px** under a 56 px title bar, with `SCCaptureResolutionBest` and
  an exact 2.0 ratio (nothing resampled). So wherever this plan says "the cropped height
  equals the game's configured resolution", read **configured resolution × backing scale**:
  the UI scale from height is 2.0 here and EXP digits are about 14 px tall.
- **Edges for the Phase 3 crop:** the leftmost pixel column is the black window border, the
  first three client rows under the title bar are darkened, and the rounded bottom corners
  are transparent (12 px on the last row). The EXP bar is clear of all of them.
- **Capture cost:** median about 18 ms, worst about 20 ms; no cached `SCStream` needed. It
  works from a plain CLI process, and Screen Recording did not need a terminal restart.
- **`Windows.List` includes off-screen windows**; `Find` prefers on-screen matches and falls
  back to the largest off-screen one, so the domain can tell hidden from missing. Capture
  works while the game is not on screen.
- **Vision:** class names read at 36, 48 and 60 px. A map name read correctly from a 15 px
  line at all three sizes; from a 30 px line (2x capture) only the 36 px upscale kept a
  trailing `<3>`. Phase 7's variants should include the smaller upscales and the half-size
  picture. About 70 ms per image.
- **New shared types:** `valobj.ErrTimeout`, `valobj.ErrPlatform`,
  `valobj.DefaultWindowMatch()` (the full rule: whole-name deny-list, layer limits, minimum
  size). `overlay.NewOverlay(window, logger, opts...)` takes no `api` until
  Phase 4. The capture adapter has `Close`, to be called at shutdown.
- **Idle overlay CPU is 3.6% of one core**, above the ~3% target: Ebitengine ticks at 60 Hz
  even when nothing is drawn. Accepted for now; Phase 9's performance pass revisits it
  (the deprecated event-driven mode is the known lever, and needs a drag test).
- **Ebitengine:** the window is not yet visible at the first `Update`, so `Raise` must not
  filter on visibility.

Still open from Phase 1, owner at the screen: the overlay visibly above the game in each
display mode, what a click on the overlay does to the game's focus, and whether the game
window leaves the screen when another app is in front. None of these affects Phase 2 or 3.

**Phase 2 is built** (verified by the main session: all checks, the six real fixtures, a
live frame checked by eye against the reader's answer). What later phases must know:

- **Results:** all six `exp_*` fixtures read 68601 [71.68%] at blur 0; `filtered_exp`
  already reads 14503 [6.03%]; 192 shrunk/enlarged/blurred/noised variants gave 116 right,
  76 declined, **0 wrong**. All the thresholds are unchanged in `DefaultRules()`.
- **Live frames:** 30 of 30 read to their label at blur 0, but they all show one value
  (nobody was playing). **Still open: frames with distinct EXP values from the owner.**
- **Thin margin on the owner's game:** the live line score is 0.889 against the 0.85
  threshold. The game shows its interface block-doubled at UI scale 2.0, while the reader
  draws the font bilinearly; drawn block-doubled bars score 0.895 to
  0.910, bilinear ones 0.987 or more. Nothing was tuned. **Added to Phase 5:** a
  block-doubled (nearest-neighbour) drawing of the font, tried when the fitted scale is
  within 0.5% of a whole number of 2 or more, proven on its own drawn scenes and on live
  frames, with every threshold kept.
- **Interfaces:** `ExpReader.Find(frame, area)` searches only `area` (empty = whole frame)
  and answers in frame pixels; the search policy (strip, remembered box, whole window,
  re-search after misses) is Phase 3's `Screen`. `UILayout.SearchStrip(w, h)` gives the
  bottom 22%. `ports.Levels` exists. `ExpReading` carries `Digits`, `DigitScore`, `Lead`,
  `LabelScore`, `Blur`, `Scale`. `domain.NewLevels(rules, table)` takes `Rules` first.
- **`ExpReading.Scale` lies on a 1.005^k grid** (2.0002 for a true 2.0), so the Phase 3
  scale cross-check needs a tolerance of at least 0.5%.
- **Cost:** a look on 2732x1536 is about 16 ms, nearly all of it the strip search; a
  remembered box makes a look under 1 ms. An `ExpReader` belongs to one goroutine.
- **Test data as built:** `testdata/golden/pixel/` (OpenCV outputs from msct's own script)
  and `testdata/synth/exp/` (msct's own OpenCV-drawn bars). `testdata/golden/readers.json`
  was not produced; expected values come from the pinned checkout's test source. Wherever
  this plan says parity runs the pinned generators or that `testdata/synth` is generated by
  them, that holds from Phase 5 on: the owner has allowed the generators to be run with the
  network blocked (see below).
- `task test` takes about 75 s (domain 33 s under the race detector; `tools/readframe`
  40 s when `./frames/` holds labelled captures).

**Phase 3 is built** (verified by the main session: all checks, both committed replays, a
replay of the live captures). What later phases must know:

- **Results:** the tracker covers twelve EXP outlier/dying checks and a random misread
  check; over 36,000 randomised looks the gain equals the truth two clean
  reads after any misread. `testdata/replay/session-1x` replays to its hand-worked total
  (3,470 EXP, one level-up, an idle pause); the 30 live captures replay to
  32813 [3.02%] with the crop measured at 56 rows.
- **Still open, owner with the game running:** a live `msct -headless` run, and the hand
  calculation from two screenshots with a real gain (the game was closed when Phase 3 ended).
- **The scale cross-check cannot catch a missed crop on the owner's machine**: an
  uncropped 2732x1592 frame still reads the bar at 2.0, a valid whole step. It only catches
  non-integer scales. Crop correctness rests on `domain.ClientArea.Measure` and its tests.
  A geometry problem is reported in `Reading.FrameErr` and `Snapshot.Detail`; it does not
  stop EXP tracking, and **every reader from Phase 5 on must skip when `FrameErr` is set**.
- **Engine:** `engine.NewLookEngine(watcher, logger, WithTick, WithClock, …)`, `Run(ctx)
  error` on its own goroutine; it is the `ports.Mailbox`; `Submit` returns
  `*engine.ErrStopped` after shutdown. Commands left in the mailbox run before the single
  `ProcessStop`. The session does not start by itself except with `-headless`.
- **Commands:** `Watch.HandleCommand` handles Start, Pause, Reset and PickWindow; every
  other kind returns `*valobj.ErrBadCommand` until its phase adds it.
- **Board:** `Snapshot()` and `Capture()` are nil before the first publish; a command
  publishes too.
- **Snapshot:** read `ExpRead`, `ExpPerHourKnown`, `ExpPerHourRecentKnown` before showing
  numbers; `ToLevel == 0` means unknown; `Detail` may hold a second line after `\n`.
- **Signatures as built:** `domain.NewLevels(rules, table)`; `NewScreen` also takes
  `levels`; part errors live in the `Reading` (`ExpErr`, `FrameErr`), and `Screen.Look`
  returns an error only when there is no frame; `Session.Observe(nil, now)` runs the idle
  rule. `domain.NewNoJournal()` is wired until Phase 7.
- **New package `internal/headless`:** a `ports.Watcher` decorator that prints one line per
  look, shared by `cmd/msct -headless` and `tools/replay`.
- **Phase 5 seam:** `Session.Observe` does not feed a %-only reading yet; `ExpTracker`'s
  doc marks where `ObservePercent` goes.
- The overlay's layer still comes from `gameLayer()` in `main.go` asking `ports.Windows`
  directly; Phase 4 moves it behind `ports.API`/`Desktop`.
- `task test` takes about 2.5 minutes.

**Phase 4 is built** (verified by the main session: all checks, and the `tools/shot`
pictures of the full card, wide shape, settings and game-missing state looked at). What
later phases must know:

- **Built:** `adapters/sqlite` (pure Go, WAL, `user_version` migrations, `Backup` keep-7),
  `adapters/api`, `domain.Settings`, `domain.Desktop`, `domain.Logbook`, clipboard and
  opener in `adapters/appkit`, and the real overlay: four shapes, settings, View capture,
  Select area (a drag on the capture picture), Pick window, all in one window.
- **Still open, owner with the game running:** the manual session (Start, grind, Pause,
  Reset, shapes, drag, settings, Select area, Pick window, close and relaunch). No real
  mouse or keyboard input was ever sent by an agent, so dragging and typing are proven only
  by unit tests and a scripted smoke test.
- **`tools/shot`** runs the overlay over a scripted fake `ports.API`, captures msct's own
  window and writes pictures under `./frames/shots/`. Every phase that changes the overlay
  adds its states there and looks at the pictures.
- **Overlay structure:** it reads only `valobj.Snapshot` through `NewCard` in
  `overlay/model.go`; a new figure means Snapshot fields, then `model.go`, then
  `layout.go`. The layout test lays out every view for every kind of Snapshot at ten sizes
  and fails on any overlap. New widgets go in `overlay/kit`.
- **Settings:** a new setting needs a field in `entity.Settings`, a key in
  `domain/settings.go`, and a line in `Watch`'s ApplySettings if the engine owns it.
  Settings are saved read-modify-write through the API.
- **Signatures as built:** `NewWatch(rules, screen, session, journal, board, settings)`;
  `API.PickWindow(ctx, window entity.Window)`; `API.GameLayer(ctx)`; `Screen.SelectArea`;
  `Session.SetGap`. The engine's context outlives the overlay's, so settings stored at
  close still reach the engine.
- **Schema:** `kv` and `entries` in `0001_kv_entries.sql`. Nothing writes `entries` yet and
  nothing is released, so Phase 7 may still edit migration 0001.
- **Not done on purpose:** click-through is stored but not offered (no way back until
  Phase 9's hotkeys); `Backup` is not scheduled (Phase 7); mesos tiles, the log panel,
  No Reset and Log-this-run controls belong to their phases.
- **Idle CPU:** 3.2% of one core, limited by Ebitengine's frame loop.
- `task test` opens a real window for about 2 s when someone is logged in
  (`go test -short` skips it) and takes about 3 minutes.

**Parity without running anything downloaded (Phase 2):** `CLAUDE.md` says downloaded files
are data and are never executed. Phase 2 therefore gets its expected values without running
downloaded code: OpenCV goldens come from msct's own script calling `cv2` directly, and the
expected EXP values of the real fixtures are read out of the pinned checkout's test source.

**Owner decision: the pinned test-scene generators may be run, with the network blocked.**
From Phase 5 on, `tools/parity` produces the plan's original parity data: scenes from the
pinned generators under `testdata/synth/`, and `testdata/golden/readers.json` with the
recorded answer of each pinned reader on each real fixture. Rules, also in `CLAUDE.md`: a
checkout pinned to the commit in `tools/parity/README.md`, kept in the scratch directory;
every run under `sandbox-exec -p '(version 1)(allow default)(deny network*)'` with
`python3 -I`; only the generators and reader functions are imported, never the app, its
updater or anything that shares or uploads; the dependencies come from PyPI in a throwaway
virtualenv installed before the sandboxed run. Go tests still read only the committed files.

**Phase 5 is built** (verified by the main session: all checks, the real fixtures and a
live capture through `tools/readframe`, the three committed replays, the `tools/shot`
pictures of the %-only and typed-level states looked at). What later phases must know:

- **Built:** the shape-and-contrast finder (`ExpReader.FindShape`, with the %-only guard),
  `domain.FilterWatch`, `domain.LevelBadge` (`entity.BadgeFont`), %-only tracking
  (`ExpTracker.ObservePercent`, `Session.SetLevel`, `CommandSetLevel`), character-change
  detection from a picture of the name row, and block-for-block font drawing in `ExpDigits`.
- **Results:** 153 generated badge scenes: 147 right, 6 declined (the six that must be),
  0 wrong, 0 different from the recorded answers. `readers.json` agrees with the Go readers on all
  21 real fixtures. Phase 2 suites unchanged (192 variants and 76 hostile, 0 wrong). The
  replay `testdata/replay/percent-1x` gives gained ≈1933, 1 level, 272,894/h, as worked by
  hand. On the owner's 30 captures the badge reads 58 and the lowest line score went from
  0.889 to 0.988 with every threshold unchanged.
- **The owner's game is drawn block for block.** At UI scale 2 the interface is every
  pixel doubled, not a smooth enlargement. Anything that draws glyphs to compare (Phase 6's
  `GlyphRun`, Phase 8's counts) must draw them the same way at whole scales: follow
  `ExpDigits` (`expPen`, `ExpReading.Block`) and `pixel.DrawScaledPart`.
- **Two additions** (the owner may reject either):
  - `FilterWatch.Blocky`: a status bar drawn block for block at a whole scale never votes
    "filter on". Without it the rule says "on" on all 30 of the owner's
    captures (bright share 0.123 against the 0.088 split). One `if` in `Feed`, two fields
    in `Rules.Filter`.
  - `Screen.RecheckLevel` keeps the level candidate. Clearing it at every "percentage
    wrapped" note would stop the new level being seen twice until the 40-read wrap wait
    runs out.
- **Still open, owner with the game running:** no live frame of a %-only bar exists, so
  %-only reading and the level-up are proven only on drawn and generated pictures; the real
  `status_gh*` fixtures hold no complete badge (the recorded answers decline them too);
  the filter has never been seen "on", or smoothly "off", on live pixels; switching
  character; the Level field and the `≈` marks in the real overlay.
- **Typed level:** a Level field on the card, under the message, shown only when the level
  is needed (not a Settings entry). A refused level is said in the status line
  (`*valobj.ErrBadLevel`).
- **Estimate flags on `Snapshot`:** `PercentOnly` (current EXP), `ExpEstimated` (sums and
  rates), `LevelEstimated` (the level), `LevelNeeded`, `LevelSource`. The headless printer
  marks estimates `~`. A meso figure needs none of them.
- **`Screen` parts** run through `runPart`: each has its own `recover`, a 60 s rest after
  a failure, and an entry in `Reading.PartErrs`. New readers are added the same way and get
  the filter flag from the screen's `filtered()`. The shape finder is skipped when the
  colour finder's number already fits the EXP table.
- **The name row** is compared as pixels in memory only. `valobj.NamePrint` prints as a
  fixed phrase under every `fmt` verb, in JSON and as text, so it cannot reach a log.
- **Signatures as built:** `ExpReader.FindShape(frame, area, filtered)` and
  `Spots(width, height)`; `ports.LevelBadge` (`Read`, `NamePrint`); `ports.FilterWatch`
  (`Look`, `Filtered`, `Reset`); `Screen.ForgetLevel()`, `RecheckLevel()`;
  `Session.SetLevel(level, now) error`. New `Rules` groups `Shape`, `Badge`, `Name`,
  `Filter` in `rules_readers.go`. No schema change, no new API method.
- **How the pinned generators were run:** `tools/parity` (see its README), under the
  sandbox command above, from a checkout of the pinned commit in the scratch directory. The
  module that holds the finders is imported whole (definitions only; its `main` is behind
  `__main__`); a stub takes tkinter's place so no window can open; the data folder points
  at an empty scratch folder. The test files are not imported. `mss` and `pillow` were
  added to the virtualenv because that module imports them.
- **`readers.json` already holds** the recorded mesos answers for the three
  `inventory_gh*` fixtures (only `inventory_gh7` reads: 18047; `gh11` is "unclear", `gh28`
  "not_found") and party answers for the seven `party_row_*` fixtures.
- **Test time:** `task test` takes about 3.5 minutes; the domain package alone about 200 s
  under `-race` (Go's limit is 10 minutes). Add live checks as another `liveCheck` in
  `TestOnTheOwnersGame`, not as a new loop over the captures, and mark heavy tests
  `t.Parallel()`.
- **Look time** on a 2732x1536 frame with every part wired: first look 9 to 18 ms, steady
  look about 1.3 ms; with no bar anywhere 123 ms first, 26 ms average.

**Phase 6 is built** (verified by the main session: all checks, the mesos replay, the
inventory fixtures and the owner's six inventory-open captures through
`tools/readframe`, the `tools/shot` mesos pictures looked at). What later phases must know:

- **Built:** `entity.GlyphFont`, `domain.GlyphRun`, `domain.MesosBox` (with the
  shop/storage/trade test in `moneywindow.go`),
  `domain.MesoTracker`, the mesos part of `Screen` (option `WithMesos`) and `Session`,
  mesos per hour in all four overlay shapes, the "Open your inventory" hint, the mesos
  picture in View capture, mesos fields at the end of each headless line.
- **Results:** 87 generated mesos scenes: 67 read, 20 declined, 0 wrong, 0 different from
  the recorded answers. 68 glyph-run slots: 57 read, 11 declined, 0 wrong. 113 of 113
  money-window scenes as recorded. `inventory_gh*` as `readers.json` records (gh7 18047, gh11
  unclear, gh28 not found). Replay `testdata/replay/mesos-1x`: mesos gained 900, 98,182/h,
  the shop visit left out, the misread not counted, as worked by hand.
- **Live:** the owner's real total, 281,653, is read on the four inventory-open captures
  where the number is in view and declined on the two where another window covers it. No
  mesos number is read on any of the 30 inventory-closed captures.
- **The owner's full-screen game is a third kind of picture.** Those captures are 3600x2336:
  154 pure-black rows above and below a 3600x2028 picture, in which the game smooths its
  interface to 2028/768 = 2.64 and every pixel is then repeated twice by the display. The
  windowed game (2732x1592, title bar 56 rows) is the interface 1:1 with every pixel
  repeated twice, the blocks starting one pixel in.
  - `ClientArea.Bands` cuts the black bands (pure black, top and bottom only; side bands
    are not handled). `tools/readframe -bands` does the same.
  - `MesosBox` thins a picture whose pixels are repeated 2 or 3 times (`pixel.Repeated`,
    `pixel.Thin`) and reads it at its own size. Only `MesosBox` does this. On full-screen
    frames the EXP line still reads (line score 0.898) but **the level badge declines**.
  - **To do first in Phase 7:** thin a repeated frame once per look, in `Screen`, before any
    reader sees it, so every reader works on the game's own pixels. Then check whether the
    per-reader block handling (`ExpDigits`' block drawing, `FilterWatch.Blocky`,
    `MesosBox`'s own thinning) is still needed.
- **Additions:** repeated-pixel reading as above; the comma takes 3 design pixels in the
  owner's game against 4 in the font description, so both are tried, 4 first
  (`Rules.Mesos.CommaRooms`); the letterbox bands. No threshold was changed.
- **Cost of a mesos search:** a whole-frame search (money windows plus box) takes about 80
  to 120 ms on the owner's captures and is due every 2 s without a box, every 4 s with one,
  every 1 s at a shop; a look between searches adds under 1 ms. That is inside the plan's
  150 ms per look and about 3 to 5% of one core. Thinning once per look should cut it;
  Phase 9's performance pass owns the rest.
- **Test time is near Go's limit.** `task test` takes about 8 minutes and the domain
  package about 470 s under `-race` on a busy machine, against the 10-minute limit per
  package. Phase 7 must bring it down before adding tests.
- **Not built yet:** the tracker's misread count, the window at a moment, the resets and
  the meso epoch (the settle side of the journal) belong to Phase 7. `Session.Pause(stale,
  bankInventory)` treats every pause as pressed where the player farms until the map is
  known. The legacy template mesos reader is not built, as planned.
- **Still open, owner with the game running:** a shop, a storage and a trade window (only
  the generated buttons were tested); mesos in the windowed game with the inventory
  open; `tools/shot` in window-capture mode (its new `-offscreen` flag has the overlay paint
  each view itself, used because no window was visible behind the full-screen game).
- **Signatures as built:** `ports.GlyphReader{Read(frame, spot) GlyphRun}`;
  `ports.MesosReader{Read(frame, area, scales, last, filtered) MesosLook; Window(frame)
  MoneyWindow}`; `Rules` groups `Glyph`, `Mesos`, `Money`, `Meso`; `Snapshot` fields
  `Mesos`, `MesosKnown`, `MesosGained`, `MesosPerHour`, `MesosPerHourRecent`, `MesosLeftIn`,
  `MesosLeftOut`, `Window`. `GlyphRun` is ready for Phase 8's potion counts. The Bar shape
  is 820 wide (was 720). No schema change, no new API method.
- **How the pinned generators were run:** `tools/parity` (see its README) under the sandbox
  command, sets `mesos`, `glyphs`, `money`, `mesos_session`. The generators live in the
  pinned checkout's test files; their source is taken out of those files and compiled
  alone, so no test file is imported. No network was used in this phase.

**Owner decision (during Phase 7): sub-agents run on Opus 5.5 and may start at most one
sub-agent of their own.** This holds for Phases 8 and 9.

**Phase 7 is built** (verified by the main session: all checks, the three earlier replays
and the new two-map replay, the owner's captures through `tools/readframe` with real
Vision, the map and class crops and the log-panel pictures looked at). What later phases
must know:

- **Built:** one thinning per look; `domain.TextReader`, `MapName`, `JobName`, `Maps`,
  `Journal` (replacing `nojournal` in production), the log side of `Logbook`; the
  session's map rules and the meso tracker's settle side; sqlite entry queries, aliases and
  the daily backup; the log commands end to end; the overlay's EXP log panel (note, rename,
  copy, delete with a question), map and class on the card, the No Reset and Log-this-run
  switches; `adapters/textfile` (recorded text answers, so replays need no Vision).
- **One thinning per look.** `ClientArea`/`Screen` find a frame whose pixels are repeated
  (`Rules.Window.Repeats`) and hand every reader the thinned frame; `Reading.Repeat` says
  what was done. The owner's windowed captures become 1365x768 at scale 1.0, the
  full-screen ones 1800x1014 at scale 1.32. The level badge now reads 58 on the full-screen
  captures, where it declined, and their line score rose from 0.898 to 0.968.
  - On the thinned windowed captures the filter state is "no effect" (the interface is 1:1
    at 768 rows), no longer "off".
  - The per-reader handling (`ExpDigits`' block drawing, `FilterWatch.Blocky`, `MesosBox`'s
    own thinning) is no longer used on any of the owner's 36 captures. It stays, because
    committed suites exercise it and an interface drawn at a whole step over an un-repeated
    world would still need it.
  - Thinning did not make a steady look faster (about 20 to 24 ms on the owner's captures
    either way). It bought correctness.
  - A synthetic frame with flat colour and a 2x block-drawn bar is taken for a repeated
    capture; tests that mean an un-repeated frame build it through the `ownPixels` helper.
- **Test time:** `task test` takes about 3 minutes, the domain package about 175 s under
  `-race`.
- **Live, through real Vision:** map and class are read on the owner's windowed and
  full-screen captures (class on 35 of 36; one full-screen capture declines rather than
  guess). Vision takes about 210 ms per map read and 150 ms per class read; a map is read
  on change, the class every 60 s. The `status_gh*` fixtures read "Bandit"/"Rogue".
- **Additions:** `JobName` looks for the HP bar alone once more at `Rules.Job.BarWhite`
  0.2, because the full-screen game's bar outline is too faint for the first rule (covered
  by a synthetic test and the owner's captures only); `TextReader` rests after any failure,
  not only a timeout; an open stretch of at least 60 s is flushed on stop, not dropped; a
  failed log write keeps the stretch and retries after 30 s; the backup also runs before
  rename, note and delete.
- **Without the map list** (`entity.DefaultMaps()` is empty; `assets/maps.txt` is not
  shipped): no spelling correction, a name is taken only when all six versions of its
  picture agree, and no map is known to be a town.
- **A map name is logged as read, channel suffix included** (for example a market room
  with its number). Whether to strip the suffix is the owner's call.
- **Schema:** migration `0002_aliases.sql` adds the `aliases` table and
  `entries.estimated`; `0001` is unchanged. (Later squashed into `0001`; see the owner
  decision of 2026-12-13 on migrations.)
- **Signatures as built:** `Database`/`DatabaseTx` gained `Aliases`, `SetAlias`; new ports
  `Maps`, `MapName`, `JobName`; `Screen.RequestMap`; `Session.SetNoReset`, `SetLogRun`,
  `RenameMaps`; `Journal.ResetClock`, `Canonical`, `Rename`, `SetNote`,
  `Delete(ctx, id, now)`, `State`; `Rules` groups `Text`, `Maps`, `Map`, `Job`, `Journal`.
  Headless lines end with `map="…" job="…"`.
- **For Phase 8:** `LogFeed.Party` and `Entry.Party` are always 0 until the party is read;
  the journal already starts a new stretch when the party size changes. `logWhere` says
  "Solo" for 0 while the log table shows blank; settle that. A rename-merge already sums
  `PotionCost`, `PotionSeconds` and `Potions`. The log has no Net/hr column yet (it needs
  the potion prices). New parts of a look follow `lookAtMap`/`lookAtJob`: their own guard
  through `runPart`, skipped on `FrameErr`.
- **Replay text:** any change to the text variants or to the `maps-1x` pictures
  invalidates `testdata/replay/maps-1x/text.json`; delete it and run
  `GOOS=darwin go run ./tools/replay testdata/replay/maps-1x -record-text`.
- **`tools/shot` pictures** for this phase were written with `-offscreen` to the scratch
  directory, not `./frames/shots/`.
- **Still open, owner with the game running:** a live two-map session (Start on map A,
  hunt just over 5 minutes, walk to map B, 5 more minutes, quit; expect one log line each);
  No Reset, Log this run, rename, note, copy and delete in the real panel; the real
  clipboard; `backups/` after the first change of the next day.
- **The pinned generators were not run in this phase.**

**Phase 8 is built** (verified by the main session: all checks, the five replays, the
owner's captures through `tools/readframe`, the quick-slot crops and the overlay pictures
looked at; one defect, five functions returning three values, sent back and fixed). What
Phase 9 must know:

- **Built:** `entity.PartyShape`, `entity.PotionTable`/`PotionItem`; `domain.PartyBars`
  (with a colour count as the weak-scale fallback), `domain.PotionBar` (counts through
  `GlyphRun`), `domain.PotionTracker`; the party and potion parts of `Screen` and `Session`;
  party size in the log key; net mesos per hour; the overlay's party label, potion rows in
  Details, Net/hr tile and log column, and the price editor in Settings.
- **Results:** 234 generated party scenes: 0 wrong, 0 different from the recorded answers.
  52 weak-scale scenes (1.04 to 1.32): the colour count equals the recorded one on every
  one.
  92 potion-bar scenes: 0 answers differ, slot fingerprints within 1e-3. The seven
  `party_row_*` cut-outs as `readers.json` records. Replay
  `testdata/replay/party-potions-1x` (run with `-potion-table
  testdata/synth/potions/table.json`): a party of 3 then alone, two log lines, potion cost
  177 at the test's made-up prices, as worked by hand.
- **`party_row_*`:** the recorded answers say 1 on two of the cut-outs, so "4 or unclear,
  never another number" became "4, 1 or unclear", to match them.
- **Live:** the party reads 1 on all 36 of the owner's captures (through the weak-scale
  fallback on the full-screen ones, UI scale 1.32). No capture shows a real party. In the
  quick slots a few items are identified and their counts match the numbers in the crops;
  most visible items are declined (slot background check, or the match is "not clearly the
  item's"). **Whether the identified items are the right ones is not verified**: the owner
  must confirm, and the pinned readers could not be run on the owner's frames (the
  permission to copy them to the scratch directory for it was denied, and was not worked
  around).
- **Prices:** every shipped price is 0. Net mesos per hour is shown only when a used potion
  has a price the user typed. A log line's net is empty when its potion cost is 0.
  (Later changed: the net mesos show once the mesos count has started, the mesos earned
  less the cost of the priced potions used, so the mesos earned alone with no price or
  Potions off. A log line's net is its mesos when its potion cost is 0; it is empty only
  when its mesos were not read and nothing was priced, and "?" when they were not read and
  something was.)
- **An unread party (0) counts as alone in the log**; `Snapshot.Party` 0 means "not read
  yet". The earlier replays' entries now say party 1.
- **No schema change:** the potion columns were already there. (For the next migration's
  number, see the owner decision of 2026-12-13 on migrations.)
- **Signatures as built:** `ports.PartyReader` (`Read`, `Weak`, `ColourCount`),
  `ports.PotionReader` (`GrabBox`, `Read`, `BarFromLook`), `Session.SetPotions(on, prices)`,
  `API.PotionItems`. Headless lines end with `party= potion_cost= potions= net_hr=`.
  (Later removed: the net mesos per hour, so `net_hr=`, the log's Net/hr column and the
  copied line's `net/hr`. Headless lines now end with `net=`.)
  `tools/replay` gained `-price ITEM=MESOS` and `-potion-table FILE`.
- **Cost:** the party read adds about 3 ms to a steady look on the owner's capture and
  about 18 ms on a busy 2732x1536 drawn picture; `topRuns` in `partybars.go` is the hot
  spot. `task test` takes about 3.5 minutes (domain 190 s, overlay 113 s under `-race`).
- **How the pinned generators were run:** `tools/parity` sets `party`, `potions`,
  `party_session` under the sandbox command; generators taken out of the test files by name
  and compiled alone; network proof inside the sandbox.
- **Sub-agents:** the Phase 8 sub-agent ran on Opus and used one sub-agent of its own, for
  the overlay work.
- **Still open, owner with the game running:** captures in a real party and while drinking
  potions; confirming the identified quick-slot items; typing a price and checking the
  card, Details and the log's Net/hr.

**Owner decision (after Phase 9): the build tool is Task, not make.** `Taskfile.yml` has the
same targets (`task build`, `test`, `vet`, `fmt`, `run`, `arch`, `app`); the architecture
check moved to `tools/arch.sh`, because Task reads `{{...}}` as its own template and
`go list -f` needs those braces. The Makefile is gone, and every `make X` in this document
was renamed `task X`. Where older text below still says "Makefile", read `Taskfile.yml`.

**Phase 9 is built** (verified by the main session: all checks, the return-value scanner,
the five replays, the owner's captures through `tools/readframe`, `task app` with
`codesign --verify` and a headless start of the bundle's binary, the settings, hotkeys and
click-through pictures looked at). Every phase of the plan is now built; what remains is
the owner's live session.

- **Built:** `adapters/carbon` (global hotkeys, registered only while the game or the
  overlay is in front, checked every 250 ms), `adapters/lockfile` (single instance, `flock`
  on `<datadir>/msct.lock`), the click-through switch with its mark on the card, the
  complete Settings panel and a Hotkeys panel (rebind, turn off, "taken" marker),
  `task app` (`build/msct.app`, git-ignored, ad-hoc signed, bundle id
  `io.github.nxdir-s.msct`, version 0.9.0, macOS 14.0 or later), the README for users,
  `docs/rules.md`, the Windows-backend section of `docs/architecture.md`.
- **Hotkeys:** Shift+1 start/pause, Shift+2 reset, Shift+3 "don't log this run", Shift+4
  compact shape; Shift+5 click-through; No Reset has no key by default. Click-through can
  only be on while hotkeys are on and its key is free, and at launch it is turned off unless
  its hotkey is there.
- **Performance:** steady look on a drawn 2732x1536 frame 57.8 → 48.4 ms (397 → 224
  allocations); worst look on the owner's captures 57 → 41 ms windowed and 103 → 63 ms full
  screen; the mesos search 37 → 23 ms. One synthetic case, the first look with no bar
  anywhere, is 159 ms, a little over the 150 ms target (the whole-frame shape search, left
  alone because reordering its sums could change answers). Idle overlay CPU 2.08% → 0.46%
  of one core (1.21% with the cursor resting on the window): the shell drops to
  `FPSModeVsyncOffMinimum` after 1 s without use. No reader's answer changed.
- **Test time:** `task test` about 3 minutes (domain about 180 s, overlay about 45 s under
  `-race`). Two GUI smoke tests (`TestOverlayOpensAndCloses`, doctor's `TestCaptureSmoke`)
  can fail when the display is asleep.
- **Signatures as built:** `ports.API` gained `SettingsVersion`, `Hotkeys`, `ReportHotkeys`,
  `HoldHotkeys`; `valobj.Hotkey`, `HotkeyStatus`; `entity.Settings.Hotkeys`; settings key
  `hotkeys`. No schema or headless-output change. The tick stays an environment setting
  (`MSCT_TICK`), not in the panel.
- **The window rule changed (found in verification):** with the game closed, the old
  rule took a notes app's window for the game because its title contained
  "maplestory", and captured it. A deny-list of app names cannot be complete. Now only a
  window whose **owner** is named like the game is picked automatically
  (`DefaultWindowMatch` sets `TitleMaxLayer: valobj.TitleOff`); a title-only window is
  listed in Pick window and reported by `tools/doctor` as "seen, not taken", never captured
  on its own. A picked window is still used whatever its owner, which is how a game running
  under another application name is chosen. The hotkey gate follows the same rule.
- **Not built, on purpose:** update check, sharing, bug report, "what's new" (network).
- **Never done by an agent, so still open for the owner:** pressing the hotkeys for real in
  the game and typing `!@#$%` in another app; the second-instance alert; click-through on
  and off; whether the ad-hoc signed bundle keeps its Screen Recording grant after a
  rebuild (the README documents a stable self-signed identity if it does not); relaunch
  restoring every setting; the one-hour session with every reader on.
- **Sub-agents:** the Phase 9 sub-agent ran on Opus and used one sub-agent of its own, for
  the look-path performance work.

**Owner decision (after Phase 9): the overlay is docked on the game (design E, "Tracker +
log drawer").** The first card (the full, Square, Wide and Bar shapes, dragged anywhere),
a quick placeholder, is replaced by msct's own design, drawn in Claude Design (boards
`DirectionE` and `TrackerE`):

- The tracker docks in the free strip at the **bottom right of the game's picture**, right
  of the status bar and the quick slots, and is placed over the game's window
  **automatically**. It **hides while the game's window moves or resizes**, and docks again
  once the window has been still for 300 ms. Minimised or on another Space, it hides; with
  no game it shrinks to a pill with Pick window and Quit.
- A **log drawer** opens above the card with today's maps.
- **`Shape`, `CompactShape`, `Details` and `Topmost` are removed** from the settings (Topmost
  is always on; the old kv rows are ignored). The compact hotkey becomes **the log
  hotkey**: `HotkeyCompact` is renamed `HotkeyLog` in Go but keeps its stored value
  `"compact"`, so a key the user chose survives.
- On the card, time to level reads as in design D (the time bold in `Eta`, then "to LV 59"
  in `Dim`), and mesos per hour are white (`Text`).
- Two phases build it: Phase 10 the geometry and the docking (no change to the look),
  Phase 11 the docked overlay. The plan was reviewed adversarially; every finding was folded
  in.

**Owner decision (Phase 14): throwing stars are counted.** This corrects Phase 13's
"stars, arrows and scrolls stay uncounted": the throwing stars thrown are now counted, from
the counts in the inventory's Use tab (Phase 14), and shown on the log line. Arrows and
scrolls stay uncounted, and the potion bar still ignores the stars it may hold (`Subi
Throwing Stars` stays `other_ignore` in `assets/potion_table.json`).

**Owner decision (Phase 14): no new migration while msct is in development.** The columns
`stars` and `star_seconds` go straight into `CREATE TABLE entries` of
`migrations/0001_kv_entries.sql`, not into a migration of their own. For the development
period this replaces "versioned migrations stay" (Adversarial review): a database made
before the change has applied 0001 already and lacks the columns, so the owner deletes their
development database in `os.UserConfigDir()/msct` once. No agent touches it.

**Owner decision (2026-12-13): the migrations are squashed into one.** msct is still in
development, so `0002_aliases.sql` (the `aliases` table and `entries.estimated`) is folded
into `migrations/0001_kv_entries.sql` and deleted; a new file is at schema 1. The versioned
runner in `adapters/sqlite` stays as it is. From the first release on `0001` is frozen and
the next schema change is migration `0002`; that first migration must bring back an upgrade
test like the deleted `TestMigrationFromVersionOne` (a file at the previous version, with
rows and settings, upgrades and keeps them). The owner clears their development data once
(`overlay.db` with its `-wal`/`-shm`, and `backups/`, in `os.UserConfigDir()/msct` and any
other `MSCT_DATA_DIR` used): a file at schema 2 is refused as newer, and a file an older
build left at schema 1 lacks columns this schema 1 has. No agent touches it.

**Owner decision (2026-12-13, Phase 14): every throwing star is recognised.** The owner saved
the 11 Classic throwing stars' item icons in `assets/throwingstars/` from a free-to-use public
archive (game art: measurement input only, git-ignored, never embedded or committed). That
archive also gives their names and item IDs. `assets/star_table.json` lists all 11 by item ID
(2070000 Subi … 2070010 Icicle), each with `reference` prints made from its icon (Phase 14,
"Star table"). Nothing in it comes from NiaDB, so the NiaDB decision above is unchanged:
`maps.txt` and the potion prices stay unshipped.

**Owner decision (2026-12-13, Phase 15): "Save to log".** Users could not tell how a
session gets into the log: a line is written only after five minutes of non-stop EXP gain,
and Start, Pause, Reset and "Log this run" dropped the open stretch. A **Save to log** action
(a hotkey, a button in the drawer and one in the full EXP log) writes what is still unsaved
now and then resets the session (the card shows Start). **Reset** does not save and is
unchanged. **Pause keeps the open stretch**: a Save after it still writes it, quitting while
paused writes it through Flush, and the Start after a Pause writes it (Flush's rules) before
it starts fresh, so pausing never loses farming time and paused time is never counted. The
default keys become Start Shift+1, **Save Shift+2**, Reset Shift+3, Don't log Shift+4, Map
log Shift+5, No Reset none, Click-through Shift+6. Stored keys that are exactly the old
defaults move to the new layout; settings where any key was changed keep every stored key,
and Save gets Shift+2 only when it is free.

**Owner decision (2026-12-14, Phase 16): every item the potion table knows is counted.**
This amends Phase 13's "scrolls stay uncounted" and the Phase 14 decision above ("Arrows
and scrolls stay uncounted"): the potion bar now counts the use of every item in
`assets/potion_table.json` that is not a skill, which adds Pet Food and Return Scroll -
Nearest Town to the potions and foods. Icons the table does not know stay unnamed and
uncounted; learning new icons is out of scope. The throwing stars rule stands: Subi
Throwing Stars on the bar stay recognised and uncounted, because the Use tab counts stars
(Phase 14), so nothing is counted twice and stars stay out of the net. An item with no price
(price 0) stays out of the net mesos, as it always has. The table, its kinds, the stored
settings keys (`potions_on`, `potion_prices`) and the headless keys (`potion_cost=`,
`potions=`) are unchanged; only the overlay's labels say "items" now.

## Phase 0: Clean slate and hexagonal skeleton

1. Delete `cmd/`, `internal/`, `docs/`, `go.mod`, `go.sum`. Keep `LICENSE` and `.git`.
   Touch nothing outside the repo.
2. `go mod init github.com/nxdir-s/msct` (Go 1.27); add `ebiten/v2`, `modernc.org/sqlite`, `testify`.
3. Create the layout above. `ports/{core,primary,secondary}.go` hold the first-cut
   interfaces, and `entity`/`valobj` declare the **type shells those interfaces name**, so
   the module builds. `domain` gets doc comments only. `cmd/msct/main.go`
   builds a logger and config and exits.
4. `assets/` with `embed.go`, the game's JSON assets, Manrope + `OFL.txt` and `NOTICE.md`
   (the MIT text; meowdb credit for the EXP table, map names and potion prices). Check meowdb's terms first; if redistribution is not
   allowed, ship without `maps.txt` and prices (names are then used as read, prices typed in).
   `tools/npz2png` converts `filter_bar.npz` once (uint8, lossless).
5. `testdata/frames/`: the test frames (`*.png`) and `screen_parts.json`.
6. `Makefile` (`build`, `test`, `vet`, `run`, `arch`, all with `GOOS=darwin`; tests with
   `-race`), `.gitignore`, `README.md` stub, `CLAUDE.md` with the commands and conventions
   above, `docs/architecture.md` with the hexagon, the dependency rule and the threading model.

**Exit:** `GOOS=darwin go build ./... && GOOS=darwin go vet ./...` pass; `task arch` passes;
`GOOS=linux go vet` passes for every package except `internal/overlay` (and for it too if
Ebitengine's linux build proves cgo-free).

## Phase 1: Outbound platform adapters (the risky parts first)

Ports made real: `Windows`, `Capture`, `TextRecognizer`, `OverlayWindow`.

- `adapters/quartz`: list windows with owner, title, layer and bounds; `Find` with a
  `valobj.WindowMatch` (default: owner or title with "maplestory" minus a deny-list,
  "largest wins"); frontmost app;
  Screen Recording preflight and request.
- `adapters/screencapturekit`: window-alone capture with the options listed in the table;
  semaphore and timeout around the async call.
- `adapters/vision`: `ReadLines` on grey images.
- `adapters/appkit`: `Raise` and `SetActivation`, called through `ebiten.RunOnMainThread`
  on the first `Update` and again after every `SetWindowFloating`.
- `tools/doctor`: permission state, every candidate window, which one is picked, one
  capture with size and timing saved as PNG. `tools/capture -o DIR -every 1.5s -n N`.
- Scratch overlay window: floating, undecorated, transparent, draggable, `InitUnfocused`.

**Gate before anything else in this phase:** `doctor`'s dump of the real game window
(owner, title, layer, bounds, title bar or not). If the default rule does not match it,
change the default and keep the matcher configurable.

**Exit criteria (numbers go in the README):**
- The capture shows the game *without* the overlay that sits on top of it, without the
  cursor and without a shadow margin.
- **Pixel fidelity:** the title-bar inset is measured and cropped, and for a windowed game
  the cropped height equals the game's configured resolution. It is recorded whether Wine
  renders at points or backing pixels, and `captureResolution` is fixed accordingly so the
  frame is never resampled a second time.
- One capture ≤ ~100 ms. If not, or if the recording indicator or prompts are intolerable
  at a 1.5 s cadence, switch the adapter to a cached `SCStream` that keeps the latest frame.
- `doctor` and `-headless` work as plain CLI processes; if `SCShareableContent` never calls
  back without an `NSApplication`, the tools start one.
- The idle overlay ≤ ~3% of one core.
- The overlay sits above the game window. **Stop condition:** if no window can sit above
  the game in fullscreen, msct supports windowed and borderless play only, and says so.
- Clicking the overlay: record whether the game loses focus, minimises or drops out of
  fullscreen, and whether an accessory activation policy avoids it.
- Vision returns a hand-cropped map name **and** a class name from at least the largest
  upscale (36/48/60 px).
- Fallbacks: `CGWindowListCreateImage` via `dlsym` inside the same adapter; screen-rect
  capture with the overlay blacked out; lower draw rate via `SetVsyncEnabled(false)` + `SetTPS`.
- Each adapter has an `_other.go` stub and a darwin-only smoke test skipped without permission.

## Phase 2: `pixel` and the EXP reader domain (offline)

Domain added: `UILayout`, `ExpFinder`, `ExpDigits`, `Levels`. Entities: `ExpFont`, `Level`.

- `tools/parity` first: pixel goldens, synthetic scenes, recorded answers.
- `internal/pixel`, tested against the OpenCV goldens within a stated tolerance.
- `domain.UILayout`: design area, Default/Ideal scale candidates, expected digit height.
- `domain.ExpFinder` (colour finder): green brackets and white digits in HSV, pair `[`…`]`
  on one line, walk left for the number, `%`-only bars via the "EXP." label dot, lowest line wins.
- `domain.ExpDigits`: render the font at pixel centres; fit scale (0.5% steps), dx, dy
  (quarter pixel) by coordinate descent over a digit bank held on the struct; accept only
  with per-digit score ≥ 0.80 and lead ≥ 0.025, line ≥ 0.85, label ≥ 0.80 (`[` ≥ 0.70 on
  %-only bars); retry with blur 0.7 and 1.2. All thresholds are `Rules` fields.
- `domain.Levels`: `ForReading(exp, pct)` and `Fits(exp, pct)` against the EXP table.
- `tools/readframe FILE... [-debug OUT.png]`: wires only the domain, prints JSON, draws boxes.

**Exit:** every `exp_full-*` and `exp_win-*` frame reads to its recorded value;
number-cut variants read as %-only; shrunk, blurred and noised variants read correctly or
return not-ok, never a wrong number; at least 20 hand-labelled frames harvested in Phase 1
read to their labels **at blur 0 with line score ≥ 0.85** (a blur fallback there means the
capture is resampling and Phase 1 is not done).

## Phase 3: Tracking core, game window, watcher, engine (headless end to end)

Ports made real: `Watcher`, `Mailbox`, `Clock`. Domain added: `ExpTracker`, `Session`,
`GameWindow`, `Screen`, `Watch`, `Board`. Adapters: `watcher`, `replay`.

- `domain.ExpTracker`: requirement learning (table lock-in after two clean reads, weighted
  agreement otherwise), consistency check, death and death-undone, big-jump confirmation,
  level-up (2 reads with the table, 5 without), session and 300 s rolling rates.
- `domain.Session` (EXP part): Start/Pause/Reset, idle pause after `Rules.GapSeconds` (15)
  rewinding to the last gain, resume on the next gain; time to level.
- `domain.GameWindow` over `Windows` + `Capture`: one capture per look, client-area crop.
- `domain.Screen` (EXP part): search the bottom 22% strip, remember the spot, re-search
  after 3 misses, whole-window search at most every 10 s, forget on resize; typed errors
  for no window, minimised, no permission, bar not found; **scale cross-check**: with UI
  size Default the fitted EXP scale × 768 must match the frame height, otherwise the look
  reports a frame-geometry problem instead of feeding the other readers.
- `domain.Watch`, `domain.Board`, `adapters/watcher`, `engine.LookEngine` with the mailbox,
  per-look `recover`, and stop/flush ordering.
- `adapters/replay`: serves timestamped PNGs as `Windows` + `Capture`; `tools/replay DIR`.
- `cmd/msct -headless`: prints one line per look.

**Exit:** table-driven tracker tests covering the recorded tracker scenarios; a randomised
test injecting digit misreads into a true EXP sequence, asserting that **after K clean reads
the gain equals the truth** and that any transient excess stays within the consistency
tolerance (a correct tracker briefly counts a slightly-high misread and takes it back);
`GameWindow` tested with fake `Windows`/`Capture` ports (title-bar crop, one capture per
look, permission errors); `Watch` tested with fake `Screen`/`Session`/`Journal`; engine
tests for command ordering, panic recovery and flush on stop, under `-race`; a replayed
folder gives a recorded total; a live headless run matches a hand calculation from two
screenshots. The live checks in Phases 3 and 4 need a character whose bar still shows the
EXP number; on a %-only character they move to the end of Phase 5.

## Phase 4: API adapter, SQLite adapter, overlay v1

Ports made real: `API`, `Database`, `Clipboard`, `Opener`. Domain added: `Settings`, `Desktop`.

- `adapters/sqlite`: migration `0001` (`kv`, `entries`), WAL, `busy_timeout`, one write
  connection, `NewTransactionAdapter`, `Backup`. Integration tests against a temp file,
  including two goroutines writing at once.
- `domain.Settings` and `domain.Desktop` over their ports.
- `adapters/api`: commands to the mailbox, reads from `Board`, `Settings` and `Desktop`;
  returns `*ErrNilDomain` when a dependency is not wired.
- `internal/overlay`: Ebitengine shell (floating, undecorated, optional transparency, drag
  to move, `SetRunnableOnUnfocused(true)`, termination on context cancel); `kit/` widgets:
  label, button, toggle, progress bar, panel, scroll list and **a text field** (typed
  level, notes, rename and prices all need one). Views: full card (EXP/hr session and last
  5 min, time to level, level and % bar, status line, Start/Pause, Reset), Square, Wide,
  Bar; "View capture" panel with the last crop and boxes; "Select area" as a drag over that
  picture; "Pick window" list for when the game is not found.
- Window position, shape and opacity saved through `API.SaveSettings`.

**Exit:** `api` tests with fake mailbox, board and domains; `Settings` round-trip against
a fake `Database`; view-model tests (Snapshot →
strings) and layout tests (view → rectangles) with no window; one display-gated smoke test
that opens the overlay against a fake `ports.API` and is skipped without a GUI session;
manual session: start the game, start msct, Start, grind, pause, reset, switch shapes,
close the window mid-session (no error, settings saved), relaunch, settings restored.

## Phase 5: Reader hardening and %-only bars

Domain added: `ExpFinder` shape finder, `FilterWatch`, `LevelBadge`. Entity: `BadgeFont`.

- Shape-and-contrast finder (brightness only, `%` glyph match, bracket "feet" test) with
  expected-spot hints tried first; colour finder as backup.
- **A %-only answer counts only when the colour finder also sees no number**: a finder that
  merely lost the leading number must not flip the tracker into estimating.
- `FilterWatch` for "Default Ratio (Filter Applied)" (3 agreeing probes, 30 s vote age) and
  sharpened glyph variants.
- `LevelBadge`; `ExpTracker.ObservePercent` with level-up confirmation and the wrap wait;
  typed-in level through `API.SetLevel` after 3 failed badge reads; estimates marked `≈`.
- Character change detection from an in-memory picture of the name row (never read as text).

**Exit:** generated badge scenes at every UI scale read to their level;
`filtered_exp-1920x1080.png` reads to its recorded value; a normal bar with its first digit
covered stays in exact mode; a replayed %-only session through a level-up; a harvested
frame of the owner's own status bar reads the right level.

## Phase 6: Mesos

Domain added: `GlyphRun`, `MesosBox`, `MesoTracker`. Entity: `GlyphFont`.

- `GlyphRun`: coarse locate, sub-pixel descent, cell-by-cell decode, "nothing after the
  last character" check; pre-drawn cell bank capped in size.
- `MesosBox`: frames at design scale, ink picture, right-to-left decode with commas, one
  box or no answer; shop/storage/trade detection pauses counting.
- `MesoTracker`: confirmation counts, jump and digit-change rules, the 120 s gap rule,
  per-hour and per-5-minute rates up to the last look.
- Overlay: mesos/hr line, "open inventory" hint, mesos crop in View capture.

**Exit:** every generated mesos box scene reads to its value, and the covered and noisy
ones return not-ok; `inventory_gh*.png` give **the recorded answer** on them (recorded by
parity; these frames were made for the legacy reader);
tracker tests for shop visits and one-off misreads; a **windowed** live harvest with the
inventory open reads the real total, which also proves the client-area scale.

## Phase 7: Map name, class and the log

Ports used for the first time by the domain: `TextRecognizer`, `DatabaseTx`. Domain added:
`TextReader`, `MapName`, `JobName`, `Maps`, `Journal`, `Logbook`.

- `domain.TextReader` over `TextRecognizer`: batching, timeout, 60 s pause after a failure.
- `MapName`: info box by colour, name line from white-text blobs, six image variants, vote,
  snap with `Maps` (edit distance 1, or 2 for long names; an unlisted name only if every
  variant agrees). `JobName` against `entity.DefaultJobs()`.
- `Session` map logic: pause on leaving the map, fresh numbers on a new map, No Reset,
  blind-map pause after 45 s.
- `Journal`: 5-minute stretches into entries keyed by day/map/level/class/party; "Log this
  run"; rename, note and delete as commands, written straight to `Database` (rename/merge
  in a transaction); flush on stop. `Logbook` reads the rows for the log panel.
- `adapters/sqlite`: entry queries; daily backup, keep 7.
- Overlay: log panel (grouped rows, note editor, rename, copy line); map and class on the card.

**Exit:** `TextReader` tested with a fake `TextRecognizer` (batching, pause after a
failure); `MapName` and `JobName` tested with a fake `TextReader`; the `status_gh*` frames
give "Bandit"/"Rogue" through real Vision in a darwin-only test; `Maps` tests from
`maps.txt` (roman numerals, near-duplicates); `Journal` tests with injected time and a fake
`Database` (stretch discarded on idle, split on map or party change, No Reset joins
"A/B", open stretch flushed on stop); a live two-map session produces two correct log lines.

## Phase 8: Party size and potions

Domain added: `PartyBars`, `PotionBar`, `PotionTracker`. Entities: `PartyShape`, `PotionItem`.

- `PartyBars`: dark-over-light run prefilter, exact frame match at sub-pixel positions
  (≥ 95% of trusted pixels, correlation ≥ 0.85), one column at 17 design px pitch, panel
  edge checks, hold for 5 looks.
- **Weak-scale fallback:** at UI scales 1.01–1.35 the frame is too thin for the shape
  reader, so an older colour count is used there instead. This covers a fullscreen game
  900–1024 px tall, which a 13–14" MacBook is.
- `PotionBar`: keyboard and controller layouts, slot rects from the UI scale, icon
  fingerprints against the potion table, counts through `GlyphRun`.
- `PotionTracker` and prices (table defaults + custom via `domain.Settings`); net mesos/hr;
  price editor in settings; party size in the journal key.

**Exit:** generated party scenes give the right counts across scales, covers and greyed
rows; the `party_row_*` cut-outs give "4 or unclear, never another number"; weak-scale
scenes are counted by the fallback; generated potion slot scenes read their counts; frames
harvested from the owner's game (name strips blacked out) give the right party size and
identify the slotted potions; tracker tests for drink-rate limits and refills.

## Phase 9: Polish and packaging

Adapter added: `adapters/carbon` (inbound, drives `ports.API`).

- Hotkeys, default Shift+1…4, **registered only while the game or the overlay is the
  frontmost window** (checked every 250 ms through `Windows.Frontmost`) and unregistered
  otherwise. A Carbon hotkey is system-wide, so without this
  `!@#$` could not be typed anywhere while msct runs.
- Click-through toggle; single-instance lock in the data dir; complete settings panel;
  "Open data folder".
- `task app`: `.app` bundle with `Info.plist`. Check whether an ad-hoc signature keeps the
  Screen Recording grant across a rebuild; if a rebuild voids it, sign with a stable
  self-signed identity instead.
- README (install, permissions, troubleshooting, accuracy, attribution) and `docs/rules.md`
  describing the tracking rules as built.
- Performance pass: allocation-free look path, look ≤ ~150 ms.
- `docs/architecture.md`: the ports a Windows backend must implement (`Windows`, `Capture`,
  `TextRecognizer`, `OverlayWindow`, `Clipboard`, `Opener`, plus a hotkey adapter) and nothing else.

**Exit:** a one-hour real session with every reader on; relaunch restores settings;
hotkeys work while the game has focus and `!@#$` type normally in another app.

## Phase 10: Game geometry and docking (core, ports, adapters; no UI change)

Ports changed: `Windows.Bounds`; `GameWindow.Geometry` and `Screen.Geometry`;
`Desktop.Dock` in the place of `Desktop.GameLayer`; `API.Dock` in the place of
`API.GameLayer`; `OverlayWindow.Place` and `TopLeft`.

- **Geometry from the engine.** New `valobj.GameGeometry`: `WindowID`; `Bands` (top and
  bottom, in points); `PixelScale`, the **thinned** frame's pixels per point (`frame.Scale /
  N`), the space the readers measure in; `Measured`, the UI scale the readers actually
  matched (`checkScale`), in thinned pixels per design pixel, with the client height in
  points it was measured at and its mode. `GameWindow` keeps the **last found ID** apart
  from `picked`, so a blank capture from a minimised window does not lose it, and clears it
  only on `ErrNoWindow`. `Watch.publish` puts the geometry in a new `Snapshot.Game`; the
  last `Measured` is kept across looks that measure nothing.
- **Live bounds.** `Windows.Bounds(ctx, id)`: frame, layer and `OnScreen`, or
  `*valobj.ErrNoWindow` when the window is gone. quartz asks
  `CGWindowListCreateDescriptionFromArray` over a `CFArray` of the raw `CGWindowID`
  (`(const void *)(uintptr_t)id`, NULL callbacks), with no owner or title strings; an empty
  answer means the window is gone. Also in `adapters/replay`, the stub, and every
  `fakeWindows`.
- **`Desktop.Dock(ctx, game)`** (stateless, safe from any goroutine): reads the live
  bounds, removes the title bar with `ClientArea.Measure` on the **live** size (or the
  bands, for a window that holds no known resolution), and works out the scale in points
  per design pixel: `Measured.Scale / PixelScale` while the live client height matches the
  height it was measured at; after a resize, the measured mode on the new height
  (`IdealStep` for Ideal, `DefaultScale` for Default); with the mode unknown or nothing
  measured, from `mainPairs` only (never the hedge steps), Default first, which is 1 at
  1366x768. It returns `valobj.Dock` in global points from the main display's top left:
  `Found`, `OnScreen`, `Layer`; `Window`, the raw live frame (for motion only); `Client`;
  `Scale`; `Anchor`, the client area's bottom-right corner; `Strip`, the width right of the
  HUD; `Lift`, the bottom-right corner on the HUD's top line; `Lifted`, a strip under
  `StripMin`.
- **`LayoutRules`** gains `HUDRight = 400` and `HUDTop = 172.6`, bottom-centre offsets in
  design pixels in `PotionRules`' convention (the keyboard's edge is +394, the controller's
  +398.4), `StripMin` (80 points: below it the card docks at `Lift`, which covers 800x600)
  and `MeasuredSlack` (1.5 points).
- **`API.Dock(ctx)`** reads the Board's `Snapshot.Game` and calls `Desktop.Dock`, with **no
  settings load**. `Dock.Layer` replaces the five-second `GameLayer` SQLite read; the shell
  raises itself above it. Every `ports.API` fake follows (`tools/shot/fake.go`, carbon's
  `fakes_test.go`, `overlay/overlay_test.go`).
- **`OverlayWindow.Place(topLeft)` and `TopLeft()`**, in **global** points, y flipped against
  `NSScreen.screens[0]`; main thread only.
- **Spike first:** a darwin smoke test (`adapters/appkit`, `TestOverlayVisibilitySpike`, its
  child run with `MSCT_OVERLAY_SMOKE=1`) checks that `ebiten.SetWindowVisible(false)` keeps
  `Update` running (also idle, woken by `ScheduleFrame`) and `Raise` holding, and that the
  window stays unfocused when shown again. It passed, so the shell hides with
  `SetWindowVisible` and the planned `OverlayWindow.SetShown` (alpha only) was dropped.
- **Docs:** `docs/architecture.md` (the port methods, docking, the Desktop entry of the
  threading model, the settings line) and this plan (Phases 10 and 11, the decision above).

**Exit:** build, vet, test, `task fmt`, `task arch` and the Linux vet pass; `Dock` table
tests over `Rules.Window.Resolutions` x thinned scale {1, 2} x mode {Default, Ideal, Unknown,
none} x bands {none, top and bottom} x measured height {matches, resized}, with 1366x768
Retina giving about a 283 point strip and 1024x768 about 112; the `HUDRight`/`HUDTop`
check on pictures; `Bounds` tests (darwin and stub); the API `Dock` test, which loads no
settings; the minimised window (`Found` stays true, `OnScreen` false); the spike's result.

## Phase 11: The docked overlay (internal/overlay, settings, hotkeys, tools/shot)

- **Shell docking.** `start()` hides the window before the first frame; it is shown only
  after the first `Place`. A poller goroutine calls `API.Dock` every 100 ms, keeps the
  result in an `atomic.Pointer`, and calls `ebiten.ScheduleFrame()` when it changes **and on
  every tick while a settle is pending**, so settling takes about 300 ms, not up to 550 ms
  with the 250 ms idle wake. A pure state machine, `overlay/dock.go`, takes
  `Step(now, dock)` and returns `{hide, show, place, view}`: a change in `Dock.Window` hides
  the overlay, and after 300 ms without one it places and shows it again; a change in
  `Anchor`, `Lift` or `Strip` alone re-places it without hiding; `!OnScreen` hides it;
  `!Found` switches to the pill. **The pill-or-card choice comes from the dock alone**, not
  `Snapshot.GameMissing`; after a change of view the window shows only once it has been
  placed. Placement keeps the bottom-right corner fixed (the top left is the corner less
  the scene's size) and is redone after every `fit()`; it raises above `Dock.Layer` after
  showing. `drag` and `follow` remain for the pill only, whose spot is
  `Settings.X/Y/Placed` in **global** points (read through `OverlayWindow.TopLeft()`),
  stored **only while the pill shows**, also in `close()`; by default the main display's
  top right, inset 40 points.
- **Views.** `layout.go` is rewritten and `full`, `square`, `wide` and `bar` are deleted;
  the views follow `TrackerE`:
  - **Card:** top row, a status dot, the map name (`Card.Map`, "Paused · Map" when paused,
    elided), play/pause, reset and settings (kit icons Play, Pause, Reset, Gear); middle
    row, `Rate` big in `Accent` with "EXP/h" in `Dim`, and on the right **`ToLevel` bold in
    `Eta` with a new `Card.ToLevelCaption`** ("to LV 59" or "to next level") in `Dim`; a
    `Fraction` bar; bottom line "LV 58 · 20.29%" in `Dim` · **"412K mesos/h" in `Text`** ·
    "net 368K" in `Good` (`Bad` when `NetLoss`), or `textInventoryShort` when `MesosAsk`; a
    "Log · N maps" tab above the card, N today's entries of the loaded journal.
  - **Width class and Size:** the class comes from `strip ÷ k`, with `k` (UIScale/100)
    clamped so `strip ÷ k` never falls below the narrow minimum; the card is laid out at
    `strip ÷ k`, then `scene.scaled(k)`. **Narrow** (< 170 points): dot, map name and a "⋯"
    button that opens settings, the time to level under the rate, no tab and no drawer.
    **Wide** (≥ 400 points): a mesos column in the drawer.
  - **Drawer** (new `Settings.LogOpen`): today's maps, newest first, in columns Map, Time
    and EXP/h (and Meso/h when wide), from `logmodel.go`'s `logRow`; the current map
    highlighted; "Open full log" opens `ViewLog`.
  - **Click-through on:** no buttons; the card shows the click-through hotkey.
  - **Pill** (no game, or no permission): dot, `Card.Status`, Pick window (opens `ViewPick`
    beside the pill) and Quit.
  - **Other views** (Settings, Capture, Pick, Log, Prices, Hotkeys) keep their layouts and
    dock at `Lift`, right-aligned, their top **clamped to `Dock.Client`'s top**: a panel
    taller than the room above the HUD slides down over it rather than off screen.
    Settings loses Shape, Details and Topmost.
- **Settings and hotkeys.** `Shape`, `CompactShape`, `Details` and `Topmost` are removed
  from `entity.Settings`, `domain/settings.go`, `ui.go`, `panels.go`, `carbon/actions.go`,
  `tools/shot` and the tests (`api/adapter_test.go` too); `LogOpen` is added.
  `HotkeyCompact` becomes `HotkeyLog` and keeps its stored value `"compact"`; carbon's
  action toggles `LogOpen` through `API.SaveSettings`, and in a narrow strip opens the full
  log instead.
- **tools/shot and the smoke test.** Scenes: regular (263), narrow (92), wide (540), paused,
  click-through, the drawer, the pill, settings lifted (also at 1280x720 with Size 200%) and
  the log lifted. The smoke test's steps follow.
- **Docs.** The overlay's package comment (the card is msct's own design),
  `docs/architecture.md`'s overlay section (no dragged card, no shapes), and
  `assets/NOTICE.md` only if it mentions the card.

**Exit:** build, vet, test, `task fmt`, `task arch` and the Linux vet pass; `dock.go` tests
on fake dock sequences (still, moving, settled within 300 ms of ticks, a geometry-only
change, off screen, missing, pill and card with no show before place); layout tests
(`checkScene`) at 92, 263, 352 and 540 points x Size {60, 100, 200}, plus the drawer,
click-through, the pill, and lifted panels at client heights 768, 720 and 600; model tests
for `ToLevelCaption`; a carbon test of the log hotkey with the `"compact"` key surviving;
`tools/shot` pictures held against the `TrackerE` board; the owner's live session:
docking at 1366x768, 1024x768 and 1920x1080 and inside the picture in full screen; hiding
while the window is dragged and docking about 300 ms after; minimise and Spaces hide it
without the pill; quitting the game shows the pill; a second display; Shift+5 and Shift+4;
panels above the HUD and never off screen; the game's own notices not covered; live bounds
keeping up with a drag (raise the settle time if they lag).

## Phase 12: Recent EXP/h on the card (internal/overlay, kit, tools/shot)

The owner asked for the card to show the EXP per hour of the last five minutes next to the
session rate. On 2026-12-13 they picked direction **A, sub-line**, from the canvas board
"Last 5 min EXP/h: three directions" (`RecentRate`, drawn with the mockup component
`TrackerRecent`).

The number already exists. Three places hold it:

- **The domain:** `ExpTracker.RollingRate`, over `Rules.Tracker.RollingSeconds` = 300 and
  known once its gains span `RollingMinSeconds` = 30.
- **The snapshot:** `Snapshot.ExpPerHourRecent` / `ExpPerHourRecentKnown`.
- **The card model:** `Card.Recent`, `Trend` and `TrendText`.

The docked card does not draw it, so this phase changes only the overlay. The domain, the
ports, the snapshot and the database stay as they are.

The rate is measured from the oldest gain sample to the newest, and is trimmed only when a
gain comes in. So it holds still while no EXP comes in, and a change of map
(`StartOver`) restarts it along with the session rate. That is kept as it is.

- **The row.** A new row between the rate row and the level bar, on **regular and wide cards
  only**: the narrow card leaves it out, as it leaves out the bottom line. With `cardGap`
  above it, the row holds, left to right:
  - "LAST 5 MIN" at 9 pt ExtraBold in `Dim`;
  - the 5-minute rate, three figures (`est + fmtCompact`), at 11 pt ExtraBold in `Text`;
  - "EXP/h" at 10 pt ExtraBold in `Dim`;
  - the trend at 10 pt ExtraBold: ▲ and the percentage in `Good` when rising, ▼ and the
    percentage in `Down` when falling, "steady" in `Dim`.

  While the rate is not known yet, the row shows "LAST 5 MIN" and a dash in `Ghost`, with no
  unit and no trend. While paused, every coloured part goes to `Faint` through `b.paint`,
  and the value it holds stays shown.

  Where the row is short of room, parts are dropped from the end, as `bottomLine` does:
  the trend goes first, then the unit.
- **Trend.** Rising and falling are decided on the **rounded** whole percentage, so the card
  never reads "▲ 0%". Anything that rounds to 0 is steady. A known 5-minute rate of 0
  shows "0" with no trend; it is not `TrendNone`'s dash. `TrendText` ("12%  vs 5 min")
  keeps its meaning. The card gets its own short text.
- **Arrows.** Manrope has no ▲ or ▼ (`kit_test.go` asserts it). Add `SignUp` and `SignDown`
  to the sign runes the kit already measures and draws itself (`signs`, `isSign` in
  `kit/fonts.go`; `sign()` in `kit/canvas.go`), and extend `TestSignsAreMeasured`.
- **Model.** Add `Card.RecentShort`, `RecentKnown` and the short trend text, filled where
  `Recent` and `Trend` are filled. Update the comment on `Card` that says those fields are
  not shown on the docked card.
- **tools/shot.** It already sets `ExpPerHourRecent`. Add these scenes:
  - the session rate known and the 5-minute rate not;
  - a falling trend;
  - a steady trend;
  - a narrow card at 200% on a short game.
- **The canvas.** `TrackerE` gains the row once the code is built, so the board and the code
  agree.

**Exit:** `build`, `vet`, `test`, `task fmt`, `task arch` and the Linux vet all pass.

The tests:
- **Model tests** (`TestCardTrend` and its neighbours): the new fields when unknown,
  rising, falling and steady, the 0.5% rounding edge, a zero rate, and estimated (≈).
- **Card and layout tests:**
  - the row shows on regular and wide cards and not on narrow ones;
  - a `Ghost` dash while unknown, and `Faint` while paused;
  - `checkScene` finds no overlap or spill at 92, 263, 352 and 540 points × Size {60, 100,
    200}, including the `huge` snapshot;
  - `TestDrawerKeepsToTheGame` still passes.

  Note that `labelWith` matches substrings, so assert on texts that differ.

The `tools/shot -offscreen` pictures are checked against the `RecentRate` board, row A.

The owner's live session checks four things:
- the row appears about 30 s after the first gain;
- a buff or a party change on one map moves it away from the session rate, and the arrow
  follows;
- a change of map restarts both rates;
- while paused, the held value shows in `Faint`.

---

## Phase 13: Potion counts in the log (entity, domain, internal/overlay, tools/shot)

The owner asked for each EXP log line to show how many of each potion it used. The counting
and the storage already work: `Journal` adds each stretch's potions into `Entry.Potions`,
the rename merge and `Flush` do too, and SQLite keeps them as JSON. Only the display is
missing. There is no schema change, no tracking change and no new port. Consumables only
(potions and foods), as counted today; stars, arrows and scrolls stay uncounted.

- **Entity.** `PotionCount` and `(*Entry).PotionsUsed`: the counts above 0, by name, the
  order the card and the headless line use. It lives on the entity so that the domain and
  the overlay list them alike.
- **Copied line.** `EntryLine` puts `EntryPotions` ("Blue Potion x12, Red Potion x1204")
  after the net and before the time. Counts are plain digits, so a comma only ever stands
  between items. A line that used none has no potions part and copies as before.
- **Log panel.** `merged` adds the potions up in a fresh map (never writing into the first
  line's). `potionsUsedText` is "" when the potions were not counted, "No potions counted"
  when they were and none was seen used, and "Potions used: Blue Potion ×12 · Red Potion
  ×40" otherwise. `(*logLine).potions` gives a line's own counts, or a party row's every
  size together. In browse mode the panel draws it as a `Dim` paragraph after the Copy,
  Rename and Delete buttons and before the hint; rename and delete modes leave it out. No
  new table column, and the drawer is unchanged.
- **tools/shot.** The Windy Ridge party sizes and the newest solo line get counts, so
  `34-log-party-row-open` shows the summed counts, and a new scene `35-log-solo-line-potions`
  shows one line's own.

**Exit:** `build`, `vet`, `test`, `task fmt`, `task arch` and the Linux vet all pass. The
tests cover `PotionsUsed` (nil, empty, a count of 0, name order), `EntryLine` with and
without potions and with no price, `potionsUsedText` in its three cases, a party row's sum,
`merged` leaving the first line's map alone, and a `layoutCases` entry with eight items that
`checkScene` holds to no overlap or spill at every UI scale. The owner's live check: with
Potions on, farm one stretch drinking potions, click the line in the log, and paste
**Copy line**.

---

## Phase 14: Throwing stars used, in the log (domain, entity, SQLite, internal/overlay, tools)

The owner asked for each EXP log line to say how many throwing stars it used. The game
shows them only in the inventory's Use tab, as a count on each stack, so they are read
there while the inventory is open, and a stack's count going down is stars thrown.

- **Anchor.** The grid is placed from the inventory's mesos box, which the mesos part has
  just read in the picture `Screen.Look` thinned: `MesosSpot` with `LineWidth` 144 (the
  inventory's; a shop's 92 never anchors). The Use grid, the tab strip and the scroll bar
  sit at fixed design offsets from the box (`domain.StarRules`, `rules_stars.go`), measured
  on the owner's frames. The box is only good to about a design pixel, so the grid snaps,
  up to `Snap` either way, to where the white gutters between the plates are lightest; no
  gutters there is `LookNotFound`. The reader does not thin again.
- **Reader `UseTab`** (`domain/usetab.go`) behind `ports.StarReader.Read(frame, box,
  filtered) valobj.StarLook`, which reuses `LookStatus` and carries `Slots
  []StarSlot{Index, Rect, Kind, Count}` and `Total`. It never guesses:
  1. the Use tab must be the active one (its pink-red, `Tab`), and the scroll thumb at the
     top (`Thumb`), or the look is `LookNotFound`;
  2. the grid's part of the picture is copied with its colours brought to the table's (the
     median of the gutters over `GutterWhite`: one capture was 0.93x darker all over);
  3. each slot is told by the potion bar's icon fingerprint, refactored into `iconRules`
     and an `iconItem` interface. `PotionBar` builds its `iconRules` from `PotionRules`
     with today's values; `TestPotionIconsAreUnchanged` holds every recorded potion scene
     slot to the fingerprints and matches from before the refactor
     (`testdata/golden/potion_icons.json`). For the stars the whole plate is the icon (no
     label cut-off), and the corner where the selection frame puts its marker is painted
     with the plate's colour on every slot first;
  4. three bands against `entity.StarTable`: `StarMax` close to a star and a decoy `Lead`
     farther is a star; `StarFar` from every star (or a bare plate) is no star; in between
     the whole look is `LookUnclear`, so an unknown star kind never drops out of the total
     unnoticed;
  5. each star slot's count is read with `GlyphRun` and the `potion_count` font's new
     `"inventory"` style, with its own `CountAgree` (the selection frame covers the first
     digit's left edge): a single "0" is fine, otherwise no leading 0, and the plate must
     be `RimMin` darker than the lightest column of the gutter right of it (a window over
     the slot could hide a last digit). Any unsure slot makes the look `LookUnclear`;
  6. the total is the sum of the counts.
- **Star table.** `entity.ParseStarTable` reads `assets/star_table.json` (embedded): name,
  item ID, kind `star` or `decoy`, and `seen`, `seen_filtered` and `reference` fingerprints
  of `PotionFingerprintLen` numbers (an item needs at least one, of any sort). Numbers only,
  no game art. It lists all 11 throwing stars of the game by item ID (2070000 Subi, 2070001
  Wolbi, 2070002 Mokbi, 2070003 Kumbi, 2070004 Tobi, 2070005 Steely Throwing Knives, 2070006
  Ilbi, 2070007 Hwabi, 2070008 Snowball, 2070009 Wooden Top, 2070010 Icicle; names and IDs
  from the icons' public archive, Decisions and corrections) and eleven other Use items seen beside them as
  decoys (item ID 0).
  - `seen` prints come from the owner's frames: four star kinds (Kumbi named from the game's
    tooltip; Tobi, Mokbi and Wolbi named by the owner on 2026-12-13) and every decoy.
    `TestStarTableMatchesTheFixtures` checks them against the fixtures.
  - `reference` prints, four per star, come from the item icons the owner saved in
    `assets/throwingstars/` (git-ignored; tests that need them skip without them;
    `domain/usetab_reference_test.go`). Each icon is alpha-blended onto a 32 x 32 design-pixel
    plate of `StarRules.Plate` in the gutters' `GutterWhite`, bottom edge on the plate's
    bottom, centred across (half a pixel right), with the count "700" in the potion_count
    font and outline over the bottom left (cell top left at design (0, 20)), then enlarged
    bilinearly to the fixtures' UI scale (1.3203125) at four sub-pixel placements (plate
    0 or 0.5 frame pixels right and below the slot's whole-pixel rectangle), and printed
    with `UseTab.Print`. This placement was measured on the fixtures: the four seen kinds'
    icons drawn so match their slots to 1.4 to 1.8 grey levels RMS above the count, and
    their counts to within 10 (the game draws the counts on its own pixel grid). A count is
    drawn because every real star slot has one; "700" matched the seen prints best (no
    count, "0", "1", "70" and "1000" were tried; four digits reach the shape's right cells
    and move a print by up to 0.3).
  - Matching uses the reference prints beside the seen ones (an item's rows are its seen,
    or filtered seen, prints plus its reference prints), in the same three bands; no band
    changed. Gate, measured before the table was written: each seen kind's seen prints lie
    0.019 to 0.090 from its nearest reference print (Wolbi 0.019–0.047, Mokbi 0.024–0.074,
    Kumbi 0.040–0.090, Tobi 0.030–0.037; StarMax 0.30), and every non-star slot of the
    fixtures is at least 0.870 from every reference print (White Bottle and Subi; StarFar
    0.80): every fixture slot reads as before. One print per icon would have left some
    placements 0.38 from their own kind (unclear); four keep every placement within 0.24.
    Reference prints are less certain than seen ones: a kind known only by its icon (Subi,
    Steely, Ilbi, Hwabi, Snowball, Wooden Top, Icicle) may still read unclear at an odd
    placement, another UI scale, the filter, or a four-digit count, and Kumbi, Tobi and
    Mokbi's prints are only 0.25 to 0.30 apart, so a star of those three is counted but its
    kind could flicker. Harvested frames of those kinds become seen prints.
  - `TestStarReferencesMatchTheIcons` checks the shipped reference prints against the icons
    (skipped without them); `TestStarReferencesStandApart` holds the gate above on the
    shipped table; `TestUseTabTellsEveryStarIcon` draws every icon with counts 0, 1, 70,
    500 and 800 at four other placements and checks each is taken for its own kind.
    `MSCT_WRITE_STARS=1` (`TestStarTableMatchesTheFixtures`) writes the whole table: the 11
    stars in item ID order with their fixture and reference prints (from the icons, or kept
    from the shipped table without them), then the decoys.
- **Screen.** `PartStars`, `WithStars(ports.StarReader)` and its own `partGuard`. It runs
  right after the mesos part, only when this look read the inventory's own box (`LookOK`,
  `LineWidth` 144) and no money window is open, at most every `StarsSeconds` (1 s); it
  writes `reading.Stars`, and `forgetMesos` brings it forward. It is always on in `Screen`;
  the switch is honoured in the session.
- **`StarTracker`** (`domain/startracker.go`) tracks slot by slot. A look is believed once
  the same slots, kinds and counts were seen `ConfirmLooks` times in a row; an unclear or
  not-found look breaks the run. The first believed look is the base; each later one adds
  `min(the drops of the slots holding the same kind in both, the total's drop,
  MaxPerSecond × seconds + Slack)` and becomes the base. A slot that appears, vanishes or
  changes kind and a rise count for nothing. While the session is not running, while a
  money window is open and across a flip of the switch nothing is counted: the next
  believed look is a new base. `Session.resetMoney` resets it; the `Epoch` moves on at a
  reset and at every flip; `SeenAt` is the last believed look's time.
- **Session.** Holds the tracker and `SetStars(on)` (`Watch.applySettings` calls it next
  to `SetPotions`); `LogFeed.Stars = valobj.LogStars{Counted, Known, Used, SeenAt, Epoch}`
  and `Snapshot.StarsOn`. The card does not change.
- **Journal.** `star0` is taken at the stretch's start in the mesos window
  (`MesoStartSeconds`) and dropped at an epoch change or when the stars stop being counted.
  At a write, within one epoch and a later look, `Stars = Used − star0.Used` and
  `StarSeconds = SeenAt − star0.SeenAt`; `add` and the rename merge add them up;
  `ResetClock` clears `star0`. Stars thrown while the inventory is closed land in the
  stretch where it is next read, as mesos do.
  (Later changed: the look that ends a stretch starts the next one's mesos and stars
  whatever its age, as long as the run had accepted a look, so a run's stretches add up to
  what the trackers counted between its first look and its last. `MesoKeepSeconds` is
  gone: it dropped a look older than 10 s at every stretch's end, and what was earned or
  thrown until the next look never reached the log.)
- **Entity and SQLite.** `entity.Entry` gains `Stars` and `StarSeconds` (`StarSeconds > 0`
  means counted). The columns go into 0001 (Decisions and corrections).
- **Settings.** `entity.Settings.StarsOn`, on by default, key `stars_on`; a "Count
  throwing stars used" switch in a THROWING STARS section of the settings, under the
  potions.
- **Log panel.** `starsUsedText`: "" when not counted, else "Throwing stars used: 1,234"
  (0 included); a party row adds up its sizes. It is a `Dim` paragraph after the potions
  paragraph.
- **Copied line.** `EntryLine` puts "Stars x1234" (plain digits) after the potions, and
  nothing when the stars were not counted. The headless printer is unchanged.
- **Tools.** `tools/replay` and `tools/readframe` wire `WithStars` (replay counts them, as
  the default settings do); readframe prints a `stars` object. A full-screen capture needs
  `-bands` there for the mesos box, and so for the stars, to be found. Replay's
  `expected.json` is unchanged: no replay set shows an open Use tab. `tools/shot`: a few
  fake lines count stars, and a new scene `36-log-line-stars` (the later scenes move up by
  one).
- **Fixtures.** `testdata/frames/usetab_gh1.png` … `usetab_gh4.png`: the inventory window
  alone (no names), cut from the owner's frames 1056{43,48,53,58} at even capture
  coordinates, with `usetab.json` (each slot's item and count, the total 7,342, and the
  mesos box in the thinned crop, which the mesos reader cannot find in a crop this small).
  Tests built on them: each reads its slots and total; the Use tab repainted grey and the
  thumb painted out give `LookNotFound`; a covered star slot and a covered gutter give
  `LookUnclear`; the meat recoloured is still no star; a table without one star kind makes
  the look unclear; and the 2x picture places the grid and tells every slot as its thinned
  form does (its counts do not read: the game draws them on its own pixel grid, which is
  why the reader is given the thinned picture).
- **For the owner to harvest** with `tools/capture`: a 1x windowed game, another tab open,
  the grid scrolled, the cursor over a star, the filter on, and the star kinds known only by
  their icons. Each
  becomes a fixture once harvested; the cursor over a star makes the look unclear today.

**Review notes (adversarial review of the plan, all folded in):** the inventory slot is
darker than its gap, the reverse of the potion bar (a new edge test); the potion
fingerprint drops the top of an icon (`iconRules` and the golden test); any unknown Use item
would block every look (three bands); a total-only tracker counts moved stacks and misreads
(per-slot tracking); the switch cannot reach `Screen` (switched in the session); no pause
gate (`running`); the anchor is rough (gutter snap, `LineWidth` gate); `LookStatus` used
throughout; a second thinning removed; `ResetClock` and the epoch on the switch added; the
embed lists, replay, readframe and docs added.

**Exit:** `build`, `vet`, `test`, `task fmt`, `task arch` and the Linux vet all pass, and
`GOOS=darwin go run ./tools/readframe -bands frames/frame-20261212-105643.993.png` reads
7,342 stars. The owner's live check: open the inventory on Use, farm a stretch throwing
stars, then open it again; the line's detail says "Throwing stars used: N", N is the drop
in the counts, and a recharge at a shop adds nothing.

---

## Phase 15: Save to log (valobj, entity, ports, domain, adapters, internal/overlay, tools)

The owner decision of 2026-12-13 above. `Journal.Save(ctx, now) (valobj.LogSave, error)`
looks, in this order, at: "Log this run" off (refused), a town with no farming map timed
(refused; a stretch timed on a farming map is saved under it after the player walked into
town), no stretch (refused), the map name out of sight (refused), every line of the run
already written (counts as saved, nothing written), less than `FlushMinSeconds` of EXP gain
in the whole unbroken run, `chainStart` to the last gain (refused, so a short remainder after
an automatic line is saved onto it), and otherwise writes the stretch ending at its last gain.
Save clears `retryAt` first, so a write that failed a moment ago is tried at once; a write
that fails is `Saved=false` with `retryAt` from the command's time and the stretch kept; an
`ErrLogBackup` is `Saved=true`. What came of it is the log's note (`LogState.Note`) for
`Rules.Journal.SaveNoteSeconds` (8 s); `ResetClock` leaves it. `Watch` runs
`CommandSaveLog`: saved, the Reset steps (`Watch.reset`); refused, nothing. `CommandPause`
no longer resets the clock, and `CommandStart` calls `Flush` before it (an error is
published and returned, the Start happens). The card says `LogNote` in place of `Detail`
(`needsSaying`), the drawer in its heading in place of "today · N maps", the full log under
its status. Hotkeys gain `save_log`; `hotkeysField` moves a legacy store to the new defaults
and otherwise keeps every stored key, then gives the missing actions their defaults only
where free. `tools/replay -save-at SECONDS` presses Save at that look (and Start when it
stopped the session) and prints a `save:` line.

**Exit:** `build`, `vet`, `test`, `task fmt`, `task arch` and the Linux vet all pass; the
`tools/shot` pictures of the drawer and the full log with Save at the narrow and the regular
width, the card with a save note and the Hotkeys panel with seven rows are looked at; and
`tools/replay -save-at 120` over the drawn two-map session writes one line for its first two
minutes, after which a new stretch starts. The owner's live check: farm for more than a
minute and press Shift+2 (a line in the drawer, the "Saved" note, the card stops); press it
again ("Nothing to save yet", nothing resets); farm, Pause, then Save (the stretch is
written).

---

## Phase 16: Every quick-slot item counted (entity, domain, valobj, ports, adapters, internal/overlay, tools)

The owner decision of 2026-12-14 above. The reader recognised Pet Food, Return Scroll -
Nearest Town and Subi Throwing Stars (kind `other_ignore`) but read no count for them, and
the tracker skipped `SlotOther`, so a scroll or pet food used from a quick slot was never
counted and the price editor offered no box for it.

- **Entity.** `(*PotionItem).Counted()` is true for every `PotionConsumable`, and for a
  `PotionOther` unless it is a throwing star: `Category == PotionCategoryStar` ("Throwing
  Star") or `ItemID/10000 == 207` (all 11 stars of `star_table.json` are 2070000-2070010).
  Skills are never counted. `(*PotionTable).Counted()` replaces `Consumables()`: the 53
  items whose uses are counted and whose price the player may set, in table order
  (`api.PotionItems`, `tools/shot`).
- **Reader.** `potionicon`'s `slotItem` carries `counted`, from `Counted()`; `PotionBar.Read`
  reads a slot's count when `item.counted`, not only for `SlotConsumable`. The kinds, the
  `CountIconMax` drop rule and `valobj.SlotRead` are unchanged: a star slot never gets
  `CountRead`, which is all the tracker needs.
- **Tracker.** `PotionTracker.Observe` skips only `SlotSkill` and `SlotEmpty`. A named
  `SlotOther` slot with a count follows the usual path (one scroll used is a drop of 1); a
  star slot has no count, makes no stack and does not hold its index, so a stack that sat
  there loses its place, as with any changed item.
- **Prices and the net.** No logic change: `PotionPrices.Cost` adds `n × price` and
  `Unpriced` lists the items priced 0, so an unpriced scroll or pet food stays out of the
  card's net, the log's Net and the copied line, and the "No price for: …" note names it.
- **Labels only.** Settings: "QUICK SLOT ITEMS", "Count items used and what they cost" (the
  heading names the quick slots, and the longer wording did not fit the 360 pt panel),
  "What each item costs you"; the editor's heading "Item prices" and its errors say
  "items"; the log panel says "Items used: " and "No items counted". `potions_on`,
  `potion_prices`, `idPotions`, `potion_cost=`, `potions=` and the Go names
  (`PotionTracker`, `PotionPrices`, `Settings.PotionPrices`) stay.
- **Known limit: Return Scroll.** Using one takes the character to town, and the map change
  pauses the session. The use is counted only if a bar look sees the lower count before the
  pause (within one look `observePotions` runs before `observeMap`, which helps). The card's
  net takes in uses at the next inventory mesos count, which may not come first, so a priced
  scroll shows reliably on the log line, not on the card. Documented, not engineered around.
- **The copied line** separates fields with " - ", and "Return Scroll - Nearest Town x1"
  holds one; the line is for people, not parsing (`docs/rules.md`).
- **tools/shot.** The newest solo line also used Pet Food and a Return Scroll, so
  `35-log-solo-line-potions` shows them under "Items used", and `39-prices-lifted` lists the
  53 counted items.

**Exit:** `build`, `vet`, `test`, `task fmt`, `task arch` and the Linux vet all pass, with no
change under `assets/*.json`, `testdata/` or the golden files. The tests cover `Counted()`
(every consumable, Pet Food and the scroll true; Subi, a made-up "Throwing Star", item ID
2070005 and skills false; 53 counted in table order), every synthetic Return Scroll slot
reading 500 or no count, the tracker counting a scroll's 3 → 2 as 1 and a star slot making
no stack, the session's cost and net with an unpriced scroll beside a priced potion and
alone, a log line with only an unpriced scroll (Net equals its mesos, the scroll listed),
and the price editor listing Pet Food ("no NPC") and the scroll but no star. The owner's
live check, with the switch on: feed the pet from a quick slot while the clock runs (no
price: the net equals the mesos; a Pet Food price drops it after the next inventory look;
the log line lists "Pet Food x1"), and use a Return Scroll from a quick slot while farming
(the log line's Items used lists it, best effort).

---

## The Windows port (Phases 17 to 25)

**Owner decision (2026-12-16): msct runs natively on Windows.** Until now msct is macOS
only: every platform adapter is a `darwin && cgo` pair whose other side returns
`ErrUnsupported`, and `cmd/msct/main.go` names the macOS adapters directly. The core, the
engine, the overlay and the API are plain Go (`docs/subsystems/adapters.md`, "A Windows
backend"), so the port is new adapters plus wiring, and nothing in the core changes but one
rule (`Window.MaxTitleBar`, Phase 17). The plan was reviewed adversarially (verdict:
revise); all 13 findings are folded into the phases below.

Owner decisions:

- **Cross-compile only.** Nobody runs msct on Windows during this work. The Windows code is
  pure Go (`golang.org/x/sys/windows`, syscalls, hand-written COM vtables), with no cgo,
  built and vetted from the Mac with `GOOS=windows`. The checks against a real system are
  Windows-only tests, which skip without a desktop and run in a CI workflow, and
  `tools/doctor`, which the owner runs later.
- **Text OCR: Windows.Media.Ocr**, through hand-bound WinRT (no go-ole).
- **Layout: new Windows packages** named after the Windows API (`win32`, `gdi`, `winocr`,
  `winhotkey`, and `graphicscapture` if Phase 25 is needed). The plain-Go logic the macOS
  adapters hold today moves out into `internal/hotkeys`, `internal/windowmatch` and
  `internal/platformrules`, which are not adapters. `cmd/msct` gets one wiring file per
  system.
- **Extra scope:** `tools/doctor` and `tools/capture` run on Windows; `task exe` builds the
  exe with an icon and version information and no console window; a GitHub Actions workflow
  for Windows is written (never pushed by an agent).
- **The resources** (`.syso`) come from an in-repo `tools/winres`; nothing downloaded is run.
- **The data folder** stays `os.UserConfigDir()`, which is `%AppData%\msct` on Windows. No
  config change.
- **`task exe` builds amd64 only.** arm64 is still vetted.
- **The CI workflow is manual only** (`workflow_dispatch`) and installs nothing on the
  runner. The OCR test skips when the en-US language pack is missing.

Facts checked against the source before the plan was written:

- **Ebitengine v2.10.7 on Windows:** it makes the process per-monitor DPI aware (v2) when
  GLFW starts; a transparent window runs on OpenGL 3.2, not DirectX; `SetWindowFloating` is
  `HWND_TOPMOST`; mouse passthrough is `WS_EX_TRANSPARENT|WS_EX_LAYERED`; `InitUnfocused`
  shows the window with `SW_SHOWNA`; `RunGameOptions.SkipTaskbar` exists (Windows only); the
  window's position is the monitor's origin in pixels plus round(DIP × scale); the window
  class is `GLFW30`, and GLFW's helper window is titled `GLFW message window`; `hideconsole`
  is blank-imported.
- `GOOS=windows go build ./...` and `GOOS=windows go vet ./...` already pass: every macOS
  adapter compiles to its stub.
- `golang.org/x/sys v0.49.0` is already in `go.sum` (indirect), so nothing is downloaded.
- **Two tests fail on amd64** (a Rosetta run), and the Windows runner is amd64:
  `TestHUDEdgesHoldTheQuickSlots` (`internal/core/domain/desktop_dock_test.go:344`, a delta
  of exactly 0.01) and `TestReplayOfTwoMapsGivesTheHandWorkedLog`
  (`tools/replay/maps_test.go:90`, `Text.Missed` = 2, the textfile cross-CPU limit already
  documented). Phase 17 fixes both.
- The reviewer confirmed every Ebitengine, build and amd64 claim, and that a client-area
  frame with `MaxTitleBar = 0` holds through `Measure`, the cut, `Bands`, `Repeat` and
  `Dock`.

**Standing rules for every Windows phase:**

1. **Thin system file, fat plain file.** Decisions live in untagged Go behind a small
   unexported interface (as `carbon`'s `registrar`) and are tested on the Mac with fakes.
2. **Pairs.** `x_windows.go` (`//go:build windows`) and `x_other.go` (`//go:build !windows`,
   returning `*valobj.ErrUnsupported`). No cgo.
3. **No package-level variables.** DLL and proc handles are fields built in the constructor.
4. **Vet-clean pointers.** A `uintptr` variable is never converted to a pointer; memory a
   call returns is copied out with `RtlMoveMemory`.
5. **Layouts in plain files.** Struct layouts, vtable slots and IIDs sit in an untagged
   file; a test on every system checks their `unsafe.Sizeof` and that every IID parses.
6. **Windows-only tests** use `internal/wintest` and `t.Skip` without a desktop. Clipboard,
   Explorer and alert tests run only when an environment variable opts in, as `appkit`'s
   do.
7. **`LazyProc.Call` results.** Most APIs named below are not in x/sys and go through
   `LazyProc`, whose third result is never nil (`dll_windows.go:310`). Each package has one
   unexported helper that turns `(r1, errno)` into a typed error, through a pure function
   tested on the Mac. The `err` from `Call` is never tested against nil.
8. **Callbacks are made once.** Each `windows.NewCallback` is built in the constructor and
   kept on the struct, because the runtime throws after 2000 callbacks. Per-call state goes
   through the callback's pointer parameter; a callback is never made per call.
9. **Own GUID and RECT types.** Untagged layout files define their own GUID and RECT types,
   because x/sys/windows has no darwin files. `internal/wintest` has an untagged `doc.go`.
10. **The done check**, from Phase 17 on (`task check` runs it all):
    ```
    task build && task vet && task test && task fmt && task arch
    GOOS=linux go vet ./...
    GOOS=windows GOARCH=amd64 go build ./... && GOOS=windows GOARCH=amd64 go vet ./...
    GOOS=windows GOARCH=arm64 go vet ./...
    GOOS=darwin GOARCH=amd64 go test -count=1 ./...
    ```

Each phase is built by one `coder` agent, and the main session re-runs the done check
itself and reviews the diff against the phase before the next one starts. Nothing
Windows-specific runs on the Mac, so each report names the Windows-only tests that were only
compiled. **Gates that need the owner:** starting the workflow, and running `msct.exe` and
`tools/doctor` on Windows with the game open, which also decides Phase 25.

---

## Phase 17: Ground work, no behaviour change on macOS (Taskfile, tools/arch.sh, internal/hotkeys, internal/windowmatch, internal/platformrules, lockfile, cmd/msct, CI, docs)

Moves the plain Go that both systems need out of the macOS adapters, gives the lockfile and
`cmd/msct` a Windows side, and makes every check of the done check runnable, so the later
phases only add Windows packages. macOS behaves exactly as before.

- **Taskfile.** `build:windows`, `vet:windows` (amd64 and arm64), `vet:linux`, `test:amd64`
  and `check`, which runs the whole done check (standing rule 10).
- **`tools/arch.sh`** runs its four checks for `GOOS=darwin` and for `GOOS=windows`. A fifth
  check: `internal/hotkeys`, `internal/windowmatch` and `internal/platformrules` depend on no
  adapter, `internal/overlay`, `internal/engine`, Ebitengine or cgo.
- **New `internal/hotkeys/`** (not an adapter): `Gate` (today's `carbon/adapter.go` logic),
  the exported `Registrar`, `ErrTaken`, `ErrUnknownAction`, the actions, and `WithWait`
  (macOS pumps the run loop in `Stop`). The gate, fake and action tests move with it.
- **`internal/adapters/carbon/`** becomes a thin `Adapter` over `*hotkeys.Gate`. The keys,
  the pair, the shim and the smoke test stay.
  - `Gate` keeps today's shape: the registrar comes from a factory at `Start`.
    `carbon.WithEvery`, `WithOwnPID` and `WithRule` forward to the gate's options.
  - The test split: `TestKeyCodes` goes to `carbon/keys_test.go`. carbon keeps its own
    `quiet()`, and the smoke test uses `*hotkeys.ErrTaken`. `hotkeys_darwin.go` returns
    `&hotkeys.ErrTaken`.
  - One new glue test with a fake registrar covers the option forwarding and `Stop`.
  - The callers of `carbon.WithRule` and `*carbon.Adapter` in `cmd/msct/main.go` are
    updated.
- **New `internal/windowmatch/`**: `match.go` and its tests move from `quartz`
  (`Candidate`, `Pick`, `Explain`); `quartz` and `tools/doctor` use it.
- **`internal/adapters/lockfile/`** gets `lock_windows.go`: `LockFileEx`, exclusive and
  failing immediately, on a byte far past the content, so the PID stays readable.
  `lock_other.go` becomes `!unix && !windows`. `lockfile/adapter_test.go` and
  `cmd/msct/main_test.go` become `unix || windows`; the 0600 check stays Unix only.
- **`go.mod`:** `golang.org/x/sys` moves to the direct block by hand (no download).
- **`cmd/msct/platform.go`:** the `platform` struct holds the six ports, `hotkeys`, a
  `rules` hook and the closers.
  - `platform_mac.go` is untagged in this phase and holds today's wiring. `main.go` builds
    from `newPlatform(logger)`.
  - `alert` is a standalone function per system, not a field: `refused` runs before any port
    is built.
  - The `rules` hook is a new non-adapter package, `internal/platformrules`, with
    `func Adjust(r domain.Rules) domain.Rules`. `adjust_windows.go` sets
    `Window.MaxTitleBar = 0` (the Windows frame is the client area, Phase 18);
    `adjust_other.go` returns `r` unchanged. `cmd/msct`, `tools/doctor` and `tools/capture`
    all call it, so there is one source.
- **The amd64 test failures:**
  - `desktop_dock_test.go:344`: the delta is widened.
  - `tools/replay/maps_test.go`: only the `Text.Missed` and `Text.Added` assertions are
    gated on `runtime.GOARCH == "arm64"`, citing the textfile cross-CPU limit. The log
    assertions stay on every CPU, and no resize code changes.
  - `TestWithDataDirNoConfigDir` is made portable.
- **`.github/workflows/windows.yml`:** `workflow_dispatch` only; `windows-latest`;
  `setup-go` from `go.mod`; vet, build and test with `CGO_ENABLED=0`. Nothing is installed on
  the runner.
- **Docs**, with the paths updated in this phase: the platform pairs (`adapters.md`,
  `conventions.md`), the layout and the dependency rule (`architecture.md`), `testing.md`,
  `add-a-command.md`, `glossary.md`, `one-look.md` (`match.go`) and `errors.md` (the moved
  errors).

**Exit:** `task check` passes (standing rule 10), including `task arch` for both systems
with the fifth check, and the amd64 tests; every moved test still runs (none dropped); the
new carbon glue test passes; macOS is unchanged (`task run`, and the `tools/shot` pictures
are identical).

---

## Phase 18: `adapters/win32`, the window list and coordinates (adapters, internal/wintest, tools/doctor)

`ports.Windows` on Windows.

- **ID** is `uint32(HWND)`. **`List`** is `EnumWindows` (Z order, `WS_VISIBLE` only);
  `OnScreen` is false when the window is iconic or DWM-cloaked.
- **Frame = client area** (`GetClientRect` and `ClientToScreen`); an iconic window reports
  its restored rect (`GetWindowPlacement`). This is why `platformrules` sets
  `MaxTitleBar = 0` on Windows.
- **Points** are the monitor's pixel origin plus the offset divided by the monitor's scale
  (Ebitengine's mapping). `toPoints` and `toPixels` are pure, in `points.go`. `toPixels` for
  a point on no monitor uses the nearest monitor.
- **Layer** is 0, or `valobj.LayerTopmost` for `WS_EX_TOPMOST`.
- **Owner** is the exe's `FileDescription`, else the exe's base name, else the window class.
  Descriptions are cached by exe path. **Title** comes from `InternalGetWindowText`.
- The shell window (`GetShellWindow`, Program Manager) is left out of the list.
- **`Frontmost`** is `GetForegroundWindow`. **`ScreenAccess`** answers true.
- **`NewAdapter`** sets per-monitor-v2 DPI awareness. Access denied, because the manifest
  already set it, counts as success.
- **Doctor extras:** `Candidates`, `DisplayScale`, `Describe`.
- **New `internal/wintest`:** a real window on its own message-loop thread, for the
  Windows-only tests (standing rule 6).

Tests: the points (scales, several monitors, a negative origin, the round trip); the adapter
over a `fakeDesktop`; the struct sizes; the stub; a Windows smoke test.

**Exit:** `task check` passes; the points, adapter, layout and stub tests pass on the Mac;
the Windows smoke test compiles under the Windows vet (it runs in the workflow).

---

## Phase 19: `win32` overlay window, clipboard, opener and alert; the shell on Windows (adapters/win32, internal/overlay)

`ports.OverlayWindow`, `ports.Clipboard` and `ports.Opener` on Windows, the alert, and the
overlay's shell built for Windows.

- **The overlay window** is the own-process `GLFW30` window not titled
  `GLFW message window`. It is found with its own enumeration, hidden windows included,
  because `Place` runs while the window is hidden.
- **`Raise`** is `SetWindowPos(HWND_TOPMOST, NOMOVE|NOSIZE|NOACTIVATE)`.
- **`Place`** is `toPixels` then `SetWindowPos`, read back and retried once.
- **`TopLeft`** is `GetWindowRect`, turned into points.
- **`SetActivation(accessory)`** sets or clears `WS_EX_TOOLWINDOW`, keeping the other bits,
  so the taskbar button stays away across a hide and a show. `SkipTaskbar` is set as well.
- **The clipboard** takes `CF_UNICODETEXT`, opened with the overlay's HWND, with retries.
- **`Open`** is `ShellExecute("explore")` on a folder.
- **`Alert`** is `MessageBoxTimeoutW`, or `MessageBoxW` when user32 lacks it.
- **Overlay build tags:** `shell.go` and `shell_test.go` become `(darwin && cgo) || windows`;
  `shell_other.go` and `stub_test.go` become `(!darwin || !cgo) && !windows`.
- **Smoke test:** the session probe is per system. When the graphics driver cannot be
  created (no OpenGL 3.2 on the runner), the child prints a distinct line and the parent
  calls `t.Skip`.
- **macOS wording:**
  - `overlay.WithOptionKeyName("Alt")` covers every "Option" site: `hotkeys.go:32,80,132,205`
    and `card.go:233`, including the `valobj.Hotkey.String()` uses. The stored form stays
    `Option+…`.
  - `logmodel.go:495` "(kept on this Mac only)" and the `-accessory` flag's help get wording
    that fits both systems.

Tests: the window filter, the extended-style bits and the read-back retry behind fakes on
the Mac; the clipboard, Explorer and alert tests on Windows behind their opt-in variable;
the overlay's tag split (the shell tests build on Windows, the stub tests on Linux); the
Option key name.

**Exit:** `task check` passes; the overlay's shell and its tests compile for Windows, and
the stub tests for Linux; with the default option name every macOS label reads as before.

---

## Phase 20: `adapters/gdi`, capture (adapters/gdi, ports)

`ports.Capture` on Windows.

- `PrintWindow(PW_CLIENTONLY|PW_RENDERFULLCONTENT)` into a top-down 32-bit DIB, with alpha
  forced to 255. A failed call is an error; failure is never inferred from a black picture.
- The adapter holds `ports.Windows`. `Frame.Scale` is the picture's width over the window's
  width in points, both taken from the client rect at capture time.
- An iconic window, or a 0×0 client area, gets a typed error (`*valobj.ErrPlatform`)
  without calling `PrintWindow`, so `GameWindow.explain` reports it as minimised.
- It captures in the window's own DPI awareness context, with the thread locked.
- A timeout bridge: 3 s or the context's deadline, then `ErrTimeout`. `Shot` for doctor;
  `Close`.
- The `ports.Capture` doc says the Frame matches `ports.Windows`' frame: the whole window on
  macOS, the client area on Windows.

Tests: the minimised and empty-client cases against a fake (no `PrintWindow` call), the
scale, the alpha fill, the timeout, the layouts and the stub.

**Exit:** `task check` passes; the fake-backed tests pass on the Mac.

---

## Phase 21: `adapters/winhotkey` (adapters/winhotkey, internal/hotkeys)

The global hotkeys on Windows, behind the same `hotkeys.Gate` as carbon.

- **Keys:** a virtual-key table (0–9, A–Z, F1–F12); Ctrl is `MOD_CONTROL`, Option is
  `MOD_ALT`, Shift is `MOD_SHIFT`, plus `MOD_NOREPEAT`.
- **Registrar:** one locked-thread goroutine that creates its message queue
  (`PeekMessage`) and signals it is ready before the first `PostThreadMessageW`. Register
  and unregister go over a channel woken by `PostThreadMessageW` (a 2 s wait, then
  `ErrTimeout`). Error 1409 is `hotkeys.ErrTaken`. `WM_HOTKEY` is a non-blocking send.
- **`Adapter`** wraps `hotkeys.Gate`.

Tests: the key table and the modifiers, error 1409 to `*hotkeys.ErrTaken` through the pure
error helper (standing rule 7), the glue with a fake registrar, the stub; a Windows-only
registration test.

**Exit:** `task check` passes; the key, error and glue tests pass on the Mac.

---

## Phase 22: `adapters/winocr`, Windows.Media.Ocr (adapters/winocr, ports)

`ports.TextRecognizer` on Windows.

- No go-ole: about 150 lines of combase plumbing. `CoIncrementMTAUsage`; the engine comes
  from "en-US" (`WithLanguage`), then the user's profile languages, else `ErrNoLanguage`
  (only the text parts pause).
- Grey, then padded BGRA, then a `Buffer` through `IBufferByteAccess`, then
  `SoftwareBitmap.CreateCopyFromBuffer`.
- `RecognizeAsync`; `IAsyncInfo.get_Status` is polled for up to 15 s or the context's
  deadline, then `Cancel` and `ErrTimeout`.
- Words are sorted by their left edge and joined with spaces (as `vision` does).
- `com.go` holds the IIDs and the vtable slots. Each one cites a pinned public source: the
  SDK idl or header and its version.

Tests: every parameterized IID is computed by a Mac test from its signature string; a Mac
test checks the BGRA padding; the word order; the layouts and the stub; a Windows-only test
reads a drawn line and skips without the en-US language pack.

**Exit:** `task check` passes; the IID, padding and word-order tests pass on the Mac.

---

## Phase 23: Wiring, tools and the console (cmd/msct, tools/doctor, tools/capture)

msct, doctor and capture built for Windows from the Windows adapters.

- `platform_mac.go` gets `//go:build !windows`.
- **New `platform_windows.go`** wires `win32`, `gdi`, `winocr` and `winhotkey`, and passes
  `overlay.WithOptionKeyName("Alt")`. The Windows rules come from `platformrules.Adjust`.
- **`console_windows.go`** runs first in `main()`, before `run` reads `os.Stdout` and
  `os.Stderr`. When the standard handles are invalid, it calls
  `AttachConsole(ATTACH_PARENT_PROCESS)`, reopens `CONOUT$` and assigns `os.Stdout` and
  `os.Stderr`. Valid handles are left alone, so a redirect still works.
- **`tools/doctor`** has `doctor_mac.go` and `doctor_windows.go`. The Windows run prints:
  - the process's DPI awareness, and every candidate;
  - the pick;
  - a client-only shot and a whole-window shot, each with its black share;
  - the timing, and the PNGs;
  - with `-ocr`, the text read.
- **`tools/capture`** has one platform file per system.
- doctor and capture take the Windows rules from the same source as msct
  (`platformrules.Adjust`).

**Exit:** `task check` passes, and
`GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/msct ./tools/doctor ./tools/capture`
succeeds; the macOS wiring is unchanged (`task run`).

---

## Phase 24: `task exe`, the icon and the docs (tools/winres, packaging, Taskfile, CI, docs)

- **In-repo `tools/winres`** writes the ico, the `VS_VERSIONINFO` and a COFF `.rsrc`
  `.syso` for amd64. Nothing downloaded is run. `-check` parses the linked exe with the
  standard library's `debug/pe`, then walks the resource directory itself.
- **Checked-in packaging:** `packaging/windows/msct.exe.manifest` and
  `packaging/icon/msct.ico`.
- **Taskfile:**
  - `ico`.
  - `exe`, amd64 only: it writes `cmd/msct/rsrc_windows_amd64.syso`, builds with
    `-H=windowsgui`, runs `-check`, then removes the `.syso`.
  - `.gitignore` gains `*.syso` and `*.exe`.
- **The workflow** also builds the exe.
- **Docs:**
  - `architecture.md`.
  - `adapters.md`: the new sections, and an "unverified on Windows" table: `PrintWindow` on
    the game; hotkeys against DirectInput or raw input and against an elevated game;
    `SkipTaskbar` or `WS_EX_TOOLWINDOW`; OpenGL 3.2 on the runner; the en-US OCR's quality;
    placement across monitors of mixed DPI.
  - overlay, engine, ports, configuration, database, tunables (`MaxTitleBar`).
  - getting-started, dev-tools, testing, add-a-port-and-adapter.
  - the README, the icon's README, history.

**Exit:** `task check` passes; `task exe` builds `build/msct.exe` and
`GOOS=darwin go run ./tools/winres -check build/msct.exe` finds the icon, the version and
the manifest; no `.syso` is left in `cmd/msct`; every unverified item is in the
`adapters.md` table.

---

## Phase 25 (gated on the owner's doctor run): `adapters/graphicscapture`

Built only if the owner's `tools/doctor` run shows that `PrintWindow` gives a black or stale
picture of the game. Windows.Graphics.Capture over D3D11 becomes the game's capture; the
WinRT plumbing of `winocr` is lifted into `internal/winrt`, which both use. The standing
rules hold.

**Exit:** `task check` passes, and the owner's doctor run on Windows shows a picture of the
game that is not black.

---

## Risks and how the plan handles them

| Risk | Handling |
|---|---|
| The picture is not the game's exact pixels (title bar, shadow, cursor, colour space, double resample) | Capture options fixed in the adapter; Phase 1 fidelity exit; Phase 2 "blur 0" exit; Phase 3 scale cross-check |
| Go image maths differs from OpenCV, so the thresholds misfire | OpenCV golden vectors for `pixel`; recorded answers as expected values |
| The real test frames do not prove the newer readers | Generated synthetic scenes are the acceptance suite; harvested frames confirm on the real game |
| The game window is not matched on this machine | Phase 1 gate on `doctor`'s dump; configurable matcher; "Pick window" in the overlay |
| ScreenCaptureKit cost, prompts, or no callback in a CLI | Measured in Phase 1; cached `SCStream`, `NSApplication` in tools, and `dlsym` capture as fallbacks |
| Overlay under the game, or a click deactivates the game | `OverlayWindow.Raise` on the main thread, re-applied after floating; activation policy tested; stop condition for fullscreen; hotkeys and click-through |
| Data races between the look loop and the UI | Single-owner engine goroutine, commands and published copies; `-race` on engine tests |
| A reader panics on an odd window size, or the app closes mid-write | Per-part and per-look `recover`; ordered shutdown with a journal flush |
| Ebitengine redraw cost next to a game | Measured in Phase 1; low TPS, no clear-every-frame, redraw only when the Snapshot changes |
| Ports drawn too early and wrong | First cut in Phase 0; each phase lists the ports it makes real; interfaces change freely until a second implementation exists |
| The mesos box reader had only ever run as a second opinion | Strict "one clear answer" rules plus `MesoTracker` confirmations; synthetic suite and a windowed live check gate Phase 6 |
| Vision misreads small names | Upscale, vote, snap to the map list; rename in the log as the manual escape |
| Harvested frames contain character and player names | `frames/` is git-ignored; name strips are blacked out before a fixture is committed (the readers never read them) |
| The Windows code is never run during the port (cross-compile only) | Decisions in untagged Go tested on the Mac with fakes (standing rule 1); Windows-only tests compiled by the Windows vet and run in the hand-started workflow; `tools/doctor` on Windows for the owner |
| Float differences on the amd64 Windows runner | The amd64 tests (Rosetta) are part of the done check; the two known failures are fixed in Phase 17 |
| How Nexon's Windows anti-cheat treats `PrintWindow` or a topmost overlay is unknown | Not engineered around; the owner's first run on Windows shows it |
| An exclusive-fullscreen game cannot be overlaid | A known limit, documented, not engineered around |
| Everything game-specific on Windows (the owner name, a capture that is not black, the DPI, the OCR) is unverified | Waits on the owner's first `tools/doctor` run on Windows, which also decides Phase 25 |
| `PrintWindow` gives a black or stale picture of the game | A failed call is an error, never inferred from black; doctor prints each shot's black share; Phase 25 (Windows.Graphics.Capture) if it does |
| Unverified on Windows: hotkeys against DirectInput or raw input and an elevated game; `SkipTaskbar` or `WS_EX_TOOLWINDOW`; OpenGL 3.2 on the runner; the en-US OCR's quality; placement across monitors of mixed DPI | Listed in `adapters.md`'s "unverified on Windows" table (Phase 24); the overlay smoke test skips without OpenGL 3.2; the OCR test skips without the en-US pack |

## Verification (end to end)

- Per phase: `GOOS=darwin go vet ./... && GOOS=darwin go test -race -count=1 ./...`, plus `gofmt -l .`.
- `task arch`: `GOOS=darwin go list -deps ./internal/core/...` contains no
  `internal/adapters`, `internal/overlay`, `internal/engine`, `ebiten` or `C`, and its only
  sibling package is `internal/pixel`; `core/entity` and `core/valobj` list no
  `internal/ports`; `internal/pixel` lists no msct package other than `core/valobj`.
- Offline: `GOOS=darwin go run ./tools/readframe testdata/frames/exp_full-1920x1080.png -debug /tmp/out.png`.
- Deterministic session: `GOOS=darwin go run ./tools/replay DIR`, compared with a recorded expectation.
- Live: `GOOS=darwin go run ./tools/doctor`, then `go run ./cmd/msct -headless`, then the
  overlay next to the running game, checking EXP/hr against two manual screenshots.
- Windows phases (17 to 25): the done check (standing rule 10, `task check`), run by the
  coder and re-run independently by the main session, plus a diff review against the phase.
- macOS unchanged by the Windows port: `task run`, and the `tools/shot` pictures identical.
- Windows build: `GOOS=windows GOARCH=amd64 go build -o /dev/null ./cmd/msct ./tools/doctor ./tools/capture`;
  `task exe`, then `tools/winres -check build/msct.exe`. The Windows-only tests compile under
  the Windows vet and run in `.github/workflows/windows.yml` when the owner starts it.
- Windows live: the real-game facts (the owner name, a capture that is not black, the DPI,
  the OCR) are confirmed only by the owner running `msct.exe` and `tools/doctor` on
  Windows; until then they are listed as unverified in `docs/subsystems/adapters.md`.

## Adversarial review (applied)

A separate agent reviewed the previous draft against the pinned checkout's source, the
Apple SDK headers and Ebitengine's source. Verdict: **Revise**. I spot-checked its
key evidence and folded in all 18 findings:

- **Blocker:** Phase 5/6/8 exits named fixtures the readers cannot pass or were never run
  on → mandatory parity goldens and generated synthetic suites.
- **Major:** client area vs window frame; capture options; two dropped safety nets
  (weak-scale party fallback, the %-only guard); no way to call the window-raise from the
  wiring and wrong Ebitengine assumptions; `Screen` shared across goroutines; no shutdown
  order or panic containment; system-wide hotkeys; an image type that broke the dependency rule.
- **Minor:** three-value returns, Phase 0 not building, a false invariant in the randomised
  test, image goldens Ebitengine cannot produce, missing text field/clipboard/opener, two
  time sources, SQLite pragmas and backup signature, hard-coded window match, names in fixtures.

After the review the owner removed the `core/service` layer: its responsibilities (one
capture per look and the client-area crop, OCR batching and pause, log transactions,
settings) moved into domain objects that hold the secondary ports directly. This also
settles the reviewer's note that the services duplicated their ports' signatures.

Not adopted: editing `init.sql` in place with no migration files (the reviewer also set it
aside; a desktop app's database outlives upgrades, so versioned migrations
stay). Still open until Phase 1 measures them: everything listed under that phase's exit
criteria. meowdb's terms were checked in Phase 0; the outcome is under "Decisions and
corrections since approval".
