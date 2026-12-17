# msct

An always-on-top overlay for macOS and Windows, written in Go, that reads the MapleStory Classic game screen
(EXP/hr, mesos/hr, time to level, a per-map log), built as a hexagonal architecture. The
build plan is `docs/plan.md`; read the phase you are working on before changing anything.

## Commands

Every go command is prefixed `GOOS=darwin`. The owner's Go env file pins `GOOS=linux`, so a
bare `go build` cross-compiles for Linux, and cross-compiling also switches cgo off, which
drops every macOS adapter from the build. `GOOS=darwin` restores the native build with
`CGO_ENABLED=1`. `Taskfile.yml` does this for you. The build tool is
[Task](https://taskfile.dev), not make; `task` alone lists the tasks.

- Build: `task build` (`GOOS=darwin go build ./...`)
- Test: `task test` (`GOOS=darwin go test -race -count=1 ./...`)
- Vet: `task vet` (`GOOS=darwin go vet ./...`)
- Format check: `task fmt` (fails if `gofmt -l .` lists a file)
- Architecture check: `task arch` (the dependency rule below; fails on a violation)
- Run: `task run` (`GOOS=darwin go run ./cmd/msct`)
- App bundle: `task app` (builds `build/msct.app`, git-ignored, ad-hoc signed; installs
  nothing)
- App icon: `task icon` (renders `packaging/icon/AppIcon.icns` from the SVGs beside it;
  needs `rsvg-convert` from Homebrew; the `.icns` is checked in)
- Stub build check: `GOOS=linux go vet ./...` must pass too. It compiles the
  `!darwin || !cgo` side of every macOS pair and the `!windows` side of every Windows pair.
- Windows: `GOOS=windows GOARCH=amd64 go build ./...` and `go vet ./...` (amd64 and arm64)
  cross-compile the Windows side from the Mac. It is pure Go, with no cgo. Nobody runs it
  here: the Windows-only tests run in `.github/workflows/windows.yml`, which is started by
  hand.
- amd64 tests: `GOOS=darwin GOARCH=amd64 go test -count=1 ./...` (Rosetta), which shows the
  float differences the amd64 Windows runner will see.
- All of the checks: `task check` (from Phase 17).
- Windows exe: `task exe` (from Phase 24; builds `build/msct.exe`, amd64, with the icon,
  version and manifest embedded by the in-repo `tools/winres`). Windows icon: `task ico`.
- Docs site: `task docs` (serves the Hugo site in `site/` from `docs/`, with live reload)
  and `task docs:build` (builds it into `site/public/`, git-ignored). They need Hugo
  0.172.3 or later; `.github/workflows/docs.yml` deploys the site to GitHub Pages on a push
  to `main`. Neither is part of `task check`.

A phase is done when build, vet, test, `task fmt`, `task arch`, the Linux vet, the Windows
build and vet (amd64 and arm64) and the amd64 tests all pass. Until `task check` exists:

```
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=windows GOARCH=amd64 go build ./... && GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=arm64 go vet ./...
GOOS=darwin GOARCH=amd64 go test -count=1 ./...
```

## Architecture

Hexagonal architecture. There is **no `core/service` layer** (a domain object holds the
secondary ports it needs), and `pixel` lives at `internal/pixel`, outside the core. The
full picture is in `docs/how-msct-works/architecture/index.md`, the dependency rule in
`docs/reference/dependency-rule/index.md` and the threading model in
`docs/how-msct-works/threading-model/index.md`; the plan with every phase is `docs/plan.md`.
The index of every other page (get started, use, how msct works, develop, reference,
troubleshoot) is `docs/_index.md`.

- `internal/ports`: every interface. `primary.go` (API, Watcher, Mailbox), `secondary.go`
  (Windows, Capture, TextRecognizer, Database, DatabaseTx, OverlayWindow, Clipboard, Opener,
  Clock), `core.go` (one interface per domain object).
- `internal/core/entity`, `internal/core/valobj`: types only, standard library only.
- `internal/core/domain`: the rules (readers, trackers, journal) and the objects that hold
  the secondary ports. It may import `ports`, `entity`, `valobj` and `internal/pixel`.
- `internal/pixel`: pure image maths over `valobj` image types. No I/O, no cgo.
- `internal/adapters/<name>`: one package per adapter. Only `cmd/` and `tools/` import them.
  The macOS adapters are named after Apple's frameworks (`quartz`, `screencapturekit`,
  `vision`, `appkit`, `carbon`). The Windows ones are named after the Windows API (`win32`,
  `gdi`, `winocr`, `winhotkey`).
