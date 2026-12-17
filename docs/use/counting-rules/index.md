---
title: "Counting rules"
linkTitle: "Counting rules"
description: "How msct counts, in plain words: when EXP, mesos, items, and throwing stars count, when they don't, when the session stands still, and how lines reach the farming log."
keywords:
  - msct
  - session
  - exp
  - mesos
  - log
weight: 200
---

# Counting rules

This page says what msct does with what it reads, in plain words.
It covers when a number counts, when it doesn't, and when the session stands still.
It describes the program as built.
The code that does it is in `internal/core/domain`, and the numbers named here are in `domain.DefaultRules()`.

msct looks at the game window every 1.5 seconds, set by `MSCT_TICK` in [Configuration](../../reference/configuration/index.md).
Each look is a picture of the game's window alone, taken by macOS.
Nothing is read from the game's memory or its network traffic, and nothing is sent anywhere.

## The session

- **Start** begins counting, **Pause** stops it, and **Reset** throws the numbers away.
  msct doesn't start by itself when it opens.
- **Pause after no EXP**: The session pauses by itself when no EXP comes in for the "Pause after no EXP for" seconds of Settings (15 by default).
  It takes that time back.
  The clock goes back to the last gain, so standing in town or at a shop doesn't thin your rate.
  The next EXP gain starts it again.
  That first gain only restarts the clock, and isn't counted as earned during the pause.
- Time spent paused never counts.
  EXP per hour is the EXP gained over the time counted.
- **Last 5 min** is the rate over the last five minutes of counted time, so you can see a change of spot or a buff at once.
- A new launch starts from zero.
  What's kept is the log, as [The log](#the-log) describes, and your settings.

## EXP

The status bar shows `EXP. 38,849 [61.02%]`.
msct finds that line, and reads it by drawing the game's own font over it and keeping the best fit.
It checks the result before it counts:

- Every level takes a fixed amount of EXP.
  The EXP and the percentage on the bar must agree with that amount (38,849 is 61.02% of 63,665).
  A reading where they don't agree is a misread digit, and it's ignored instead of being counted as a gain or a loss.
- The amount comes from the game's EXP table once two clean readings point at the same level.
  Without the table, it's learned from several readings that agree.
- A change counts when the next reading confirms it.
- A level-up is recognised when the EXP falls back and the percentage starts over at the next level.
- A drop of 1% to 15% of the level's EXP (or to zero), seen on two readings in a row, is a death.
  It's counted, and the EXP lost isn't taken off your gains, so a death doesn't drag the rate down.
  If the EXP comes back soon after, the drop was a misread, and the death is taken back.
- **A different character**: The picture of the name row under your class is compared from one look to the next.
  It's compared only as pixels: the name is never read, stored, or logged.
  When it differs on two looks in a row, the session starts over for the new character.

### When the bar shows only a percentage

Some interface settings show `EXP. [58.47%]` without the number.
msct then needs your level, so it reads the "LV." badge on the status bar, and two looks in a row must agree.
If the badge can't be read three times in a row, the card shows a Level field to type it in.

The EXP is then the level's amount times the percentage.
That's an estimate, and the card marks every number worked out this way with `≈`.
A level the EXP table doesn't have can't be estimated, and the card says so.

## Mesos

The mesos count is read from the box at the bottom of the inventory, so it's known only while the inventory is open.
Until msct has seen it, the card says "Open your inventory".
Once it has, closing the inventory doesn't stop the rate.
The rate runs on the EXP's clock, from the first count to the last look that read the box.

- The first count is only a starting point.
- A change counts at the second look that shows it, and a big change at the third.
- A jump, or a change in the number of digits, counts only when the very same number is read three times in a row.
  A tenfold change needs eight.
- One look that misreads counts for nothing.
- A count is given only when every digit is sure.
  A covered or unclear box reads nothing, which is better than a wrong number.

### Shops, storage, and trades

What moves while a shop, storage, or trade window is open isn't earned or lost by hunting, so it's left out.
msct tells those windows apart by their buttons.
A jump in the count that no such window explains is left out too.

A Pause, or a wait because you left the map, is taken as a possible trip to town.
What the count does meanwhile, such as a sale, a purchase, or a trade, can't be told from earnings, so it isn't counted.
An idle pause on the map, with no EXP for a while, isn't a trip, and nothing is left out.

