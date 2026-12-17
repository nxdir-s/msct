---
title: "Mesos"
menuTitle: "Mesos"
description: "How msct reads the mesos count off the game's screen with its bitmap-font readers, tells the money windows, and turns counts into mesos gained, a rate, and the net mesos."
keywords:
  - msct
  - mesos
  - glyph
  - tracker
  - net
weight: 600
---

# Mesos

This page explains how msct reads the mesos count off the game's screen and turns it into mesos gained, a rate, and the net mesos.
It covers the game's small bitmap fonts and the reader that draws them (`GlyphRun`), the reader of the mesos box (`MesosBox`), and the money windows.
It also covers the tracker (`MesoTracker`) and the net mesos in `Session`.
What a user sees of all this is in [Counting rules](../../use/counting-rules/index.md).

## Source of the count

The game shows the player's mesos in one place msct can read: the mesos box at the bottom of the inventory.
A shop window shows a narrower one.
So the count is known only while the inventory is open.
Until the first count the snapshot says so (`Snapshot.MesosKnown`, `MesosStarted`), and the card asks for it ("Open your inventory").
Nothing has to stay open afterwards: every later count adds what changed since the one before.

## Glyph fonts

The game draws its small numbers in bitmap fonts.
msct holds each as a description, not as pictures: `entity.ParseGlyphFont` reads a JSON asset into an `entity.GlyphFont`.
A `GlyphFont` holds:

- The fill colour of each row (`Fill`).
- The outline's colour and rule (`Outline`, and `Rule`: `OutlineNone` or `OutlineCross`).
- Per character, its rows of ink, its width, and its advance (`Glyphs`).
- Named places a run is drawn at (`Styles`, each an `Origin`).

`assets/fonts_v2/mesos.json` is the mesos font: the ten digits and the comma, ten rows high, no outline.
`assets/fonts_v2/potion_count.json` is the font of the counts on item slots: the ten digits with a cross outline, and three styles (`keyboard`, `controller`, `inventory`).
A bad asset is refused with `*entity.ErrBadAsset` (`TestParseGlyphFontReadsTheMesosDigits`, `TestParseGlyphFontReadsThePotionCounts`, `TestParseGlyphFontRefusesABadAsset`).
Fonts are injected: `cmd/msct/main.go` parses them and hands them to the constructors.

Both readers on this page read by drawing.
They draw a character the way the game would, at the UI scale and the sub-pixel place in question, and compare the drawing with the frame.
The pen is shared (`glyphPen` in `glyphpaint.go`) and draws in two ways (`glyphDrawings`):

- **smooth**: enlarged and smoothed between pixel centres;
- **block for block**: each design pixel a square of frame pixels, as the game draws at a whole UI scale.

At scale 1 only the block drawing is tried.
At a whole step (within `Rules.Glyph.WholeScale`, 0.01) both are, block first, because Ideal copies block for block and Default may still smooth.
At any other scale only the smooth one is.
The pen mixes colours through double precision, so that "entirely ink" is the same pixel set on every machine.

## Run reader

`GlyphRun` (`ports.GlyphReader`) reads a short run of characters near a place the caller already knows.
`PotionBar` uses it for the counts on the quick slots, and `UseTab` for the counts of the throwing stars.
Refer to [Party and items](../party-and-items/index.md) for both.
`MesosBox` doesn't call it: the mesos box has its own decoder ([Mesos box](#mesos-box)), which shares only the font and the pen.

`Read(frame, spot valobj.GlyphSpot) valobj.GlyphRun` takes a spot, which holds:

- The `Origin` where the first cell should be, and the `Spread` in design pixels to search round it.
- The UI `Scale`.
- The longest run and the characters allowed (`MaxChars`, `Chars`).
- A `Hint`: the run an earlier look read here, with its `Corner` and `Block`.
- `Filtered`, true when the game's filter is known to be on.

The reader works in this order, each part with its `Rules.Glyph` field:

1. **The hint first.**
   With a hint, the run is decoded at the hinted corner and drawing.
   If that reads, nothing else is done.
   This is what makes a steady look cheap.
