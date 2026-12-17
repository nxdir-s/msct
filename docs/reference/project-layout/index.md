---
title: "Project layout"
linkTitle: "Project layout"
description: "Where everything in the msct repository lives: the full repository tree, the top-level directories, every package under internal/ with the page that explains it, and the overlay's files."
keywords:
  - msct
  - layout
  - repository
  - packages
  - files
weight: 200
---

# Project layout

This page lists where things are in the msct repository: the full tree, the top-level directories, the packages under `internal/`, and the files of the overlay.
How the packages fit together is in [Architecture](../../how-msct-works/architecture/index.md).

## Repository tree

```text
cmd/msct/main.go                    composition root: the overlay app (-headless prints instead of drawing)
cmd/msct/platform.go                what msct takes from the system; platform_mac.go and platform_windows.go build it
cmd/msct/console.go                 Windows: standard output and error to the terminal's console when they go nowhere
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
    carbon/                         inbound: global hotkeys calling ports.API, registered while the game or msct is in front
    winhotkey/                      inbound, Windows: the same hotkeys (RegisterHotKey on a locked thread of their own), behind the same gate
    lockfile/                       one copy of msct per data directory (flock, or LockFileEx on Windows, on msct.lock); used by cmd/msct only
    quartz/                         outbound: window list, one window's bounds, frontmost app, Screen Recording permission
    win32/                          outbound, Windows: window list (client areas in points), one window's bounds, foreground window
    screencapturekit/               outbound: window-alone capture
    gdi/                            outbound, Windows: one window's client area (PrintWindow into a DIB), in the window's own DPI awareness
    vision/                         outbound: text recognition
    winocr/                         outbound, Windows: text recognition (Windows.Media.Ocr over hand-bound WinRT, no cgo)
    appkit/                         outbound: overlay window level, place and activation, pasteboard, open folder; an alert for cmd/msct
    sqlite/                         outbound: log and settings; migrations/*.sql
    replay/                         outbound: Windows + Capture + Clock served from a folder of PNGs
    textfile/                       outbound: text recognition answered from a file of recorded answers (tools/replay)
  hotkeys/                          not an adapter: the hotkeys' Gate, Registrar and actions, shared by every system's hotkey adapter
  windowmatch/                      not an adapter: the game window rule (Candidate, Pick, Explain), shared by every system's window list
  platformrules/                    not an adapter: Adjust, the domain's rules for this system (a pair: adjust_windows.go, adjust_other.go)
  wintest/                          not an adapter, for tests only: a real window on its own message-loop thread, for the Windows-only tests
  engine/                           look loop + mailbox; drives ports.Watcher; owns the clock
  headless/                         a ports.Watcher that prints one line per look, for msct -headless and tools/replay
  overlay/                          Ebitengine delivery: views + kit/ (widgets); uses ports.API and ports.OverlayWindow
  config/                           config.New(config.WithX()...) from env, typed errors
  logs/                             slog handler
assets/                             embed.go + game font JSON, potion table, star table, party shapes, filter bar, Manrope, README.md, NOTICE.md
tools/{doctor,capture,readframe,replay,shot,npz2png,winres}/main.go   Go dev tools; tools/internal/frames is what several of them share
tools/arch.sh                       the dependency rule of docs/reference/dependency-rule/index.md, run by `task arch`
tools/parity/                       dev-only Python: msct's own scripts calling OpenCV, write goldens and drawn scenes (not part of the build; nothing downloaded is ever run, except the pinned test-scene generators and readers, in a network-blocked sandbox, to write test data)
docs/_index.md                      the index of the documentation: start there
docs/how-msct-works/architecture/index.md   the architecture overview
docs/use/counting-rules/index.md    the tracking rules in plain words
docs/plan.md, docs/history.md       the build plan, and what each phase built
docs/{get-started,use,how-msct-works,develop,reference,troubleshoot}/   first steps, using the overlay, how each part works, how to work here, lookup pages, symptoms and fixes
packaging/Info.plist                the bundle's Info.plist; `task app` builds build/msct.app (git-ignored) and signs it ad hoc
packaging/icon/                     the app icon: two SVGs, and the checked-in AppIcon.icns (`task icon`) and msct.ico (`task ico`) rendered from them
packaging/windows/msct.exe.manifest msct.exe's manifest (DPI awareness, Windows 10 and 11, asInvoker); `task exe` builds build/msct.exe with it, the icon and a version through tools/winres
testdata/{frames,synth,golden,replay}/   test frames; scenes drawn by tools/parity (with OpenCV, and by the pinned test-scene generators); OpenCV's outputs and the recorded answers; drawn sessions to replay
Taskfile.yml                        the tasks; every go command with GOOS=darwin, the cross checks with GOOS=windows or linux; `task check` runs them all
.github/workflows/windows.yml       vet, build and test on a Windows runner, with cgo off, then msct.exe as `task exe` builds it; started by hand only
.github/workflows/docs.yml          builds the documentation site with Hugo and deploys it to GitHub Pages, on a push to main that changes docs/, site/ or the workflow
site/hugo.toml                      the documentation site's Hugo configuration; `task docs` serves the site, `task docs:build` builds it into site/public/ (git-ignored)
site/go.mod, site/go.sum            the Relearn theme, pinned as a Hugo module
site/layouts/                       the site's overrides of Relearn: the link render hook (_markup/render-link.html) and the heading partial
```

