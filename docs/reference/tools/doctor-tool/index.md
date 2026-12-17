---
title: "Window and capture doctor"
linkTitle: "doctor"
description: "The flags and output of tools/doctor, the msct tool that reports the Screen Recording permission, every candidate game window, the window msct picks, and a timed capture on macOS and Windows."
keywords:
  - msct
  - doctor
  - capture
  - windows
weight: 200
---

# Window and capture doctor

This page lists the flags of `tools/doctor` and what each part of its report says, on macOS and on Windows.
The doctor is a plain command-line process, with no window and no run loop.
It says what msct can see of the game on this machine.

## Synopsis

```sh
GOOS=darwin go run ./tools/doctor [flags]
go run ./tools/doctor [flags]           # on Windows
```

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-o` | string | empty | The PNG to save the capture as. Empty: `frames/doctor-<time>.png`. On Windows it's the client area's, and the whole window's goes beside it as `<name>-window.png` |
| `-n` | int | `20` | The number of captures to time (on Windows, of each of the two kinds) |
| `-resolution` | string | `best` | macOS only: `best` or `nominal`, as for `tools/capture` |
| `-legacy` | bool | false | macOS only: capture with `CGWindowListCreateImage` instead of ScreenCaptureKit |
| `-window` | uint | `0` | A window id to take for the game instead of the one the rule picks |
| `-all` | bool | false | List every window, not only those named like the game |
| `-request` | bool | false | macOS only: ask for the Screen Recording permission when it's missing |
| `-no-capture` | bool | false | Stop after the window list |
| `-ocr` | string | empty | `X,Y,W,H` in capture pixels: read that line of text at 36, 48 and 60 px, with Vision on macOS and Windows.Media.Ocr on Windows. A value that isn't four numbers: `*ErrBadFlag` |

On Windows a macOS-only flag that's given is ignored, and the doctor says so first.

## Examples

```sh
GOOS=darwin go run ./tools/doctor              # permission, windows, the pick, one capture with checks and timing
GOOS=darwin go run ./tools/doctor -no-capture  # stop after the window list; works without the permission
GOOS=darwin go run ./tools/doctor -all         # list every window, not only those named like the game
```

## Output on macOS

The report has four parts:

- **Permission**: whether Screen Recording is granted.
  Without it, window titles are blank and nothing can be captured.
  `-request` asks macOS for it.
- **Windows**: every window that could be the game, with its id, owner, title, layer, bounds, and display scale, and what the matching rule made of it.
  `->` marks the one picked, and `+` one that was accepted.
- **Pick**: the picked window, why it won, its client area and title bar as the domain measures them, and the layer the overlay must be raised above.
  A window named like the game only in its title is listed as "seen, not taken".
  `-window ID` takes it, as **Pick window** does in msct.
- **Capture**: the picture's size against the window's, where a whole number of pixels per point means nothing was resampled.
  It also gives the colour space, whether the game draws at points or at backing pixels, the transparent corners, and the rows the look loop would crop.
  Last come the median, worst, and best time of `-n` more captures (20 by default).

The capture is saved as `frames/doctor-<time>.png`, or where `-o` says.
`-resolution nominal` captures at one pixel per point.
`-legacy` uses `CGWindowListCreateImage` instead of ScreenCaptureKit.
`-ocr X,Y,W,H` reads that line of the capture with Vision at 36, 48 and 60 pixels tall.

## On Windows

msct isn't yet tested on Windows, and the doctor is how a first run there is checked.
Run it with the game open, in a terminal (PowerShell or Command Prompt) at the repository's root:

```sh
go run ./tools/doctor > doctor.txt                     # everything below, into one file
go run ./tools/doctor -ocr X,Y,W,H > doctor.txt        # and read a line of the client area's picture
go run ./tools/doctor -no-capture                      # stop after the window list
```

It prints, in order:

- **Process**: the doctor's DPI awareness, and a reminder that Windows asks no capture permission.
  The doctor makes itself per-monitor aware, as msct does.
- **Windows**: every window that could be the game (`-all`: every window), with what the rule made of it and what the system says.
  The system gives the program's description and exe, the window class and title, and whether it's topmost, cloaked, visible, and minimised.
  It also gives the whole window and the client area in screen pixels, the display with its scale and DPI, and the DPI awareness of the window and of the doctor.
- **Pick**: the picked window, why it won, its client area in points and pixels, where a minimised one comes back, and the game resolution the domain measures.
  On Windows the frame is the client area, so there's no title bar to measure (`MaxTitleBar` is 0, from `internal/platformrules`).
- **Capture**: twice, first the client area (`PrintWindow` with `PW_CLIENTONLY`, what msct reads), then the whole window, frame included, to compare.
  Each prints the picture's size, the client area in pixels, the window in points, and the pixels per point with the window's and the display's DPI.
  Each also prints the share of pure-black pixels, with a warning above 90% that means `PrintWindow` didn't get the game's pixels.
  Last come the first capture's time and the median, worst, and best of `-n` more.
  The client area is saved as `frames/doctor-<time>.png` and the whole window beside it as `frames/doctor-<time>-window.png`.
- **Text**, with `-ocr X,Y,W,H`: that area of the client area's picture read with Windows.Media.Ocr at 36, 48 and 60 pixels tall, as on macOS.
  Without an OCR language installed (en-US first, then the profile's languages) it fails with `*winocr.ErrNoLanguage`.

`-resolution`, `-legacy` and `-request` are macOS only.
Given on Windows, they're ignored and the doctor says so first.

### What to send back

Send `doctor.txt`, and the two PNGs with the character and player names blacked out.
Or say what they show: the game, a black picture, or an old picture.
Whether the client-area picture is the game and not black decides whether msct needs another capture on Windows (Phase 25 of [`docs/plan.md`](../../../plan.md)).

## Related documentation

- [Frame capture tool](../capture-tool/index.md): harvest frames once the doctor's picture is the game.
- [Run msct on Windows](../../../get-started/run-msct-on-windows/index.md): the first run on Windows.

## Source files

- `tools/doctor/*.go`
- `internal/platformrules`: `MaxTitleBar` on Windows
