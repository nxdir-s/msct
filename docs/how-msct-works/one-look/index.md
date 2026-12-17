---
title: "One look"
linkTitle: "One look"
description: "What msct does between two ticks of its engine: how it finds and pictures the game's window, prepares the frame, runs the reader parts, contains a part that breaks, and reports problems."
keywords:
  - msct
  - look
  - screen
  - reader
  - pipeline
weight: 300
---

# One look

This page explains what happens between two ticks of the engine.
It covers how the game's window is found and pictured, and how the picture is made fit to read.
It also covers which reader parts run on it, and what a part that breaks costs.
Read it first, because the pages on the single features start where it stops.

## The pipeline

```mermaid
sequenceDiagram
    participant E as engine
    participant A as adapters/watcher
    participant W as Watch
    participant S as Screen
    participant G as GameWindow
    participant N as Session
    participant J as Journal
    participant B as Board
    E->>A: ProcessLook at now
    A->>W: HandleLook
    W->>S: Look
    S->>G: Frame
    G-->>S: the client area or an error
    Note over S: thin a repeated capture then run every part
    S-->>W: a Reading or the error
    opt a map name was read
        W->>J: Canonical
    end
    W->>N: Observe
    N-->>W: ObserveResult
    opt the session asks for it
        W->>S: Forget or ForgetLevel or RecheckLevel
    end
    W->>N: Snapshot
    W->>S: Geometry
    W->>J: State
    W->>B: Publish
    W->>J: Tick
    opt the tick changed the log's state
        W->>B: Publish again
    end
    W-->>E: nil or an error for the log
```

The engine calls `ports.Watcher.ProcessLook(ctx, now)` once per tick (1.5 seconds, `engine.DefaultTick`), with `now` from its own clock.
Nothing further down reads the time itself.
The loop, the mailbox, commands, and shutdown belong to [the engine](../engine/index.md).
`adapters/watcher` is a thin inbound adapter: it hands the call to `Watch.HandleLook` and holds no state.
For `msct -headless` and `tools/replay`, `headless.Printer` wraps it and prints one line per look.

`Watch.HandleLook` (`watch.go`) is the whole look:

1. `Screen.Look` takes one picture and reads it.
   It returns a `valobj.Reading`, or the `GameWindow`'s error and no reading.
   A context cancelled meanwhile ends the look here, because a look cut short says nothing about the game (`TestWatchLookDuringShutdown`).
2. A newly read map name is put through `Journal.Canonical`, so that the session sees the name the log uses (a rename, a small misread set right).
   `Reading.MapRead` keeps it as read.
3. `Session.Observe(reading, now)` counts.
   It's called with `nil` when there was no picture, because its idle rule runs on every look.
   Refer to [Session](../session/index.md).
4. The session's wishes go back to the screen.
   `LookAgain` calls `Screen.Forget`, `ForgetLevel` and `RecheckLevel` call the methods of those names, and `OtherCharacter` resets the journal's clock (`TestWatchPassesTheSessionsWishesToTheScreen`, `TestWatchAnotherCharacterResetsTheLogsClock`).
5. `Watch.publish` builds the snapshot: `Session.Snapshot(now)`, then `Screen.Geometry` into `Snapshot.Game`, the journal's state and the two log lines.
   Last comes the look's own problem, over the session's state, when there was no picture.
   `Board.Publish` stores the snapshot and the capture view together behind one atomic pointer, and neither is changed afterwards.
6. `Journal.Tick` takes its step with that snapshot.
   Refer to [Farming log](../farming-log/index.md).
   When the step changed the journal's state, the snapshot is published once more.
   So the card says so at this look and not at the next (`TestWatchPublishesAgainWhenTheTickChangedTheLog`).

## Which window is the game

One rule decides, `valobj.WindowMatch`, and one port applies it, `ports.Windows.Find` (`internal/windowmatch/match.go`, which `adapters/quartz` calls).
Production starts with `valobj.DefaultWindowMatch()`, held in `Rules.Window.Match`:

- A window on a layer below zero, a window of msct itself, and one smaller than 100 x 100 points (`MinWidth`, `MinHeight`) are never the game.
  Neither is a window whose owner is on the deny-list (`Deny`, the whole name, case ignored).
