---
title: "Overlay screenshot tool"
menuTitle: "shot"
description: "The flags and behaviour of tools/shot, the msct tool that runs the real overlay over a scripted engine and writes a PNG of every view of the card and panels, without the game."
keywords:
  - msct
  - shot
  - overlay
  - screenshots
weight: 600
---

# Overlay screenshot tool

This page lists the flags of `tools/shot` and what it needs to run.
The tool takes a picture of every view of the overlay, without the game.
Run it after a change to a layout or to how something is drawn, and look at the pictures.

## Synopsis

```sh
GOOS=darwin go run ./tools/shot [flags]
```

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-out` | string | `frames/shots` | The folder the pictures are written to |
| `-settle` | int | `40` | Ticks to wait after each step before its picture is taken |
| `-offscreen` | bool | false | Paint each picture in the overlay itself instead of capturing its window |

`-settle N` is how many ticks each step waits before its picture is taken.
The overlay waits 300 ms for a game that moved before it docks on it again.

## Examples

```sh
GOOS=darwin go run ./tools/shot
GOOS=darwin go run ./tools/shot -offscreen    # the overlay paints the pictures itself
```

## How it runs

The tool runs the real overlay over a scripted stand-in for the engine (a fake `ports.API`) and a made-up game to dock on.
It clicks through the card's widths and the panels from the inside, so no input is sent to the system.
It writes one PNG per view, 60 of them, under `./frames/shots/`, or where `-out` says.
The window closes by itself when the script ends.
By the earlier notes that takes about half a minute; it wasn't timed again for this page.

## Requirements

A picture is a capture of msct's own window, so the tool needs a login session with a display and the Screen Recording permission.

The window server stops showing a window nobody can see.
With the display asleep, or another application in full screen (the game, say), every capture shows the picture from before.

`-offscreen` is for then.
The overlay paints each view to an image of its own, through the same painter, on a made-up picture of the game.
Nothing is captured, so it needs no permission.

## Related documentation

- [Overlay](../../../how-msct-works/overlay/index.md): the window whose views the tool captures.
- [Troubleshoot hotkeys and docking](../../../troubleshoot/troubleshoot-hotkeys-and-docking/index.md): use the tool to see every state of the dock.

## Source files

- `tools/shot/*.go`
