# msct documentation

msct is a macOS always-on-top overlay, written in Go, that reads the MapleStory Classic game
screen and shows EXP per hour, mesos per hour, the time to the next level and a per-map
farming log. It is built as a hexagonal architecture and makes no network calls.

These pages are for whoever works on the code: an engineer new to the repository, a reviewer,
an agent given one phase or one fix. A user of msct wants [the repository README](../README.md)
and [rules.md](rules.md) instead.

## Start here

Read these four in order; after them, go by need.

1. [Getting started](guides/getting-started.md): install, build, the `GOOS=darwin` trap, the
   checks a change must pass.
2. [Architecture](architecture.md): the hexagon, where things are, the dependency rule, the
   threading model, and a map of the subsystem pages.
3. [Glossary](reference/glossary.md): the words the code and these pages use in their own
   meanings (a look, a part, a stretch, a print).
4. [One look](subsystems/one-look.md): what msct does every 1.5 seconds. Every feature page
   starts where it stops.

Then: the subsystem page of what you are about to change, the how-to that matches the change,
and [conventions](guides/conventions.md) before the first line of code.

## Guides

How to work in this repository.

| Page | What you get from it |
|---|---|
| [Getting started](guides/getting-started.md) | From a fresh clone to a first change that has passed every check; a tour of the repository; the limits a contributor works within |
| [Conventions](guides/conventions.md) | Why the code looks the way it does: the reason for each rule of CLAUDE.md, with one real example |
| [Testing](guides/testing.md) | What the tests are, what data they read, which touch the real machine, and the tests behind the accuracy table |
| [Dev tools](guides/dev-tools.md) | How to use `msct -headless`, the Go tools under `tools/`, `tools/parity` and `tools/arch.sh`, with one example each |
| [Debugging](guides/debugging.md) | A decision path for a wrong or missing reading, and which tool answers which question |

## Subsystems

How each part of the program works, and why.

| Page | What you get from it |
|---|---|
| [One look](subsystems/one-look.md) | The pipeline of a look: which window is the game, the frame made fit to read, the reader parts and their pacing, what a broken part costs |
| [The EXP line](subsystems/exp.md) | Finding and reading the EXP line, the EXP table check, the filter watch, the level badge, and `ExpTracker` |
| [The session](subsystems/session.md) | What `Session` does with a reading: states, the idle pause, the map rules, the character check, the Snapshot |
| [Mesos](subsystems/mesos.md) | The game's small fonts and the run reader, the mesos box, money windows, `MesoTracker`, the net mesos |
| [Map name and class](subsystems/map-and-class.md) | The two texts read by the text recognizer, the list of maps, aliases, what the recognizer is shown, text in a replay |
| [Party and items](subsystems/party-and-items.md) | The party size, the items used from the quick slots and their prices, the throwing stars, and how a log line carries them |
| [The farming log](subsystems/journal.md) | Stretches and lines, what starts, parks and breaks a stretch, Save to log, rename, note, delete, `Logbook` |
| [Pixel](subsystems/pixel.md) | Every image operation with the reader that uses it, parity with OpenCV, work buffers, adding an operation |
| [The engine](subsystems/engine.md) | Start-up, the look loop, the mailbox and the clock, commands, the API adapter, stored settings, headless, shutdown |
| [The overlay](subsystems/overlay.md) | From a Snapshot to the card, the kit, the panels, docking, the pill, hotkeys and click-through, idling, `Script` |
| [Adapters](subsystems/adapters.md) | Every package under `internal/adapters`, platform pairs and shims, what was measured on the owner's Mac, msct on Windows and what is unverified there |

## How-to

Recipes for the common changes, each from the first file to the last check.

| Page | The change |
|---|---|
| [Show a new value](howto/show-a-new-value.md) | A new number or text on the card, in the log or in the headless line |
| [Add a reader part](howto/add-a-reader-part.md) | A new thing read off the frame at every look |
| [Add a command](howto/add-a-command.md) | A new write from the overlay or a hotkey |
| [Add a setting](howto/add-a-setting.md) | A new stored setting |
| [Add a port and an adapter](howto/add-a-port-and-adapter.md) | A new secondary port with its adapter and platform pair |
| [Add a migration](howto/add-a-migration.md) | A schema change, before and after the first release |
| [Add test data](howto/add-test-data.md) | A fixture, a drawn scene, a replay session, goldens |
| [Update the star table](howto/update-the-star-table.md) | The star table's prints |