- A window whose owner contains `maplestory` (case and spaces ignored) is the game when its layer is at most `OwnerMaxLayer`.
  That's 100, right under the pop-up menu layer: Nexon's client puts the game on layer 26, above the menu bar.
- A title alone never makes a window the game: `TitleMaxLayer` is `valobj.TitleOff`.
  With a rule that matched titles, a notes app with "MapleStory" in a window's title was taken for the game and pictured while the game was closed.
  And no deny-list of applications is ever complete.
- Of the windows that pass, the largest on screen wins.
  One that isn't on screen is taken only when none is.

A window the user picked is taken by its application, whatever its name.
`GameRule(rules, owner, id)` replaces `Contains` with that owner and drops the deny-list (`TestGameRule`).
This is also how a game running under another application's name is chosen.
`id`, when not zero, takes one window outright.
`GameWindow.find` falls back to the owner's rule when that window is gone, so a restarted game is found again (`TestGameWindowPickFallsBackToItsRule`, `TestWatchPickWindowCarriesTheRuleInForce`).

Everyone asks with the same rule, so they agree:

- `GameWindow` and the hotkeys' gate (`adapters/carbon`, wired with `GameRule` in `cmd/msct/main.go`) both call `Find`.
- `Desktop.Dock` follows the window `GameWindow` last found, by its number (`Snapshot.Game.WindowID`, `Windows.Bounds`), so the overlay docks on the window the readers read.
- `Desktop.Windows`, the "Pick window" list, shows every ordinary window, those named like the game only in their title included.
  `tools/doctor` says it saw such a window and didn't take it.
  `adapters/replay` serves its one window to any rule.

`GameWindow` (`gamewindow.go`) holds `ports.Windows` and `ports.Capture`.
It caches the following:

- **The permission**: `Windows.ScreenAccess` is asked until a grant was seen, then never again, unless a capture is refused.
- **The window**: `Find` runs once, and from then on the window is pictured by its number, without listing the desktop again (`TestGameWindowTakesOneCapturePerLook`).
  When `Capture.Window` answers `*valobj.ErrNoWindow`, it looks anew, and pictures the new window in the same look (`TestGameWindowWithoutAWindow`).
  Any other look that gave no picture, and a `Pick`, forget the window too, so the next look finds it again.
- **The window last found** (`found`): it stays while the window gives no picture, and is cleared only when no window is the game.
  The bands cut off the last picture are cached too.
  Both go out through `GameWindow.Geometry`.

A window listed as not on screen is still pictured: the game can be captured on another Space or behind a full-screen application.
It's reported as `*valobj.ErrMinimized` only when such a window gives no picture, or a picture with nothing in it.
A picture with nothing in it is `blank`: every pixel of a 16 x 16 grid (`Rules.Window.BlankGrid`) is fully transparent.

## Preparing the frame

The readers take the UI scale from the picture's height, so they need exactly the client area.
A capture is the whole window, so three things are done to it before any reader sees it.

### The title bar

The window server doesn't say how tall a title bar is, so `ClientArea` measures it.
The game offers a fixed list of resolutions (`Rules.Window.Resolutions`).
A window as wide as one of them (within `SizeSlack`, 0.5 points) and up to `MaxTitleBar` (60 points) taller has a title bar on top.
Of several that fit, the smallest title bar wins (`ClientArea.Measure`).
`ClientArea.InsetTop` turns that into pixel rows at the capture's `Frame.Scale`.
`Rules.Window.InsetTop`, when zero or more, replaces the measurement (the `-inset-top` flag of the tools).
`ClientArea.Crop` cuts the rows off and shares the capture's pixels.

On the owner's machine, a 1366 x 796 point window holds 1366 x 768 under a 28 point title bar.
Its capture at two pixels per point loses 56 rows (`TestGameWindowCutsTheTitleBarOff`).
The crop leaves in what lies inside the client area: the window's border in the leftmost pixel column, three rows darkened by the title bar's shadow, and the transparent rounded bottom corners.
The EXP bar is clear of all three.

### The bands

