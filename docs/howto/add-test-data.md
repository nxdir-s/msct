# Add test data

Use this recipe when a test needs a picture or a recorded answer that is not in `testdata/`
yet: a frame of the real game that a reader got wrong, a drawn scene for a new reader, a whole
drawn session, or recorded outputs for a new image operation.

Source: a walk through what is there: `testdata/frames`, `testdata/synth`, `testdata/replay`,
`testdata/golden`, the scripts of `tools/parity` and `tools/parity/README.md`, and the tests
that read them. The one commit that added real frames since the first is d60bae1 (the four
Use tab cut-outs `usetab_gh1.png` to `usetab_gh4.png` and `usetab.json`).

## Read first

- [Testing](../guides/testing.md): what each folder of `testdata/` holds, who writes it, what
  parity means, and the two variables that make a test write.
- [tools/parity/README.md](../../tools/parity/README.md): how the Python scripts are run, with
  which versions, and how the `ref_*.py` scripts are kept to the one thing `CLAUDE.md` allows.
  This page does not repeat those rules; follow them from there.
- [Dev tools](../guides/dev-tools.md): `tools/capture`, `tools/readframe`, `tools/replay`.

## Which kind

| You have | You add | Written by | Section |
|---|---|---|---|
| A frame of the real game | A fixture in `testdata/frames/` | You, by hand | a |
| A reader to exercise on many controlled pictures | A scene in `testdata/synth/<part>/` | `tools/parity` | b |
| A rule that needs a whole run: gains, pauses, maps, the log | A session in `testdata/replay/<name>/` | `tools/parity` | c |
| A new operation in `internal/pixel` | Cases in `testdata/golden/` | `tools/parity` | d |

Go tests only read these files. Nothing under `testdata/` is written by `task test`.

## a. A fixture from a real frame

1. **Harvest into a subfolder.** `/frames/` is git-ignored and is where captures live:

   ```
   GOOS=darwin go run ./tools/capture -o frames/some-session
   ```

   A subfolder, because `TestReplayOfTheLiveCaptures` looks at `frames/frame-*.png` itself
   and replays what it finds there. The tool needs the game running and the Screen Recording
   permission; see [dev tools](../guides/dev-tools.md).
2. **Find the frame that shows the problem.**
   `GOOS=darwin go run ./tools/readframe frames/some-session/*.png -inset-top 56` prints what
   every reader says of each picture.
3. **Cut it down.** Keep only the part the reader needs: the committed fixtures are cut-outs
   (an EXP bar strip, a status bar, an inventory window, one party row, the Use tab), not
   whole windows. No tool in the repository does the cutting; any image editor that writes a
   plain PNG without resampling will do. Two rules the existing cut-outs follow:
   - the pixels are untouched: no scaling, no smoothing, no colour change;
   - where a capture repeats each game pixel, cut at an even coordinate. `usetab.json`
     records `"repeat": 2` and says its crops are "2x repeated pixels, at even capture
     coordinates", and the test thins them with `valobj.Repeat{N: file.Repeat}`.
4. **Black out every name.** Frames of the owner's game show character and player names.
   Before a fixture is committed, paint the name strips black (`CLAUDE.md`, "Limits"). No
   file lists the strips; the committed fixtures show the practice: on the status bar
   cut-outs the name row under the class word is painted over, the party rows carry a
   stand-in label where a name was, and the inventory and Use tab crops hold none
   (`usetab.json`: "They hold no names"). Then look at the picture again at full size. Never
   write such a name into a JSON file, a test or a commit message either. One trap:
   `PartyBars` takes a pure black block over the bar column for msct's own window and
   answers unclear, so the paint must stay off the HP bar column.
5. **Name it** after what it shows and where it came from: `exp_win-1920x1080.png`,
   `status_gh28.png`, `inventory_gh7.png`, `party_row_gh11_2.png`, `usetab_gh1.png`.
6. **Record the answer** where the test for that reader keeps it:
   - an EXP bar: the list `expFixtures()` in `internal/core/domain/helpers_test.go`. Every
     bar there shows the same reading, and the tests that range over the list assert it; a
     bar with another reading needs its own test;
   - a status bar, an inventory or a party row: a section of
     `testdata/frames/screen_parts.json` (`status`, `inventory`, `party`), which says where
     the part is on the cut-out;
   - a Use tab: `testdata/frames/usetab.json` (the frames, the mesos box, every slot's item
     and count, the total).
7. **Write the failing test first**, beside the reader's other fixture tests
   (`TestUseTabReadsTheFixtures`, `expfinder_test.go`, `jobname_test.go`), then fix the
   reader.
8. **Think about `readers.json`.** `testdata/golden/readers.json` holds the reference's
   answers on the pictures of `testdata/frames/`, written by `ref_readers.py`, which takes
   every PNG in the folder. It holds 21 pictures today; the four Use tab cut-outs were added
   later and are not in it. `TestReadersAgreeWithTheAnswersOnEveryRealFixture` asserts that
   number (`assert.Equal(t, 21, names)`). A fixture you add does not change the file, so the
   test still passes; the next run of `ref_readers.py` will pick up every new picture, and
   the number in the test must then follow.

## b. A drawn scene

Drawn scenes are how a reader meets every scale, every digit and every way of being covered,
without a real frame for each.

