---
title: "Add test data"
linkTitle: "Add test data"
description: "How to add test data to msct: a fixture cut from a real frame with its names blacked out, a drawn scene, a whole drawn replay session, or recorded goldens for a new image operation."
keywords:
  - msct
  - testdata
  - fixtures
  - parity
  - replay
weight: 300
---

# Add test data

Add test data when a test needs a picture or a recorded answer that isn't in `testdata/` yet.
That could be a frame of the real game that a reader got wrong, a drawn scene for a new reader, a whole drawn session, or recorded outputs for a new image operation.

## Before you begin

- Read [Test data](../../../reference/test-data/index.md) for what each folder of `testdata/` holds and who writes it.
  [Test strategy](../test-strategy/index.md) says what parity means, and [Configuration](../../../reference/configuration/index.md) lists the two variables that make a test write.
- Read [tools/parity/README.md](../../../../tools/parity/README.md): how the Python scripts are run, with which versions, and how the `ref_*.py` scripts are kept to the one thing `CLAUDE.md` allows.
  This page doesn't repeat those rules; follow them from there.
- Know the [Frame capture tool](../../../reference/tools/capture-tool/index.md), the [Single-frame reader tool](../../../reference/tools/readframe-tool/index.md), and the [Session replay tool](../../../reference/tools/replay-tool/index.md).

## Choose the kind of test data