A game in full screen on a display of another shape stands between two black bands.
When the capture holds no known resolution and has no title bar to cut, `ClientArea.Bands` cuts them.
They're rows of pure black from edge to edge, at least `Rules.Window.BandMin` (8) at the bottom and as many at the top (one fewer is allowed).
The bottom decides, because the game's own picture never ends in a black row while it shows its interface.
A dark scene at the top is therefore not a band.
A capture whose bottom quarter is all black is left whole (the black screen between two maps).
`GameWindow` keeps the bands in points for the dock (`TestClientAreaCutsTheBandsOfAFullScreenGame`).

### Repeated pixels

On a display with several pixels per point, the game draws one pixel per point.
Every pixel of the capture is then there two times across and down.
The blocks needn't start at the picture's edge: the owner's window starts them one pixel in, after the border.
`Screen.thinned` finds that out once per look and reads one pixel of every block:

- `ClientArea.Repeat` tries the repeat it knew first, then every repeat of `Rules.Window.Repeats` (3, then 2) from every starting pixel.
  The outermost `RepeatEdge` (8) blocks aren't asked, because the window server draws the border, the title bar's shadow, and the rounded corners at the display's own pixels.
  Everything inside them must be repeated to the pixel.
  A picture under `RepeatMin` (64) blocks either way isn't looked at.
- A picture that's repeated from one pixel and from the next alike (one colour all over) can't say.
  `Screen` then keeps what it knew (`TestClientAreaRepeatCannotSayOnAFlatPicture`).
- A size that was seen un-repeated turns "repeated" only after `Rules.Window.RepeatLooks` (8) captures in a row look it.
  An interface the game draws at a whole step over a world gone black between two maps looks repeated for a moment.
  Thinning it would move every remembered spot twice (`TestScreenThinWaitsBeforeItTakesAKnownSizeForRepeated`).
  The other way round needs no wait: a picture that isn't repeated can't be thinned.
- `Thinned` writes the small picture into memory that `Screen` keeps between looks, with `Frame.Scale` divided by the repeat.

So the readers work on a quarter of the pixels, and on the game's own (`TestScreenThinHandsEveryPartTheGamesOwnPixels`).
Everything in a `Reading` is in thinned pixels, and `Reading.Repeat` says how to get back (`valobj.Repeat.Grow`).
Two things stay in the pixels of the capture before thinning:

- The capture view's `Origin` and `Shrink` (`Screen.grown`).
- The area the user selected (`Screen.area`). `Screen.within` is the same area in the picture read.

### The scale

`Frame.Scale` is the picture's pixels per point: 2 for a capture of the owner's display, 1 once it's thinned.
`Screen.Geometry` publishes it (`GameGeometry.PixelScale`) with the last UI scale the EXP line matched, for the dock.
Refer to [Overlay docking](../overlay-docking/index.md).

### The cross-check

The digit reader fits its own scale, so it reads the EXP line whatever the frame is.
Every other reader takes its scale from the frame's height (`UILayout.Candidates`; refer to [EXP line](../exp-line/index.md)).
`Screen.checkScale` holds the two against each other.
When no allowed scale is within `Rules.Screen.ScaleTolerance` (0.75%) of the scale the digits were read at, the frame isn't the exact client area.
`Reading.FrameErr` is then `*valobj.ErrFrameGeometry` (`TestScreenScaleCrossCheck`, `TestScreenThinScaleCrossCheck`).
Otherwise, `Reading.UI` is the mode of the scale that fits.

The check can't catch every missed crop.
The whole steps 1 and 2 are always among the candidates, so a bar drawn at a whole step passes on a frame of any height.
That the crop is right rests on `ClientArea.Measure` and its tests.

## The parts

`Screen.Look` runs the parts in the order of the following table.
Each is named by a constant in `screen.go`.
All but the EXP part are options of `NewScreen` (`WithLevelBadge`, `WithFilterWatch`, `WithMesos`, `WithMapName`, `WithJobName`, `WithParty`, `WithPotions`, `WithStars`).

