---
title: "Party and items"
menuTitle: "Party and items"
description: "How msct counts the party by its HP bars, the items used from the quick slots, and the throwing stars thrown from the Use tab, and how each count reaches a line of the farming log."
keywords:
  - msct
  - party
  - potions
  - items
  - stars
weight: 800
---

# Party and items

msct reads three things beside the EXP and the mesos.
They're how many people are in the party, what's used from the quick slots (potions, food and other items), and how many throwing stars are thrown.
For each, this page covers the reader, the tracker or the belief that turns looks into a number, and how the number reaches a line of the log.
The net mesos, which the items' cost goes into, are in [Mesos](../mesos/index.md).

## What the three have in common

- **Shapes and prints, never text**: the party is counted by the shape of its HP bars.
  An item is told by a print of its icon: 45 numbers (`entity.PotionFingerprintLen`), compared, never shown to anything.
  No name is read on any of the three.
- **Assets are measurements**: the three JSON files hold numbers measured on the game's interface, no game art (`assets/NOTICE.md`).
- **A reader may decline**: each look has a `valobj.LookStatus`, which is `LookOK`, `LookNotFound`, `LookUnclear`, or `LookHeld` for a kept answer.
  Unclear is never rounded to a number.
- **Counts go through the run reader**: the small numbers on a slot are read by `GlyphRun` with the font `assets/fonts_v2/potion_count.json`.
  How it reads is in [Mesos](../mesos/index.md).

How often `Screen` runs each part is in [Reader part pacing](../../reference/reader-part-pacing/index.md).

## The party size

### `PartyBars`: find, count, hold

`PartyBars` (`ports.PartyReader`) counts the members of the game's party list by their HP bars, which stand in one column.

The bar's shape is injected: `entity.ParsePartyShape` reads `assets/party_shapes.json` into an `entity.PartyShape`.
It describes a frame, not a fill: an opaque black frame one pixel thick, a white rim one pixel inside it, and a fill that changes with HP and is never used.
The bar is 67 by 11 design pixels and the rows are 17 design pixels apart (`Pitch`).

`Read(frame, hint, last, filtered) valobj.PartyLook` does three things.

1. **Find.**
   A cheap pass looks for a bar's top edge: a dark run with the light rim right under it, and the bottom edge at the right distance.
   Each such spot is then checked exactly.
   The frame is drawn as the game draws it at this UI scale and sub-pixel place, and nearly every pixel that's surely frame or rim must agree (`ShareOK`, 0.95).
   The scale of the last look and the scale of the EXP digits are tried first, then the candidates the window's height allows.
   The place of the last list is searched first, the whole frame only when that finds nothing.
2. **Count.**
   The bars must stand in one column at the exact row pitch.
   The panel's top line over the first row and its bottom line under the last must be seen (`EdgeShare`, 0.75).
   There must be 2 to `MaxMembers` (6) bars, and nothing pure black may lie over the column.
   Pure black is what msct's own window is in a capture: it's blacked out.
   A gap, a stray bar, a cover: unclear.
3. **Hold.**
   The state travels in the last `PartyLook`, which the caller hands back.

| What the look finds | After a party of 2 or more | Otherwise |
| --- | --- | --- |
| a list it can count | `LookOK` with the count | the same |
| a list it cannot count | `LookHeld`: the count is kept as long as this lasts | `LookUnclear` |
| no list | `LookHeld` for four looks: until `HoldLooks` (5) in a row | `LookOK`, 1 |

No list means alone.
Holding keeps a list that's covered or gone for a moment from reading as a new party size.
`TestPartyBarsHoldACount` follows both rows, and `TestPartyBarsOnTheRecordedScenes` holds the reader to the reference's answers.

### Two guards in `Screen.readParty`

**A filtered list isn't taken for alone.**
The reader draws the bars differently when the game's filter is on, and it's told which by `filtered`.
While the filter state isn't known, a look that says 1 is therefore checked: the list is looked for again the filtered way.
When that second read is unclear or counts 2 or more, there's a list.
So the look is not "alone", and it isn't read either: it becomes `LookUnclear` (`TestScreenDoesNotTakeAFilteredListForAlone`).

**Weak scales and the colour count.**
At UI scales from `WeakLow` (1.01) up to `WeakHigh` (1.35) the frame is under about 1.35 pixels thick and too smoothed for the shape: `PartyBars.Weak(scale)` is true.
An unclear look at such a scale is counted another way.
`ColourCount(frame, glyphHeight)` takes the longest evenly spaced column of dark blobs of a bar's size, sized by the EXP digit height.
The look is then `LookOK` with `Fallback` set, and at least 1 (`TestScreenCountsAnUnclearListByItsColoursAtAWeakScale`).
`docs/plan.md` records that the owner's full-screen captures, at scale 1.32, are read this way.

