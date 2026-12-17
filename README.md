# msct

msct is an always-on-top overlay for macOS (and, untested yet, Windows) that reads the MapleStory Classic game screen.
It shows how fast you're levelling: EXP per hour, mesos per hour, the time to the next level, and a per-map farming log.
It looks at the game window, never at the game's memory or network, and it makes no network calls of its own.

msct is written in Go, with a hexagonal architecture.

## Status

Every phase of [docs/plan.md](docs/plan.md) is built.
msct finds the game window and reads the EXP line, also a bar that shows only its percentage.
It reads the mesos, the map name, your class, the party size, and the items in your quick slots.
It keeps a farming log, and has hotkeys, click-through, a `.app` bundle, and a Windows `msct.exe` (built, not yet run on Windows).
What it counts and when is written out in [Counting rules](docs/use/counting-rules/index.md).

## Get started

msct is built from source.
To start counting on a Mac, follow these steps:

1. Build and open the app bundle, as [Install msct](docs/get-started/install-msct/index.md) describes.
2. Allow msct to take pictures of the game, as [Grant the Screen Recording permission](docs/get-started/grant-screen-recording/index.md) describes.
3. Open the game and msct together, then press **Start**, as [Start your first session](docs/get-started/start-first-session/index.md) describes.

On Windows, where msct is still untested, follow [Run msct on Windows](docs/get-started/run-msct-on-windows/index.md).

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

- [Hotkeys and click-through](docs/use/hotkeys-and-click-through/index.md): the default keys, and how to get clicks back from the card.
- [Troubleshoot common problems](docs/troubleshoot/troubleshoot-common-problems/index.md): what each message on the card means, and what to do.
- [Reader accuracy](docs/reference/reader-accuracy/index.md): how often each reader reads a picture right, declines it, or reads it wrong.
- [Counting rules](docs/use/counting-rules/index.md): how msct counts, in plain words.
- [msct documentation](docs/_index.md): the index of every page, with a reading path for developers.

## Develop

Run `task check`, the whole done check with the Linux and Windows cross vets and the amd64 tests, before you call a change finished.
To set up a Mac to build msct, refer to [Set up your development environment](docs/develop/set-up-development-environment/index.md) and [Develop msct](docs/develop/_index.md).

## Licence and attribution

msct is licensed under the GNU Affero General Public License v3.0 ([LICENSE](LICENSE)).

It contains material under the MIT licence and the Manrope typeface (SIL Open Font License);
the notices are in [assets/NOTICE.md](assets/NOTICE.md).

msct is not made by or affiliated with Nexon.