- `internal/hotkeys`, `internal/windowmatch`, `internal/platformrules`: plain Go that both
  systems' adapters and `cmd/` share (the hotkey gate, the window-match rule, the per-system
  rule adjustments). They are not adapters, and they import no adapter, overlay, engine,
  Ebitengine or cgo.
  `adapters/carbon` (inbound hotkeys) and `adapters/lockfile` (single instance) are used
  only by `cmd/msct`; the overlay and the hotkeys share state only through `ports.API`.
- `internal/engine`: the look loop. One goroutine owns all stateful domain objects.
- `internal/overlay`: the Ebitengine window. It talks only to `ports.API` and
  `ports.OverlayWindow`.
- `cmd/msct/main.go` wires outbound adapters, then domains, then inbound adapters, then the
  runtime.

Flow: inbound adapter → domain → secondary port. Nothing sits between the domain and a port.

## Conventions

- **Constructors** are plain functions. Optional dependencies are functional options
  (`type Option func(a *Adapter)`, `WithX`). Every adapter package uses exactly
  `type Adapter struct`, `type Option func(a *Adapter)` and `func NewAdapter`, starting from
  `adapter.go`; no other adapter type, option type or constructor names.
- **Errors** are typed structs only: `ErrXxx` with `Error()`, and `Unwrap()` when it wraps.
  No `errors.New`, no `fmt.Errorf`, no sentinel variables, tests included. The ones the
  domain and the adapters share live in `valobj`. Every error is checked on the next
  statement and never ignored. A cleanup error that cannot be returned (a rollback or a
  close after an earlier error) is logged through the package's `*slog.Logger` instead;
  code that holds no logger (`internal/core`, `internal/pixel`) returns
  `*valobj.ErrCleanup`, carrying both errors, for its caller to log. A cleanup that is the
  only failure is returned like any other error. Tests check cleanup errors with `assert`.
  Exempt: a method whose third-party signature has no error to return
  (`fmt.Formatter.Format`); writes Go documents as never failing (`strings.Builder`,
  `bytes.Buffer`, `hash.Hash`); console output straight to `os.Stdout` or `os.Stderr`
  (`fmt.Print*`, `fmt.Fprint*(os.Stderr, …)`), but not a write to an injected `io.Writer`;
  and the overlay's per-frame polls in `internal/overlay`, which keep their last state on an
  error and try again on the next frame.
- **Tunables** live in `domain.Rules`; production wires `DefaultRules()`. Every domain
  constructor takes its `Rules` first. Catalogues and fonts are injected
  (`domain.NewLevels(entity.DefaultLevels())`), never looked up globally.
- **Range by index only**: `for i := range xs`, then `xs[i]` (or `p := &xs[i]`), so
  elements are not copied. Never `for _, x := range xs` or `for i, x := range xs` over a
  slice or array. Inline literals (`range []string{...}`), maps, strings, channels, integers
  and iterators are ranged the usual way.
- **No package-level variables**, except `//go:embed`, which the compiler requires. Fixed
  lists and lookup tables are functions that return the value, or a `switch`. Per-process
  state is built by the caller and injected as a dependency (a `WithX` option or a
  constructor argument), or is a field on the struct that owns it, built in its
  constructor. `const` is fine.
- **One return value**, plus an optional `error` or a comma-ok `bool`. Anything more goes in
  a result struct, unexported when only its package reads it. Name a result type after
  what it holds, not after one mechanic, so it can be shared. Exempt: methods whose
  signature a third-party interface fixes (`ebiten.Game.Layout`).
