# msct

An always-on-top overlay for MapleStory Classic that shows how fast you're levelling.

<!--
How to render the screenshots again. tools/shot runs the real overlay over a backdrop of flat
colours, with made-up data, so no game art and no player names appear:

  GOOS=darwin go run ./tools/shot -offscreen -out <dir>

Then copy these scenes from <dir> into .github/assets/:

  22-regular-drawer-closed.png -> card.png
  19-regular-drawer.png        -> map-log-drawer.png
  33-log-lifted.png            -> exp-log.png
  32-settings-lifted-open.png  -> settings.png

Never use scene 30 or 40: their window list shows other apps' names.
-->
<p align="center">
  <img src=".github/assets/card.png" width="443" alt="The msct card docked beside the game's status bar, showing 15.4K EXP per hour, 1 h 26 min to level 28, the last five minutes up 12%, and 43.2K mesos per hour with a net of +18.1K">
</p>

## What it does

msct is a small card that floats over MapleStory Classic, on macOS and, untested yet, on Windows.
It shows your EXP per hour, your mesos per hour, the time to the next level, and a log of each map you farm.
It reads pixels from the game's window, never the game's memory or its network traffic.
It makes no network calls of its own.

## Features

- **EXP per hour**: The rate over the session, with the last five minutes and their trend beside it.
- **Time to the next level**: With your level and percentage.
  msct reads the EXP line even when the bar shows only its percentage.
- **Mesos per hour and net mesos**: The net is what's left after the items you use from the quick slots.
  Those are potions, foods, Pet Food, and Return Scrolls, priced by you.
- **Throwing stars**: msct counts the stars you throw, from the inventory's Use tab, and each log line says how many.
- **A per-map log**: A drawer of today's maps, and the full EXP log, where you add notes, rename, copy, and delete lines.
  Each line also records your class and the party size.
- **Auto-pause**: The session pauses by itself after 15 seconds with no EXP, by default, and carries on at the next gain.
- **Docking**: The card docks on the game's window, and moves with it.
- **Settings**: Click-through, hotkeys, a size from 60 to 200%, and transparency from 0 to 40%.

## Screenshots

These pictures use made-up data, not a real game.

<table>
  <tr>
    <td align="center"><img src=".github/assets/map-log-drawer.png" width="280" alt="The map log drawer open over the card, listing today's five maps with the time and EXP per hour of each"></td>
    <td align="center"><img src=".github/assets/exp-log.png" width="280" alt="The full EXP log, with one line per day, map, level, class, and party size, and columns for time, EXP per hour, mesos per hour, and net"></td>
    <td align="center"><img src=".github/assets/settings.png" width="200" alt="The settings panel, with transparency, size, pause after no EXP, quick slot items, throwing stars, and hotkeys"></td>
  </tr>
  <tr>
    <td align="center">The map log drawer</td>
    <td align="center">The EXP log</td>
    <td align="center">Settings</td>
  </tr>
</table>

## Platform support

| Platform | Status | How you get it |
|---|---|---|
| macOS 14 or later | Supported | Build the app bundle from source, as [Install msct](docs/get-started/install-msct/index.md) describes |
| Windows 10 or later, amd64 | Built, but not yet run on Windows | Run it from a clone with Go 1.27, after the doctor, as [Run msct on Windows](docs/get-started/run-msct-on-windows/index.md) describes. There's no download |

## Install

msct is built from source, and there are no prebuilt releases.
[Install msct](docs/get-started/install-msct/index.md) has the full details.

You need the following:

