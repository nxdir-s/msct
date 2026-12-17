---
title: "Measurements on the owner's Mac"
linkTitle: "Mac measurements"
description: "The figures msct's macOS adapters were built on, measured once with tools/doctor on the owner's Mac: the game window, its layer and title bar, the capture, the overlay's idle cost, and Vision."
keywords:
  - msct
  - macos
  - measurements
  - capture
  - doctor
weight: 600
---

# Measurements on the owner's Mac

This page lists the figures measured once, with `tools/doctor`, on the owner's Mac.
The Mac ran macOS 26.7 on a 2x Retina display, with Nexon's own client in a 1366x768 window.
They were measured when the four macOS adapters were first built, in Phase 1 of [the build plan](../../../plan.md), which records the same figures.
The second idle figure was added when the overlay learnt to idle.
The repository's history doesn't carry the dates.
They can't be measured again without that machine and the game, so they're carried here as recorded.

## Figures

| What | Measured |
|---|---|
| Game window | owner `MapleStory Classic World`, title `MapleStory`, layer 26 (above the menu bar's 24), 1366x796 points |
| Title bar | 28 points; the client area is the rest, 1366x768 points |
| What the game draws at | backing pixels: the client area is 2732x1536 game pixels, with one-pixel glyph strokes. A capture at one pixel per point is a blurred half-size copy |
| Capture | ScreenCaptureKit at `SCCaptureResolutionBest`, 2732x1592 pixels for 1366x796 points (exactly 2.0 x 2.0, nothing resampled), sRGB, BGRA, the system's own bytes; no cursor, no shadow margin, nothing that sits above the game |
| Capture time | median 17 ms, worst 21 ms of 20 (first one about 65 ms, which includes finding the window) |
| Plain CLI | `doctor` and `capture` need no `NSApplication` and no run loop |
| Idle overlay | about 3.6% of one core (0.54 s of CPU in 15 s); Ebitengine runs its loop at 60 Hz even when nothing is drawn. Since Phase 9 an idle overlay runs only when woken, a few times a second: 0.5 to 1.2% |
| Overlay window | layer 27 when the game is on 26, on every Space, regular or accessory |
| Vision | the class name of every `status_gh*` fixture at 36, 48 and 60 px; a live map name from a 15 px line at all three sizes |
| While another app is in front | the client's window is listed as not on screen, and is still captured, animating |

## Window corners

The window's corners are rounded: a few pixels at each corner of a capture are transparent (black in a PNG).
The leftmost pixel column is the window's border.

## Defaults that rest on these figures

- `ResolutionBest` is the capture's default.
- `Raise` puts the overlay one layer above the game's.
- `List` includes windows that aren't on screen, to which `windowmatch.Pick` falls back.

## Related documentation

- [macOS adapters](../macos-adapters/index.md): the adapters these figures were measured with.
- [Unverified Windows assumptions](../unverified-windows-assumptions/index.md): the Windows side, which has no measurements yet.

## Source files

- `tools/doctor/*.go`: the tool that took the measurements
- `internal/adapters/screencapturekit/adapter.go`: `ResolutionBest`
- `internal/adapters/appkit/window.go`: `Raise`
- `internal/adapters/quartz/windows.go`: `List`
- `internal/windowmatch/match.go`: `Pick`
- `docs/plan.md`: Phase 1, which records the same figures