2. **A cheap first look** (`firstLook`): the search area is shrunk to design size and each character's ink is correlated with it.
   The best `FirstTries` (3) peaks are kept.
3. **Two passes**, each over every drawing.
   A quick one goes round the peaks on `Grid` (half design pixels, -1 to 1).
   When that reads nothing, a wide one goes with every character on `WideGrid` (-1.5 to 1.5) round the origin.
   The best `Descents` (2) candidates are walked downhill in sub-pixel steps (`DescentCoarse`, `DescentFine`, then one sub-pixel) and decoded.
4. **Decoding** goes cell by cell from the corner.
   Every allowed character is drawn in the cell (`cell`) and compared (`eval`).

How a character is sure or unsure:

- Only sure ink is compared: the pixels the drawing covers by at least `SureInk` (0.97).
  A cell needs `MinSure` (12) of them.
- A pixel agrees when no colour channel is off by more than `Tolerance` (40).
  A character fits when at least `Agree` (0.97) of its sure pixels agree.
- No character fits and nothing much is there: the text has ended.
  The run is `RunOK`, or `RunNone` when it never began.
- No character fits but the strongest still agrees by `Weak` (0.45): something is there that can't be told.
  The run is `RunUnsure`.
- Two characters fit, and the better agrees on fewer than `Margin` (6) pixels more than the other: `RunUnsure`.
  A cell must be the single best explanation of its pixels.
- A character still fits in the cell after `MaxChars`: `RunUnsure`.
- The spot is cut off by the picture's edge: `RunEdge`.

`GlyphRun.Text` means something only with `RunOK`.
An unsure run is declined, never rounded to a guess (`TestGlyphRunRefusesWhatItCannotRead`).
With `Filtered` set, the reader draws sharpened glyphs (`SharpSigma`, `SharpAmount`), because the filter is a sharpened smooth enlargement.
An unknown filter state is never a guess.

Drawn cells are kept in a bank keyed by character, scale, drawing, and sub-pixel place (`SubPixels`, 8 per pixel).
The bank is emptied when it passes `BankCells` (30,000) or `BankBytes` (96 MiB) (`TestGlyphRunKeepsItsBankWithinTheCap`).
Because of the bank, a `GlyphRun` belongs to one goroutine.
The recorded scenes hold the reader to the reference's answers (`TestGlyphRunReadsTheRecordedSlots`, `TestGlyphRunReadsSlotsDrawnBlockForBlock`).

## Mesos box

`MesosBox` implements `ports.MesosReader`: `Read` and `Window`.
`Read(frame, area, scales, last, filtered) valobj.MesosLook` takes these arguments:

- An empty `area` means the whole frame.
- `scales` are the UI scales worth trying, the likeliest first.
- `last` is the `*valobj.MesosSpot` where an earlier look read the box.
- `filtered` is ignored: the mesos are read the same way with the filter on and off.

### Box search

The box is a dark frame one pixel thick, 143 by 14 design pixels inside in the inventory and 91 by 14 in a shop.
It has a gold coin at its left and the number right-aligned in black.
`find` looks for it at one UI scale:

1. The picture is shrunk to design size.
2. Upright dark lines `InnerHeight` (14) apart are looked for everywhere.
   Level lines are looked for only where both upright ones are strong (`FrameMin`, 10 grey levels).
   The line widths tried are those of `LineWidths` (144 for the inventory, 92 for a shop), each one pixel either way.
   At most `PeakTries` (12) peaks and `MaxBoxes` (4) boxes are kept.
3. Each candidate must show the coin: gold pixels (`CoinMinHue` to `CoinMinVal`) filling `CoinShare` (0.30) of the coin's place, and little gold round it (`CoinAround`).
   The frame alone isn't enough: the slots of the quick-slot bar and other frames of the same size look the same.
4. Overlapping candidates are dropped.

The scales come from `Screen.mesosScales`: the scale the EXP digits fitted first, then the candidates the window's height allows (`UILayout.Candidates`).
So the likeliest scale is tried first (`TestScreenSearchesTheMesosAtTheScaleOfTheExpLineFirst`).

