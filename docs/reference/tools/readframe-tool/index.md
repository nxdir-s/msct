---
title: "Single-frame reader tool"
menuTitle: "readframe"
description: "The flags and JSON output of tools/readframe, the msct tool that runs every reader on one picture or more, without the game or a permission, and can draw debug pictures of what it read."
keywords:
  - msct
  - readframe
  - readers
  - debug
weight: 400
---

# Single-frame reader tool

This page lists the flags of `tools/readframe` and the objects of the JSON it prints.
The tool runs the readers on pictures and prints one JSON object per file.
It wires only the domain, so it needs no game and no permission.

## Synopsis

```sh
GOOS=darwin go run ./tools/readframe [flags] FILE...
```

Flags may stand anywhere among the files.
At least one file is needed.
A bad command line is `*ErrUsage`, whose text ends with the usage line.

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-debug` | string | empty | Write the line with its boxes to this PNG |
| `-inset-top` | int | `0` | Rows of title bar to cut off the top of each picture. Not negative |
| `-bands` | bool | false | Cut off the black bands above and below a full-screen game's picture |
| `-no-thin` | bool | false | Read a picture whose pixels are repeated as it is, not thinned to the game's own pixels |
| `-runs` | int | `1` | Times to repeat the look for the timing. At least 1 |
| `-filtered` | bool | false | Take the game's filter for on, whatever the probe says |
| `-vision` | bool | false | Read the map name and the class with macOS's Vision |
| `-text-debug` | string | empty | Write the map's info box and the class word, as they're shown to Vision, into this folder |

What the flags do in more detail:

- `-inset-top N` cuts `N` rows of title bar off a capture of the whole window.
  Without it, the picture is taken for the client area as it is.
  The owner's game in a window has 56.
- `-bands` cuts the black bands off a capture of a game in full screen, as the program does.
  `bands` then says how many rows went, top and bottom.
  A full-screen capture needs it for the mesos box, and so the stars, to be found.
- A picture whose pixels are repeated (a capture from a Retina display) is thinned first, as the program does.
  `repeat` says how many times and from which pixel, and `width` and `height` are then the thinned picture's.
  `-no-thin` reads it as it is.
- `-debug OUT.png` writes the part round the line, enlarged, with what the reader worked from.
  It draws the layout's box in yellow, the cells of the number in cyan and of the percentage in magenta, and a white tick where the fit put the first cell.
  The quick slots alone go beside it as `NAME.potions.png`.
  With several files, the name of each is added to `OUT`.
  Keep it under `./frames/` for a capture of the game.
- `-runs N` repeats the colour look and reports the median time.
  The first look also draws the digits it compares with.
- `-filtered` takes the game's filter for on whatever the probe says, for a picture that's only a part of the window.

## Examples

```sh
GOOS=darwin go run ./tools/readframe testdata/frames/exp_win-1920x1080.png
GOOS=darwin go run ./tools/readframe frames/*.png -inset-top 56          # whole-window captures: cut the title bar off
GOOS=darwin go run ./tools/readframe frames/one.png -inset-top 56 -debug frames/debug/one.png -runs 5
GOOS=darwin go run ./tools/readframe frames/fullscreen.png -bands        # a game in full screen: cut the black bands off
GOOS=darwin go run ./tools/readframe frames/one.png -inset-top 56 -vision -text-debug frames/debug   # the map name and the class too
```

The first command prints one line, wrapped and cut short here:

```text
{"file":"testdata/frames/exp_win-1920x1080.png","width":212,"height":44,"inset_top":0,
 "ui_scale_from_height":1,"found":true,"search":"whole","finder":"colour",
 "layout":{"box":{"x":66,"y":11,"w":113,"h":22},"glyph_height":11,"center_y":22.5,"exp_cells":5,"pct_cells":5,"percent_only":false},
 "read":true,"exp":68601,"pct":"71.68","percent_only":false,"levels":[30],"fits_table":true,
 "digits":"686017168","scores":{"line":0.969,"digit":0.956,"lead":0.067,"label":0.988},
 "blur":0,"fitted_scale":1.41077664423275, ...}
```

## Output

Each object holds the following:

- **Top level**: the EXP line, whether it was found (`found`), where (`layout`, and `search`), and by which finder (`finder`).
  `search` is `strip` or `whole` for the colour finder, and `shape spot`, `shape strip` or `shape whole` for the shape finder.
  It also holds the EXP and the percentage, the levels that fit them, the match scores, the smoothing used (`blur`), and the fitted UI scale.
  `ui_scale_from_height` is the scale UI Size "Default" gives a picture this tall.
- `filter`: what the filter probe makes of the status bar.
- `level`: what the level badge reads or why it reads nothing, and whether the name row shows anything (never what).
- `mesos`: what the mesos reader made of the same picture, the count or why there is none (`not found`, `unclear`).
  It also gives the boxes found, the scores, the money window that's open, and the time.
- `map` and `job`: where the minimap's name box and the class word were found.
  They're read only with `-vision`, which asks Apple Vision.
  `-text-debug DIR` writes the two parts that are shown to it, and nothing else of the picture, into `DIR` (`NAME.map.png`, `NAME.job.png`).
- `party`: how many members the party list shows, with `colour_count`, the count by colour the program falls back on at a weak scale.
- `potions`: what's in each quick slot and the count read there.
- `stars`: the throwing stars of the inventory's Use tab, read beside the inventory's own mesos box.
  It's `null` when there was no such box or a money window is open.
- `ms`: the time each part took, in milliseconds.

## Related documentation

- [Debug a wrong or missing reading](../../../troubleshoot/debug-wrong-reading/index.md): how to read this output when a reading is wrong.
- [Frame capture tool](../capture-tool/index.md): harvest the frames to read.

## Source files

- `tools/readframe/*.go`