Which phase of the build plan built which of these is in [docs/history.md](../../history.md).

## Top-level directories

| Path | What is there |
|---|---|
| `cmd/msct/` | The composition root: `main.go` wires outbound adapters, domain objects, inbound adapters, then the runtime |
| `internal/` | The program; refer to [Packages under internal](#packages-under-internal) |
| `assets/` | The files msct reads at run time, embedded by `embed.go`: the game's font descriptions, the item and star tables, the party bar shape, the status bar picture, the Manrope typeface. `assets/README.md` lists them, `assets/NOTICE.md` holds the notices |
| `tools/` | The development tools and `arch.sh`: [Development tools](../tools/_index.md). `tools/parity/` is dev-only Python and no part of the build |
| `testdata/` | `frames`, `synth`, `golden` and `replay`: [Test data](../test-data/index.md) |
| `packaging/` | `Info.plist` for the bundle, `icon/` with the app icon, its SVGs and the Windows `msct.ico`, and `windows/` with `msct.exe`'s manifest |
| `docs/` | These documents; [plan.md](../../plan.md) is the build history |
| `Taskfile.yml` | The tasks: [Task targets](../task-targets/index.md) |
| `site/` | The documentation site, built by Hugo from `docs/`: `hugo.toml`, `go.mod` and `go.sum` pinning the Relearn theme, and `layouts/` with the overrides. `public/` is git-ignored: [Preview the documentation site](../../develop/preview-documentation-site/index.md) |
| `.github/workflows/` | `windows.yml`, the Windows checks, started by hand, and `docs.yml`, which deploys the documentation site to GitHub Pages |
| `CLAUDE.md` | The rules that bind every change: commands, conventions, workflow, limits |
| `build/` | Git-ignored: what `task app` and `task exe` make, and the scratch work of `task icon` and `task ico` |
| `frames/` | Git-ignored: your own captures of the game. They show names: refer to [Contributor limits](../../develop/contributor-limits/index.md) |

## Packages under internal

| Package | What it is | Explained in |
|---|---|---|
| `ports` | Every interface: primary, secondary, and one per domain object | [Ports](../ports/index.md) |
| `core/entity` | Things with identity, and catalogue data (fonts, tables, levels, settings, log lines) | [Data model](../data-model/index.md) |
| `core/valobj` | Value objects: image types, readings, the snapshot, commands, typed errors | [Data model](../data-model/index.md), [Errors](../errors/index.md) |
| `core/domain` | The rules: `Screen` and the readers, `Session` and the trackers, `Journal`, and the port holders | [One look](../../how-msct-works/one-look/index.md), [EXP line](../../how-msct-works/exp-line/index.md), [Session](../../how-msct-works/session/index.md), [Mesos](../../how-msct-works/mesos/index.md), [Map name and class](../../how-msct-works/map-name-and-class/index.md), [Party and items](../../how-msct-works/party-and-items/index.md), [Farming log](../../how-msct-works/farming-log/index.md) |
| `pixel` | Pure image maths over `valobj` image types; no I/O, no cgo | [Pixel](../../how-msct-works/pixel/index.md) |
| `engine` | The look loop and the mailbox; one goroutine owns the stateful domain objects | [Engine](../../how-msct-works/engine/index.md) |
| `overlay`, `overlay/kit` | The Ebitengine window: the card, the panels, the dock, and the widgets | [Overlay](../../how-msct-works/overlay/index.md), [Overlay files](#overlay-files) |
| `headless` | A `ports.Watcher` that prints one line per look, for `msct -headless` and `tools/replay` | [Development tools](../tools/_index.md) |
| `config` | The start-up configuration, from the environment | [Configuration](../configuration/index.md) |
| `logs` | The `slog` handler that adds a context's attributes to each record | [Log messages](../log-messages/index.md) |
| `hotkeys` | Not an adapter: the hotkeys' `Gate` (when they are registered) and what a press does, shared by every system | [Adapters](../../how-msct-works/adapters/_index.md) |
| `windowmatch` | Not an adapter: the game window rule, shared by every system's window list | [One look](../../how-msct-works/one-look/index.md) |
| `platformrules` | Not an adapter: `Adjust`, the domain's rules for this system | [Architecture](../../how-msct-works/architecture/index.md) |
| `adapters/api` | Inbound: `ports.API`, commands to the mailbox and reads from the board | [api and watcher](../../how-msct-works/adapters/portable-adapters/index.md#api-and-watcher) |
| `adapters/watcher` | Inbound: `ports.Watcher` over `domain.Watch` | [api and watcher](../../how-msct-works/adapters/portable-adapters/index.md#api-and-watcher) |
| `adapters/carbon` | Inbound: global hotkeys that call `ports.API`, Carbon's registrar under a `hotkeys.Gate` | [carbon](../../how-msct-works/adapters/macos-adapters/index.md#carbon) |
| `adapters/lockfile` | One copy of msct per data folder; used by `cmd/msct` only | [lockfile](../../how-msct-works/adapters/portable-adapters/index.md#lockfile) |
| `adapters/quartz` | Outbound: the window list, a window's bounds, the app in front, the permission | [quartz](../../how-msct-works/adapters/macos-adapters/index.md#quartz) |
| `adapters/screencapturekit` | Outbound: a picture of one window | [screencapturekit](../../how-msct-works/adapters/macos-adapters/index.md#screencapturekit) |
| `adapters/vision` | Outbound: text recognition | [vision](../../how-msct-works/adapters/macos-adapters/index.md#vision) |
| `adapters/appkit` | Outbound: the overlay window's level and place, the clipboard, opening a folder | [appkit](../../how-msct-works/adapters/macos-adapters/index.md#appkit) |
| `adapters/sqlite` | Outbound: the log and the settings, with `migrations/*.sql` | [sqlite](../../how-msct-works/adapters/portable-adapters/index.md#sqlite), [Database](../database/index.md) |
| `adapters/replay` | Outbound: windows, capture and clock served from a folder of PNGs | [replay](../../how-msct-works/adapters/portable-adapters/index.md#replay) |
| `adapters/textfile` | Outbound: text recognition answered from recorded answers | [textfile](../../how-msct-works/adapters/portable-adapters/index.md#textfile) |

## Overlay files

The files of `internal/overlay`, with `kit/` for `internal/overlay/kit`:

| File | What it holds |
|---|---|
| `overlay.go` | `Overlay`, `NewOverlay`, the options, `Run`; `Script` and `Director`; `drag`; the loop's constants (`ticksPerSecond`, `idleAfter`, `idleFrame`) |
| `shell.go` | the `ebiten.Game`: input, `Update`, `Draw`, the dock poller, placing, showing, hiding, idling |
| `shell_other.go` | the stub `run` where there is no window adapter (neither macOS nor Windows) |
| `ui.go` | `ui` and `Input`: polling the API, clicks, keys, fields, `save`, what each widget ID does (`act`) |
| `scene.go` | `Scene`, `View`, `Picture`, hit testing (`At`, `Find`, `IDs`), `Parts` for the tests |
| `layout.go` | `Layout`, the `state` struct, the `builder` and its text measuring, the panels' sizes, every widget ID |
| `card.go` | the docked card, its tab, the drawer and the pill |
| `panels.go` | the settings, View capture and Pick window panels |
| `logpanel.go` | the EXP log panel: its table and what stands under it |
| `logmodel.go` | log lines to table rows (party sizes folded), notes, the drawer's rows |
| `logui.go` | what the log panel's clicks do: select, note, copy, rename, delete |
| `prices.go` | the item price editor: its rows, its panel, parsing and storing a price |
| `hotkeys.go` | the hotkeys panel, choosing a key, and when click-through may be on |
| `dock.go` | `docker` (the docking machine), `dockCard`, `panelCorner`, `topLeft`, the width classes |
| `model.go` | `Card` and `NewCard` |
| `format.go` | numbers and times as text (`fmtCompact`, `fmtEta`, `groupDigits`) |
| `draw.go` | `painter`: a `Scene` onto an image, the capture pictures as textures |
| `kit/geometry.go` | `Point` and `Rect` in points, with `Overlaps`, `Within`, `Scaled` |
| `kit/theme.go` | `Theme` and `DefaultTheme`, the colours; `Alpha` |
| `kit/fonts.go` | `Fonts`: faces, measuring, `Elide`, `Wrap`; `MinTextSize` |
| `kit/widgets.go` | the widgets as structs: `Label`, `Button`, `Toggle`, `Progress`, `Panel`, `Pill`, `Dot`, `Line`, `List` |
| `kit/textfield.go` | `TextField`: one line of text, its caret and its keys |
| `kit/canvas.go` | `Canvas`: draws each widget with Ebitengine |

## Related documentation

- [Architecture](../../how-msct-works/architecture/index.md): the short picture of how the packages fit.
- [Glossary](../glossary/index.md): the words used here, such as look, part, reading, snapshot, and port holder.
- [Dependency rule](../dependency-rule/index.md): what each package may import.

## Source files

- `cmd/msct/main.go`
- `Taskfile.yml`
- `.gitignore`: `build/` and `frames/`
- `assets/embed.go`
- `assets/README.md`
- `assets/NOTICE.md`
- `packaging/Info.plist`
- `packaging/windows/msct.exe.manifest`
- `.github/workflows/windows.yml`
- `.github/workflows/docs.yml`
- `site/hugo.toml`
- `site/go.mod`
- `site/layouts/_markup/render-link.html`
- `site/layouts/partials/heading.html`
- `tools/arch.sh`
- `internal/overlay/*.go`
- `internal/overlay/kit/*.go`
- `CLAUDE.md`