The spot of the last look is tried before any search.
`stillThere` checks only that the coin and the four frame lines are where they were, which is far cheaper than finding the box again (`TestMesosBoxTriesTheSpotItReadBefore`).

### Number decoding

`readBox` works on an ink picture: how much darker each pixel is than the lightest of its surroundings.
The picture is cleaned of the background's noise, which is measured on the strip over the text.
The number is then decoded from the last digit leftwards, because the number is right-aligned and its right end is the one place that's known:

- digits are `mesosPitch` (6) design pixels apart, in groups of three;
- a digit is sure when its error is at most `FitOK` (0.45) and it's `FitGap` (0.12) ahead of the runner-up;
- after every third digit a comma is expected, and must fit (`FitComma`, 0.65);
- the number ends only where the rest of the box, up to the coin, is empty (`Empty`).
  A faint digit is never taken for the end, so a number is never read short;
- at most `MaxDigits` (12) digits, and at the end the text must be exactly the value written with commas.

A number is given only when every digit is sure.
A box that's covered, cut off, or unclear reads nothing.

| `MesosLook.Status` | When |
| --- | --- |
| `LookOK` | exactly one box is there and it reads with certainty |
| `LookUnclear` | several boxes, or a box whose number does not read |
| `LookNotFound` | no box at any scale |

`MesosLook.Spot` (`valobj.MesosSpot`) is what the next look gets back.
It holds `Rect`, `Scale`, `LineWidth`, the sub-pixel `Corner`, whether the drawing was `Block`, the `Comma` room, and the `Repeat`.
With it, the next read decodes at the known place first.
The recorded scenes and the fixtures hold all this (`TestMesosBoxReadsTheRecordedScenes`, `TestMesosBoxStillDeclinesWhenDrawnBlockForBlock`, `TestMesosBoxMatchesTheAnswersOnTheInventoryFrames`).

### Two things the owner's game showed

#### Repeated pixels

On a display with several pixels per point, a capture arrives with every pixel repeated.
`Screen` thins such a frame once per look, before any reader ([One look](../one-look/index.md)), so `MesosBox` normally gets the game's own pixels.
It still copes alone, for a caller that hands it a raw picture.
`repeat` looks for the largest of `Rules.Mesos.Repeats` (3, then 2) that holds.
`readThin` then reads one pixel of each block, at a half or a third of each scale, and gives the place back in the frame's own pixels with `Spot.Repeat` set.

The blocks may start on any pixel.
The outermost `RepeatEdge` (8) blocks aren't asked, because a window's border and rounded corners are drawn over them.
Everything inside must repeat to the pixel (`TestMesosBoxReadsARepeatedPictureAtItsOwnSize`, `TestMesosBoxReadsBlocksThatAreNotAllRepeated`).

#### Comma room

The font description gives the comma four design pixels.
In the owner's game it takes three: digits either side of a comma start 8.94 design pixels apart, not 10.
So both are tried, four first (`Rules.Mesos.CommaRooms`, `{4, 3}`).
The room that read is kept in `Spot.Comma` as part of the hint (`TestMesosBoxReadsACommaWithThreePixelsOfRoom`).

## Money windows

Mesos move at a shop, in storage, and in a trade without being earned, so the tracker has to know when one is open.
`MesosBox.Window(frame) valobj.MoneyWindow` tells them by their buttons, not by text:

1. The picture is shrunk to `Rules.Money.LookWidth` (1600) pixels wide.
2. Three button colours are painted: `Orange`, `Green`, and `Blue`.
3. Closed blobs with a button's shape count as buttons (`MinHeight`, `MinAspect` 2.5 to `MaxAspect` 7, `MinFill` 0.6).
4. Their arrangement names the window.
   A green button over an orange one, left edges and widths alike, is a shop (`MoneyShop`).
   The same with a blue one under them is storage (`MoneyStorage`).
   An orange one over a green one is a trade (`MoneyTrade`).
   Storage is asked first, then shop, then trade.

