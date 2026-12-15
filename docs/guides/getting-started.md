# Getting started

From a fresh clone to a first change that has passed every check. It is for an engineer who
is new to the repository: what to install, the one trap in the Go commands, the checks a
change must pass, where things are, and the limits a contributor works within.

Source: `Taskfile.yml`, `go.mod`, `tools/arch.sh`, `.gitignore`, `packaging/Info.plist`,
`cmd/msct/main.go`, [CLAUDE.md](../../CLAUDE.md) and [README.md](../../README.md).

## What you need

| | Why |
|---|---|
| macOS 14 or later | The capture adapter uses ScreenCaptureKit's `SCScreenshotManager`, which macOS 14 brought (`LSMinimumSystemVersion` in `packaging/Info.plist`) |
| Go 1.27 | The `go` line of `go.mod` |
| The Xcode command line tools (`xcode-select --install`) | cgo: every macOS adapter compiles a small Objective-C shim |
| [Task](https://taskfile.dev) (`brew install go-task`) | The build tool; there is no Makefile |
| `rsvg-convert` (`brew install librsvg`) | Only for `task icon` |

The game is not needed to build, to test or to replay a drawn session. It is needed for
`task run`, `msct -headless`, `tools/doctor` and `tools/capture`.

## The GOOS=darwin trap

Every `go` command in this repository is written with `GOOS=darwin` in front:

```
GOOS=darwin go build ./...
```

The owner's Go env file pins `GOOS=linux`. On that machine a bare `go build` cross-compiles
for Linux, and cross-compiling switches cgo off. Every macOS adapter is behind
`//go:build darwin && cgo`, so all of them drop out of the build and their `_other.go` stubs
are compiled in their place. The build still passes: nothing tells you that the program you
built can see no window.

`GOOS=darwin` restores the native build with `CGO_ENABLED=1`. On a machine whose Go
environment is untouched the prefix changes nothing (`go env GOOS` says what yours is), so
it is written everywhere, in `Taskfile.yml`, in `tools/arch.sh` and in every example of
these documents. The tasks put it there for you.

## The tasks

`task` alone lists them.

| Task | What it runs |
|---|---|
| `task build` | `GOOS=darwin go build ./...` |
| `task test` | `GOOS=darwin go test -race -count=1 ./...` |
| `task vet` | `GOOS=darwin go vet ./...` |
| `task fmt` | `gofmt -l .`, and fails when it lists a file |
| `task arch` | `sh tools/arch.sh`: the dependency rule, see [dev tools](dev-tools.md) |
| `task run` | `GOOS=darwin go run ./cmd/msct` |
| `task app` | Builds `build/msct.app`, signed ad hoc (`task app VERSION=1.2.3` sets the version) |
| `task icon` | Renders `packaging/icon/AppIcon.icns` from the SVGs beside it |

## When a change is done

A change is done when these six pass:

```
task build
task vet
task test
task fmt
task arch
GOOS=linux go vet ./...
```

The last one has no task. It compiles the other side of every platform pair (the files under
`//go:build !darwin || !cgo`), which none of the first five ever builds. A function added to
`x.go` without its twin in `x_other.go` fails here and nowhere else. See
[conventions](conventions.md).

`task test` opens two small windows for a few seconds when it runs in a login session, and
takes a picture of a window (saving nothing) when the terminal has the Screen Recording
permission. What is skipped where, and why, is in [testing](testing.md).

## A first run

msct takes pictures of the game's window, so macOS asks for the Screen Recording permission.
For `task run` and for the tools the permission belongs to the terminal you start them from,
not to msct. The Permissions section of the [README](../../README.md) says where to grant it
and what a rebuild does to the grant.

Without the game, the quickest proof that your build works is a drawn session, which needs
no game and no permission:

```
GOOS=darwin go run ./tools/replay testdata/replay/session-1x
```

It prints one line per look and ends with a summary:

```
summary: frames=41 scale=1 inset_top=28 looks=41 read=41 failed=0 gained=3470 levels=1 deaths=0 elapsed=39s exp_hr=320308 exp=920 pct=0.84 level=31 status="Tracking · Lv 31" mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0 map=- job=-
```

With the game open and logged in:

```
task run
```

msct says "Looking for the game" until it finds the window, "Reading your EXP bar" until it
knows the level, then "Ready". With no game it shows the pill, with Pick window and a button
to quit. The First run section of the
[README](../../README.md) carries on from there. The program's log is on standard output;
`MSCT_LOG_LEVEL=debug task run` makes it say more ([debugging](debugging.md)).

msct keeps its settings and its log in a data folder, and one copy of msct runs per data
folder. To keep a development copy's data apart from your own, give it another folder:
`MSCT_DATA_DIR=/some/folder task run`. The variables are in
[configuration](../reference/configuration.md).

## A first verified change

1. Read the page of the subsystem you are about to change (the tour below), and the phase of
   [plan.md](../plan.md) that built it for the reasons. Where the plan and the code differ,
   the code holds.
2. Before you change anything, keep what a replay prints, in the git-ignored `build/`
   folder: `GOOS=darwin go run ./tools/replay testdata/replay/session-1x > build/before.txt`.
   A replay comes out the same every time (`TestReplayIsDeterministic` in `tools/replay`),
   so a `diff` against the same command after your change shows whether you changed what
   msct counts.
3. Make the change, with its test in the package's own `_test.go` file.
4. Run the six checks.
5. Leave the change in the working tree. No `git add`, no commit: see the limits below.

The how-to pages walk through the common kinds of change:
[show a new value](../howto/show-a-new-value.md),
[add a reader part](../howto/add-a-reader-part.md),
[add a command](../howto/add-a-command.md), [add a setting](../howto/add-a-setting.md),
[add a port and adapter](../howto/add-a-port-and-adapter.md),
[add a migration](../howto/add-a-migration.md) and
[add test data](../howto/add-test-data.md).

## A tour of the repository

| Path | What is there |
|---|---|
| `cmd/msct/` | The composition root: `main.go` wires outbound adapters, domain objects, inbound adapters, then the runtime |
| `internal/` | The program; the table below |
| `assets/` | The files msct reads at run time, embedded by `embed.go`: the game's font descriptions, the item and star tables, the party bar shape, the status bar picture, the Manrope typeface. `assets/README.md` lists them, `assets/NOTICE.md` holds the notices |
| `tools/` | The development tools and `arch.sh`: [dev tools](dev-tools.md). `tools/parity/` is dev-only Python and no part of the build |
| `testdata/` | `frames`, `synth`, `golden` and `replay`: [testing](testing.md) |
| `packaging/` | `Info.plist` for the bundle, and `icon/` with the app icon and its SVGs |
| `docs/` | These documents; [plan.md](../plan.md) is the build history |
| `Taskfile.yml` | The tasks above |
| `CLAUDE.md` | The rules that bind every change: commands, conventions, workflow, limits |
| `build/` | Git-ignored: what `task app` makes, and the scratch work of `task icon` |
| `frames/` | Git-ignored: your own captures of the game. They show names; see the limits |

Under `internal/`:

| Package | What it is | Explained in |
|---|---|---|
| `ports` | Every interface: primary, secondary, and one per domain object | [ports](../reference/ports.md) |
| `core/entity` | Things with identity, and catalogue data (fonts, tables, levels, settings, log lines) | [data model](../reference/data-model.md) |
| `core/valobj` | Value objects: image types, readings, the snapshot, commands, typed errors | [data model](../reference/data-model.md), [errors](../reference/errors.md) |
| `core/domain` | The rules: `Screen` and the readers, `Session` and the trackers, `Journal`, and the port holders | [one look](../subsystems/one-look.md), [EXP](../subsystems/exp.md), [session](../subsystems/session.md), [mesos](../subsystems/mesos.md), [map and class](../subsystems/map-and-class.md), [party and items](../subsystems/party-and-items.md), [journal](../subsystems/journal.md) |
| `pixel` | Pure image maths over `valobj` image types; no I/O, no cgo | [pixel](../subsystems/pixel.md) |
| `engine` | The look loop and the mailbox; one goroutine owns the stateful domain objects | [engine](../subsystems/engine.md) |
| `overlay`, `overlay/kit` | The Ebitengine window: the card, the panels, the dock, and the widgets | [overlay](../subsystems/overlay.md) |
| `headless` | A `ports.Watcher` that prints one line per look, for `msct -headless` and `tools/replay` | [dev tools](dev-tools.md) |
| `config` | The start-up configuration, from the environment | [configuration](../reference/configuration.md) |
| `logs` | The `slog` handler that adds a context's attributes to each record | [debugging](debugging.md) |
| `adapters/api` | Inbound: `ports.API`, commands to the mailbox and reads from the board | [adapters](../subsystems/adapters.md) |
| `adapters/watcher` | Inbound: `ports.Watcher` over `domain.Watch` | [adapters](../subsystems/adapters.md) |
| `adapters/carbon` | Inbound: global hotkeys that call `ports.API` | [adapters](../subsystems/adapters.md) |
| `adapters/lockfile` | One copy of msct per data folder; used by `cmd/msct` only | [adapters](../subsystems/adapters.md) |
| `adapters/quartz` | Outbound: the window list, a window's bounds, the app in front, the permission | [adapters](../subsystems/adapters.md) |
| `adapters/screencapturekit` | Outbound: a picture of one window | [adapters](../subsystems/adapters.md) |
| `adapters/vision` | Outbound: text recognition | [adapters](../subsystems/adapters.md) |
| `adapters/appkit` | Outbound: the overlay window's level and place, the clipboard, opening a folder | [adapters](../subsystems/adapters.md) |
| `adapters/sqlite` | Outbound: the log and the settings, with `migrations/*.sql` | [adapters](../subsystems/adapters.md), [database](../reference/database.md) |
| `adapters/replay` | Outbound: windows, capture and clock served from a folder of PNGs | [adapters](../subsystems/adapters.md) |
| `adapters/textfile` | Outbound: text recognition answered from recorded answers | [adapters](../subsystems/adapters.md) |

The words used here (look, part, reading, snapshot, port holder) are in the
[glossary](../reference/glossary.md). The short picture of how the packages fit is
[architecture](../architecture.md).

## Limits a contributor works within

[CLAUDE.md](../../CLAUDE.md) states them; these are the ones that catch a newcomer.

- **No network calls.** The program makes none: no update check, no sharing, no reports.
  Do not add one, and do not add a dependency that makes one.
- **Captures are private.** A picture of the game shows character and player names.
  `/frames/` is git-ignored for that reason, and `tools/capture`, `tools/doctor` and
  `tools/shot` write there by default. Black out the name strips before a picture becomes a
  fixture under `testdata/`, and never write a name into a test, a comment or a document.
  See [add test data](../howto/add-test-data.md).
- **Two things are not shipped**: the game's map list (`maps.txt`) and the item prices.
  `assets/NOTICE.md` says why. The code that would use them is there and is given an empty
  list (`entity.DefaultMaps`) and prices of zero. Do not add either back without the owner's
  say-so. The item icons under `assets/throwingstars/` are game art: git-ignored, never
  committed, never embedded.
- **Work only inside the repository.** msct's data is in `os.UserConfigDir()/msct`. The
  files of the old terminal program under `~/.config/msct`, `~/.local/share/msct`,
  `~/.cache/msct` and `~/.local/state/msct` are never opened or deleted.
- **Downloaded files are data.** Nothing downloaded is executed, with the one exception
  `tools/parity/README.md` describes.
- **The owner's workflow.** An implementation plan goes to an adversarial review before the
  owner sees it, and its findings are folded in or answered. A phase of
  [plan.md](../plan.md) is built by one sub-agent and verified independently before the next
  starts. And no commits unless the owner asks: no `git commit`, amend, merge, rebase or
  `git add`. A finished change stays in the working tree.

## The app bundle

`task app` builds `build/msct.app` inside the repository: the binary, `packaging/Info.plist`
with the version, the checked-in icon, and an ad-hoc signature. It installs nothing. The
Install section of the [README](../../README.md) says how to use the bundle and what an
ad-hoc signature means for the Screen Recording grant.

`task icon` is needed only after editing an SVG of the icon; the `.icns` it writes is
checked in, so `task app` needs no extra tool.
[packaging/icon/README.md](../../packaging/icon/README.md) describes the files.

## See also

- [Conventions](conventions.md): why the code looks the way it does.
- [Testing](testing.md): what `task test` runs, and the test data.
- [Dev tools](dev-tools.md): the tools, each with an example.
- [Debugging](debugging.md): a wrong or missing reading, step by step.
- [Architecture](../architecture.md) and the [glossary](../reference/glossary.md).
