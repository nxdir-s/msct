# Debugging a wrong or missing reading

A decision path for the day msct shows a wrong number, or none. It tells three kinds of
problem apart, because each is fixed in a different place, and says which tool answers which
question. It is for an engineer with a bug report in hand, and for the owner at the game.

Source: `internal/core/domain/screen.go`, `watch.go`, `session.go` and `gamewindow.go`,
`internal/core/valobj/reading.go` and `errors.go`, `internal/engine/engine.go`,
`internal/logs/handler.go`, `internal/overlay/panels.go` and `dock.go`,
`internal/adapters/carbon`, and the tools under `tools/`.

What the user sees when msct declines to read, and what to do about it at the game, is the
section "When msct declines to read" of [rules.md](../rules.md). This page starts where that
one ends: the card's advice did not help, and someone has to find out why.

## Three kinds of problem

| Kind | What is wrong | Where it is fixed |
|---|---|---|
| Window | msct looks at the wrong window, or at the right one cut wrongly: a title bar left in, black bands left in, a repeated capture not thinned | `GameWindow`, `ClientArea`, the window rule ([one look](../subsystems/one-look.md)) |
| Reader | The frame is right and a reader reads it wrong, or declines a picture a person can read | The reader in `core/domain` and its `Rules` |
| Tracker | Every reading is right and the count made of them is wrong | `Session` and its trackers, or `Journal` |

A reader that declines is not by itself a bug. msct would rather read nothing than read
wrong, and the trackers carry on from the readings they trusted. It is a bug when a clear,
uncovered picture is declined look after look.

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

## Step 1: read the card

The status and the line under it already name most causes. Who writes them tells you the
kind:

| The card says | Written by | Kind |
|---|---|---|
| "Looking for the game", "Game minimized", "No permission" | `lookProblem` in `watch.go`, from the typed error the look returned | Window |
| "Can't read the screen", with the error in brackets | The same, for any other error | Window, or a capture the system refused; the log has it |
| "Can't find the EXP bar ..." or "Found the EXP bar, but can't read its numbers clearly." | `expProblem` in `session.go`, from `Reading.ExpErr` | Window (the crop) or reader |
| "The picture is not the game's exact area (...)" | `Session.detail`, from `Reading.FrameErr` | Window: the crop |
| "Can't read the EXP bar" | `Session.state`, after `SessionRules.AlertRejections` readings the tracker turned down | Reader (a misread) or tracker |
| "Reading the EXP bar went wrong, so it rests for a moment" | `expProblem`, for a part that broke | A part that rests, below |

"The picture is not the game's exact area" is the most useful of them. The EXP digits were
read at a UI scale that a frame of this height does not allow (`*valobj.ErrFrameGeometry`,
within `ScreenRules.ScaleTolerance`), so a title bar or a border is still in the picture, or
it was resampled. The EXP reading stands, but the mesos, the map name, the class, the party
list and the quick slots are not read on such a frame, because they take their scale from
the frame's height.

## Step 2: View capture

Settings > View capture shows the picture behind the last look (`valobj.CaptureView`):

- **A crop round the EXP line**, enlarged, with a box around each digit of the number and of
  the percentage. The line was found. If the boxes sit on the right digits and the number
  shown is wrong, it is a reader problem.
- **Under it, the picture round the mesos box**, with the box the number was read in. It is
  missing while the inventory was never open.
- **The whole window, shrunk, with no digit boxes**, and a Select area button. No EXP line was
  found. Look at what the picture holds: a title bar or black bands at the edges mean the
  crop is wrong; another window means the wrong window was taken.
- **"Nothing has been read from the game yet."** No look has produced a picture at all.

Two things to keep in mind. Each of the two pictures stays as it was last seen while later
looks have none (`Watch.keepViews`), so the mesos picture can be older than the one above
it. And if "Using your selected area" stands under the picture, an area dragged earlier
replaces the search: msct looks for the EXP line inside it alone. Follow game goes back to
finding the line. A forgotten area is a common cause of "Can't find the EXP bar in your
selected area".