A lone button and an orange chat line don't count.
The result is `Reading.Window` (`TestMesosBoxTellsTheMoneyWindows`, `TestScreenReportsAnOpenMoneyWindow`).
`Screen` goes on reporting a window for `ScreenRules.MoneyGraceSeconds` (4) after a search last saw it.
In a trade the mesos box isn't read at all, because the other player's mesos are shown beside the player's own (`TestScreenReadsNoMesosInATrade`).

## Search cost

`Screen` runs the mesos part at a set pace.
A search of the whole frame (money windows, then the box) runs every `MesosSearchSeconds` (2) without a box, every `MesosScanSeconds` (4) with one, and every `MoneyScanSeconds` (1) at a money window.
Between searches, the part reads only the crop round the known box.

The part is skipped while the frame isn't the game's exact area (`Reading.FrameErr`, at this look or at the one that last read the EXP line).
Every scale would be wrong (`TestScreenReadsNoMesosOnAFrameOfTheWrongSize`).
The pacing belongs to [Reader part pacing](../../reference/reader-part-pacing/index.md), and what happens when the part breaks belongs to [One look](../one-look/index.md).

The search is the dear part of a look, and two benchmarks in `screen_bench_test.go` watch it.
`BenchmarkMesosSearch` is the search alone, and `BenchmarkScreenLook` a whole look with every part on (`GOOS=darwin go test -run '^$' -bench MesosSearch ./internal/core/domain`).

Measured for this page on an Apple M2 Pro, on the benchmark's two drawn 2732 x 1536 frames (`closed` and `open`), a search took 40 to 55 ms.
About 25 ms of it was `MesosBox.Window`.
A read of the crop with the last spot as a hint took about a quarter of a millisecond.
The benchmark also runs on the owner's captures when they're there (`capture`, `window`); those weren't run for this page.

The earlier architecture notes recorded 80 to 160 ms for a search on the owner's Retina window.
There, a look without one took 3 ms, about half of the search for the money windows; that figure wasn't measured again here.
The gap between a search and a read is the reason for the pace: a box, once found, is cheap to follow.

## Meso tracker

`Session.observeMesos` does two things at every look:

- It tells the tracker which money window is open (`SetWindowAt(window, now)`).
- Only when the look's status is `LookOK`, it hands the tracker the count, with the EXP tracker's counted time and whether it's running (`Observe(value, now, elapsed, running)`).

### Count confirmation

One misread must count for nothing.
So a new number is first a candidate, and `confirm` counts how many readings in a row back it.
A reading backs it when it's near it (the same number of digits, and within the larger of `AgreeFloor`, 1,000, and `AgreeShare`, 2%), or exactly the same.

| The change | Needs |
| --- | --- |
| the first count ever | the same number `ConfirmSame` (3) times |
| an ordinary change | `Confirm` (2) near readings |
| a big one, over the larger of `BigFloor` (10,000) and `BigShare` (5%) | `ConfirmBig` (3) near |
| a jump, or a change in the number of digits | the same number `ConfirmSame` (3) times |
| the same, about tenfold or a tenth (`TenfoldMin` to `TenfoldMax`, `TenthMin` to `TenthMax`) | `ConfirmTenfold` (8) |

A jump is a change of more than `JumpShare` (half) of the larger of the two counts.
When the number of digits changed, it's a change of more than `JumpShareDigits` (a tenth).
Why each rule is as it is:

- The first count isn't gained, so a misread there would never cancel out.
- A change is measured against the bigger of the two counts, so that a misread and its correction are judged alike and cancel.
- A tenfold change is almost always a digit read too many or lost.
- A small digit rollover (9,980 to 10,020) is no jump: it counts, after three identical readings (`TestMesoTrackerDigitRollovers`).
- A jump upwards after the box wasn't seen for more than `GapSeconds` (120) is believed as earned.
  Selling is seen as it happens, so a big rise after a long wait is more likely loot (`TestMesoTrackerBelievesARiseAfterALongWait`, `TestMesoTrackerGapRuleEdge`).