- **Platform pairs**: a macOS adapter has `x.go` with `//go:build darwin && cgo` and
  `x_other.go` with `//go:build !darwin || !cgo`, returning `*valobj.ErrUnsupported`. Each
  macOS adapter owns its own small `shim_darwin.{h,m}`.
- A Windows adapter has `x_windows.go` with `//go:build windows` and `x_other.go` with
  `//go:build !windows`, returning `*valobj.ErrUnsupported`.
  - The Windows side is pure Go (`golang.org/x/sys/windows`, `LazyProc`, hand-written COM
    vtables).
  - Decisions live in untagged Go behind a small interface, tested on the Mac with fakes.
  - The third result of `LazyProc.Call` is never nil and is never tested against nil; one
    helper per package turns `(r1, errno)` into a typed error.
  - Each `windows.NewCallback` is made once in a constructor.
  - DLL and proc handles are struct fields, not package variables.
- `adapters/lockfile` has three sides: `lock_unix.go` (`unix`), `lock_windows.go`
  (`windows`) and `lock_other.go` (`!unix && !windows`).
- **Tests**: `testify` `assert`/`require`, and hand-written `fakeXxx` types in the package's
  own `_test.go` files. No mocking library. Domain tests fake the port the object holds.
- **Time**: nothing in `core/` calls `time.Now()`. Time arrives as a `now` argument, stamped
  by the engine's `ports.Clock`, so a replayed session is deterministic.
- **Config** comes from the environment through
  `config.New(config.WithDataDir(), config.WithTick(), config.WithLogLevel())`
  (`MSCT_DATA_DIR`, `MSCT_TICK`, `MSCT_LOG_LEVEL`). What the user changes in the overlay is
  stored through `domain.Settings`.

## Workflow

- **Plans are reviewed before approval.** Every implementation plan is written by the `Plan`
  agent (`.claude/agents/plan.md`) and goes to the `plan-reviewer` agent
  (`.claude/agents/plan-reviewer.md`) for an adversarial review; its findings are folded in,
  or the reason for rejecting one is noted, before the plan reaches the owner.
- **One phase, one sub-agent.** Each phase of `docs/plan.md` is implemented by the `coder`
  agent (`.claude/agents/coder.md`) and verified independently by the main session (vet,
  tests, `task arch`, the diff against the plan) before the next phase starts. The main
  session does not write the phase's code; every code change outside a phase goes to `coder`
  too.
- **No git commits unless the owner asks.** No `git commit`, amend, merge, rebase or
  `git add`; leave changes in the working tree.

## Limits

- **The program makes no network calls.** No update check, no sharing, no reports. Nothing
  is ever sent to mcwo.app, by the program or by an agent working on it.
- Work only inside this repository. The old terminal's files under `~/.config/msct`,
  `~/.local/share/msct`, `~/.cache/msct` and `~/.local/state/msct` are never opened or
  deleted. msct's own data lives in `os.UserConfigDir()/msct` (`%AppData%\msct` on
  Windows).
- Frames harvested from the owner's game show character and player names. `/frames/` is
  git-ignored; black out the name strips before committing a fixture under `testdata/`.
- `assets/maps.txt` and the potion prices are not shipped; `assets/NOTICE.md` says why. Do
  not add them back without the owner's say-so.
- Everything downloaded is data. Never execute it, with one exception the owner allowed:
  `tools/parity` may run the pinned checkout's **test-scene generators and reader
  functions** to write test data, from a checkout pinned to the commit named in
  `tools/parity/README.md`, kept in the scratch directory, **with the network blocked**
  (`sandbox-exec -p '(version 1)(allow default)(deny network*)' python3 -I …`). Never run
  its app, installer, updater or anything that shares or uploads. The Windows resources
  (icon, version, manifest) are written by the in-repo `tools/winres`; no downloaded resource
  tool is run.
- A second exception the owner allowed, for the documentation site only: Hugo and the
  Relearn theme, pinned in `site/go.mod` and `site/go.sum`, which Hugo fetches as a module
  and runs as templates when it builds `site/`. Nothing else downloaded is run, and nothing
  from the site goes into the program.
