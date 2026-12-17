---
title: "Install msct"
menuTitle: "Install"
description: "How to build msct from source as an ad-hoc signed macOS app bundle, what the bundle holds, how to render its icon again, and what msct deliberately doesn't ship."
keywords:
  - msct
  - install
  - bundle
  - macOS
weight: 100
---

# Install msct

msct is built from source.
You build it as a macOS app bundle, `build/msct.app`, and open it like any other app.

## Before you begin

You need the following:

- macOS 14 or later.
- Go 1.27, with the Xcode command line tools, for cgo.
- [Task](https://taskfile.dev), which you install with `brew install go-task`.

## Build and open the app bundle

To install msct, follow these steps:

1. From the repository's root, build the bundle, then open it:

   ```sh
   task app      # builds build/msct.app, signed ad hoc
   open build/msct.app
   ```

2. Optional: copy the bundle to `/Applications` yourself if you want it there.
   `task app` installs nothing.

`task app` builds `build/msct.app` inside the repository, where it's git-ignored.
The bundle holds the following:

- The binary.
- `packaging/Info.plist` as its `Info.plist`, with the version and the bundle id `io.github.nxdir-s.msct`.
- The app icon, the checked-in `packaging/icon/AppIcon.icns`.
- An ad-hoc signature (`codesign -s -`).

You can also run msct without the bundle, with `task run`.
An ad-hoc signature has a cost for the Screen Recording grant, which [Grant the Screen Recording permission](../grant-screen-recording/index.md) explains.

## Render the app icon again

The `.icns` that `task icon` writes is checked in, so `task app` needs no extra tool.
You need `task icon` only after you edit one of the icon's SVGs.

To render the app icon again, follow these steps:

1. Install `rsvg-convert` with `brew install librsvg`.
2. Edit the icon's SVGs.
   [packaging/icon/README.md](../../../packaging/icon/README.md) describes the files.
3. Run `task icon`, which renders `packaging/icon/AppIcon.icns` again.

## What msct doesn't ship

Two things are left out of msct:

- **The game's map list** (`maps.txt`): With it, a misread map name could be corrected and the towns would be known.
  Without it, msct takes a map name only when every reading of it agrees.
  It can't set a misread name right, so you rename the line.
  It also logs farming in towns like anywhere else.
- **Item prices**: Every item costs 0 until you type its price under **Settings** > **Prices**.
  Without a price an item has no cost, and with none priced the net mesos are the mesos earned.

[`assets/NOTICE.md`](../../../assets/NOTICE.md) says why both are left out.

## Next steps

- [Grant the Screen Recording permission](../grant-screen-recording/index.md)
- [Start your first session](../start-first-session/index.md)
- [Run msct on Windows](../run-msct-on-windows/index.md)
