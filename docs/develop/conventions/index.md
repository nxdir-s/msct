---
title: "Code conventions"
menuTitle: "Conventions"
description: "Why msct's Go code looks the way it does: for each code convention, the reason where one is recorded, one real example from the code, and what a reader of the rule alone wouldn't know."
keywords:
  - msct
  - conventions
  - go
  - style
weight: 500
---

# Code conventions

This page explains why msct's code looks the way it does.
For each convention it gives the reason where one is written down, one real example, and what a reader of the rule alone wouldn't know.
It's for anyone about to write code here, and for a reviewer who wants to know whether a rule applies.

> [!NOTE]
> The rules are stated in [CLAUDE.md](../../../CLAUDE.md), and only there.
> This page doesn't repeat them.

Where neither the plan nor a comment in the code gives a reason for a rule, this page says "no reason is recorded".
It then goes on to what the code shows the rule is used for.
That second part is an observation, not the owner's reasoning.

## Constructors and options

No reason is recorded.
What the code shows: one constructor serves production, a replay, and the tests, each with a different set of optional parts.
`cmd/msct` builds the engine with a tick; `tools/replay` builds the same engine with the replay's clock and no waiting:

```go
// internal/engine/engine.go
// WithClock sets the clock every look and command is stamped with. A replay
// passes one that follows its frames.
func WithClock(c ports.Clock) Option {
	return func(e *LookEngine) {
		if c != nil {
			e.clock = c
		}
	}
}
```

What the rule doesn't say:

- What an object can't work without is a positional argument; what it can do without is an option.
  `domain.NewScreen(rules, gameWindow, exp, levels, parts...)` takes the EXP reader by position and every other reader part as a `ScreenOption`.
  That's how `tools/replay` leaves the map name and the class out when it has no recorded text.
- An option given a zero value keeps the default (`WithClock(nil)`, `WithTick(0)`), so a caller can pass a configuration value through without checking it first.
- A package with one configurable type calls the type `Option`.
  `core/domain` has several, so there they're `ScreenOption`, `SessionOption`, and `DesktopOption`.
- `config.Option` is the one option that returns an error, because reading an environment variable can fail.
- An adapter built without something it needs says so with a typed error, not with a panic.
  `sqlite.NewAdapter` without `WithPath` returns `*sqlite.ErrNoPath`, and an inbound adapter without its domain object returns `*valobj.ErrNilDomain` when it's called.

## Typed errors

No reason is recorded.
What the code shows: callers tell errors apart by type and read their fields.
`domain.Watch` decides with `errors.As` whether a look without a picture is a state of the world or a failure, and takes the words for the card from the error's own fields:

```go
// internal/core/domain/watch.go
switch {
case err == nil:
case errors.As(err, &noPermission):
	snap.State, snap.Status = valobj.StateAlert, "No permission"
	snap.Detail = "Can't see other windows. Allow msct (or your terminal) in System Settings > Privacy & Security > " +
		noPermission.Permission + ", then restart it."
case errors.As(err, &noWindow):
	snap.State, snap.Status = valobj.StateWaiting, "Looking for the game"
```

What the rule doesn't say:

- An error is returned as a pointer (`&valobj.ErrNoWindow{}`) and matched as one (`var noWindow *valobj.ErrNoWindow`).
  msct has no error of its own to compare with `errors.Is`.
  That's used only for other packages' sentinels (`sql.ErrNoRows`, `fs.ErrNotExist`, `ebiten.Termination`).
- Where an error lives follows who shares it.
  The ones an adapter returns and the domain matches are in `valobj`, and an asset that doesn't parse is `entity.ErrBadAsset`.
  An error that only one package returns stays in that package (`sqlite.ErrMigration`, `engine.ErrStopped`, the `ErrUsage` of `tools/readframe` and of `tools/replay`).
- The message is built by joining strings (`"asset " + e.Name + ": " + e.Err.Error()`), since `fmt.Errorf` is out.

Every error type is listed in [Errors](../../reference/errors/index.md).

## Rules and injected catalogues