### What `Session` believes

`Session.observeParty` doesn't take one look's word:

- `LookOK` and `LookHeld` count; `LookUnclear` says nothing and clears the held mark; a look that didn't look changes nothing.
- A size is believed when two such looks in a row say the same number.
  The two is in the code, not in `Rules`.
- Until a size is believed, `Snapshot.Party` is 0, which means "not read yet".
  The log takes 0 for alone (`TestJournalTakesAnUnreadPartyForAlone`).
- While the look is held, `Snapshot.PartyHeld` is set and the detail text says "Can't see the party list: party size kept at N."
- Reset puts it back to unread.

`TestSessionBelievesAPartySizeSeenTwice` holds all five.
The party size is part of a log line's key, and a change of it ends the open stretch, as a new map does; refer to [Farming log](../farming-log/index.md).

## Items on the quick slots

The code calls the quick slots the potion bar, because potions were counted first.
Today every item the table knows is counted, except skills and throwing stars.

### `PotionBar`: where the bar is

`PotionBar` (`ports.PotionReader`) knows two layouts (`valobj.LayoutKeyboard`, `valobj.LayoutController`):

- **Keyboard**: the keyboard bar, 12 slots, 4 columns by 3 rows (`KeyboardRects`).
- **Controller**: the controller's Cross-Style cluster, 8 cells (`ControllerRects`).

Both sit at fixed design offsets from the middle of the frame's bottom edge (`Rules.Potion.KeyboardX0`, `KeyboardY0`, `ControllerX0`, `ControllerY0` and their neighbours).
So finding the bar is a matter of scale and a few pixels of shift, not a search of the frame.

- `GrabBox(width, height, last)` is the part of the window the bar can be in.
  It's round the last good bar's scale in either layout (the interface can flip), else round every place a candidate scale could put it.
  `Screen` hands only that part to `Read`, as a `valobj.PotionPicture`.
- `Read(pic, hint, filtered)` tries the last good spot first, shifted by at most `HintShift` (1) pixel, then every candidate scale in both layouts.
  A bar is there when the slots' edges stand out (`RowMin`, `BarMin`; for the controller `ControllerBarMin`, `CellMin` over its best `CellsMin` cells).
- `BarFromLook` turns a look into the next look's hint (`valobj.PotionHint`: the last bar, the runs read per slot, the UI mode).

### What a slot holds

Each slot is trimmed, shrunk and turned into a print (`potionicon.go`): colour by hue bin, the dark and grey shares, and the shape in cells.
The key label at the top and the count's corner are left out of the shape, so that neither a rebound key nor a changing count moves the print.

The print is compared with every item of `entity.PotionTable` (`assets/potion_table.json`: 97 items, of which 51 consumables, 43 skills and 3 others).

- An item is taken when its print is within `AcceptMax` (0.60) and the runner-up is `MinRatio` (1.5) times farther.
  An item whose print was never recorded on a real slot needs more: `UnseenMax` (0.30) and `UnseenRatio` (3.0).
- A slot is called a skill only within `SkillMax` (0.20).
- Anything else is something that can't be named.
  It gets no count and is left alone.

`TestPotionBarOnTheRecordedScenes` and `TestPotionIconsAreUnchanged` (against `testdata/golden/potion_icons.json`) hold the prints and the matches.

### Which items are counted

