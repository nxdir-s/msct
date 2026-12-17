---
title: "Session replay tool"
menuTitle: "replay"
description: "The flags, output, and behaviour of tools/replay, the msct tool that runs a folder of captured or drawn frames through the whole program, deterministically, without the game or a permission."
keywords:
  - msct
  - replay
  - frames
  - deterministic
weight: 500
---

# Session replay tool

This page lists the flags of `tools/replay`, what it prints, and how a replay differs from the program.
A replay does what `msct -headless` does, over a folder of whole-window captures (the ones `tools/capture` writes), as fast as the machine goes.

## Synopsis

```sh
GOOS=darwin go run ./tools/replay [flags] DIR
```

It takes exactly one folder of frames.
Flags may stand before or after the folder.

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-inset-top` | int | `-1` | Pixel rows of title bar to cut off each picture. `-1`: measured. `0`: the pictures are the client area already |
| `-scale` | float | `0` | Pixels per point of the captured window. Zero: found by trying 1, 2 and 3 |
| `-limit` | int | `0` | Replay only the first N pictures. Zero: all |
| `-text` | string | empty | The recorded answers of the text recognizer. Empty: `text.json` in DIR, when it's there |
| `-record-text` | bool | false | Ask Vision about the pictures the answers file doesn't know, and write the file. macOS only |
| `-potion-table` | string | empty | The quick slots' items. Empty: the shipped `assets/potion_table.json` |
| `-save-at` | seconds | not set | Press "Save to log", then Start, at the first look this many seconds into the frames. Zero or more |
| `-price` | `ITEM=MESOS` | none | An item's price. Repeat it for more items. A whole number, zero or more |

What two of the flags do in more detail:

- `-limit N` replays only the first `N` pictures.
- `-save-at SECONDS` presses **Save to log** at the first look that many seconds into the frames, and **Start** right after it when the save stopped the session.
  A `save:` line says what came of it.
  On `maps-1x`, `-save-at 200` prints `save: at=200.0s note="Saved to the log. Press Start to track again."` and the first entry becomes `exp=1600 seconds=160.0`.

## Examples

```sh
GOOS=darwin go run ./tools/replay testdata/replay/session-1x   # a drawn session: 3,470 EXP in 39 s, one level-up
GOOS=darwin go run ./tools/replay frames                       # your own captures
GOOS=darwin go run ./tools/replay frames -scale 2              # say the pixels per point instead of having it found
GOOS=darwin go run ./tools/replay frames -inset-top 56         # cut exactly 56 rows of title bar off
```

## How it runs

The tool wires what `cmd/msct -headless` wires, with `adapters/replay` in the place of the window list, the capture, and the clock.
Each look is stamped with the time in its picture's name, so a session comes out the same every time.
It needs no game and no permission.
The session starts before the first picture.

## Output

After the lines of the looks, the tool prints a summary.
Then come the lines the log ended with, the oldest first, and then how the recorded text answers were used.
The end of `testdata/replay/maps-1x`:

```text
summary: frames=77 scale=1 inset_top=28 looks=77 read=77 failed=0 gained=3900 levels=0 deaths=0 elapsed=6m30s exp_hr=36000 exp=67200 pct=70.21 level=30 status="Tracking · Lv 30" mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0 map="Old Stone Bridge" job="Bandit"
entry: date=2026-01-01 map="Quiet Glade" level=30 job="Bandit" party=1 exp=3000 seconds=300.0 mesos=0
entry: date=2026-01-01 map="Old Stone Bridge" level=30 job="Bandit" party=1 exp=3800 seconds=380.0 mesos=0
text: asked=90 missed=0 added=0
```

The summary's `scale` and `inset_top` say how the pictures were cropped.
Check them first when a replay of your own captures reads nothing.
The fields of each line are in [Headless output](../../headless-output/index.md).

## Differences from the program

- **The log**: it's kept in a database in a temporary folder, which is deleted when the replay ends.
  Your own log is never touched.
- **Text**: a replay doesn't ask Vision.
  The map name and the class come from `text.json` beside the frames (or `-text FILE`), which holds what Vision answered on each picture when the answers were recorded.
  A folder without the file replays without map and class.
  `-record-text` asks Vision about every picture the file doesn't know yet and writes the file.
  It needs macOS, and it's how the file of a new folder is made.
- **The crop**: a PNG doesn't say how many pixels a point of its window was, which the title bar is measured from.
  `-scale` says it (2 for a Retina display).
  Left out, 1, 2 and 3 are tried, and the first at which the picture is a game resolution under a title bar is taken.
  `-inset-top N` skips the measuring and cuts exactly `N` rows (0: the pictures are the client area already).
- **Settings**: a replay has no stored settings, so quick-slot items and throwing stars are counted, with no prices but those of `-price`.
  `-price ITEM=MESOS` gives an item a price for the replay, once per item (the shipped table has none).
  `-potion-table FILE` reads the items from another table than the shipped one; the drawn sessions use made-up icons.
- **Its own log**: the program's messages are at `warn` on standard error, whatever `MSCT_LOG_LEVEL` says.

## Drawn sessions

The six drawn sessions under `testdata/replay/`, what each holds, and what its replay ends with are in [Test data](../../test-data/index.md).

## Related documentation

- [msct command-line options](../msct-command/index.md): the live run that a replay copies.
- [Frame capture tool](../capture-tool/index.md): harvest a folder to replay.
- [Test data](../../test-data/index.md): the drawn sessions and their expected results.

## Source files

- `tools/replay/main.go`
- `internal/adapters/replay/adapter.go`
- `testdata/replay/`