No reason is recorded for putting every tunable in one struct.
What the plan records is why the values matter: "The thresholds only mean something if the Go maths matches OpenCV's".
Its notes on Phase 2 and Phase 5 say that the thresholds stayed as they were ("All the thresholds are unchanged in `DefaultRules()`").
One struct with one `DefaultRules()` is the place where such a statement can be checked.

```go
// internal/core/domain/rules.go
// Rules holds every tunable of the domain: each threshold a reader or a
// tracker decides by is a field here, with the value production runs with in
// DefaultRules. Every domain constructor takes its Rules first. Phase 2 of
// docs/plan.md filled in the EXP reader's, Phase 3 the tracker's, the
// session's, the game window's and the screen's; later phases add theirs.
// What the user may choose (entity.Settings) is bounded by entity's own
// constants, which the overlay shares.
type Rules struct {
	Layout  LayoutRules
	Finder  ExpFinderRules
```

Because `Rules` is a value handed in, a caller can change one field without touching the rest.
`tools/replay` sets `rules.Window.InsetTop` from its `-inset-top` flag, and `TestExpDigitsKeepsNoMoreBanksThanAllowed` sets `rules.Digits.MaxBanks = 3` to test a limit.
Each field and its default is in [Tunables](../../reference/tunables/index.md).

For catalogues and fonts, the code records two reasons.
The core may not import `assets` (the dependency rule), so something outside must hand the data in.
`internal/core/domain/helpers_test.go` says "The domain may not import the assets package, so the test reads the file".
And what's handed in can differ.
Production passes `entity.DefaultMaps()`, which is empty because the map list isn't shipped.
`tools/replay -potion-table FILE` passes a table of made-up icons for the drawn sessions.

```go
// cmd/msct/main.go
// The game's map list is empty: msct does not ship a list of the
// game's maps (assets/NOTICE.md). A map name is then taken as it is read,
// when every try at it agrees, and no map is known to be a town.
maps := domain.NewMaps(rules, entity.DefaultMaps())
```

## Range by index

No reason is recorded.
The form in use:

```go
// tools/doctor/main.go
for i := range candidates {
	c := &candidates[i]
	if c.Picked {
		picked = &c.Window
	}
```

Here the pointer matters: `picked` must point into the slice, not at a copy of an element.
The rule covers slices and arrays only.
`for range n` over an integer and a map ranged with key and value are both in the code (`timing` in `tools/doctor/main.go`; `TestPotionIconsAreUnchanged` in `internal/core/domain/potionicon_golden_test.go`).

## No package-level variables

No reason is recorded.
What the code shows: a fixed list is a function, so every caller gets its own copy and none can change another's:

```go
// internal/overlay/panels.go
// boxKinds are the marks the capture viewer draws on the capture picture:
// the digits of the EXP number and of the percentage.
func boxKinds() []string {
	return []string{"exp", "pct"}
}
```

The catalogues follow the same shape (`entity.DefaultLevels()`, `entity.DefaultJobs()`, `valobj.DefaultWindowMatch()`), and so do the tests (`expFixtures()` in `internal/core/domain/helpers_test.go`).
The only two package-level variables in the program are the `//go:embed` ones the rule allows: `assets.FS` and the SQLite adapter's `migrations`.
State that would elsewhere be a global is a field of the struct that owns it.
The stateful domain objects are then owned by one goroutine, with no mutex in the core; refer to [Engine and runtime](../../how-msct-works/engine/index.md).

## One return value and result structs

No reason is recorded.
A function that has more than one thing to say returns a struct whose fields are named and documented:

```go
// internal/core/valobj/snapshot.go
// ObserveResult is what a Session reports after taking in one look.
type ObserveResult struct {
	// Accepted is true when the EXP tracker trusted the reading, and Note
	// what it made of it. Note is ExpNoteNone when the look gave the
	// tracker nothing to read.
	Accepted bool
	Note     ExpNote
	// Counted is true when the reading moved the session's numbers.
	Counted bool
```

