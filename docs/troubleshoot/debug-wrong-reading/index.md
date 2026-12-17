---
title: "Debug a wrong or missing reading"
linkTitle: "Debug a reading"
description: "A decision path for the day msct shows a wrong number or none: tell a window, reader, or tracker problem apart, and use the card, View capture, the log, and the tools to find it."
keywords:
  - msct
  - debugging
  - readers
  - capture
  - replay
weight: 200
---

# Debug a wrong or missing reading

Use this decision path on the day msct shows a wrong number, or none.
It tells three kinds of problem apart, because each is fixed in a different place, and it says which tool answers which question.
It's for an engineer with a bug report in hand, and for the owner at the game.

## Before you begin

What the user sees when msct declines to read, and what to do about it at the game, is in [Troubleshoot common problems](../troubleshoot-common-problems/index.md).
That page holds the user guide's "When msct declines to read".
This page starts where that one ends: the card's advice didn't help, and someone has to find out why.

A hotkey that does nothing, or an overlay that docks in the wrong place, is covered in [Troubleshoot hotkeys and docking](../troubleshoot-hotkeys-and-docking/index.md).

## Three kinds of problem

| Kind | What is wrong | Where it is fixed |
|---|---|---|
| Window | msct looks at the wrong window, or at the right one cut wrongly: a title bar left in, black bands left in, a repeated capture not thinned | `GameWindow`, `ClientArea`, the window rule ([One look](../../how-msct-works/one-look/index.md)) |
| Reader | The frame is right and a reader reads it wrong, or declines a picture a person can read | The reader in `core/domain` and its `Rules` |
| Tracker | Every reading is right and the count made of them is wrong | `Session` and its trackers, or `Journal` |

A reader that declines isn't by itself a bug.
msct would rather read nothing than read wrong, and the trackers carry on from the readings they trusted.
It's a bug when a clear, uncovered picture is declined look after look.

## The decision path

```mermaid
flowchart TD
    A["What does the card say?"]
    A -->|"Looking for the game, Game minimized, No permission"| W["Window problem: run tools/doctor"]
    A -->|"a value is wrong, missing or stuck"| B["Open View capture"]
    B -->|"the whole window, no boxes"| C["The EXP line was not found"]
    B -->|"a crop with boxes"| D["The EXP line was found"]
    C --> E["Harvest frames with tools/capture"]
    D --> E
    E --> F["Read one frame with tools/readframe"]
    F -->|"inset_top, bands, repeat or scale is off"| W2["Window problem: the crop"]
    F -->|"the crop is right, a value is wrong or declined"| R["Reader problem"]
    F -->|"every frame reads right"| G["Replay the folder with tools/replay"]
    G -->|"the count is wrong again"| T["Tracker problem"]
    G -->|"the count is right"| L["Only live: read the log at debug"]
```