| Part | What it does | Page |
|---|---|---|
| `PartExp` | Finds the EXP line by colour, then by shape, reads it and checks it against the EXP table | [EXP line](../exp-line/index.md) |
| `PartFilter` | Asks `FilterWatch` whether "Default Ratio (Filter Applied)" is on | [EXP line](../exp-line/index.md) |
| `PartName` | Takes the name print, by which another character is noticed | [Session](../session/index.md) |
| `PartLevel` | Reads the level from the "LV." badge while the bar shows no number | [EXP line](../exp-line/index.md) |
| `PartMesos` | Finds and reads the mesos box and tells an open money window | [Mesos](../mesos/index.md) |
| `PartStars` | Reads the throwing stars in the inventory's Use tab | [Party and items](../party-and-items/index.md) |
| `PartMap` | Keeps the minimap's map name up to date | [Map name and class](../map-name-and-class/index.md) |
| `PartJob` | Reads the class from the status bar | [Map name and class](../map-name-and-class/index.md) |
| `PartParty` | Counts the party list's HP bars | [Party and items](../party-and-items/index.md) |
| `PartPotion` | Reads the potion bar's items and counts | [Party and items](../party-and-items/index.md) |

### Pacing

Only the EXP line is read at every look.
Every other part has a due time, and runs at the first look at or after it.
[Reader part pacing](../../reference/reader-part-pacing/index.md) lists how often each part runs, when it's skipped, the fields that set its pace, and the tests that hold it.

### What Screen remembers

- **The spot** (`box`): where the EXP line was last read, with room round it (`BoxLead`, `BoxTail`, `BoxHalfHeight`, in digit heights), and the looks in a row that missed it.
  Only a spot whose digits matched the game's font is kept.
  The shape finder has a spot of its own (`shapeSpot`).
- **The anchor**: where the EXP number starts on the bar's centre line, and the EXP digit height (`glyph`), from the last line read.
  The badge, the name row, the class, and the minimap's box are found from them.
  That's why most parts wait for the first EXP line.
  `skewed` says that line came with a `FrameErr`.
- **Scales**: the capture's repeat, the picture's pixels per point, and the last UI scale matched (`measured`).
- **The selected area** (`area`): set by `SelectArea`.
  While it's set, nothing else is searched for the EXP line.
  An area that lies outside a new picture is dropped.
- **Per part**: the level and a level seen once, the mesos box and the money window, the minimap's box and its last print, the class, the last party look, the last potion bar, and each part's due time and guard.

A frame of another size forgets all places (`TestScreenForgetsTheSpotWhenTheSizeChanges`).
Four methods let the caller forget on purpose:

| Method | What it does | Who calls it |
|---|---|---|
| `Forget` | Drops every place, so the next look searches again; resets the filter watch. It keeps the level, and does not bring the next whole-frame EXP search forward | A resize, `PickWindow`, `SelectArea`, Reset and a saved "Save to log" (`Watch.reset`), `ObserveResult.LookAgain`, the EXP part after a panic |
| `ForgetLevel` | Drops the level read from the badge and its failure count | `PickWindow`, `SelectArea`, `Watch.reset`, `ObserveResult.ForgetLevel` |
| `RecheckLevel` | Makes the next look read the badge. It keeps a level seen once: the session asks at every look while it waits, and dropping the candidate would stop two looks from ever agreeing | `ObserveResult.RecheckLevel` |
| `RequestMap` | Makes the next look search the minimap's box and read the name, changed or not | `Forget`, the Start command |

## When a part breaks

Every part runs through `Screen.runPart` under its own `partGuard`.
`guardPart` recovers a panic and turns it into `*valobj.ErrPartFailed{Part, Err or Detail, Stack}`.
The failure is appended to `Reading.PartErrs` at the look where it happened.
The part rests for `Rules.Screen.PartPauseSeconds` (60 s), during which it isn't run at all, and the rest of the look carries on (`TestScreenTurnsAPanicIntoAFailedPart`, `TestScreenAPartThatBreaksRestsAlone`).
The rest is there because a part that broke on one picture is likely to break on the next the same way.

What a resting part leaves behind is chosen so that nothing downstream takes silence for news:

- The EXP part forgets every place and reports `LookNone` with the failure in `Reading.ExpErr`, which the session shows as "it rests for a moment".
- The filter is unknown again, never a guess.
  The mesos part forgets its box.
  The potion part forgets its bar.