## Step 3: the log at debug

```
MSCT_LOG_LEVEL=debug task run
MSCT_LOG_LEVEL=debug GOOS=darwin go run ./cmd/msct -headless 2> msct.log
```

The log is `slog` text. With the overlay it goes to standard output, with `-headless` to
standard error, since standard output carries the look lines. A bundle opened from the
Finder has no terminal: start it from one. The tools do not read `MSCT_LOG_LEVEL` and log at
`warn`.

The domain does not log. Nothing in `core/` holds a logger: what the domain has to say goes
into the snapshot (the status and the detail) or comes back as an error, and the engine and
the adapters write the log. So at `debug` you see the edges of a look, not its inside:

| Message | Level | From | Tells you |
|---|---|---|---|
| `config resolved` | info | `cmd/msct` | The data folder, the tick and the level in force |
| `captured` | debug | `adapters/screencapturekit` | Every capture: the window id, `width` and `height` in pixels, `scale`, and how long finding the window and taking the picture took |
| `capture failed` | debug | `adapters/screencapturekit` | The capture's own error |
| `the look failed` | warn | `internal/engine` | The error `Watch.HandleLook` returned. Logged once while the same error repeats; `looking works again` (info) ends it |
| `the look panicked` | error | `internal/engine` | A panic outside any part, with its stack; the engine tries again after `engine.DefaultRetry` |
| `command submitted`, `command` | debug | `adapters/api`, `adapters/watcher` | A click or a hotkey reached the mailbox, and then the engine, with its `kind` |
| `the command failed` | warn | `internal/engine` | A command that returned an error, named under `command` |
| `text recognition failed` | debug | `adapters/vision` | Vision's error for one picture |
| `hotkeys`, `hotkey pressed` | debug | `adapters/carbon` | Whether the keys are registered and how many; each press with its action |
| `overlay window raised` | debug | `adapters/appkit` | The layer the overlay was raised above |
| `overlay active`, `overlay idle` | debug | `internal/overlay` | The window's loop speeding up and idling |

`captured` is the one to read for a window problem: `width` and `height` divided by `scale`
are the window in points, title bar included, and that must be a size the game can have.

`internal/logs` is a thin wrapper: a handler that adds the attributes a context carries
(`logs.AddCtxAttr`) to every record logged with that context. Nothing in the program adds
one today.

## Step 4: harvest frames and read one

Reproduce the problem at the game while `tools/capture` runs, into a folder of its own:

```
GOOS=darwin go run ./tools/capture -o frames/bug -every 1.5s -n 40
```

The pictures show names, so they stay under `./frames/`. Then read one frame with every
reader, as a look does:

```
GOOS=darwin go run ./tools/readframe frames/bug/frame-<time>.png -inset-top 56 -debug frames/debug/one.png
```

A capture is the whole window, so `readframe` must be told the crop: `-inset-top N` for the
title bar's rows (56 on the owner's Retina window, 28 at one pixel per point), or `-bands`
for a game in full screen. This is where a window problem shows. Compare what a drawn 2x
capture gives with and without its inset (`testdata/replay/window-2x`, any frame):

| | `width` x `height` | `repeat` | `ui_scale_from_height` | `fitted_scale` |
|---|---|---|---|---|
| no flag | 2732 x 1592 | none | 2.07 | 2 |
| `-inset-top 56` | 1365 x 768 | `[2,1,0]` | 1 | 1 |

With the right crop the picture is thinned to the game's own pixels and the scale the digits
were fitted at is one the height allows: the "Default" scale `ui_scale_from_height`, or a
whole step for UI Size "Ideal". With the wrong crop neither holds. In the program the same
mismatch becomes `Reading.FrameErr`.

Once the crop is right, read the JSON part by part ([dev tools](dev-tools.md) lists the
objects):

- `found` false: the finder did not find the line. `search` and `finder` say what was tried
  last.