`entity.PotionItem.Counted()` is the rule: every consumable; every other item except a throwing star (told by its category or by an item ID 207xxxx); never a skill.
In the shipped table the other items that are counted are Pet Food and the Return Scroll.
Throwing stars are left out because the Use tab counts them, as [Throwing stars](#throwing-stars) describes: counting them on the bar too would count them twice.
`PotionTable.Counted()` is the same items in the table's order, the ones whose price may be set (`ports.API.PotionItems`, `TestPotionItemCountedCountsEveryItemButStarsAndSkills`).

For a counted item the count under the icon is read with `GlyphRun`.
It reads within `Spread` (3.0) design pixels of where the font's style puts it (`keyboard` or `controller`), `MaxDigits` (4) at most, with the slot's last run as the hint.
A count is refused when:

- The run isn't `RunOK`.
- It has several digits and starts with 0.
- The slot's right edge doesn't stand out by `RimMin` (40) grey levels (`rimVisible`).
- It's under 1,000 and the icon is farther than `CountIconMax` (0.40) from its item (`SlotRead.Dropped`): a count is believed only from an icon that's clearly the item's.

A star slot has no count read at all.

### `PotionTracker`: a drop is use

`Session.observePotions` hands every look at the bar to `PotionTracker.Observe(look, counting, now, window)`, with `counting` true while the EXP's clock runs.
The tracker keeps a stack per item and slot.

| What happens to a stack's count | What it means |
| --- | --- |
| it drops while counting | use, when drinking could explain it |
| it rises | buying or looting: the new count, no use |
| it drops by more than drinking could explain | a move, a trade or a misread: starts over |
| it drops by more than `MaxStep` (10) | believed only when a second look shows the same count |
| it becomes a prefix of itself ("224" to "22") | a hidden last digit: never use |
| the next look is back at the count before a use | the use was a misread and is taken back |

"What drinking could explain" is `DrinkRate` (4 a second) over the time since the stack was last counted, taken as at least `RateMinSeconds` (1) and at most `RateMaxSeconds` (60).

When nothing is counted:

- **The clock isn't running**: looks then only set the counts, and `Pause` forgets the stacks, so time in town never counts.
- **A money window is open**: counts move for other reasons there, so every stack starts over.
- **No look for `LookGapSeconds` (60)**: the stacks start over.
- **Potions is switched off** (`Session.SetPotions`): nothing used meanwhile counts when it's switched on again.

A stack is told by its item and its count history, not by its place alone.
When the bar flips to the other layout, or an item is moved, a stack is found again by item and count.
When that's ambiguous nothing is counted for the item and it starts over (`TestPotionTrackerStacks`, `TestPotionTrackerDrinkingSpeed`, `TestPotionTrackerMisreadDigits`, `TestPotionTrackerRefillsAndWindows`, `TestPotionTrackerCountsOtherItems`).
While counting, if the bar hasn't been seen for `Rules.Potions.UnseenSeconds` (60), the snapshot's `PotionNote` says "Potion bar not seen" (`TestSessionSaysThePotionBarIsNotSeen`).

### Prices

msct ships no prices: every `price` in `assets/potion_table.json` is 0, and `assets/NOTICE.md` says why.
The prices are the user's own, typed in Settings and stored as `entity.Settings.PotionPrices` (item name to mesos) beside the switch `PotionsOn`.
`Session.SetPotions(on, prices)` builds a `PotionPrices` from the table and those.

- `Get(name)` is the user's price, else the table's (0).
  A negative price is dropped.
- `Cost(used)` adds up count times price.
- `Unpriced(used)` is the used items without a price.
  The snapshot names up to two of them ("No price for: ...").

An item with no price costs nothing and never enters the net (`TestSessionLeavesUnpricedItemsOutOfTheNet`, `TestPotionPrices`).
How to add a setting like this one is in [Add a setting](../../develop/extend-msct/add-setting/index.md).

## Throwing stars

The game shows how many stars are left only in the inventory's Use tab, as a count on each stack.
So stars are read there, while the inventory is open, and a stack's count going down is stars thrown.

### `UseTab` behind `ports.StarReader`

`Screen` runs the stars part right after the mesos part.
It runs only when that part read the inventory's own mesos box at this look and no money window is open (`TestScreenReadsTheStarsBesideTheInventoryBox`, `TestScreenReadsNoStarsBesideTheShopBox`, `TestScreenReadsNoStarsWithAMoneyWindowOpen`).
It runs at most every `ScreenRules.StarsSeconds` (1).
The box is the anchor:

```go
Read(frame *valobj.Frame, box valobj.MesosSpot, filtered bool) valobj.StarLook
```

`UseTab` never guesses.
In order:

1. **Only the inventory's box.**
   A box whose `LineWidth` isn't 144 (a shop's is 92) anchors nothing: `LookNotFound` (`TestUseTabOnlyTheInventoryBox`).
2. **Place the grid.**
   The Use grid is 5 columns by 6 rows (`Rules.Stars.Columns`, `Rows`), its first plate at a fixed design offset from the box (`GridX`, `GridY`).
   The box is only good to about a design pixel, so the grid is snapped, up to `Snap` (2) design pixels either way, to where the white gutters between the plates are lightest.
   No gutters there: `LookNotFound` (`TestUseTabNoGridNoRead`).
3. **The Use tab must be the open one.**
   Its pink-red must fill `TabShare` of the tab's place.
   Another tab: `LookNotFound` (`TestUseTabAnotherTabIsNotFound`).
4. **The grid must be scrolled to the top.**
   The scroll thumb must be at the top (`ThumbShare`).
   Otherwise the 30 slots seen aren't the first 30: `LookNotFound` (`TestUseTabScrolledIsNotFound`).