## Reference

Lookup pages.

| Page | What it lists |
|---|---|
| [Glossary](reference/glossary.md) | The words msct's code and documents use for their own ideas, each with where it lives in the code |
| [Ports](reference/ports.md) | Every interface, who implements and calls it, on which goroutine |
| [Data model](reference/data-model.md) | `Snapshot`, `Reading`, `Command`, `Dock`, `Entry`, `Settings` and the catalogues |
| [Tunables](reference/tunables.md) | `domain.Rules` by group, and how to change a value |
| [Errors](reference/errors.md) | Every typed error |
| [Database](reference/database.md) | The schema, the `kv` keys, migrations, backups |
| [Configuration](reference/configuration.md) | Environment variables, every flag, the headless line |

## Also

| Page | What it is |
|---|---|
| [rules.md](rules.md) | How msct counts, in plain words, for users: when a number counts and when msct declines to read |
| [history.md](history.md) | What each phase of the build plan built, Phase 0 to Phase 16 |
| [plan.md](plan.md) | The build plan with the owner's decisions. History: never take a fact from it without the code |
| [The repository README](../README.md) | The user guide: install, the card, settings, hotkeys, troubleshooting, accuracy |
| [assets/README.md](../assets/README.md) | Each embedded file and what reads it |
| [assets/NOTICE.md](../assets/NOTICE.md) | Licence notices, and why the map list and the item prices are not shipped |
| [tools/parity/README.md](../tools/parity/README.md) | The dev-only Python scripts, the pinned reference, and the conditions for running any of it |
| [packaging/icon/README.md](../packaging/icon/README.md) | The app icon's files and how the `.icns` is rendered |
| [CLAUDE.md](../CLAUDE.md) | The rules that bind anyone working here: commands, conventions, workflow, limits |

## Which page do I need?

| I want to … | Page |
|---|---|
| build and run msct for the first time | [Getting started](guides/getting-started.md) |
| know what a word means | [Glossary](reference/glossary.md) |
| know why a rule of the code exists | [Conventions](guides/conventions.md) |
| find out why a number is wrong or missing | [Debugging](guides/debugging.md) |
| see what msct sees without the overlay, or replay a session | [Dev tools](guides/dev-tools.md) |
| put a new number on the card or in the log | [Show a new value](howto/show-a-new-value.md) |
| read something new off the game | [Add a reader part](howto/add-a-reader-part.md), after [one look](subsystems/one-look.md) |
| add a button or a hotkey that changes the session | [Add a command](howto/add-a-command.md) |
| change a threshold, or how often a part runs | [Tunables](reference/tunables.md), [one look](subsystems/one-look.md) |
| change the database | [Add a migration](howto/add-a-migration.md), [database](reference/database.md) |
| add a fixture or a replay session | [Add test data](howto/add-test-data.md), [testing](guides/testing.md) |
| know which goroutine may call what | "Threading model" in [architecture](architecture.md), [ports](reference/ports.md) |
| know what an error means and who returns it | [Errors](reference/errors.md) |
| look up a flag, an environment variable or a field of the headless line | [Configuration](reference/configuration.md) |
| bring msct to another platform | [Adapters](subsystems/adapters.md), [add a port and an adapter](howto/add-a-port-and-adapter.md) |
| know how msct counts, as a user would be told | [rules.md](rules.md) |

## Keeping these pages true

- **Each page names its source.** Under its opening, a "Source:" line lists the files the page
  was written from. A change to one of those files is a reason to read the page again.
- **The code is the source.** Where a page and the code differ, the code holds and the page is
  fixed. [plan.md](plan.md) is history, with first-cut sketches: a fact from it is confirmed
  in the code before it is written down.
- **One fact lives on one page.** Other pages link to it and do not repeat it. Who owns what:

  | Fact | Its page |
  |---|---|
  | The pacing of `Screen`'s parts | [One look](subsystems/one-look.md) |
  | Flags, environment variables, the headless line | [Configuration](reference/configuration.md) |
  | The schema, the `kv` keys, migrations, backups | [Database](reference/database.md) |
  | The convention rules themselves | [CLAUDE.md](../CLAUDE.md) |
  | The accuracy counts | [The repository README](../README.md) |
  | How msct counts, for users | [rules.md](rules.md) |

- **Diagrams are Mermaid**, in a `mermaid` fence, so that they are text, show in a diff and
  are drawn where the page is read.
