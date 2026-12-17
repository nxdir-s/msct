---
title: "Overlay settings"
menuTitle: "Settings"
description: "Every setting in msct's Settings panel and what it does, how the game's window is found, and the few things msct deliberately keeps out of Settings, such as the tick."
keywords:
  - msct
  - settings
  - overlay
  - configuration
weight: 300
---

# Overlay settings

The sliders icon on the card opens Settings.
This page lists every setting and what it does.
Every setting is stored at once, and is back at the next launch.

## Settings

| Setting | What it does |
|---|---|
| Transparency | 0 to 40% |
| Size | 60 to 200% |
| Pause after no EXP for | Seconds without EXP after which the session pauses by itself (default 15) |
| No Reset | Keep one set of numbers across maps |
| Log this run | Write this session's lines to the log |
| Clicks pass through | Click-through, which [Hotkeys and click-through](../hotkeys-and-click-through/index.md) describes; only with its hotkey on |
| Quick slot items | Count the items used from the quick slots and what they cost; **Prices** sets what each item costs you |
| Throwing stars | Count the throwing stars used, from the inventory's Use tab (on by default) |
| Hotkeys | Switch them off or on; **Keys** chooses the key of each, as [Change a hotkey](../change-hotkey/index.md) describes |
| EXP log, View capture, Pick window | The panels that [Card and panels](../card-and-panels/index.md) describes |
| Data folder | Opens msct's data folder in the Finder |
| Quit msct | Stores what is left and closes |

The last line of Settings says how the game's window is found: by its name, or as the application you picked.

## What isn't in Settings

- **The time between two looks at the game**: It's 1.5 s, and you set it with `MSCT_TICK`, as [Configuration](../../reference/configuration/index.md) describes.
- **The level field**: For a bar that shows only its percentage, the level field is on the card, where it appears when it's needed.
- **Update check, sharing, and bug report**: There are none, because msct makes no network calls.

## Related documentation

- [Card and panels](../card-and-panels/index.md)
- [Counting rules](../counting-rules/index.md)
- [Database](../../reference/database/index.md), for what's in the data folder