- The map part clears `Reading.MapSeenAt`, so that a box "not seen" doesn't pause the session for a name gone out of view.
- A badge read that broke counts as a read that gave no level.
  While the level part rests, the look reports enough failures for the Level field to open at once.

The text recognizer failing is handled the same way without a panic.
`Screen.textFailed` adds an `ErrPartFailed` for the map or the class part and waits the same 60 s.
The exception is while the recognizer is only resting after an earlier failure (`*valobj.ErrTextPaused`), which was said then (`TestScreenMapAndJobWhenTheTextReaderFails`).

### A frame that can't be trusted

`Reading.FrameErr` doesn't stop the EXP, because its reader fits its own scale.
Every part that takes a scale or a place from the frame's height is skipped:

- On a look with a `FrameErr`: the mesos (and with them the stars), the map, the class, the party, and the potions.
- While the last EXP line read had one: the filter probe, the name print, and the badge.
  The badge then reports enough failures for the Level field to open.

The status line says the picture isn't the game's exact area (`TestScreenSkipsTheStatusBarOnAFrameOfTheWrongSize`, `TestScreenReadsNoMesosOnAFrameOfTheWrongSize`, `TestScreenReadsNoPartyOrPotionsOnAFrameOfTheWrongSize`, `TestScreenMapAndJobAreSkippedWithoutATrustedFrame`).

## An error, or only a status

What a look couldn't do is mostly a state of the world, not a failure of the loop.

| What happened | Where it shows | Error of the look |
|---|---|---|
| No Screen Recording permission (`*valobj.ErrNoPermission`) | `StateAlert`, "No permission" | No |
| No window is the game (`*valobj.ErrNoWindow`) | `StateWaiting`, "Looking for the game", `Snapshot.GameMissing` | No |
| The game is minimised (`*valobj.ErrMinimized`) | `StateWaiting`, "Game minimized" | No |
| The EXP bar not found, or not clear | `Snapshot.Detail`, from `Reading.ExpErr` | No |
| Any other error of the capture | `StateAlert`, "Can't read the screen" | Yes |
| The journal could not write | `Snapshot.Detail`, from the journal's state | Yes |
| A part broke at this look | The part's own status | Yes, the first of `Reading.PartErrs` |

`lookProblem` (`watch.go`) writes the first three rows and the fifth over the session's state in the published snapshot.
The session carries on underneath: its idle rule ran, and its numbers are kept (`TestWatchLookWithoutAPicture`, `TestWatchSaysWhenTheGameIsMissing`).
`Watch.HandleLook` returns an error only for what's worth a line in the program's log, and always after publishing (`TestWatchJournalFailureIsReturnedAfterPublishing`, `TestWatchReportsAPartThatBroke`).
[The engine](../engine/index.md) covers what it does with that error, and how it contains a panic of the whole look.

## Related documentation

- [Engine and runtime](../engine/index.md): the loop that calls `ProcessLook`, the mailbox, commands, and shutdown.
- [EXP line](../exp-line/index.md): finding and reading the EXP line, the filter, the badge, and the EXP tracker.
- [Session](../session/index.md): what `Session.Observe` does with a reading.
- [Farming log](../farming-log/index.md): what `Journal.Tick` does with a snapshot.
- [Pixel](../pixel/index.md): the image operations the readers and the thinning use.
- [Reader part pacing](../../reference/reader-part-pacing/index.md): how often each part runs.
- [Data model](../../reference/data-model/index.md): every field of `Reading` and `Snapshot`.
- [Tunables](../../reference/tunables/index.md): every field of `Rules`.

## Source files

- `internal/core/domain/screen.go`
- `internal/core/domain/gamewindow.go`
- `internal/core/domain/watch.go`
- `internal/core/domain/board.go`
- `internal/core/domain/uilayout.go`
- `internal/core/domain/rules.go`: `WindowRules`, `ScreenRules`
- `internal/core/valobj/window.go`
- `internal/core/valobj/geometry.go`
- `internal/core/valobj/reading.go`
- `internal/core/valobj/errors.go`
- `internal/adapters/watcher/adapter.go`
- `internal/windowmatch/match.go`
