---
title: "Card and panels"
menuTitle: "Card and panels"
description: "What msct's card shows as it docks on the game's window, the pill, the map log drawer, the EXP log, View capture, Pick window, and how click-through lets clicks pass to the game."
keywords:
  - msct
  - card
  - overlay
  - log
  - click-through
weight: 100
---

# Card and panels

The *card* is msct's window over the game.
This page explains what the card shows, the panels it opens, and when a line reaches the log.

## The card

The card is dark, and it docks on the game's window, in the free strip right of the status bar and the quick slots.
It moves with the game's window.
It shows the following:

- The map.
- EXP per hour.
- The time to the next level.
- The level bar.
- A line with your level, the mesos per hour, and the net mesos.

The play button starts and pauses, the round arrow resets, and the sliders open [Settings](../settings/index.md).

While you move or resize the game's window, the card hides, and comes back once the window keeps still.
While the game is minimised, it stays hidden.

The card fills the strip.
In a narrow strip it keeps to the numbers, and its "⋯" button opens Settings.
In a wide one the drawer shows more.
When the game's window is too narrow for a strip, the card stands on top of the status bar instead.
Settings and the other panels open above the status bar, at the right.

## The pill

With no game window, msct shows a small pill instead, with **Pick window** and a button to quit.
Drag the pill where you like, and its place is stored.

## Mesos per hour and net mesos

Mesos per hour stand on the bottom line once msct has seen the mesos count, so keep the inventory open.
Until then the card says "open inventory".
It says so again once the session's clock is running, until it has seen the count while it runs.

The net mesos ("net +1.23M") stand beside them from then on.
They're the mesos earned between the first and the latest look at the inventory, less what the priced items used over the same stretch cost.
They're red when it's a loss.
With no item priced, or items not counted, the net is the mesos earned.

## Quick-slot items

Keep the quick slots in view.
msct counts an item when its count drops while the session runs, not when you buy more.

- It counts every item it knows: potions, foods, Pet Food, and Return Scrolls.
  It counts a scroll on a best-effort basis, as the scroll takes you to town.
- Throwing stars on the bar are left to the Use tab, as [Throwing stars](#throwing-stars) describes.
- Once an item is priced, its cost comes off the net mesos.
  An item with no price never does.
- Items used while the inventory is closed join the net at the next look, with the mesos earned meanwhile.

The log has a Net column.
Click a log line to see how many of each item it used.
**Copy line** carries the counts too.

## Throwing stars

Open the inventory on the Use tab now and then.
msct reads each star stack's count there, and a line of the log says how many stars it used.

## The map and the log

The card shows the map on its top line.

- Leave the map and the session waits.
  Your first EXP on another map starts fresh numbers for it.
- **No Reset**, in Settings, keeps one set of numbers across maps instead.
  The log line then names them all, "A/B".
- **Log this run**, in Settings, switched off counts as before and writes nothing.
- Keep the minimap's name box in view.
  After 45 seconds without it, the session pauses, because msct can't tell whether you're still on the map.

## Map log

The tab over the card ("Log · 3 maps") opens a drawer of today's maps.
The newest is first, and the one you're on is lit, with the time and EXP per hour of each.
**Open full log** opens the EXP log.

## EXP log

The EXP log opens from the drawer, and from Settings.
It lists the lines, the newest first.
There's one line per day, map, level, class, and party size, and each grows five minutes of steady farming at a time.
Lines that differ only in party size fold into one row.

Click a line to do the following with it:

- Write a note about it.
- Copy it as text.
- Rename its map.
  Every line of that map is renamed, and the name is remembered when it's read again.
- Delete it.

## When a line is written

The log times a stretch from your first EXP gain.
It adds the stretch to the day's line after five minutes of steady farming, then starts the next five.
What's still open when you quit is written if it's at least a minute long.

- **Save to log** writes what's open now, however short, once the run has a minute of EXP gain in it.
  It then stops the session as Reset does, and the card says what happened.
  It's the button in the drawer and in the EXP log, or Shift+2.
- **Reset** doesn't save.
- **Pause** keeps the open stretch.
  Save to log still writes it.
  Start writes it, if it's a minute long, before it starts again, so paused time is never counted.

Nothing is logged in a town, while "Log this run" is off, or while the minimap's name is out of sight.

## View capture

**View capture** shows the last picture msct read, with a box around each digit it found.
Under it is the mesos box as it was read.
If msct can't find the EXP numbers, the picture is the whole game window.
**Select area** then lets you drag a box around them, and **Follow game** goes back to finding them.

## Pick window

**Pick window** lists the open windows, so you can choose the game's when msct doesn't find it by its name.
msct remembers the application.
**Find automatically** goes back.

## Click-through

With *click-through* on, clicks pass through the card to the game, so you can leave the card over the playing field.
The card shows a mark at its bottom with the key that switches it off ("Clicks pass through · Shift+6 stops it").
That hotkey is the only way back.

So click-through can be switched on only while hotkeys are on and the click-through key is set and free.
Switching hotkeys off, or taking the key away, switches click-through off too.
At the next launch it stays off unless its hotkey is there.
The Dock icon's Quit also always works, unless msct was started with `-accessory`, which has no Dock icon.

## Related documentation

- [Overlay settings](../settings/index.md)
- [Hotkeys and click-through](../hotkeys-and-click-through/index.md)
- [Counting rules](../counting-rules/index.md)
- [Troubleshoot common problems](../../troubleshoot/troubleshoot-common-problems/index.md)