| You have | You add | Written by | Section |
|---|---|---|---|
| A frame of the real game | A fixture in `testdata/frames/` | You, by hand | [Add a fixture from a real frame](#add-a-fixture-from-a-real-frame) |
| A reader to exercise on many controlled pictures | A scene in `testdata/synth/<part>/` | `tools/parity` | [Add a drawn scene](#add-a-drawn-scene) |
| A rule that needs a whole run: gains, pauses, maps, the log | A session in `testdata/replay/<name>/` | `tools/parity` | [Add a replay session](#add-a-replay-session) |
| A new operation in `internal/pixel` | Cases in `testdata/golden/` | `tools/parity` | [Add goldens for a new pixel operation](#add-goldens-for-a-new-pixel-operation) |

Go tests only read these files.
Nothing under `testdata/` is written by `task test`.

## Add a fixture from a real frame

To add a fixture from a real frame, follow these steps:

1. Harvest into a subfolder.
   `/frames/` is git-ignored and is where captures live:

   ```sh
   GOOS=darwin go run ./tools/capture -o frames/some-session
   ```

   Use a subfolder, because `TestReplayOfTheLiveCaptures` looks at `frames/frame-*.png` itself and replays what it finds there.
   The tool needs the game running and the Screen Recording permission; refer to the [Frame capture tool](../../../reference/tools/capture-tool/index.md).
2. Find the frame that shows the problem.
   `GOOS=darwin go run ./tools/readframe frames/some-session/*.png -inset-top 56` prints what every reader says of each picture.
3. Cut it down.
   Keep only the part the reader needs: the committed fixtures are cut-outs (an EXP bar strip, a status bar, an inventory window, one party row, the Use tab), not whole windows.
   No tool in the repository does the cutting; any image editor that writes a plain PNG without resampling will do.
   The existing cut-outs follow two rules:
   - The pixels are untouched: no scaling, no smoothing, no colour change.
   - Where a capture repeats each game pixel, cut at an even coordinate.
     `usetab.json` records `"repeat": 2` and says its crops are "2x repeated pixels, at even capture coordinates", and the test thins them with `valobj.Repeat{N: file.Repeat}`.
4. Black out every name.
   Frames of the owner's game show character and player names.
   Before a fixture is committed, paint the name strips black (`CLAUDE.md`, "Limits").
   No file lists the strips, so follow the practice of the committed fixtures:
   - On the status bar cut-outs, the name row under the class word is painted over.
   - The party rows carry a stand-in label where a name was.
   - The inventory and Use tab crops hold none (`usetab.json`: "They hold no names").

   Then look at the picture again at full size.
   Never write such a name into a JSON file, a test, or a commit message either.
   One trap: `PartyBars` takes a pure black block over the bar column for msct's own window and answers unclear, so the paint must stay off the HP bar column.
5. Name it after what it shows and where it came from: `exp_win-1920x1080.png`, `status_gh28.png`, `inventory_gh7.png`, `party_row_gh28_2.png`, `usetab_gh1.png`.
6. Record the answer where the test for that reader keeps it:
   - An EXP bar: the list `expFixtures()` in `internal/core/domain/helpers_test.go`.
     Every bar there shows the same reading, and the tests that range over the list assert it; a bar with another reading needs its own test.
   - A status bar, an inventory, or a party row: a section of `testdata/frames/screen_parts.json` (`status`, `inventory`, `party`), which says where the part is on the cut-out.
   - A Use tab: `testdata/frames/usetab.json` (the frames, the mesos box, every slot's item and count, the total).
7. Write the failing test first, beside the reader's other fixture tests (`TestUseTabReadsTheFixtures`, `expfinder_test.go`, `jobname_test.go`), then fix the reader.
8. Think about `readers.json`.
   `testdata/golden/readers.json` holds the reference's answers on the pictures of `testdata/frames/`, written by `ref_readers.py`, which takes every PNG in the folder.
   It holds 21 pictures today; the four Use tab cut-outs were added later and aren't in it.
   `TestReadersAgreeWithTheAnswersOnEveryRealFixture` asserts that number (`assert.Equal(t, 21, names)`).
   A fixture you add doesn't change the file, so the test still passes.
   The next run of `ref_readers.py` will pick up every new picture, and the number in the test must then follow.

## Add a drawn scene

Drawn scenes are how a reader meets every scale, every digit, and every way of being covered, without a real frame for each.

To add a drawn scene, follow these steps:

1. Find the script that owns the folder.
   `exp_scenes.py` writes `testdata/synth/exp`.
   `ref_scenes.py` writes `badge`, `percent_only`, `filter`, `mesos`, `glyphs`, `money`, `party` and `potions`, in named sets, with the reference's generators.
   It needs the pinned checkout and the network block described in the parity README.
2. Add the scene to the script, with its answer.
   Each folder has a `scenes.json` that lists every picture with what it must read as (`file`, `kind`, `scale`, `exp`, `pct` for the EXP scenes), and records the versions that drew it.
3. Run the script as the README says.
   It rewrites the whole folder.
   On the same platform the pictures you didn't touch come out byte for byte the same, so `git status` should show only your additions.
4. Read it in the reader's test.
   `expdigits_test.go` loads `testdata/synth/exp/scenes.json` and ranges over its scenes, so a new scene of a known kind is read without a new test; `expreader_test.go` uses the same folder.
   The other folders are read by `levelbadge_test.go`, `filterwatch_test.go`, `mesosbox_test.go`, `glyphrun_test.go`, `partybars_test.go` and `potionbar_test.go`.
   A new kind of scene needs a test that knows it.
5. Update the folder's `README.md`.

## Add a replay session

A session is a folder of whole-window pictures named as `tools/capture` names them, `frame-20060102-150405.000.png`, with an `expected.json` beside them.
`adapters/replay` serves the pictures in name order, and reads the time of each look from its name, as UTC.
Other files in the folder are ignored.

To add a replay session, follow these steps:

1. Add the session to `replay_scenes.py` (no reference code: `session-1x`, `window-2x`, `maps-1x`) or to `ref_scenes.py` (`percent-1x`, `mesos-1x`, `party-potions-1x`).
   The script draws the pictures and works the expected totals out by hand, apart from msct.
   `expected.json` holds what every picture shows (`frames`) and what the session must add up to (`expect`: looks, gained, levels, deaths, elapsed seconds, EXP per hour, and more for the later sessions).
2. Run the script, then look at the session:

   ```sh
   GOOS=darwin go run ./tools/replay testdata/replay/session-1x
   ```

3. If the session shows a map name or a class, it needs a `text.json`, because a replay doesn't ask Vision.
   Only `maps-1x` has one.
   It's recorded after the pictures are drawn, with `GOOS=darwin go run ./tools/replay testdata/replay/maps-1x -record-text`; delete the old file first when the pictures changed.
   This is the one file under `testdata/` a Go tool writes, and it needs macOS.
4. Write the test in `tools/replay`: `replayOf(t, options{dir: drawn + "your-session", …})`, then compare with `expected.json`.
   The models are `TestReplayOfTheDrawnSessionGivesTheRecordedTotal` (`main_test.go`), `TestReplayOfTwoMapsGivesTheHandWorkedLog` (`maps_test.go`), and `TestReplayOfThePartyAndPotionSessionGivesTheHandWorkedLog` (`party_test.go`).
   `TestReplayIsDeterministic` is the model for "twice gives the same".
5. Add the session to the table in [Drawn sessions](../../../reference/test-data/index.md#drawn-sessions).
   The three sessions `ref_scenes.py` writes each have a `README.md` in their folder; give a new one the same.

## Add goldens for a new pixel operation

[Add a pixel operation](../../extend-msct/add-pixel-operation/index.md) has the six steps for a new `internal/pixel` operation.
The goldens part of it, in short, follows.

To add goldens for a new `internal/pixel` operation, follow these steps:

1. Add the case to `pixel_goldens.py`, `shape_goldens.py` or `glyph_goldens.py`.
   These call OpenCV on inputs they make, and write raw little-endian arrays and a `manifest.json` under `testdata/golden/pixel`, `shape` or `glyph`.
   These three scripts run nothing of the reference.
2. Read the cases of the operation by name with `casesFor(t, op)` in the Go test (`internal/pixel/golden_test.go`, `morph_test.go`, `match_test.go`).
   `casesFor` fails when the manifest has none.

## Verify the change

```sh
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
git status --short        # only the files you meant to add
```

Then open every new PNG once more and check it for names.

## Common mistakes

- **A name in a fixture**: It's the one mistake here that can't be taken back once pushed.
- **Harvesting into `frames/` itself**: The live replay test then runs on your captures.
- **Setting `MSCT_WRITE_GOLDEN=1` or `MSCT_WRITE_STARS=1` to "fix" a red test**: They make `TestPotionIconsAreUnchanged` and `TestStarTableMatchesTheFixtures` write the file they check.
  The first then returns without comparing anything.
  They're for a change you mean; refer to [Configuration](../../../reference/configuration/index.md) and [Update the star table](../update-star-table/index.md).
- **Editing `expected.json` by hand to match msct**: Its numbers are worked out in the script, apart from the program.
  If msct disagrees, one of the two is wrong; find which.
- **Editing a generated picture or `scenes.json` by hand**: The next run of the script undoes it.
  Change the script.
- **A stale `text.json`**: Its answers are keyed by a fingerprint of the picture the text recognizer was shown.
  Redrawn pictures give new fingerprints, which the old file doesn't know.
- **Another numpy**: The README pins the versions and says why numpy is installed second.
  Another platform can change the last place of a few golden values.
- **Running anything else of the reference**: Only its test-scene generators and reader functions, from the pinned checkout, with the network blocked.
  Not its app, not its tests.

## Next steps

- [Test data](../../../reference/test-data/index.md) and the [Development tools](../../../reference/tools/_index.md).
- [tools/parity/README.md](../../../../tools/parity/README.md).
- [Add a pixel operation](../../extend-msct/add-pixel-operation/index.md): adding an operation and its goldens.
- [Update the star table](../update-star-table/index.md): the one asset a test writes.
- [Debug a wrong or missing reading](../../../troubleshoot/debug-wrong-reading/index.md): from a wrong reading to the frame that shows it.

## Source files

- `testdata/frames`: commit d60bae1 added the four Use tab cut-outs `usetab_gh1.png` to `usetab_gh4.png` and `usetab.json`, the one commit that added real frames since the first
- `testdata/synth`
- `testdata/replay`
- `testdata/golden`
- `tools/parity/*.py`: the scripts that write the test data
- `tools/parity/README.md`
- `internal/core/domain/helpers_test.go`: `expFixtures()`
- `internal/core/domain/expshape_test.go`: `TestReadersAgreeWithTheAnswersOnEveryRealFixture`
- `internal/pixel/golden_test.go`: `casesFor`
- `tools/replay/main_test.go`: `replayOf`
- `internal/adapters/replay`
