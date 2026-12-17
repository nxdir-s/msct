---
title: "Frame capture tool"
linkTitle: "capture"
description: "The flags, file names, and behaviour of tools/capture, the msct tool that harvests PNG frames of the game's window on macOS and of its client area on Windows, for replays and fixtures."
keywords:
  - msct
  - capture
  - frames
  - harvest
weight: 300
---

# Frame capture tool

This page lists the flags of `tools/capture` and what it writes.
The tool harvests frames of the game: one PNG every interval, into a folder that `tools/replay` can replay.

## Synopsis

```sh
GOOS=darwin go run ./tools/capture [flags]
go run ./tools/capture [flags]          # on Windows
```

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-o` | string | `frames` | The folder to write the PNGs to |
| `-every` | duration | `1500ms` | The time between two frames |
| `-n` | int | `20` | The number of frames to take. Zero: until interrupted |
| `-resolution` | string | `best` | macOS only: `best` (the display's backing pixels) or `nominal` (one pixel per point). Anything else: `*ErrBadFlag`. On Windows it's ignored, and says so |
| `-window` | uint | `0` | A window id to capture instead of the one the rule picks |

## Examples

```sh
GOOS=darwin go run ./tools/capture -o frames -every 1.5s -n 20   # harvest frames
GOOS=darwin go run ./tools/capture -o frames/shop-visit -n 0     # until Ctrl-C
```

The values of the first command are the defaults: `./frames`, 1.5 seconds, and 20 frames.

## Output

- Each frame is one PNG of the whole window, title bar included, named by local time (`frame-20060102-150405.000.png`).
- The tool prints each file's path, size, and capture time.
- A folder it wrote is what `tools/replay` replays.

A subfolder per session keeps sessions apart.
It also keeps your captures out of a test that replays whatever lies directly in `frames/`, as [Test suites](../../test-suites/index.md) describes.

## Window choice

The game is found by its application's name (`valobj.DefaultWindowMatch`).
For a game that msct finds only through **Pick window**, give `-window ID` with the id `tools/doctor` lists.
`-resolution nominal` captures at one pixel per point.

## On Windows

```sh
go run ./tools/capture -o frames -n 20
```

On Windows each PNG is the game's client area, taken through GDI as msct takes it, with no title bar to cut off.
`tools/readframe` reads them as they are, which is its default, and `tools/replay` needs `-inset-top 0` for them.
`-resolution` is macOS only.
Given on Windows, it's ignored and the tool says so.
Send a few of these back after the doctor's run when the doctor's picture was the game.

## Related documentation

- [Window and capture doctor](../doctor-tool/index.md): find the window id for `-window`.
- [Session replay tool](../replay-tool/index.md): replay a folder of captures.
- [Single-frame reader tool](../readframe-tool/index.md): read one capture with every reader.

## Source files

- `tools/capture/*.go`
- `internal/core/valobj/window.go`: `DefaultWindowMatch`
