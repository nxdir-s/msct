---
title: "How msct works"
menuTitle: "How msct works"
description: "How each part of msct works and why: the hexagonal architecture, the threading model, one look at the game, every reader and tracker, the engine, the overlay, and the adapters."
keywords:
  - msct
  - architecture
  - concepts
  - subsystems
weight: 300
---

# How msct works

These pages explain how each part of the program works, and why.
Start with [Architecture](architecture/index.md) and [One look](one-look/index.md), then read the page of the part you're about to change.

| Page | What you get from it |
|---|---|
| [Architecture](architecture/index.md) | The hexagon, the composition root, a map of every subsystem, and how msct handles time and data |
| [Threading model](threading-model/index.md) | Which goroutine and which thread owns each part, and how start, shutdown, and containment work |
| [One look](one-look/index.md) | The pipeline of a look: which window is the game, the frame made fit to read, the reader parts, and what a broken part costs |
| [EXP line](exp-line/index.md) | Finding and reading the EXP line, the EXP table check, the filter watch, the level badge, and `ExpTracker` |
| [Session](session/index.md) | What `Session` does with a reading: states, the idle pause, the map rules, the character check, and the Snapshot |
| [Mesos](mesos/index.md) | The game's small fonts and the run reader, the mesos box, money windows, `MesoTracker`, and the net mesos |
| [Map name and class](map-name-and-class/index.md) | The two texts read by the text recognizer, the list of maps, aliases, and text in a replay |
| [Party and items](party-and-items/index.md) | The party size, the items used from the quick slots, the throwing stars, and how a log line carries them |
| [Farming log](farming-log/index.md) | Stretches and lines, what starts, parks, and breaks a stretch, Save to log, rename, note, delete, and `Logbook` |
| [Pixel image maths](pixel/index.md) | The pure image maths package, parity with OpenCV down to its rounding, goldens, and work buffers |
| [Engine and runtime](engine/index.md) | Start-up, the look loop, the mailbox and the clock, the API adapter, stored settings, headless runs, and shutdown |
| [Overlay](overlay/index.md) | From a Snapshot to the card, the kit, the panels, the pill, hotkeys and click-through, idling, and `Script` |
| [Overlay docking](overlay-docking/index.md) | How the card docks on the game's window: `valobj.Dock`, the poller, the docking machine, the corner, and hiding |
| [Adapters](adapters/_index.md) | Every package under `internal/adapters`, platform pairs and shims, the owner's Mac measurements, and msct on Windows |