- `found` true, `read` false: the digits did not match well enough. `scores` holds the
  match, and the debug picture shows the layout's box and the cells the reader worked from.
  Cells that sit beside the digits point at the finder; cells on the digits with a low
  score point at the font drawing or at `blur`.
- `read` true and the number wrong: the one thing that must never happen. Keep the frame.
- `mesos`, `party`, `potions`, `stars`, `level`, `filter`: each says what it read or why it
  read nothing (`status`, `why`).

A reader problem is settled here. Make the frame a fixture (name strips blacked out) and a
failing test before changing the reader: [add test data](../howto/add-test-data.md). Every
change to a reader is held to the counts of the accuracy tests ([testing](testing.md)).

## Step 5: replay the folder

If every frame reads right on its own, run them all through the whole program:

```
GOOS=darwin go run ./tools/replay frames/bug
```

Each look is stamped with the time in its picture's name, so the replay gives the same
gains, pauses and rates every time, at any speed. First check `scale` and `inset_top` on the
summary line: they say how the pictures were cropped, and `-scale` and `-inset-top` set them
when the guess is wrong. Then read the lines. Each shows what the session holds after that
look: `exp` and `pct` are the last reading it trusted (or the last one read while none
is), `gained`, `mesos_gained`, `mesos_left_out`, `potions` and `net` what it counted. The
fields are in [configuration](../reference/configuration.md).

- The count goes wrong at a line you can point at: a tracker problem, and now a
  deterministic one. The rules it should have followed are in [rules.md](../rules.md); the
  trackers are in [EXP](../subsystems/exp.md), [session](../subsystems/session.md),
  [mesos](../subsystems/mesos.md) and [party and items](../subsystems/party-and-items.md).
  Write the readings and times of those looks into a domain test: tracker tests need no
  picture.
- The log lines (`entry:`) are wrong while the session's numbers are right: the journal
  ([journal](../subsystems/journal.md)).
- The replay is right and the live session was not: the difference is something a replay
  does not have. A replay has no stored settings (a selected area, a picked window, the
  pause-after seconds, prices), it answers text from `text.json` instead of Vision, and it
  never waits. Go back to the log at debug.

## A part that rests

A look is made of parts (`PartExp` to `PartStars` in `screen.go`), and each runs under its
own `recover`. A part that panics does not take the look down:

1. The panic becomes a `*valobj.ErrPartFailed` naming the part, appended to
   `Reading.PartErrs` at the look where it happened.
2. The part rests for `ScreenRules.PartPauseSeconds` (60): it is not run at all, and the
   rest of every look carries on (`Screen.runPart`;
   `TestScreenAPartThatBreaksRestsAlone`).
3. `Watch.HandleLook` returns the first of the look's `PartErrs`
   (`TestWatchReportsAPartThatBroke`), and the engine logs it as `the look failed`, with
   `error="reader part 'mesos' failed: ..."`, once (`TestEngineLogsARepeatedLookErrorOnce`).

The sign of it is one value that stops moving for a minute while everything else carries
on, and the same warning in the log about once a minute. A text recognizer that cannot be
asked is reported the same way for the map name and the class (`Screen.textFailed`). The
warning is at `warn`, so it shows without `debug`. To find the cause, harvest a frame from
that moment and run `tools/readframe` on it: the tool calls the readers without a guard
(it has no `recover`), so the panic arrives with its stack.

## Window problems, one by one

- **The wrong window.** The game is taken by its application's name alone; a window that
  only has the name in its title is never taken. `tools/doctor` lists every candidate with
  the rule's verdict, and names such a window as "seen, not taken". The last line of
  Settings says how the window is found, by its name or as the application you picked, and
  Pick window has Find automatically to go back.
- **A title bar left in, or too much cut off.** The inset is measured: the window's size is
  held against the game's resolutions (`WindowRules.Resolutions`, a title bar of at most
  `WindowRules.MaxTitleBar` points). A size that holds no known resolution gets no inset at
  all. `tools/doctor` prints the client area it measures, or "no standard game resolution
  fits this window".
