# Testing

What the tests are, where they live, what data they read, and which of them touch the real
machine. It is for anyone who runs `task test` and wants to know what passed, what was
skipped and why, and for anyone about to add a test or a fixture.

Source: every `_test.go` file, `testdata/`, `tools/parity/README.md`, `Taskfile.yml` and the
"Accuracy" section of the [README](../../README.md).

## Running them

```
task test                                                        # everything, with the race detector
GOOS=darwin go test -race -count=1 ./internal/core/domain        # one package
GOOS=darwin go test -count=1 -v -run TestMesosBoxReadsTheRecordedScenes ./internal/core/domain
GOOS=darwin go test -short ./...                                 # without the tests that open a window or link an exe
task test:amd64                                                  # everything as amd64, under Rosetta
task check                                                       # the whole done check, tests included
```

`task test` is `GOOS=darwin go test -race -count=1 ./...`. `-v` matters for the reader
tests: they log their counts (read right, declined, wrong) with `t.Logf`.

`task test:amd64` (`GOOS=darwin GOARCH=amd64 go test -count=1 ./...`) runs them the way the
Windows runner's CPU rounds floating point. Two tests know the difference: the quick-slot edge
of `TestHUDEdgesHoldTheQuickSlots` has room for it, and `TestReplayOfTwoMapsGivesTheHandWorkedLog`
holds its text counts (`Text.Missed`, `Text.Added`) only on arm64, where the recorded answers
were made (the `textfile` limit in [adapters](../subsystems/adapters.md#textfile)); its log
holds on every CPU.

On Windows the tests run in `.github/workflows/windows.yml`, by hand only, with cgo off.
Nothing Windows-only can run on the Mac: a test under `//go:build windows`, such as
`internal/platformrules`' `TestAdjustTakesNoTitleBar`, is only compiled there, by
`GOOS=windows go vet ./...`. The lock tests of `adapters/lockfile` and `cmd/msct`
(`unix || windows`) run on the Mac, and meet `LockFileEx` only on the runner. So do
`cmd/msct`'s console tests (`console_test.go`, over a fake console); the runner adds
`platform_windows_test.go` (every port of the Windows wiring is built, and the test's own
streams are left alone) and `tools/doctor`'s `smoke_windows_test.go` (a real picture of a
test window through `win32` and `gdi` together, skipped without a desktop). The workflow then
builds `msct.exe` as `task exe` does and runs `tools/winres -check` on it.

## The kinds of test

| Kind | Where | How it works |
|---|---|---|
| Reader tests | `internal/core/domain` (`expreader_test.go`, `mesosbox_test.go`, `partybars_test.go` and the like) | A reader as production wires it (`DefaultRules()`, the real fonts read from `assets/`) is run over pictures from `testdata/` and held to what each picture shows |
| Tracker and rule tests | `internal/core/domain` (`exptracker_test.go`, `session_*_test.go`, `journal_*_test.go`) | Readings and times are made up in the test and fed in; no picture, no clock |
| Port holder tests | `internal/core/domain` (`gamewindow_test.go`, `settings_test.go`, `desktop_test.go`, `watch_test.go`) | The object is built over hand-written `fakeXxx` types for the ports it holds |
| Image maths | `internal/pixel` | Each operation is compared with OpenCV's own output, recorded in `testdata/golden/` |
| Engine | `internal/engine` | The loop over a `fakeWatcher` and a `fakeClock`: ticks, commands, panics, the one flush at stop |
| Shared plain Go | `internal/hotkeys` (the gate and the actions, over a fake registrar, API and window list), `internal/windowmatch` (the game window rule), `internal/platformrules` | Fakes for the ports they call; `platformrules` has one test per side of its pair |
| Adapters in plain Go | `adapters/api`, `watcher`, `replay`, `textfile`, `sqlite`, `lockfile`, `carbon`'s wrapper over the gate (`TestTheAdapterForwardsToTheGate`) and key codes, `win32`'s decisions over a `fakeDesktop` (with its points, version resource, layout and `callErr` tests), `gdi`'s over a `fakeShooter` and a `fakeWindows` (with its frame, layout and `callErr` tests, and the timeout with a fake that blocks), and `winhotkey`'s wrapper over the gate, key codes, layout and `callErr` tests, with its registrar's thread over a `fakeQueue` (`registrar_test.go`), and `winocr`'s over a `fakeSystem` that counts every object's references and every live HSTRING, so each test, every failure path included, ends with nothing leaked (with its picture, word order, layout, `callErr` and IID tests; `com_test.go` computes each parameterized IID from its WinRT signature) | Fakes for the ports they call; `sqlite` opens a real database in `t.TempDir()` |
| Platform smoke tests | `adapters/quartz`, `screencapturekit`, `vision`, `carbon`, `appkit` (files under `darwin && cgo`); on Windows, `adapters/win32`, `adapters/gdi`, `adapters/winhotkey`, `adapters/winocr` and `internal/wintest` (files under `windows`, compiled on the Mac by the Windows vet, run by the Windows workflow) | The real system is called once; each skips itself where it cannot run (below), except `vision`'s `TestReadLinesReadsTheClassName`, which needs only macOS and never skips |
| Stub tests | `*_other_test.go` in `adapters/quartz`, `screencapturekit`, `vision`, `appkit`, `win32`, `gdi`, `winhotkey` and `winocr` (the pairs of `carbon` and of `internal/overlay` have none) | Every call answers `*valobj.ErrUnsupported`; compiled by `GOOS=linux go vet ./...` |
| Overlay | `internal/overlay` (`layout_test.go`, `card_test.go`, `dock_test.go`, `ui_test.go`, `model_test.go`) | Pure functions over a `fakeAPI`: no window is opened, except by the smoke test |
| Tools | `tools/replay`, `tools/readframe`, `tools/doctor`, `tools/npz2png`, `tools/winres`, `tools/internal/frames`, `cmd/msct` | The tool's own functions are called directly; no process is started, except by `tools/winres`' link test (below) |

Three of these deserve a closer look.

**Fakes.** There is no mocking library. A fake is a small struct in the package's own
`_test.go` file that keeps what it was given and returns what the test set; see
[conventions](conventions.md). `core/domain` alone has about two dozen (`fakeWindows`,
`fakeCapture`, `fakeTextRecognizer`, `fakeDatabase`, `fakeScreen`, `fakeSession` and more).

**Overlay layout tests.** `TestEveryLayoutKeepsItsWidgetsApartAndInside` lays out every view
with every kind of snapshot at every Size and checks that no widget overlaps another or
leaves the window. A layout is a pure function, so this needs no display. Pictures of the
real thing come from `tools/shot` ([dev tools](dev-tools.md)).

**Replay tests.** `tools/replay`'s tests run whole sessions through the real wiring (the
replay adapter, the domain, the engine, SQLite in a temporary folder) and hold the summary
and the log to numbers worked out by hand. They are the closest thing to an end-to-end test
that needs no game.