## Maps

msct reads the map's name from the minimap's box, and your class from the status bar, with Apple Vision on your Mac.
Text recognition is slow, so they're read only when the picture of that box changes (the map name) or once a minute (the class).

- **A map change**: Leave a map and the session waits.
  The next EXP gain carries on.
  On the same map, it carries on with the same numbers.
  On another map, it starts from zero, with fresh numbers for it.
  **No Reset** keeps one set of numbers across maps instead.
- **Minimap out of sight**: If the map's name can't be seen for 45 seconds, msct can't tell whether you changed maps.
  So the session pauses until the name is back.
  With No Reset on, it carries on.
- **Names are used as they're read**: A name is taken when every version of its picture that msct hands to Vision gives the same text.
  With the game's list of maps, a misread name could be corrected and the towns known.
  msct doesn't ship that list (refer to [`assets/NOTICE.md`](../../../assets/NOTICE.md)).
  So a name it reads wrong stays wrong until you rename the line in the log, and no map is known to be a town.

## The log

The log is a list of lines, one per day, map, level, class, and party size.
It's kept in `overlay.db` on your Mac, as [Database](../../reference/database/index.md) describes.

- A line grows in *stretches* of five minutes.
  A stretch is five minutes of EXP without a break, on one map, at one level, as one class, with one party size.
  Each finished stretch is added to the line it belongs to: its time, its EXP, its mesos, and its potions.
- Mesos earned and stars thrown while the inventory is closed join the stretch where it's next read, within one unbroken run.
  Those between the last look and a break (a map change, a party change, or an EXP gap) aren't logged.
  Nor are those after the last look when msct stops.
- A line's net with priced potions counts their cost over the time its mesos cover.
- A stretch that's broken starts over, and what it had isn't written, so a line holds only steady farming.
  A stretch breaks when the map changes, the party size changes, or no EXP comes in for the "Pause after" seconds.
  With No Reset on, a map change doesn't break it, and the line then names every map it covered ("Map A/Map B").
- When msct closes, the open stretch is written if it's at least a minute long.
- **Log this run** switched off keeps the current run out of the log, and the numbers on the card aren't affected.
  It switches itself back on when the session pauses by itself, and at a Reset, so the next run is logged.
- Lines of one day, map, level, and class that differ only in party size are shown folded into one row.
  Open it to see each size.
- You can write a note on a line, copy it as text, rename its map, or delete it.
  Renaming renames every line of that map, and the name is remembered when it's read again.
- Before the first line of a day, msct copies the database to `backups/`, and keeps the last seven copies.

## Party

msct counts the members in the party list by the shape of their HP bars.
It never reads a name.

- No party list means solo.
- A list it can't count clearly is "unclear".
  The count of a moment ago is kept for four looks, and the card shows it with a "?".
  Then it's given up.
- A new size is believed when two looks in a row agree.
- A change of party size starts a new line in the log, as a map change does.
- With the game's "Default Ratio (Filter Applied)" interface filter, a single bar is checked again as if filtered.
  So a filtered list isn't taken for "solo".

## Potions

msct reads the items and their counts in your quick slots.