1. Find the script that owns the folder. `exp_scenes.py` writes `testdata/synth/exp`.
   `ref_scenes.py` writes `badge`, `percent_only`, `filter`, `mesos`, `glyphs`, `money`,
   `party` and `potions`, in named sets, with the reference's generators; it needs the pinned
   checkout and the network block described in the parity README.
2. Add the scene to the script, with its answer. Each folder has a `scenes.json` that lists
   every picture with what it must read as (`file`, `kind`, `scale`, `exp`, `pct` for the EXP
   scenes) and records the versions that drew it.
3. Run the script as the README says. It rewrites the whole folder; on the same platform
   the pictures you did not touch come out byte for byte the same, so `git status` should
   show only your additions.
4. Read it in the reader's test. `expdigits_test.go` loads `testdata/synth/exp/scenes.json`
   and ranges over its scenes, so a new scene of a known kind is read without a new test;
   `expreader_test.go` uses the same folder. The other folders are read by
   `levelbadge_test.go`, `filterwatch_test.go`, `mesosbox_test.go`, `glyphrun_test.go`,
   `partybars_test.go` and `potionbar_test.go`. A new **kind** of scene needs a test that
   knows it.
5. Update the folder's `README.md`.

## c. A replay session

A session is a folder of whole-window pictures named as `tools/capture` names them,
`frame-20060102-150405.000.png`, with an `expected.json` beside them. `adapters/replay` serves
the pictures in name order and reads the time of each look from its name, as UTC; other files
in the folder are ignored.

1. Add the session to `replay_scenes.py` (no reference code: `session-1x`, `window-2x`,
   `maps-1x`) or to `ref_scenes.py` (`percent-1x`, `mesos-1x`, `party-potions-1x`). The
   script draws the pictures and **works the expected totals out by hand**, apart from msct:
   `expected.json` holds what every picture shows (`frames`) and what the session must add
   up to (`expect`: looks, gained, levels, deaths, elapsed seconds, EXP per hour, and more
   for the later sessions).
2. Run the script, then look at the session:

   ```
   GOOS=darwin go run ./tools/replay testdata/replay/session-1x
   ```

3. If the session shows a map name or a class, it needs a `text.json`, because a replay does
   not ask Vision. Only `maps-1x` has one. It is recorded after the pictures are drawn, with
   `GOOS=darwin go run ./tools/replay testdata/replay/maps-1x -record-text`; delete the old
   file first when the pictures changed. This is the one file under `testdata/` a Go tool
   writes, and it needs macOS.
4. Write the test in `tools/replay`: `replayOf(t, options{dir: drawn + "your-session", …})`,
   then compare with `expected.json`. Models: `TestReplayOfTheDrawnSessionGivesTheRecordedTotal`
   (`main_test.go`), `TestReplayOfTwoMapsGivesTheHandWorkedLog` (`maps_test.go`),
   `TestReplayOfThePartyAndPotionSessionGivesTheHandWorkedLog` (`party_test.go`).
   `TestReplayIsDeterministic` is the model for "twice gives the same".
5. Add the session to the table in [dev tools](../guides/dev-tools.md). The three sessions
   `ref_scenes.py` writes each have a `README.md` in their folder; give a new one the same.

## d. Goldens for a new `internal/pixel` operation

The six steps are in "Adding an operation" in [pixel](../subsystems/pixel.md). In short: the
case goes into `pixel_goldens.py`, `shape_goldens.py` or `glyph_goldens.py`, which call OpenCV
on inputs they make and write raw little-endian arrays and a `manifest.json` under
`testdata/golden/pixel`, `shape` or `glyph`; the Go test reads the cases of its operation by
name with `casesFor(t, op)` (`internal/pixel/golden_test.go`, `morph_test.go`,
`match_test.go`), which fails when the manifest has none. These three scripts run nothing of
the reference.

## Checks

```
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
git status --short        # only the files you meant to add
```

Then open every new PNG once more and check it for names.

## Mistakes this code base makes easy

- **A name in a fixture.** It is the one mistake here that cannot be taken back once pushed.
- **Harvesting into `frames/` itself.** The live replay test then runs on your captures.
- **Setting `MSCT_WRITE_GOLDEN=1` or `MSCT_WRITE_STARS=1` to "fix" a red test.** They make
  `TestPotionIconsAreUnchanged` and `TestStarTableMatchesTheFixtures` write the file they
  check. The first then returns without comparing anything. They are for a change you mean;
  see [testing](../guides/testing.md) and [update the star table](update-the-star-table.md).
- **Editing `expected.json` by hand to match msct.** Its numbers are worked out in the
  script, apart from the program. If msct disagrees, one of the two is wrong; find which.
- **Editing a generated picture or `scenes.json` by hand.** The next run of the script
  undoes it. Change the script.
- **A stale `text.json`.** Its answers are keyed by a fingerprint of the picture the text
  recognizer was shown. Redrawn pictures give new fingerprints, which the old file does not
  know.
- **Another numpy.** The README pins the versions and says why numpy is installed second.
  Another platform can change the last place of a few golden values.
- **Running anything else of the reference.** Only its test-scene generators and reader
  functions, from the pinned checkout, with the network blocked. Not its app, not its tests.

## See also

- [Testing](../guides/testing.md) and [dev tools](../guides/dev-tools.md).
- [tools/parity/README.md](../../tools/parity/README.md).
- [Pixel](../subsystems/pixel.md): adding an operation and its goldens.
- [Update the star table](update-the-star-table.md): the one asset a test writes.
- [Debugging](../guides/debugging.md): from a wrong reading to the frame that shows it.