The comma-ok form is used for "there is no answer", which in this code isn't an error.
A reader that declines returns `false` (`ExpReader.Read`), and so does a measurement that doesn't apply (`ClientArea.Measure`).
The exempt signature in the code is the overlay's `shell.Layout(outsideWidth, outsideHeight int) (int, int)` in `internal/overlay/shell.go`, which `ebiten.Game` fixes.

## Platform pairs and shims

No reason is recorded as such.
What [CLAUDE.md](../../../CLAUDE.md) records, under Commands, is the check: the stub side must compile, and `GOOS=linux go vet ./...` compiles it.
What the code shows, given [The GOOS=darwin trap](../set-up-development-environment/index.md#the-goosdarwin-trap): a build without cgo is still a build.
It fails at run time with an error that says what's missing, not at link time.

```go
// internal/adapters/quartz/windows_other.go
//go:build !darwin || !cgo

package quartz

func listWindows(bool) ([]entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window list"}
}
```

What the rule doesn't say:

- The pair is as small as it can be: only the calls into the system are in it, and what decides is plain Go without a build tag.
  What both systems need isn't in an adapter at all (Phase 17).
  - The game window rule is `internal/windowmatch`, which `adapters/quartz` calls around its pair `windows.go`.
  - The hotkeys' gate and actions are `internal/hotkeys`, and `adapters/carbon` keeps only its key codes and the registering itself, `hotkeys_darwin.go` and `hotkeys_other.go`.
  - `adapters/winhotkey` is the same on Windows, with its registrar's thread in plain Go and `hotkeys_windows.go` the system calls alone.
- The stub side has tests of its own (`windows_other_test.go`, `TestEveryCallIsUnsupportedHere`), which the Linux vet compiles.
- The file names vary where the split isn't darwin against the rest.
  `adapters/lockfile` has three sides, `lock_unix.go` (`unix`), `lock_windows.go` (`windows`), and `lock_other.go` (`!unix && !windows`).
  That's because `flock` is Unix's, not macOS's alone, and Windows has `LockFileEx`.
- A Windows adapter (Phases 18 to 25) is pure Go with no cgo: `x_windows.go` under `//go:build windows` and `x_other.go` under `//go:build !windows`, returning `*valobj.ErrUnsupported`.
  - The decisions live in untagged Go behind a small interface, tested on the Mac with fakes.
  - The third result of `LazyProc.Call` is never nil and is never tested against nil: one helper per package turns `(r1, errno)` into a typed error.
  - Each `windows.NewCallback` is made once, in a constructor, and DLL and proc handles are struct fields.
  - `internal/platformrules` is such a pair outside the adapters (`adjust_windows.go`, `adjust_other.go`).
  - `GOOS=windows go vet ./...`, part of `task check`, compiles that side.
- A shim is a C header and an Objective-C file.
  The header is the whole surface Go sees: plain C types and result codes (`MSCT_SHOT_OK`, `MSCT_SHOT_NO_PERMISSION`), which the Go side turns into typed errors.
  No reason is recorded for one shim per adapter instead of a shared one.
  The effect is that each adapter links only the frameworks it uses (the `#cgo LDFLAGS` line of its Go file).

How to add one is in [Add a port and an adapter](../extend-msct/add-port-and-adapter/index.md).

## Tests and fakes

No reason is recorded for hand-written fakes over a mocking library.
The plan gives the reason they're possible at all: there's no service layer, so "a domain object takes the secondary ports it needs in its constructor (`domain.NewJournal(rules, database)`), and tests fake the port".
A fake is a few lines that keep what they were given:

```go
// internal/core/domain/desktop_test.go
// fakeClipboard is a ports.Clipboard that keeps what it was given.
type fakeClipboard struct {
	texts []string
	err   error
}

func (f *fakeClipboard) SetText(_ context.Context, text string) error {
	f.texts = append(f.texts, text)

	return f.err
}
```

What the rule doesn't say:

- A fake isn't shared across packages.
  `fakeWindows` exists in `core/domain` and again in `adapters/carbon`, each with what its own tests need.
- Domain objects are faked through `ports/core.go` too: `Watch` is tested over `fakeScreen`, `fakeSession`, `fakeJournal`, and `fakeBoard` (`internal/core/domain/watch_test.go`).
- A test that a type satisfies its port is one assignment (`TestExpReaderIsThePort`: `var reader ports.ExpReader = testReader(t)`).
- The one fake outside a `_test.go` file is `tools/shot/fake.go`, a scripted `ports.API` that the tool itself runs the overlay over.

The test strategy as a whole is in [Test msct](../test-msct/_index.md).

## Time as `now`

The reason is recorded in [CLAUDE.md](../../../CLAUDE.md) and in [Architecture](../../how-msct-works/architecture/index.md): a replayed session is deterministic.
The engine asks its `ports.Clock` once per look and hands the answer down:

```go
// internal/engine/engine.go
err := e.watcher.ProcessLook(ctx, e.clock.Now())
```

In production the clock is `engine.SystemClock`.
In a replay it's `adapters/replay` itself, whose `Now` is the time in the name of the picture the next capture will serve.
So the same folder gives the same gains, pauses, and rates on any machine (`TestReplayIsDeterministic` in `tools/replay/main_test.go`).

What the rule doesn't say:

- It binds `core/` only.
  An adapter may read the machine's time for its own purposes: the SQLite adapter takes the day of a backup from the machine's clock unless it's given another (`sqlite.WithNow`).
- A command is stamped the same way as a look, by the engine, when it runs.
- The engine's own waiting (the tick, the pause after a panic) is on the machine's clock; a replay switches it off with `engine.WithoutPacing()`.
- Domain tests need no clock at all: they pass times they make up (`testTime()` in `internal/core/domain/exptracker_test.go`).

## Config

No reason is recorded for the option-per-variable shape.
What the code records is the split between the two kinds of setting:

```go
// internal/config/config.go
// Package config builds the process configuration from the environment.
// Each option reads one variable; main lists the options it needs:
//
//	cfg, err := config.New(config.WithDataDir(), config.WithTick(), config.WithLogLevel())
//
// These are start-up settings only. What the user changes in the overlay is
// stored through domain.Settings.
```

Only `cmd/msct` calls `config.New`.
The tools take flags instead and read no `MSCT_` variable: `tools/replay` logs at `warn` whatever `MSCT_LOG_LEVEL` says.
A value that doesn't parse stops the program at start with a typed error (`*config.ErrInvalidEnv`, `*config.ErrNonPositiveEnv`); it doesn't fall back to the default.
The variables and their defaults are in [Configuration](../../reference/configuration/index.md).
How to add a stored setting is in [Add a setting](../extend-msct/add-setting/index.md).

## Related documentation

- [CLAUDE.md](../../../CLAUDE.md): the rules.
- [Architecture](../../how-msct-works/architecture/index.md): the dependency rule and the threading model.
- [Test msct](../test-msct/_index.md), [Errors](../../reference/errors/index.md), [Tunables](../../reference/tunables/index.md), and [Ports](../../reference/ports/index.md).

## Source files

- `CLAUDE.md`: the "Conventions" section, the rules themselves
- `docs/plan.md`: the "Conventions" and "Decisions" sections, the reasons where given
- `internal/engine/engine.go`: `WithClock` and `ProcessLook`
- `internal/core/domain/watch.go`
- `internal/core/domain/rules.go`: `Rules`
- `internal/core/domain/helpers_test.go`: `expFixtures()`
- `cmd/msct/main.go`: `domain.NewMaps`
- `tools/doctor/main.go`
- `internal/overlay/panels.go`: `boxKinds`
- `internal/core/valobj/snapshot.go`: `ObserveResult`
- `internal/overlay/shell.go`: `shell.Layout`
- `internal/adapters/quartz/windows_other.go`
- `internal/core/domain/desktop_test.go`: `fakeClipboard`
- `internal/core/domain/watch_test.go`
- `internal/core/domain/exptracker_test.go`: `testTime()`
- `internal/core/domain/potionicon_golden_test.go`
- `tools/shot/fake.go`
- `tools/replay/main_test.go`: `TestReplayIsDeterministic`
- `internal/config/config.go`