`TestMesoTrackerConfirmsBeforeItCounts` and `TestMesoTrackerIgnoresOneOffMisreads` hold it.

### Earned, left out, or a new start

```mermaid
flowchart TD
    A["MesosBox.Read says LookOK"] --> B{"Confirmed by enough readings"}
    B -- no --> W["Waits as a candidate"]
    B -- yes --> C{"Idle pause and no money window"}
    C -- yes --> K["Count kept for when tracking carries on"]
    C -- no --> D{"A jump"}
    D -- "yes, at a money window" --> L["Left out"]
    D -- "yes, no window" --> N["New start, nothing counted"]
    D -- no --> E{"First look after a Pause"}
    E -- "yes, banking" --> G["Earned"]
    E -- no --> F{"A money window read before, or a pause that is not idle"}
    F -- yes --> L
    F -- no --> H{"First count, or stale after a Pause"}
    H -- yes --> N
    H -- no --> I{"A drop round a window, or a window never read"}
    I -- yes --> L
    I -- no --> G
    G --> S["Snapshot.MesosGained"]
    L --> T["Snapshot.MesosLeftIn and MesosLeftOut"]
```

In words:

- **A new start**: the first count, and the first count after a pause made the old one stale (`Pause(stale, bankInventory)`), only set where counting starts from.
  A jump with no money window open does the same, and adds nothing to the mesos gained or to what was left out (`TestMesoTrackerStartsAfreshOnAJump`).
- **Left out**: these changes are left out of the mesos gained:
  - a change read at a money window after its first read;
  - a jump at a money window;
  - anything that changes during a pause that isn't an idle one (a Pause, or a wait off the map or without the map's name);
  - a drop at a window's first look or at the first look after one (a purchase not read in time: mesos never go down by grinding);
  - the first change after a window that closed without a single count.

  The tests are `TestMesoTrackerLeavesOutWhatMovesAtAWindow`, `TestMesoTrackerDoesNotCountWhilePaused`, and `TestMesoTrackerNeverCountsADropAtAWindowAsEarnings`.
  The amounts add up in `Snapshot.MesosLeftIn` and `MesosLeftOut`.
  For `IgnoredNoteSeconds` (30) the detail line names the window (`IgnoredNote`, `TestSessionNamesTheMoneyWindow`).
- **Banking**: after a Pause on the farming map, the first inventory look, or the first read at a money window, still counts what was earned before the trip (`TestMesoTrackerBanksWhatWasEarnedBeforeATrip`).
  The card asks for that look (`StaleNote`, `TestSessionAsksForTheInventoryRoundAPause`).
- **An idle pause** keeps the count (`TestMesoTrackerIdlePauseKeepsTheCount`).
- **Earned**: everything else, and the change is added to `Gained`.

### Rate clock

The rate runs on the EXP's clock.
The tracker never asks for the time it counts over: `elapsed` is the EXP tracker's counted time.
Refer to [EXP line](../exp-line/index.md) and [Session](../session/index.md) for that clock.

The rate runs from the first count to the last confirmed read (`end`), not to now.
So closing the inventory doesn't thin the rate: it holds still until the next count, which brings the mesos and the time together.
`PerHour` needs `RateSeconds` (30) of counted time.
`RecentPerHour` covers the last `RollingSeconds` (300) and needs `RecentSeconds` (60) (`TestMesoTrackerRatesNeedTime`, `TestMesoTrackerRatesCopeWithResumingInsideAWindow`).

### Log data: epochs, windows, and misreads

`MesoTracker.ForLog` returns a `valobj.LogMesos` for the journal ([Farming log](../farming-log/index.md)).
It holds:

- Whether a count is held, and the mesos gained so far (`Known`, `Gained`).
- When the box was last read (`SeenAt`).
- When a money window was last seen (`WindowAt`, recorded by `SetWindowAt`).
- The spans in which a count later proven wrong was shown (`Misreads`).
- How often the tracker was reset (`Epoch`).

