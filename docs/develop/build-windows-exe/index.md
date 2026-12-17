---
title: "Build the Windows exe"
menuTitle: "Build the Windows exe"
description: "How to build msct.exe for Windows on the Mac with task exe: what goes into the exe, how tools/winres embeds and checks its icon, version and manifest, and when to render the icon again."
keywords:
  - msct
  - windows
  - exe
  - winres
weight: 600
---

# Build the Windows exe

Build `msct.exe` on the Mac to get msct as a Windows program with no console window.
The build embeds the icon, the version, and the manifest, then checks that they're in the exe.

## Build the exe

To build the Windows exe, follow these steps:

1. At the repository root on the Mac, run `task exe`:

   ```sh
   task exe
   ```

2. Find the exe at `build/msct.exe`.

`task exe` builds `build/msct.exe` for Windows on amd64 (arm64 is vetted, not built).
It's a GUI program (`-H=windowsgui`), so no console window opens beside the overlay.

`tools/winres`, msct's own tool, writes three things into `cmd/msct/rsrc_windows_amd64.syso`, which the Go linker takes in:

- The checked-in `packaging/icon/msct.ico`.
- A version resource for `VERSION` (0.9.0 unless given).
- `packaging/windows/msct.exe.manifest`: per-monitor DPI awareness v2, Windows 10 and 11, run as the user, Common Controls 6.

The `.syso` is removed whether the build worked or not, and both `*.syso` and `*.exe` are git-ignored.
Then `tools/winres -check` reads the icon, the version, and the manifest back out of the exe, and fails when one is missing.

Nothing downloaded is run, and the exe isn't signed.
So SmartScreen may warn the first time a copy that came from the internet is started.

## Render the Windows icon again

`task ico` is needed only after editing an SVG.
The `.ico` is checked in, so `task exe` needs no extra tool.

To render the Windows icon again, follow these steps:

1. Edit the SVG of the icon.
2. Run `task ico`:

   ```sh
   task ico
   ```

3. Build the exe again with `task exe`.

## Next steps

- [Windows support](../../how-msct-works/adapters/windows-support/index.md)
- [Windows resource tool](../../reference/tools/winres-tool/index.md): `tools/winres`.
- [Run msct on Windows](../../get-started/run-msct-on-windows/index.md)

## Source files

- `Taskfile.yml`: the `exe` and `ico` tasks
- `tools/winres/main.go`
- `packaging/windows/msct.exe.manifest`
- `packaging/icon/msct.ico`
- `.gitignore`: `*.syso` and `*.exe`
