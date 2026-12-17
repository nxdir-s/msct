---
title: "Troubleshoot common problems"
linkTitle: "Common problems"
description: "What each message on msct's card means, why msct declines to read, and how to fix common problems with the game window, permission, EXP, mesos, maps, party, and hotkeys."
keywords:
  - msct
  - troubleshooting
  - card
  - messages
weight: 100
---

# Troubleshoot common problems

msct would rather show nothing than a wrong number, and it says so on the card.
What you see is the heading of each section, often a message on the card.
Under it are the cause and the fix.

## "Looking for the game"

No window of an application named like MapleStory is open.
msct takes a window for the game only when its application is named like it ("MapleStory Classic World" for Nexon's client).
A window that only has "MapleStory" in its title, such as a note, a browser tab, or an editor, is never taken by itself.
So msct doesn't picture it.

To fix it, open the game.
Your game may run under an application with another name, such as a Windows layer like CrossOver or wine.
If it does, use **Settings** > **Pick window** and choose it.
msct remembers the application.

## "Game minimized"

The game's window is minimised, which is what the message says.
Bring it back up.

## "No permission"

macOS hasn't allowed msct to see other windows (Screen Recording).

Allow msct under Screen Recording and reopen it, as [Grant the Screen Recording permission](../../get-started/grant-screen-recording/index.md) describes.
For `task run`, allow the terminal.

## Windowed or full screen

Both work.
In full screen on a display with a different shape than the game, the black bands above and below are cut off.
The card stays above the game, full screen too.
It joins every Space.

## "Can't find the EXP bar at the bottom of the game. Is something covering it?"

The status bar is hidden, covered, or not where msct looks.
Something may cover it, or the game's interface may be scaled in a way msct doesn't find.

To fix it, uncover the bar.
Open View capture to see what msct sees, and use Select area to drag a box around the EXP numbers.

## "Can't see the map name. Is the minimap open?"

The minimap or its name box is closed or covered.

Open the minimap.
After 45 seconds without it, the session pauses.

## Numbers marked ≈

The bar shows only a percentage, so the EXP is worked out from your level.
If the level badge can't be read, the card asks for your level.
A level the EXP table doesn't have can't be estimated.

## The EXP stays the same while you hunt

The EXP stops moving for a moment.
msct ignores a reading whose EXP and percentage don't agree with the level, a misread digit, instead of counting it.

There's nothing to do.
It's usually a moment of a covered or animated bar, and it recovers by itself.

## "Open your inventory"

The card says "Open your inventory", or shows no mesos, because the mesos count hasn't been seen yet.

Open the inventory once.
The mesos box must be in view and not covered.

## No "Throwing stars used" on a log line

The stars weren't counted, for one of these reasons:

- The Use tab wasn't open, or wasn't scrolled to the top, at two looks of the stretch.
- A slot couldn't be told.
- The switch is off.

Open the inventory on Use now and then while you hunt.

## Mesos "left out"

The count changed at a shop, storage, or trade, or jumped without a reason.
What changes at a shop, storage, or a trade is left out on purpose.

There's nothing to fix: that's on purpose.

## Party size with "?"

The party list is covered or unclear, and the last size is kept for a moment.

Uncover the party list.

## A map name that is wrong

Vision misread it, and msct has no list of the game's maps to correct a misread name.
[What msct doesn't ship](../../get-started/install-msct/index.md#what-msct-doesnt-ship) says why.

Rename the line in the log, and the name is remembered.

## "msct is already running"

One copy of msct runs per data folder.

Quit the other one.
If it crashed, start msct again: a lock left by a copy that's gone is taken over by itself.

## A hotkey does nothing

Check the following:

- The game or msct is in front.
- Hotkeys are on.
- The key isn't marked "taken" under **Settings** > **Hotkeys** > **Keys**.

## Related documentation

- [Counting rules](../../use/counting-rules/index.md)
- [Card and panels](../../use/card-and-panels/index.md)
- [Troubleshoot hotkeys and docking](../troubleshoot-hotkeys-and-docking/index.md)
- [Debug a wrong or missing reading](../debug-wrong-reading/index.md)

## Source files

- `internal/core/domain/watch.go`
- `internal/core/domain/session.go`
