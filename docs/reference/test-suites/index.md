---
title: "Test suites"
linkTitle: "Test suites"
description: "Every kind of test in msct and where it lives, the tests that need the game, a login session, Windows or a permission and when each one skips itself, and the five reader benchmarks."
keywords:
  - msct
  - testing
  - fakes
  - benchmarks
  - skips
weight: 1700
---

# Test suites

This page lists the kinds of test in msct, the tests that need the game, a session, or a permission, and the benchmarks.

## Kinds of test

| Kind | Where | How it works |
|---|---|---|
| Reader tests | `internal/core/domain` (`expreader_test.go`, `mesosbox_test.go`, `partybars_test.go` and the like) | A reader as production wires it (`DefaultRules()`, the real fonts read from `assets/`) is run over pictures from `testdata/` and held to what each picture shows |
| Tracker and rule tests | `internal/core/domain` (`exptracker_test.go`, `session_*_test.go`, `journal_*_test.go`) | Readings and times are made up in the test and fed in; no picture, no clock |
| Port holder tests | `internal/core/domain` (`gamewindow_test.go`, `settings_test.go`, `desktop_test.go`, `watch_test.go`) | The object is built over hand-written `fakeXxx` types for the ports it holds |
| Image maths | `internal/pixel` | Each operation is compared with OpenCV's own output, recorded in `testdata/golden/` |
| Engine | `internal/engine` | The loop over a `fakeWatcher` and a `fakeClock`: ticks, commands, panics, the one flush at stop |
| Shared plain Go | `internal/hotkeys` (the gate and the actions, over a fake registrar, API and window list), `internal/windowmatch` (the game window rule), `internal/platformrules` | Fakes for the ports they call; `platformrules` has one test per side of its pair |
| Adapters in plain Go | `adapters/api`, `watcher`, `replay`, `textfile`, `sqlite`, `lockfile`, `carbon`'s wrapper over the gate (`TestTheAdapterForwardsToTheGate`) and key codes, `win32`'s decisions over a `fakeDesktop` (with its points, version resource, layout and `callErr` tests), `gdi`'s over a `fakeShooter` and a `fakeWindows` (with its frame, layout and `callErr` tests, and the timeout with a fake that blocks), and `winhotkey`'s wrapper over the gate, key codes, layout and `callErr` tests, with its registrar's thread over a `fakeQueue` (`registrar_test.go`), and `winocr`'s over a `fakeSystem` that counts every object's references and every live HSTRING, so each test, every failure path included, ends with nothing leaked (with its picture, word order, layout, `callErr` and IID tests; `com_test.go` computes each parameterized IID from its WinRT signature) | Fakes for the ports they call; `sqlite` opens a real database in `t.TempDir()` |
| Platform smoke tests | `adapters/quartz`, `screencapturekit`, `vision`, `carbon`, `appkit` (files under `darwin && cgo`); on Windows, `adapters/win32`, `adapters/gdi`, `adapters/winhotkey`, `adapters/winocr` and `internal/wintest` (files under `windows`, compiled on the Mac by the Windows vet, run by the Windows workflow) | The real system is called once; each skips itself where it can't run ([Tests that need the game, a session, or a permission](#tests-that-need-the-game-a-session-or-a-permission)), except `vision`'s `TestReadLinesReadsTheClassName`, which needs only macOS and never skips |
| Stub tests | `*_other_test.go` in `adapters/quartz`, `screencapturekit`, `vision`, `appkit`, `win32`, `gdi`, `winhotkey` and `winocr` (the pairs of `carbon` and of `internal/overlay` have none) | Every call answers `*valobj.ErrUnsupported`; compiled by `GOOS=linux go vet ./...` |
| Overlay | `internal/overlay` (`layout_test.go`, `card_test.go`, `dock_test.go`, `ui_test.go`, `model_test.go`) | Pure functions over a `fakeAPI`: no window is opened, except by the smoke test |
| Tools | `tools/replay`, `tools/readframe`, `tools/doctor`, `tools/npz2png`, `tools/winres`, `tools/internal/frames`, `cmd/msct` | The tool's own functions are called directly; no process is started, except by `tools/winres`' link test ([Tests that need the game, a session, or a permission](#tests-that-need-the-game-a-session-or-a-permission)) |

Three of these deserve a closer look.

### Fakes

There's no mocking library.
A fake is a small struct in the package's own `_test.go` file that keeps what it was given and returns what the test set; refer to [Code conventions](../../develop/conventions/index.md).
`core/domain` alone has about two dozen (`fakeWindows`, `fakeCapture`, `fakeTextRecognizer`, `fakeDatabase`, `fakeScreen`, `fakeSession` and more).

### Overlay layout tests

`TestEveryLayoutKeepsItsWidgetsApartAndInside` lays out every view with every kind of snapshot at every Size, and checks that no widget overlaps another or leaves the window.
A layout is a pure function, so this needs no display.
Pictures of the real thing come from `tools/shot`; refer to the [Overlay screenshot tool](../tools/shot-tool/index.md).

### Replay tests

`tools/replay`'s tests run whole sessions through the real wiring (the replay adapter, the domain, the engine, SQLite in a temporary folder).
They hold the summary and the log to numbers worked out by hand.
They're the closest thing to an end-to-end test that needs no game.

## Tests that need the game, a session, or a permission

None of these fails where it can't run: each skips itself and says why.

| Test | Needs | Skips when |
|---|---|---|
| `TestOnTheOwnersGame` (`core/domain/live_test.go`) | The owner's captures and labels | `frames/labels.json` can't be read. One subtest also needs `frames/labels-open.json` |
| `TestHarvestedFramesReadToTheirLabels` (`tools/readframe`) | The same | `frames/labels.json` can't be read |
| `TestReplayOfTheLiveCaptures` (`tools/replay`) | Captures | No `frames/frame-*.png` |
| `TestStarReferencesMatchTheIcons`, `TestUseTabTellsEveryStarIcon` (`core/domain/usetab_reference_test.go`) | The star icons | `assets/throwingstars/` isn't there |
| `TestCaptureSmoke` (`tools/doctor`), `TestWindowThatIsGone` (`adapters/screencapturekit`) | Screen Recording for the terminal | The permission is missing, or there's no window to picture |
| `TestWindowServerSmoke`, `TestBoundsSmoke` (`adapters/quartz`) | A login session | The window server lists no windows |
| `TestTheSystemListsATestWindow`, `TestAMinimisedTestWindowKeepsItsSize`, `TestAnAlwaysOnTopTestWindowIsTopmost`, `TestTheOverlayCallsOnATestWindow` (`adapters/win32`), `TestPicturesAWindowOfItsOwn`, `TestWindowThatIsGone`, `TestAMinimisedTestWindowIsNotPictured` (`adapters/gdi`), `TestAWindowOpensAndCloses` (`internal/wintest`) | Windows and a desktop; each opens a window for a moment | No window can be opened (`internal/wintest.New` fails) |
| `TestCarbonRegistersAndUnregisters` (`adapters/carbon`) | A login session | There's none, or another application has the test's key |
| `TestRegistersReplacesAndUnregisters`, `TestASecondRegistrarFindsTheKeyTaken`, `TestAPostedPressArrivesOnPresses`, `TestCloseEndsTheThread` (`adapters/winhotkey`) | Windows; each registers Ctrl+Alt+Shift+F11 for a moment and presses no key | The registrar's thread can't start, or another application has the test's key |
| `TestReadLinesReadsTheClassName`, `TestReadLinesKeepsOrderAndLeavesBlanksEmpty`, `TestReadLinesAcceptsAShortLastRow` (`adapters/winocr`) | Windows with an OCR language for en-US or one of the user's languages; no window | Windows has none (`*winocr.ErrNoLanguage`). `TestStringsRoundTrip`, `TestTheFactoriesAreThere` and `TestTheSlotsAnswerWhatTheyShould` need no language and run on any Windows; the last stops before the recognizer without one, and `TestTheFactoriesAreThere` skips where a class isn't registered |
| `TestVisionReadsTheClassOnTheStatusBars`, `TestVisionReadsTheMapNameOfADrawnWindow` (`tools/readframe`) | Apple Vision | Vision doesn't answer a blank picture |
| `TestOverlayOpensAndCloses` (`internal/overlay`), `TestOverlayVisibilitySpike` (`adapters/appkit`) | A login session; each opens a window for a few seconds. On Windows the overlay's also needs OpenGL 3.2 | `-short`, or no login session (on Windows: no `internal/wintest` window can be opened), or, on Windows, no graphics driver for a transparent window |
| `TestSetTextOnTheClipboard` (`adapters/appkit`, and `adapters/win32` on Windows) | To be asked for: it overwrites the clipboard | `MSCT_TEST_CLIPBOARD` isn't `1` |
| `TestOpenShowsAFolder` (`adapters/appkit`, and `adapters/win32` on Windows) | To be asked for: it opens a Finder or an Explorer window | `MSCT_TEST_OPEN` isn't `1` |
| `TestAlertClosesByItself` (`adapters/win32`) | Windows, and to be asked for: it shows a message box for two seconds | `MSCT_TEST_ALERT` isn't `1` |
| `TestCheckALinkedExe`, `TestCheckRefusesAnExeWithoutResources` (`tools/winres`) | The `go` command, to link a tiny Windows amd64 exe in a temporary folder with the local toolchain (`GOTOOLCHAIN=local`, `GOPROXY=off`: nothing is downloaded); it runs on the Mac | `-short`, or no `go` command on the `PATH` |

`frames/` is git-ignored, so on a fresh clone the first three are skipped.
Two things to know once you harvest frames of your own:

- `TestReplayOfTheLiveCaptures` runs as soon as any `frames/frame-*.png` exists.
  It replays the first three and expects each to read the EXP bar and nothing to be gained between them, as on the owner's captures, where the character stood still.
  Captures of your own that gain EXP in the first three pictures fail it.
  Harvest into a subfolder (`tools/capture -o frames/some-session`): the test looks at `frames/` itself only.
- `TestOnTheOwnersGame` holds constants of the owner's captures (`liveInset`, a title bar of 56 rows, and `liveLevel`).
  A `labels.json` of your own makes it run against them.

The two tests that open a window can't run in the test process, because Ebitengine needs the main thread.
Each starts its own test binary again with `MSCT_OVERLAY_SMOKE=1`, and `TestMain` then opens the window instead of running tests.
`MSCT_LOCKFILE_HELPER_DIR` is the same trick for `TestTheLockOfAKilledCopyIsTakenOver`.
Both variables are set by the tests for their child process; don't set them yourself.

## Benchmarks

There are five benchmarks, all in `internal/core/domain`, and `task test` runs none of them:

```sh
GOOS=darwin go test -run '^$' -bench . -benchmem ./internal/core/domain
GOOS=darwin go test -run '^$' -bench 'BenchmarkScreenLook$' ./internal/core/domain
```

| Benchmark | What it times |
|---|---|
| `BenchmarkExpReaderLook` | One look at a 2732 x 1536 frame: the search of the bottom strip and the read of the digits |
| `BenchmarkExpReaderRead` | The read alone, once the line is known |
| `BenchmarkMesosSearch` | The mesos part of a look at which a search is due: the money windows, then the whole frame |
| `BenchmarkScreenLook` | One whole look with every part on: `first`, a `Screen` that knows nothing yet, and `steady`, the mean over later looks, each part at its own pace |
| `BenchmarkScreenLookWithText` | The same with the map name and the class wired |

Each runs on drawn windows, all but one (`maps`, 800 x 600) the size of the owner's.
The sub-benchmarks named `capture`, `window` and `fullscreen` run on real captures, and only when `frames/` is there.
What the numbers mean for the pacing of a look is in [Reader part pacing](../reader-part-pacing/index.md).

## Related documentation

- [Run the tests](../../develop/test-msct/run-tests/index.md)
- [Test data](../test-data/index.md)
- [Configuration](../configuration/index.md): the variables that make a test write, and the test-only variables.

## Source files

- `internal/core/domain/*_test.go`: the reader, tracker, rule, and port holder tests
- `internal/core/domain/live_test.go`: `TestOnTheOwnersGame`, `liveInset`, and `liveLevel`
- `internal/core/domain/usetab_reference_test.go`
- `internal/core/domain/expreader_test.go`: `BenchmarkExpReaderLook` and `BenchmarkExpReaderRead`
- `internal/core/domain/screen_bench_test.go`: `BenchmarkMesosSearch` and `BenchmarkScreenLook`
- `internal/core/domain/screen_text_bench_test.go`: `BenchmarkScreenLookWithText`
- `internal/pixel/*_test.go`
- `internal/engine/*_test.go`
- `internal/overlay/layout_test.go`: `TestEveryLayoutKeepsItsWidgetsApartAndInside`
- `internal/overlay/smoke_test.go`: `TestOverlayOpensAndCloses` and `TestMain`
- `internal/adapters/*/*_test.go`
- `internal/adapters/lockfile/adapter_test.go`: `TestTheLockOfAKilledCopyIsTakenOver`
- `tools/replay/main_test.go`: `TestReplayOfTheLiveCaptures`
- `tools/readframe/main_test.go`: `TestHarvestedFramesReadToTheirLabels`
- `tools/winres/check_test.go`: `TestCheckALinkedExe`