- **A repeated capture.** On a display with several pixels per point every pixel of the
  capture is repeated, and the look thins it before any reader sees it. `readframe` shows
  `repeat` when it thinned; `-no-thin` reads the picture as it is, to compare. A window size
  that was seen un-repeated turns "repeated" only after `WindowRules.RepeatLooks` looks in a
  row.
- **Bands.** A game in full screen on a display of another shape stands between two black
  bands, which `ClientArea.Bands` cuts off. `readframe -bands` does the same and prints how
  many rows went; without it the mesos box of a full-screen capture is not found.

## Hotkeys

A hotkey that does nothing is rarely a bug in the action. Check, in this order:

1. **Is the game or msct in front?** The keys are registered only then. The adapter looks
   every 250 ms (`carbon.DefaultEvery`). It finds the game by the same rule the engine uses,
   so a game the engine does not find has no hotkeys either.
2. **Are hotkeys on, and has the action a key?** Settings > Hotkeys. An action whose key is
   off registers nothing.
3. **Is the key "taken"?** Another application registered it first. Settings > Hotkeys >
   Keys marks it, and the log says `some hotkeys are taken by another application` at info.
4. **Are they held?** While one of msct's fields has the keyboard, or a new key is being
   chosen, the overlay holds them off (`API.HoldHotkeys`).
5. **Did the press arrive?** At debug, `hotkeys registered=true keys=N` appears when the
   state changes, `hotkey pressed action=...` at each press, and then `command submitted`
   and `command` with the kind. A press that is logged and changes nothing is a matter for
   the command, not for the hotkey.

`no hotkeys` at warn, at start, means the hotkey adapter could not start; the error is on
the same line. `-headless` has no hotkeys at all.

Click-through can be switched off only by its hotkey, so everything above applies to a card
that no longer takes clicks. The Dock icon's Quit always works, unless msct was started with
`-accessory`.

## The dock

The overlay asks `API.Dock` every 100 ms (`dockEvery`) and a pure machine, `docker.Step` in
`overlay/dock.go`, decides what to do. What it does tells you what it was given:

- **The pill instead of the card**: no window is the game (`Dock.Found` is false). It is the
  window problem above, not the overlay's.
- **Nothing at all**: the game is minimised, hidden or on another Space (`Found` and not
  `OnScreen`), or its window is moving. After a move the overlay comes back once the window
  has kept still for 300 ms (`settleFor`).
- **The card stands on top of the status bar**: the strip right of the interface is
  narrower than `LayoutRules.StripMin`, so the card is lifted. That is by design on a narrow
  window.
- **The card is a little off**: the dock is the window's live bounds put together with what
  the engine last knew of the picture (`Snapshot.Game`: the bands, the pixels per point, the
  UI scale the readers matched). Until a scale has been matched the dock uses the "Default"
  rule, so a game on UI Size "Ideal" whose EXP line is not read yet may be docked by
  another scale than the one it draws at. Fix the reading and the dock follows.
- **The card is under the game**: the overlay is raised above the game's layer when it
  shows and when the layer changes. `tools/doctor` prints the game's layer, and the log at
  debug has `overlay window raised above_layer=...`.

Warnings name a call that failed: `could not ask where to dock`, `could not place the
overlay`, `could not raise the overlay`. To see every state of the dock without the game,
run `tools/shot` ([dev tools](dev-tools.md)); the machine itself is covered by
`internal/overlay/dock_test.go`.

## See also

- [rules.md](../rules.md): what msct counts and when it declines, for the user.
- [Dev tools](dev-tools.md): every flag of the tools used here.
- [One look](../subsystems/one-look.md): the parts of a look and their pace.
- [Errors](../reference/errors.md): every typed error named on this page.
- [Tunables](../reference/tunables.md): the `Rules` fields named on this page.
- [Add test data](../howto/add-test-data.md): from a harvested frame to a fixture.