5. **Colours are brought to the table's.**
   The gutters should be `GutterWhite`; what they measure gives a gain for the whole grid.
   `docs/plan.md` records one of the owner's captures as about 0.93 times darker all over.
6. **Each slot is told** by the same icon print as the quick slots, with the whole plate as the icon.
   The corner where the selection frame puts its marker is painted with the plate's colour first.
7. **Each star slot's count is read** with `GlyphRun` and the font's `inventory` style.
   The reader's `Agree` is lowered to `CountAgree` (0.94) here, because the selection frame covers the first digit's left edge.
   A single "0" is a count (an emptied stack stays in its slot); several digits must not start with 0.
   The plate must stand out from the gutter right of it by `RimMin`, or a window may be hiding a last digit.
8. **The total** is the sum of the counts (`StarLook.Total`).

`UseTab` reads the frame the look already thinned and doesn't thin again.
The game draws the counts on its own pixel grid, so they don't read on a repeated picture (`TestUseTabThinnedTellsAsTheRepeatedPicture`).

### The star table and its three bands

`entity.ParseStarTable` reads `assets/star_table.json`: 22 items, each a `StarItem` with a `Name`, an `ItemID`, a `Kind` (`StarThrowing` or `StarDecoy`) and prints.

- **Stars**: the 11 stars are every throwing star of the game, by item ID.
- **Decoys**: the 11 decoys are other Use items seen beside them.
  A star slot must be clearly closer to a star than to any decoy.
- **Seen and reference prints**: seen prints (`Seen`, `SeenFiltered`) were measured on real slots of the owner's frames.
  Reference prints (`Reference`), four per star, were made from the item's icon drawn on a synthetic slot at four sub-pixel places.
  A star known only by its icon may still read unclear at an odd placement or another UI scale.
  A harvested frame can turn it into a seen print, but the test that measures them reads its fixtures by name, so the test changes first.
  Refer to [Update the star table](../../develop/test-msct/update-star-table/index.md).

A slot's print is put in one of three bands:

| Band | Rule | Result |
| --- | --- | --- |
| a star | within `StarMax` (0.30) of a star, the nearest decoy `Lead` (0.30) farther | a star |
| no star | farther than `StarFar` (0.80) from every star, or a bare plate | skipped |
| in between | anything else | the whole look is `LookUnclear` |

The middle band is the point.
With only "star" and "not star", a star kind the table doesn't know would drop out of the total unnoticed.
Making the whole look unclear costs one look and counts nothing wrong (`TestUseTabUnknownIconNearAStarIsUnclear`, `TestUseTabCoveredStarIsUnclear`, `TestUseTabHiddenCountIsUnclear`, `TestUseTabRecolouredFoodIsStillNoStar`).

`TestUseTabReadsTheFixtures` reads the four fixtures `testdata/frames/usetab_gh1.png` to `usetab_gh4.png` against `testdata/frames/usetab.json`.
`TestStarReferencesStandApart` holds the distance between the bands on the shipped table.

### `StarTracker`: believed looks, drops per slot

`Session.observeStars` runs only while the switch is on (`entity.Settings.StarsOn`, `Session.SetStars`).
`Screen` always reads; the switch is honoured in the session, because a setting can't reach `Screen`.
The session tells the tracker the money window (`SetWindow`) and hands it the look (`Observe(look, now, running)`).

- **Believed looks**: a look is believed once the same slots, kinds and counts were seen `Rules.StarTrack.ConfirmLooks` (2) times in a row.
  An unclear or not-found look breaks the run; a look that didn't look changes nothing (`TestStarTrackerNeedsConfirmedLooks`, `TestStarTrackerUnsureLookBreaksTheRun`).
- **A base**: the first believed look is the base.
  Each later believed look adds what was thrown since the base and becomes the base.
- **Drops per slot**: what was thrown is the sum of the drops of the slots that hold the same kind in both looks (`TestStarTrackerSumsDropsPerSlot`).
  A total alone would count a moved stack or a misread as thrown.
- **Two caps**: the sum is at most what the total lost, and at most `MaxPerSecond` (6) times the seconds since the base plus `Slack` (20) (`TestStarTrackerCapsByTime`).

What isn't use: a rise (a recharge, a purchase, a pickup); a slot that appears, vanishes or changes kind (`TestStarTrackerRiseRebases`, `TestStarTrackerMovedOrVanishedStackIsNotUsage`).
And nothing is counted while the session isn't running, while a money window is open, or across a flip of the switch.
The first look believed afterwards is a new base (`TestStarTrackerPauseWindowAndSwitchCountNothing`).