## The testdata tree

Go tests read these files and never write them (two exceptions, under "Variables that make a
test write"). Each folder's own `README.md` is the detail.

| Folder | What it holds | Who writes it | Which tests read it |
|---|---|---|---|
| `testdata/frames/` | Fixtures: cut-outs of real screenshots with the name strips blacked out (EXP bars at six window sizes, status bars, inventories, party rows, Use tabs), and `screen_parts.json` and `usetab.json`, which say what is where on them | Checked in by hand; no script makes them | The reader tests of `core/domain`, `tools/readframe`, `tools/internal/frames`, `adapters/vision`, `adapters/winocr` (on Windows) |
| `testdata/synth/` | Synth scenes: drawn pictures of one part of the game's interface, each with what it must read as in `scenes.json`. One folder per part: `exp`, `badge`, `percent_only`, `filter`, `mesos`, `glyphs`, `money`, `party`, `potions` | `tools/parity` | The reader tests of `core/domain`; a few tests of `tools/readframe`; `tools/replay` (`potions/table.json`) |
| `testdata/golden/` | Recorded outputs: OpenCV's for `internal/pixel` (`pixel`, `shape`, `glyph`), the reference's answers on 21 of the 25 fixtures (`readers.json`; the four `usetab_gh*.png` are not in it), and the icon matcher's fingerprints (`potion_icons.json`) | `tools/parity`; `potion_icons.json` by a Go test, below | `internal/pixel`, and `exppaint_test.go`, `expshape_test.go`, `levelbadge_test.go`, `mesosbox_test.go`, `partybars_test.go`, `potionicon_golden_test.go` in `core/domain` |
| `testdata/replay/` | Six drawn sessions: folders of whole-window pictures named by time, each with an `expected.json` | `tools/parity`; `maps-1x/text.json` by `tools/replay -record-text` | `tools/replay`, `tools/readframe`, `adapters/replay`, and two files of `core/domain` (`desktop_dock_test.go`, `screen_text_bench_test.go`) |

The READMEs: [synth/exp](../../testdata/synth/exp/README.md),
[synth/badge](../../testdata/synth/badge/README.md),
[synth/percent_only](../../testdata/synth/percent_only/README.md),
[synth/filter](../../testdata/synth/filter/README.md),
[synth/mesos](../../testdata/synth/mesos/README.md),
[synth/glyphs](../../testdata/synth/glyphs/README.md),
[synth/money](../../testdata/synth/money/README.md),
[synth/party](../../testdata/synth/party/README.md),
[synth/potions](../../testdata/synth/potions/README.md),
[golden/pixel](../../testdata/golden/pixel/README.md),
[golden/shape](../../testdata/golden/shape/README.md),
[golden/glyph](../../testdata/golden/glyph/README.md),
[replay/percent-1x](../../testdata/replay/percent-1x/README.md),
[replay/mesos-1x](../../testdata/replay/mesos-1x/README.md) and
[replay/party-potions-1x](../../testdata/replay/party-potions-1x/README.md).
`testdata/frames/` and the other three replay folders have none; the six sessions are
described in [dev tools](dev-tools.md), and adding a fixture in
[add test data](../howto/add-test-data.md).

## Parity

Parity means msct's image maths and readers give the same answers as OpenCV and as the
reference, the Python program the readers are checked against. `tools/parity` is the
dev-only Python that recorded those answers. It is no part of the Go build, of `task` or of
any test: the Go tests read only the files it wrote, which are committed.

Its scripts are of two kinds. Some run nothing of the reference: they call OpenCV and numpy
on inputs they make themselves and write `testdata/golden/pixel`, `shape` and `glyph`,
`testdata/synth/exp` and three of the replay sessions. The `ref_*.py` scripts run the pinned
checkout's test-scene generators and reader functions, and nothing else of it, with the
network blocked by the system; they write the other synth scenes, `readers.json` and the
other three sessions. This is the one exception to "nothing downloaded is executed", and
[tools/parity/README.md](../../tools/parity/README.md) says exactly how it is kept: the
pinned commit, the modules imported, the sandbox command and the versions.

A scene made with the reference carries two answers: `expect`, what must come out, and
`answer`, what the reference's reader said. The Go tests hold msct to the first without
exception (never a wrong number) and list every difference from the second.

## The tests behind the accuracy table

The table in the "Accuracy" section of the [README](../../README.md) is the output of six
tests in `internal/core/domain`. Run one with `-v` to see its counts.

| Row of the table | Test | File | Pictures |
|---|---|---|---|
| EXP line, drawn variants | `TestExpReaderNeverReadsADamagedBarWrong` | `expreader_test.go` | The six real bars of `testdata/frames/`, shrunk, enlarged, blurred and noised by `variants`, with and without their number |
| EXP line, hostile pictures | `TestExpReaderOnHostilePictures` | `expreader_test.go` | One real bar cut, masked, mirrored and stacked, and noise |
| Level badge | `TestLevelBadgeReadsTheRecordedScenes` | `levelbadge_test.go` | `testdata/synth/badge` |
| Mesos box | `TestMesosBoxReadsTheRecordedScenes` | `mesosbox_test.go` | `testdata/synth/mesos` |
| Digit runs | `TestGlyphRunReadsTheRecordedSlots` | `glyphrun_test.go` | `testdata/synth/glyphs` |
| Party list | `TestPartyBarsOnTheRecordedScenes` | `partybars_test.go` | `testdata/synth/party` |

Every one of them asserts that nothing is read wrong. The picture counts of the EXP
variants, the badge, the mesos box and the digit runs are asserted too ("the scene set
changed: write the new counts down here"), so a change to the scenes fails until the test and
the README are brought up to date. The hostile pictures' counts and the party list's 234 are
logged, not asserted; the party test asserts more than 200 scenes read and at most one
answer in fifty different from the recorded one.

The two sentences under the table name more tests. "The drawn sessions must come out the
same in every build" is `tools/replay`: `TestReplayIsDeterministic`, and one test per
session that holds it to its `expected.json`
(`TestReplayOfTheDrawnSessionGivesTheRecordedTotal`,
`TestReplayOfAWindowAtTwoPixelsPerPoint`,
`TestReplayOfAPercentOnlySessionThroughALevelUp`,
`TestReplayOfTheMesosSessionGivesTheHandWorkedTotal`,
`TestReplayOfTwoMapsGivesTheHandWorkedLog`,
`TestReplayOfThePartyAndPotionSessionGivesTheHandWorkedLog`). `TestOnTheOwnersGame` is a
live test.

## Tests that need the game, a session or a permission

None of these fails where it cannot run: each skips itself and says why.

| Test | Needs | Skips when |
|---|---|---|
| `TestOnTheOwnersGame` (`core/domain/live_test.go`) | The owner's captures and labels | `frames/labels.json` cannot be read. One subtest also needs `frames/labels-open.json` |
| `TestHarvestedFramesReadToTheirLabels` (`tools/readframe`) | The same | `frames/labels.json` cannot be read |
| `TestReplayOfTheLiveCaptures` (`tools/replay`) | Captures | No `frames/frame-*.png` |
| `TestStarReferencesMatchTheIcons`, `TestUseTabTellsEveryStarIcon` (`core/domain/usetab_reference_test.go`) | The star icons | `assets/throwingstars/` is not there |
| `TestCaptureSmoke` (`tools/doctor`), `TestWindowThatIsGone` (`adapters/screencapturekit`) | Screen Recording for the terminal | The permission is missing, or there is no window to picture |
| `TestWindowServerSmoke`, `TestBoundsSmoke` (`adapters/quartz`) | A login session | The window server lists no windows |
| `TestTheSystemListsATestWindow`, `TestAMinimisedTestWindowKeepsItsSize`, `TestAnAlwaysOnTopTestWindowIsTopmost`, `TestTheOverlayCallsOnATestWindow` (`adapters/win32`), `TestPicturesAWindowOfItsOwn`, `TestWindowThatIsGone`, `TestAMinimisedTestWindowIsNotPictured` (`adapters/gdi`), `TestAWindowOpensAndCloses` (`internal/wintest`) | Windows and a desktop; each opens a window for a moment | No window can be opened (`internal/wintest.New` fails) |
| `TestCarbonRegistersAndUnregisters` (`adapters/carbon`) | A login session | There is none, or another application has the test's key |
| `TestRegistersReplacesAndUnregisters`, `TestASecondRegistrarFindsTheKeyTaken`, `TestAPostedPressArrivesOnPresses`, `TestCloseEndsTheThread` (`adapters/winhotkey`) | Windows; each registers Ctrl+Alt+Shift+F11 for a moment and presses no key | The registrar's thread cannot start, or another application has the test's key |
| `TestReadLinesReadsTheClassName`, `TestReadLinesKeepsOrderAndLeavesBlanksEmpty`, `TestReadLinesAcceptsAShortLastRow` (`adapters/winocr`) | Windows with an OCR language for en-US or one of the user's languages; no window | Windows has none (`*winocr.ErrNoLanguage`). `TestStringsRoundTrip`, `TestTheFactoriesAreThere` and `TestTheSlotsAnswerWhatTheyShould` need no language and run on any Windows; the last stops before the recognizer without one, and `TestTheFactoriesAreThere` skips where a class is not registered |
| `TestVisionReadsTheClassOnTheStatusBars`, `TestVisionReadsTheMapNameOfADrawnWindow` (`tools/readframe`) | Apple Vision | Vision does not answer a blank picture |
| `TestOverlayOpensAndCloses` (`internal/overlay`), `TestOverlayVisibilitySpike` (`adapters/appkit`) | A login session; each opens a window for a few seconds. On Windows the overlay's also needs OpenGL 3.2 | `-short`, or no login session (on Windows: no `internal/wintest` window can be opened), or, on Windows, no graphics driver for a transparent window |
| `TestSetTextOnTheClipboard` (`adapters/appkit`, and `adapters/win32` on Windows) | To be asked for: it overwrites the clipboard | `MSCT_TEST_CLIPBOARD` is not `1` |
| `TestOpenShowsAFolder` (`adapters/appkit`, and `adapters/win32` on Windows) | To be asked for: it opens a Finder or an Explorer window | `MSCT_TEST_OPEN` is not `1` |
| `TestAlertClosesByItself` (`adapters/win32`) | Windows, and to be asked for: it shows a message box for two seconds | `MSCT_TEST_ALERT` is not `1` |
| `TestCheckALinkedExe`, `TestCheckRefusesAnExeWithoutResources` (`tools/winres`) | The `go` command, to link a tiny Windows amd64 exe in a temporary folder with the local toolchain (`GOTOOLCHAIN=local`, `GOPROXY=off`: nothing is downloaded); it runs on the Mac | `-short`, or no `go` command on the `PATH` |

`frames/` is git-ignored, so on a fresh clone the first three are skipped. Two things to
know once you harvest frames of your own:

- `TestReplayOfTheLiveCaptures` runs as soon as any `frames/frame-*.png` exists. It replays
  the first three and expects each to read the EXP bar and nothing to be gained between
  them, as on the owner's captures, where the character stood still. Captures of your own
  that gain EXP in the first three pictures fail it. Harvest into a subfolder
  (`tools/capture -o frames/some-session`): the test looks at `frames/` itself only.
- `TestOnTheOwnersGame` holds constants of the owner's captures (`liveInset`, a title bar of
  56 rows, and `liveLevel`). A `labels.json` of your own makes it run against them.

The two tests that open a window cannot run in the test process, because Ebitengine needs
the main thread. Each starts its own test binary again with `MSCT_OVERLAY_SMOKE=1`, and
`TestMain` then opens the window instead of running tests. `MSCT_LOCKFILE_HELPER_DIR` is the
same trick for `TestTheLockOfAKilledCopyIsTakenOver`. Both variables are set by the tests
for their child process; do not set them yourself.

## Variables that make a test write

Two variables turn a check into a write. Both write **tracked files**, and one of them an
asset that is embedded in the program. Neither is ever set by `task test`.

| Variable | Test | What it writes |
|---|---|---|
| `MSCT_WRITE_GOLDEN=1` | `TestPotionIconsAreUnchanged` (`potionicon_golden_test.go`) | `testdata/golden/potion_icons.json`, from the icon matcher as the code now is. The test then returns without comparing anything |
| `MSCT_WRITE_STARS=1` | `TestStarTableMatchesTheFixtures` (`usetab_test.go`) | `assets/star_table.json`: every throwing star with its reference prints, then every print the Use tab fixtures show. The reference prints are made from `assets/throwingstars/` when it is there, and carried over from the table as shipped when it is not |

Setting either makes the test pass by definition: the file now says what the code does. Use
them only when you mean to record a new truth, read the `git diff` of the written file
before anything else, and run the test again without the variable. Writing the star table is
its own procedure: [update the star table](../howto/update-the-star-table.md).

No other test writes into the repository. The tests that need files use `t.TempDir()`.

## Benchmarks

Five, all in `internal/core/domain`, none run by `task test`:

```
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

Each runs on drawn windows, all but one (`maps`, 800 x 600) the size of the owner's. The
sub-benchmarks named `capture`, `window` and `fullscreen` run on real captures and only when
`frames/` is there. What the numbers mean for the pacing of a look is in
[one look](../subsystems/one-look.md).

## The race detector

`task test` always runs with `-race`, and `-count=1` so that no result comes from the cache.
The core has no mutex: one goroutine owns the stateful domain objects, and the others reach
them through the mailbox and the board ([engine](../subsystems/engine.md)). With `-race`, a
test that crosses goroutines and finds two of them at the same memory fails.

It has a cost. Decoding a Retina capture takes over a second under it, which is why
`TestReplayOfTheLiveCaptures` replays three pictures and not the folder.

## Frames are private

A capture of the game shows character and player names. The rule, from
[CLAUDE.md](../../CLAUDE.md):

- Harvested frames stay under `/frames/`, which is git-ignored. The tools write there by
  default.
- Before a picture becomes a fixture under `testdata/`, the name strips are blacked out.
- No test prints, saves or compares a name. The name row is only ever turned into a print
  and compared with another; `TestANamePrintNeverPrintsItsPicture` holds that a
  `valobj.NamePrint` formats as a fixed phrase under every `fmt` verb and in JSON.
- The names on the drawn scenes are made up, or are strokes a generator draws.

One more guard of a limit is a test: `TestPotionTableShipsNoPrices` in `assets/` fails if a
price finds its way into the shipped item table.

## See also

- [Add test data](../howto/add-test-data.md) and
  [update the star table](../howto/update-the-star-table.md).
- [Dev tools](dev-tools.md): `tools/replay`, `tools/readframe` and the six drawn sessions.
- [Conventions](conventions.md): fakes, and time as `now`.
- [tools/parity/README.md](../../tools/parity/README.md): how the recorded data is made.
- The "Accuracy" section of the [README](../../README.md): the table itself.