- macOS 14 or later.
- Go 1.27, with the Xcode command line tools, for cgo.
- [Task](https://taskfile.dev), which you install with `brew install go-task`.

To install msct, follow these steps:

1. Clone the repository, and go to its root:

   ```sh
   git clone https://github.com/nxdir-s/msct.git
   cd msct
   ```

2. Build the app bundle, then open it:

   ```sh
   task app
   open build/msct.app
   ```

   `task app` builds `build/msct.app` and installs nothing.
   Copy the bundle to `/Applications` yourself if you want it there.
3. When macOS asks, allow msct under **System Settings** > **Privacy & Security** > **Screen & System Audio Recording**.
4. Quit msct, and open it again.
   A grant reaches only processes started after it.

> [!NOTE]
> The app is signed ad hoc, and macOS remembers the grant by the app's signature.
> So a rebuilt `msct.app` may be asked again, or may appear twice in the list.
> [Grant the Screen Recording permission](docs/get-started/grant-screen-recording/index.md) says how to allow it again, or keep one grant across rebuilds.

### Update

To update msct, pull the latest code and build the bundle again:

```sh
git pull
task app
```

## Quick start

To start your first session, follow these steps:

1. Start MapleStory Classic, in a window or in full screen, and log in.
2. Open msct.
   The card says "Looking for the game" until it finds the window, then "Ready".
3. Keep the EXP line, the minimap, and the quick slots in view.
4. Open the inventory once, so msct sees your mesos.
5. Press **Start**, or Shift+1 with the game in front.

[Start your first session](docs/get-started/start-first-session/index.md) has the full steps.

## Default hotkeys

| Default | Does |
|---|---|
| Shift+1 | Start / Pause |
| Shift+2 | Save to log (writes what is not in the log yet, then stops the session) |
| Shift+3 | Reset |
| Shift+4 | Don't log this run (switches "Log this run") |
| Shift+5 | The map log's drawer open or shut (on a narrow card, the EXP log) |
| (off) | No Reset on or off |
| Shift+6 | Click-through on or off |

The hotkeys work only while MapleStory or msct is the app in front.
[Hotkeys and click-through](docs/use/hotkeys-and-click-through/index.md) says when they work, and [Change a hotkey](docs/use/change-hotkey/index.md) says how to choose others.

## Privacy

msct does the following:

- Reads pixels from the game window, not its memory.
- Sends no keys or clicks to the game.
- Makes no network calls.
- Keeps its data, the log and your settings, in `~/Library/Application Support/msct` (`%AppData%\msct` on Windows), or in `MSCT_DATA_DIR`.

[Database](docs/reference/database/index.md) describes the data folder and what's in it.

## What msct doesn't ship

- **The game's map list**: msct uses map names as it reads them, so you rename a misread name in the log yourself.
- **Item prices**: Every item costs 0 until you type its price under **Settings** > **Prices**.
  Until you do, the net is the mesos earned.

[assets/NOTICE.md](assets/NOTICE.md) says why both are left out.

## Documentation

The documentation is published as a site at <https://nxdir-s.github.io/msct/>, built from the pages under `docs/`.
It has six sections:

| Section | What you get from it |
|---|---|
| [Get started](docs/get-started/_index.md) | Install msct, grant the Screen Recording permission, start a first session, and run msct on Windows |
| [Use msct](docs/use/_index.md) | The card and panels, how msct counts, every setting, and the hotkeys |
| [How msct works](docs/how-msct-works/_index.md) | How each part of the program works, and why |
| [Develop msct](docs/develop/_index.md) | How to work in this repository: set up, change, test, and extend msct |
| [Reference](docs/reference/_index.md) | Lookup pages: the glossary, ports, types, tunables, errors, the database, configuration, and the tools |
| [Troubleshoot](docs/troubleshoot/_index.md) | The card's messages, a wrong or missing reading, hotkeys, docking, and the database |

These pages are the ones you're most likely to want:

- [Card and panels](docs/use/card-and-panels/index.md): what the card shows, and the panels it opens.
- [Counting rules](docs/use/counting-rules/index.md): how msct counts, in plain words.
- [Hotkeys and click-through](docs/use/hotkeys-and-click-through/index.md): the default keys, and how to get clicks back from the card.
- [Troubleshoot common problems](docs/troubleshoot/troubleshoot-common-problems/index.md): what each message on the card means, and what to do.
- [Reader accuracy](docs/reference/reader-accuracy/index.md): how often each reader reads a picture right, declines it, or reads it wrong.
- [msct documentation](docs/_index.md): the index of every page, with a reading path for developers.

## Troubleshooting

If the card shows a message, or a number looks wrong or stays missing, start with [Troubleshoot common problems](docs/troubleshoot/troubleshoot-common-problems/index.md).
For hotkeys and docking, refer to [Troubleshoot hotkeys and docking](docs/troubleshoot/troubleshoot-hotkeys-and-docking/index.md).

## Contributing

msct is written in Go, with a hexagonal architecture, which [Architecture](docs/how-msct-works/architecture/index.md) describes.
To set up a Mac to build msct, refer to [Set up your development environment](docs/develop/set-up-development-environment/index.md) and [Develop msct](docs/develop/_index.md).
[Contributor limits](docs/develop/contributor-limits/index.md) explains the limits that bind every change.

Run `task check` before you call a change finished.
It's the whole done check, with the Linux and Windows cross vets and the amd64 tests, as [Task targets](docs/reference/task-targets/index.md) describes.

## Licence and attribution

msct is licensed under the GNU Affero General Public License v3.0 ([LICENSE](LICENSE)).

It contains material under the MIT licence and the Manrope typeface (SIL Open Font License);
the notices are in [assets/NOTICE.md](assets/NOTICE.md).

msct is not made by or affiliated with Nexon.