- Every item msct knows is counted: potions, foods, Pet Food, and Return Scroll - Nearest Town.
- Throwing stars on the bar are told apart and not counted there.
  The Use tab counts them, as [Throwing stars](#throwing-stars) describes, so they're never counted twice.
- Skills, and icons msct doesn't know, are never counted.
- An item is *used* when its count drops while the session's clock runs.
  A count that rises, because you bought or picked up more, isn't use.
  A drop while a shop, storage, or trade window is open isn't use either.
- A Return Scroll is counted on a best-effort basis.
  Using one takes you to town, and the map change pauses the session.
  Its use is counted only if a look at the bar sees the lower count before the pause.
  The card's net takes uses in only at the next inventory look, which may come too late.
  A priced scroll shows reliably on the log line (Items used and Net), not always on the card.
- A slot whose icon isn't clearly an item msct knows gives no count, rather than a wrong one.
- **Prices are yours**: msct ships no prices, and every item costs 0 until you type a price under **Settings** > **Prices**.
  An item without a price, or priced 0, never enters the net.
  It has no cost, and with nothing priced the net is the mesos earned.
  It's still counted and listed, and the card's note "No price for: …" names it.
- **Net mesos**: The mesos earned between the first look at the inventory after Start and the latest one.
  What the priced items used over the same stretch cost comes off them.
  Items used before the first look are left out.
  Those drunk while the inventory is closed join at the next look, with the mesos earned meanwhile.
  So the net holds still while the inventory is closed.
  The net shows once the mesos count has started, with Potions on or off.
  With no potion priced, or Potions off, it's the mesos earned.
  Switching Potions off drops the cost counted so far from the net, and switching it back on brings it back.
- Each log line keeps the potions of its stretches and their cost.
  Its Net is its mesos less the potion cost over the time its mesos were counted.
  It's its mesos alone when its potions cost nothing or weren't counted.
  A line whose mesos weren't read shows "?" when its potions cost something, and nothing when they didn't.
- Click a log line to see how many of each item it used ("Items used: …"), under its buttons, by name.
  A party row shows every party size together, and an opened party size shows its own.
  A line whose items were counted with none seen used says "No items counted".
  A line whose items weren't counted says nothing about them.
- **Copy line** carries the net ("27,913net") after the mesos per hour, whenever the log's Net column shows one.
  It carries the counts ("Red Potion x300") after the net and before the time.
  Its fields are split by " - ", and "Return Scroll - Nearest Town x1" holds one too.
  So the line is for people to read, not for parsing.
  On a party row it copies one size, the smallest unless one is picked, as it always has.
- **Quick slot items** in Settings switches the counting off.
  What's used meanwhile isn't counted when it's switched back on.

## Throwing stars

msct reads the throwing stars in your inventory's **Use** tab, while the inventory is open on that tab and scrolled to the top.

- The grid is found from the inventory's mesos box, never a shop's, and placed on the white lines between the slots.
  With another tab open, the grid scrolled, or no grid where the box puts it, nothing is read.
- Each slot's icon is held against all 11 throwing stars of the game: Subi, Wolbi, Mokbi, Kumbi, Tobi, Ilbi and Hwabi Throwing Stars, Steely Throwing Knives, Snowball, Wooden Top, and Icicle.
  - A slot that's clearly a star is counted.
  - One that's clearly something else is left alone.
  - One msct can't tell makes that whole look count for nothing, rather than a wrong total.
    That's the cursor over it, a window over it, or an icon it doesn't know that looks like a star.
    So does a count it can't read for sure.
- Kumbi, Tobi, Mokbi, and Wolbi are known from the owner's own screen.
  The other seven are known only from their item icons, drawn the way the inventory shows them, which is less certain.
  In odd cases, such as another interface size, the game's filter, or a stack of 1,000 or more, a slot of those can still make the look unclear.
  Then nothing is counted for it.
- The inventory is read about once a second.
  A reading is believed when two looks in a row show the same stacks with the same counts.
- Stars are *used* when a stack's count drops in its slot, between two believed readings, while the session's clock runs.
  The count used is the sum of those drops, but never more than the whole count dropped.
  It's never more than 6 a second since the last reading plus 20 either, because a misread of a hundred isn't a hundred stars.
- A stack that moves to another slot, disappears (dropped or sold), or changes kind isn't use.
  Nor is a count that rises (a recharge, a purchase, or a pickup).
  An empty stack stays in its slot as 0.
- Nothing is counted while the clock is paused, while a shop, storage, or trade window is open, and across a flip of the switch.
  The next believed reading is a new start.
  Reset and a new map start the stars over, as they do the mesos.
- Stars thrown while the inventory is closed are counted at the next reading, in the stretch where the inventory is next read, as mesos are.
- Each log line keeps the stars of its stretches.
  Click it to see "Throwing stars used: 1,234" under its potions.
  That's 0 when it counted and none were thrown, and nothing when they weren't counted.
  A party row shows every party size together.
- **Copy line** carries them as "Stars x1234", after the potions.
  The headless line doesn't.
- **Throwing stars** in Settings switches the counting off, and it's on by default.

## Related documentation

- [Card and panels](../card-and-panels/index.md)
- [Overlay settings](../settings/index.md)
- [Troubleshoot common problems](../../troubleshoot/troubleshoot-common-problems/index.md), for what the card says when msct declines to read
- [Reader accuracy](../../reference/reader-accuracy/index.md)
