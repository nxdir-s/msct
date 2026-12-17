---
title: "Hotkeys and click-through"
menuTitle: "Hotkeys"
description: "The default msct hotkeys and what each does, when the hotkeys are registered and held off, how keys from an earlier msct move, and the rules that keep click-through safe."
keywords:
  - msct
  - hotkeys
  - keys
  - click-through
weight: 400
---

# Hotkeys and click-through

This page lists msct's default hotkeys, when they work, and the rules for click-through.
To choose other keys, refer to [Change a hotkey](../change-hotkey/index.md).

## Default hotkeys

| Default | Does |
|---|---|
| Shift+1 | Start / Pause |
| Shift+2 | Save to log (writes what is not in the log yet, then stops the session) |
| Shift+3 | Reset |
| Shift+4 | Don't log this run (switches "Log this run") |
| Shift+5 | The map log's drawer open or shut (on a narrow card, the EXP log) |
| (off) | No Reset on or off |
| Shift+6 | Click-through on or off |

## Keys from an earlier msct

An earlier msct had other defaults: Shift+1 to 5 for Start, Reset, Don't log, Map log, and Click-through.
Keys stored by an earlier msct that are still those old defaults move to the current ones.
If you changed any key, every key you had is kept, and Save to log gets Shift+2 only when no other action has it.

## When hotkeys work

- Hotkeys work only while MapleStory or msct is the app in front.
  macOS hotkeys are system-wide, so msct registers them when the game or msct comes to the front.
  It lets them go as soon as another app does, and it checks four times a second.
  `!@#$%` then type normally everywhere else, and the same keys type as usual in every other app.
- While you type in one of msct's fields, or choose a new key, the hotkeys are held off.
- A key that another app has already taken is marked "taken", so choose another.

## Click-through

*Click-through* lets clicks pass through the card to the game.

- It can be switched on only while its hotkey is set and on, because that hotkey is then the only way to switch it off.
  The card shows the key.
- If hotkeys are switched off or its key is taken away, click-through is switched off too.
- At the next launch it's off unless its hotkey is there.

[Click-through](../card-and-panels/index.md#click-through) on the card page says what the card shows while it's on.

## Related documentation

- [Change a hotkey](../change-hotkey/index.md)
- [Overlay settings](../settings/index.md)
- [Troubleshoot hotkeys and docking](../../troubleshoot/troubleshoot-hotkeys-and-docking/index.md)