`Reset` and `Switch` both move the tracker's epoch; `Switch` keeps what was used so far (`TestStarTrackerResetMovesTheEpoch`).
`Session.resetMoney` resets the stars together with the mesos and the items.

Stars stay out of the net mesos: they're counted, not priced.
A star on the quick slots is recognised and not counted, so nothing is counted twice.

## How a log line carries items and stars

`Session.Snapshot` puts both into the log's feed:

- `LogFeed.Potions` (`valobj.LogPotions`: `Counted`, `Used`, `Cost`) while Potions is on.
- `LogFeed.Stars` (`valobj.LogStars`: `Counted`, `Known`, `Used`, `SeenAt`, `Epoch`) from `StarTracker.ForLog`, with `Counted` set while the switch is on.

The journal takes the difference over a stretch.
How, and why items and stars are timed differently, is in [Farming log](../farming-log/index.md).
What ends up on the line (`entity.Entry`):

| Field | Meaning |
| --- | --- |
| `Potions` | the items used, by name |
| `PotionCost` | what the priced ones cost |
| `PotionSeconds` | the time they were counted over; more than 0 means "counted" |
| `Stars` | the stars thrown |
| `StarSeconds` | the time between the two believed looks; more than 0 means "counted" |

Three functions turn a line into text, and they're kept in step on purpose:

- `Entry.PotionsUsed()` lists the counts over 0 in name order.
  It lives on the entity so that the overlay and the domain show the same list without the overlay importing the domain (`TestPotionsUsedIsInNameOrder`).
- `domain.EntryLine(e)` is the line as it's copied to the clipboard.
  After the mesos come the net, the items (`EntryPotions`, counts without commas) and "Stars xN" in plain digits, 0 included when stars were counted.
  The line `TestEntryLineCarriesTheStars` expects ends `3,209mesos/hr - 1,337net - Orange Potion x25 - Stars x1234 - 25 min`.
- `domain.EntryNetTotal(e)` is the line's net: the mesos less `PotionCost` scaled by `MesosSeconds / PotionSeconds`.
  The items run over the whole stretch while the mesos may cover only a few minutes of it, so the cost is scaled, not taken in full.
  With no cost the net is the mesos.
  With a cost but no mesos read it's "?"; with neither it's empty.
  The overlay's `netTotalText` keeps the same rule (`TestEntryLineCarriesTheNet`, `TestEntryLineCarriesPotionsWithoutAPrice`, `TestEntryLineWithoutPotions`).

In the log panel the selected row shows its item counts and, when stars were counted, "Throwing stars used: N".
A party row adds up its sizes (`merged` and `starsUsedText` in `internal/overlay/logmodel.go`).
Refer to [Overlay](../overlay/index.md).
The headless line (`internal/headless/printer.go`) prints `potion_cost=`, `potions=` and `net=`, and no star count.

## Related documentation

- [Mesos](../mesos/index.md): the run reader, money windows and the net mesos.
- [Reader part pacing](../../reference/reader-part-pacing/index.md): the pace of the party, potion and stars parts.
- [Session](../session/index.md): the clock that decides whether a drop counts.
- [Farming log](../farming-log/index.md): the stretch, the line's key and how the counts are added up.
- [Update the star table](../../develop/test-msct/update-star-table/index.md): adding prints for a star.
- [Counting rules](../../use/counting-rules/index.md): party, potions and throwing stars in a user's words.
- [Tunables](../../reference/tunables/index.md): `PartyRules`, `PotionRules`, `PotionTrackerRules`, `StarRules`, `StarTrackerRules`.
- [Data model](../../reference/data-model/index.md): every field of `Entry` and of the looks.

## Source files

- `internal/core/domain/partybars.go`
- `internal/core/domain/partyshape.go`
- `internal/core/domain/rules_party.go`
- `internal/core/domain/potionbar.go`
- `internal/core/domain/potionicon.go`
- `internal/core/domain/potiontracker.go`
- `internal/core/domain/usetab.go`
- `internal/core/domain/startracker.go`
- `internal/core/domain/rules_stars.go`
- `internal/core/domain/session.go`: `observeParty`, `observePotions`, `observeStars`
- `internal/core/domain/screen.go`: `readParty`, `readPotions`, `lookAtStars`
- `internal/core/domain/logbook.go`
- `internal/core/entity/partyshape.go`
- `internal/core/entity/potion.go`
- `internal/core/entity/startable.go`
- `internal/core/entity/entry.go`
- `assets/party_shapes.json`
- `assets/potion_table.json`
- `assets/star_table.json`