The sections that follow take each box in turn.
A window problem leads to [Check the window](#check-the-window).

## Read the card

The status and the line under it already name most causes.
Who writes them tells you the kind.

To read the card, follow these steps:

1. Read the status and the line under it.
1. Find the message in the following table, and note its kind.

| The card says | Written by | Kind |
|---|---|---|
| "Looking for the game", "Game minimized", "No permission" | `lookProblem` in `watch.go`, from the typed error the look returned | Window |
| "Can't read the screen", with the error in brackets | The same, for any other error | Window, or a capture the system refused; the log has it |
| "Can't find the EXP bar ..." or "Found the EXP bar, but can't read its numbers clearly." | `expProblem` in `session.go`, from `Reading.ExpErr` | Window (the crop) or reader |
| "The picture is not the game's exact area (...)" | `Session.detail`, from `Reading.FrameErr` | Window: the crop |
| "Can't read the EXP bar" | `Session.state`, after `SessionRules.AlertRejections` readings the tracker turned down | Reader (a misread) or tracker |
| "Reading the EXP bar went wrong, so it rests for a moment" | `expProblem`, for a part that broke | [Find a part that rests](#find-a-part-that-rests) |

"The picture is not the game's exact area" is the most useful of them.
The EXP digits were read at a UI scale that a frame of this height doesn't allow (`*valobj.ErrFrameGeometry`, within `ScreenRules.ScaleTolerance`).
So a title bar or a border is still in the picture, or it was resampled.
The EXP reading stands.
But the mesos, the map name, the class, the party list, and the quick slots aren't read on such a frame, because they take their scale from the frame's height.

## Open View capture

**View capture** shows the picture behind the last look (`valobj.CaptureView`).

To open View capture, follow these steps:

1. Open **Settings** > **View capture**.
1. Match what it shows to the following list.

- **A crop round the EXP line**: enlarged, with a box around each digit of the number and of the percentage.
  The line was found.
  If the boxes sit on the right digits and the number shown is wrong, it's a reader problem.
- **Under it, the picture round the mesos box**: with the box the number was read in.
  It's missing while the inventory was never open.
- **The whole window, shrunk, with no digit boxes**: with a **Select area** button.
  No EXP line was found.
  Look at what the picture holds.
  A title bar or black bands at the edges mean the crop is wrong, and another window means the wrong window was taken.
- **"Nothing has been read from the game yet."**: no look has produced a picture at all.

Keep two things in mind:

- Each of the two pictures stays as it was last seen while later looks have none (`Watch.keepViews`).
  So the mesos picture can be older than the EXP picture.
- If "Using your selected area" stands under the picture, an area dragged earlier replaces the search.
  msct then looks for the EXP line inside it alone.
  **Follow game** goes back to finding the line.
  A forgotten area is a common cause of "Can't find the EXP bar in your selected area".

## Read the log at debug

To read the log at debug, follow these steps:

1. Start msct from a terminal with `MSCT_LOG_LEVEL=debug`, with the overlay or headless:

   ```sh
   MSCT_LOG_LEVEL=debug task run
   MSCT_LOG_LEVEL=debug GOOS=darwin go run ./cmd/msct -headless 2> msct.log
   ```

1. Read the log where it goes.
   With the overlay it goes to standard output, and with `-headless` to standard error, since standard output carries the look lines.

The log is `slog` text.
A bundle opened from the Finder has no terminal, so start it from one.
The tools don't read `MSCT_LOG_LEVEL` and log at `warn`.

The domain doesn't log, so at `debug` the log shows the edges of a look, not its inside.
Every message, its level, and what it tells you are in [Log messages](../../reference/log-messages/index.md).
`captured` is the one to read for a window problem.
Its `width` and `height` divided by `scale` are the window in points, title bar included, and that must be a size the game can have.

## Harvest frames and read one

To harvest frames and read one, follow these steps:

1. Reproduce the problem at the game while `tools/capture` runs, into a folder of its own:

   ```sh
   GOOS=darwin go run ./tools/capture -o frames/bug -every 1.5s -n 40
   ```

   The pictures show names, so they stay under `./frames/`.
1. Read one frame with every reader, as a look does:

   ```sh
   GOOS=darwin go run ./tools/readframe frames/bug/frame-<time>.png -inset-top 56 -debug frames/debug/one.png
   ```

1. Check the crop, as [Check the crop](#check-the-crop) describes.
1. Once the crop is right, read the JSON part by part, as [Read the JSON](#read-the-json) describes.

### Check the crop

A capture is the whole window, so `readframe` must be told the crop.
Give `-inset-top N` for the title bar's rows (56 on the owner's Retina window, 28 at one pixel per point), or `-bands` for a game in full screen.
This is where a window problem shows.
Compare what a drawn 2x capture gives with and without its inset (`testdata/replay/window-2x`, any frame):

| | `width` x `height` | `repeat` | `ui_scale_from_height` | `fitted_scale` |
|---|---|---|---|---|
| no flag | 2732 x 1592 | none | 2.07 | 2 |
| `-inset-top 56` | 1365 x 768 | `[2,1,0]` | 1 | 1 |

With the right crop, the picture is thinned to the game's own pixels, and the scale the digits were fitted at is one the height allows.
That's the "Default" scale `ui_scale_from_height`, or a whole step for UI Size "Ideal".
With the wrong crop, neither holds.
In the program the same mismatch becomes `Reading.FrameErr`.

### Read the JSON

[Single-frame reader tool](../../reference/tools/readframe-tool/index.md) lists the objects.

- `found` false: the finder didn't find the line.
  `search` and `finder` say what was tried last.
- `found` true, `read` false: the digits didn't match well enough.
  `scores` holds the match, and the debug picture shows the layout's box and the cells the reader worked from.
  Cells that sit beside the digits point at the finder.
  Cells on the digits with a low score point at the font drawing or at `blur`.
- `read` true and the number wrong: the one thing that must never happen.
  Keep the frame.
- `mesos`, `party`, `potions`, `stars`, `level`, `filter`: each says what it read or why it read nothing (`status`, `why`).

A reader problem is settled here.
Make the frame a fixture (name strips blacked out) and a failing test before changing the reader, as [Add test data](../../develop/test-msct/add-test-data/index.md) describes.
Every change to a reader is held to the counts of the accuracy tests in [Reader accuracy](../../reference/reader-accuracy/index.md).

## Replay the folder

If every frame reads right on its own, run them all through the whole program.
Each look is stamped with the time in its picture's name, so the replay gives the same gains, pauses, and rates every time, at any speed.

To replay the folder, follow these steps:

1. Replay the folder:

   ```sh
   GOOS=darwin go run ./tools/replay frames/bug
   ```

1. Check `scale` and `inset_top` on the summary line.
   They say how the pictures were cropped, and `-scale` and `-inset-top` set them when the guess is wrong.
1. Read the lines.
   Each shows what the session holds after that look.
   `exp` and `pct` are the last reading it trusted (or the last one read while none is).
   `gained`, `mesos_gained`, `mesos_left_out`, `potions` and `net` are what it counted.
   The fields are in [Headless output](../../reference/headless-output/index.md).

Then match what you find:

- The count goes wrong at a line you can point at: a tracker problem, and now a deterministic one.
  The rules it should have followed are in [Counting rules](../../use/counting-rules/index.md).
  The trackers are in [EXP line](../../how-msct-works/exp-line/index.md), [Session](../../how-msct-works/session/index.md), [Mesos](../../how-msct-works/mesos/index.md) and [Party and items](../../how-msct-works/party-and-items/index.md).
  Write the readings and times of those looks into a domain test: tracker tests need no picture.
- The log lines (`entry:`) are wrong while the session's numbers are right: it's the journal ([Farming log](../../how-msct-works/farming-log/index.md)).
- The replay is right and the live session wasn't: the difference is something a replay doesn't have.
  A replay has no stored settings (a selected area, a picked window, the pause-after seconds, prices).
  It answers text from `text.json` instead of Vision, and it never waits.
  Go back to [Read the log at debug](#read-the-log-at-debug).

## Find a part that rests

A look is made of parts (`PartExp` to `PartStars` in `screen.go`), and each runs under its own `recover`.
A part that panics doesn't take the look down:

1. The panic becomes a `*valobj.ErrPartFailed` naming the part, appended to `Reading.PartErrs` at the look where it happened.
2. The part rests for `ScreenRules.PartPauseSeconds` (60): it isn't run at all, and the rest of every look carries on (`Screen.runPart`; `TestScreenAPartThatBreaksRestsAlone`).
3. `Watch.HandleLook` returns the first of the look's `PartErrs` (`TestWatchReportsAPartThatBroke`), and the engine logs it as `the look failed`, with `error="reader part 'mesos' failed: ..."`, once (`TestEngineLogsARepeatedLookErrorOnce`).

The sign of it is one value that stops moving for a minute while everything else carries on.
The same warning shows in the log about once a minute.
A text recognizer that can't be asked is reported the same way for the map name and the class (`Screen.textFailed`).
The warning is at `warn`, so it shows without `debug`.

To find the cause of a part that rests, follow these steps:

1. Harvest a frame from that moment with `tools/capture`.
1. Run `tools/readframe` on it.
   The tool calls the readers without a guard (it has no `recover`), so the panic arrives with its stack.

## Check the window

Each window problem has its own sign and its own check:

- **The wrong window**: the game is taken by its application's name alone.
  A window that only has the name in its title is never taken.
  `tools/doctor` lists every candidate with the rule's verdict, and names such a window as "seen, not taken".
  The last line of **Settings** says how the window is found, by its name or as the application you picked.
  **Pick window** has **Find automatically** to go back.
- **A title bar left in, or too much cut off**: the inset is measured.
  The window's size is held against the game's resolutions (`WindowRules.Resolutions`, a title bar of at most `WindowRules.MaxTitleBar` points).
  A size that holds no known resolution gets no inset at all.
  `tools/doctor` prints the client area it measures, or "no standard game resolution fits this window".
- **A repeated capture**: on a display with several pixels per point, every pixel of the capture is repeated.
  The look thins it before any reader sees it.
  `readframe` shows `repeat` when it thinned, and `-no-thin` reads the picture as it is, to compare.
  A window size that was seen un-repeated turns "repeated" only after `WindowRules.RepeatLooks` looks in a row.
- **Bands**: a game in full screen on a display of another shape stands between two black bands, which `ClientArea.Bands` cuts off.
  `readframe -bands` does the same and prints how many rows went.
  Without it, the mesos box of a full-screen capture isn't found.

## Next steps

- [Counting rules](../../use/counting-rules/index.md): what msct counts, for the user.
- [Troubleshoot common problems](../troubleshoot-common-problems/index.md): when msct declines to read, for the user.
- [Development tools](../../reference/tools/_index.md): every flag of the tools used here.
- [One look](../../how-msct-works/one-look/index.md): the parts of a look.
- [Reader part pacing](../../reference/reader-part-pacing/index.md): the pace of each part.
- [Errors](../../reference/errors/index.md): every typed error named on this page.
- [Tunables](../../reference/tunables/index.md): the `Rules` fields named on this page.
- [Add test data](../../develop/test-msct/add-test-data/index.md): from a harvested frame to a fixture.

## Source files

- `internal/core/domain/screen.go`: the parts, `Screen.runPart`, and `Screen.textFailed`
- `internal/core/domain/watch.go`: `lookProblem` and `Watch.keepViews`
- `internal/core/domain/session.go`: `expProblem`, `Session.detail`, and `Session.state`
- `internal/core/domain/gamewindow.go`: `GameWindow` and `ClientArea`
- `internal/core/valobj/reading.go`
- `internal/core/valobj/errors.go`
- `internal/engine/engine.go`
- `internal/overlay/panels.go`: View capture
- `tools/capture/main.go`
- `tools/readframe/main.go`
- `tools/replay/main.go`
- `tools/doctor/main.go`
