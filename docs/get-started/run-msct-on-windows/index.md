---
title: "Run msct on Windows"
menuTitle: "Run on Windows"
description: "How to run msct on Windows 10 or later from a clone with Go 1.27: run the doctor first, then msct itself, and start the msct.exe built on a Mac, which is still untested."
keywords:
  - msct
  - windows
  - doctor
  - exe
weight: 400
---

# Run msct on Windows

msct also builds for Windows 10 or later, amd64, from the same tree, in pure Go with no cgo.
It reaches the window list, the overlay's window, the clipboard, and Explorer through the Win32 API.
It captures through GDI's `PrintWindow`, and reads the map name and class through Windows.Media.Ocr.
The hotkeys go through `RegisterHotKey`, where Option is called Alt.

> [!IMPORTANT]
> msct is still untested on Windows, and has not been run on Windows yet.
> Everything Windows-specific was cross-compiled and vetted from a Mac, and its Windows-only tests run in a workflow started by hand.
> Nobody has run it against the game there yet.
> Whether `PrintWindow` sees the game's pixels is the first thing to find out.

## Before you begin

- A clone of this repository.
- Go 1.27, and nothing else.
  `GOOS` is `windows` there already, and the `task` targets are for the Mac.
- MapleStory Classic, open.

## Run the doctor

Run the doctor first, before msct itself.

To run the doctor, follow these steps:

1. Open the game.
2. At the repository's root, run the doctor, and keep what it prints:

   ```sh
   go run ./tools/doctor > doctor.txt
   ```

3. Check what it printed against [On Windows](../../reference/tools/doctor-tool/index.md#on-windows), which says what to look for and what to send back.

The doctor lists the windows it could take for the game, and picks one.
It takes two pictures of that window into `frames/`, and they show names.

## Run msct from the clone

To run msct from the clone, follow these steps:

1. Run msct itself, as a console program, so its log stays in the terminal.
   The second line runs it with no overlay for two minutes, and writes every look to `looks.txt`:

   ```sh
   go run ./cmd/msct
   go run ./cmd/msct -headless -exit-after 2m > looks.txt
   ```

Windows asks no permission for the capture or the hotkeys.
The data folder is `%AppData%\msct`, which [Database](../../reference/database/index.md) describes.
[msct command-line options](../../reference/tools/msct-command/index.md) lists the flags.

## Start msct.exe

`msct.exe` is built on a Mac, with `task exe`.
It's `build/msct.exe`, which is git-ignored, for amd64.
It has no console window, the app icon, a version (`task exe VERSION=1.2.3`), and a manifest that makes it DPI aware on every monitor.

To start msct.exe, follow these steps:

1. Build it on a Mac, as [Build the Windows exe](../../develop/build-windows-exe/index.md) describes.
2. Start `msct.exe`.
   It isn't signed, so SmartScreen may warn the first time a copy that came from the internet is started.
3. For `-headless`, redirect its output to a file: `msct.exe -headless > looks.txt`.

Started from a terminal, this GUI build prints through the console of the terminal it's started from, but the prompt comes back at once.
[Output on Windows](../../reference/tools/msct-command/index.md#output-on-windows) says why a redirect to a file is the reliable way for `-headless` then.

## Next steps

- [Unverified Windows assumptions](../../how-msct-works/adapters/unverified-windows-assumptions/index.md) lists what has not been checked on Windows yet.
- [Build the Windows exe](../../develop/build-windows-exe/index.md)
- [Troubleshoot common problems](../../troubleshoot/troubleshoot-common-problems/index.md)