A *misread span* is a count that went A, B, A with no money window in between: grinding can't do that, so B was wrong.
The last `MisreadsKept` (50) are kept (`TestMesoTrackerSnapBackIsAMisread`, `TestMesoTrackerWindowIsNoSnapBack`).

`Reset` clears everything but the *epoch*, which goes up by one.
A look from before a reset says nothing about one after it, so the journal never subtracts across epochs (`TestMesoTrackerResetStartsANewEpoch`, `TestJournalMesosDoNotCrossAReset`).

## Net mesos

The net mesos are the mesos earned less what the priced items used meanwhile cost.
`Session` makes them in `netSnapshot`; the items themselves are on [Party and items](../party-and-items/index.md).

The hard part is time.
Mesos are counted only when the inventory is open, but items are counted at every look at the quick slots.
Taking the cost at every look would make the net sink between two inventory looks and jump back at the next.
So `Session` takes both at the same moments:

- At the look where the mesos count starts (`MesoTracker.Started`), it keeps the items used so far twice: as `netBase` and as `netEnd`.
- At every new count after that (`LastRead` moved), it takes the items used again as `netEnd`.
- `observeMesos` runs before `observePotions`, so what the same look sees used joins at the next count, with the mesos earned meanwhile.

`netSnapshot` then sets `Snapshot.Net` to `MesosGained` less `prices.Cost(usedFrom(netBase, netEnd))`, and `NetKnown` to true.
What follows from that:

- The net holds still while the inventory is closed, and items used before the first count aren't in it (`TestSessionNetHoldsStillWhileTheInventoryIsClosed`, `TestSessionNetLeavesOutPotionsBeforeTheFirstCount`).
- It's known once the mesos count has started, whatever the Potions switch says (`TestSessionNetWaitsForTheFirstCount`).
  The cost counts only while Potions is on, and only for items with a price.
  With no price, or Potions off, the net is the mesos earned (`TestSessionNetWithoutPricesIsTheMesosEarned`, `TestSessionNetWithPotionsOffIsTheMesosEarned`).
- Mesos left out at a money window aren't in `MesosGained`, so they aren't in the net (`TestSessionNetLeavesOutTheShopAndStorage`).
- A use that was undone as a misread never makes the cost negative: `usedFrom` keeps only what rose (`TestSessionNetClampsAnUndoneUse`, `TestUsedFromKeepsOnlyWhatRose`).
- `resetMoney` resets the mesos, the items, the stars, and the net together: at Reset, and on a new map unless No Reset is on (`TestSessionNetStartsOverOnAnotherMap`).

A line of the log has a net of its own, worked out from what the line stores (`EntryNetTotal`).
That rule is on [Party and items](../party-and-items/index.md).

## Related documentation

- [Reader part pacing](../../reference/reader-part-pacing/index.md): the pace of the mesos part.
- [One look](../one-look/index.md): thinning, and a part that breaks.
- [Party and items](../party-and-items/index.md): the quick slots, the Use tab, and the prices.
- [Session](../session/index.md): the clock the rates run on, pauses, and map changes.
- [Farming log](../farming-log/index.md): how the mesos of a stretch reach a line of the log.
- [Counting rules](../../use/counting-rules/index.md): how msct counts mesos, in a user's words.
- [Tunables](../../reference/tunables/index.md): every field of `GlyphRules`, `MesosRules`, `MoneyRules`, and `MesoRules`.
- [Data model](../../reference/data-model/index.md): every field of `MesosLook` and `Snapshot`.

## Source files

- `internal/core/domain/glyphrun.go`
- `internal/core/domain/glyphpaint.go`
- `internal/core/domain/mesosbox.go`
- `internal/core/domain/moneywindow.go`
- `internal/core/domain/mesotracker.go`
- `internal/core/domain/rules_mesos.go`
- `internal/core/domain/session.go`: `observeMesos` and `netSnapshot`
- `internal/core/domain/screen.go`: `lookAtMesos` and `readMesos`
- `internal/core/entity/glyphfont.go`
- `internal/core/valobj/reading.go`
- `internal/core/valobj/snapshot.go`
- `assets/fonts_v2/mesos.json`
