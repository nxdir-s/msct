---
title: "msct documentation"
linkTitle: "msct"
description: "The documentation of msct, the always-on-top MapleStory Classic overlay for macOS and Windows: how to install and use it, how it works, how to develop it, reference pages, and fixes."
keywords:
  - msct
  - documentation
  - overlay
  - index
weight: 0
---

# msct documentation

msct is an always-on-top overlay for macOS (and, untested yet, Windows), written in Go, that reads the MapleStory Classic game screen.
It shows EXP per hour, mesos per hour, the time to the next level, and a per-map farming log.
It's built as a hexagonal architecture and makes no network calls.

Most of these pages are for whoever works on the code.
That's an engineer new to the repository, a reviewer, or an agent given one phase or one fix.
If you use msct, start with [Get started](get-started/_index.md) and [Counting rules](use/counting-rules/index.md).

## Start here

Read these four in order, and after them, go by need:

1. [Set up your development environment](develop/set-up-development-environment/index.md): install, build, and the `GOOS=darwin` trap.
   [Task targets](reference/task-targets/index.md) lists the checks a change must pass.
2. [Architecture](how-msct-works/architecture/index.md): the hexagon and a map of the subsystem pages.
   [Project layout](reference/project-layout/index.md) says where things are, and [Dependency rule](reference/dependency-rule/index.md) and [Threading model](how-msct-works/threading-model/index.md) complete the picture.
3. [Glossary](reference/glossary/index.md): the words the code and these pages use in their own meanings, such as a look, a part, a stretch, and a print.
4. [One look](how-msct-works/one-look/index.md): what msct does every 1.5 seconds.
   Every feature page starts where it stops.

Then read the page in [How msct works](how-msct-works/_index.md) for what you're about to change, and the page in [Extend msct](develop/extend-msct/_index.md) that matches the change.
Read [Code conventions](develop/conventions/index.md) before the first line of code.

## Sections

| Page | What you get from it |
|---|---|
| [Get started](get-started/_index.md) | Install msct, grant the Screen Recording permission, start a first session, and run msct on Windows |
| [Use msct](use/_index.md) | The card and panels, how msct counts, every setting, and the hotkeys |
| [How msct works](how-msct-works/_index.md) | How each part of the program works, and why |
| [Develop msct](develop/_index.md) | How to work in this repository: set up, change, test, and extend msct |
| [Reference](reference/_index.md) | Lookup pages: the glossary, ports, types, tunables, errors, the database, configuration, and the tools |
| [Troubleshoot](troubleshoot/_index.md) | The card's messages, a wrong or missing reading, hotkeys, docking, and the database |

## Also

| Page | What it is |
|---|---|
| [history.md](history.md) | What each phase of the build plan built, Phase 0 to Phase 24 |
| [plan.md](plan.md) | The build plan with the owner's decisions. History: never take a fact from it without the code |
| [msct](../README.md) | The repository README: what msct is, with screenshots, its features, the platforms, install and quick start, the default hotkeys, privacy, where to read on, and the licence |
| [assets/README.md](../assets/README.md) | Each embedded file and what reads it |
| [assets/NOTICE.md](../assets/NOTICE.md) | Licence notices, and why the map list and the item prices aren't shipped |
| [tools/parity/README.md](../tools/parity/README.md) | The dev-only Python scripts, the pinned reference, and the conditions for running any of it |
| [packaging/icon/README.md](../packaging/icon/README.md) | The app icon's files and how the `.icns` is rendered |
| [CLAUDE.md](../CLAUDE.md) | The rules that bind anyone working here: commands, conventions, workflow, and limits |

## Which page do I need?

| I want to … | Page |
|---|---|
| build and run msct for the first time | [Set up your development environment](develop/set-up-development-environment/index.md) |
| know what a word means | [Glossary](reference/glossary/index.md) |
| know why a rule of the code exists | [Code conventions](develop/conventions/index.md) |
| find out why a number is wrong or missing | [Debug a wrong or missing reading](troubleshoot/debug-wrong-reading/index.md) |
| see what msct sees without the overlay, or replay a session | [Development tools](reference/tools/_index.md) |
| put a new number on the card or in the log | [Show a new value](develop/extend-msct/show-new-value/index.md) |
| read something new off the game | [Add a reader part](develop/extend-msct/add-reader-part/index.md), after [One look](how-msct-works/one-look/index.md) |
| add a button or a hotkey that changes the session | [Add a command](develop/extend-msct/add-command/index.md) |
| change a threshold, or how often a part runs | [Tunables](reference/tunables/index.md), [Reader part pacing](reference/reader-part-pacing/index.md) |
| change the database | [Add a migration](develop/extend-msct/add-migration/index.md), [Database](reference/database/index.md) |
| add a fixture or a replay session | [Add test data](develop/test-msct/add-test-data/index.md), [Test msct](develop/test-msct/_index.md) |
| know which goroutine may call what | [Threading model](how-msct-works/threading-model/index.md), [Ports](reference/ports/index.md) |
| know what an error means and who returns it | [Errors](reference/errors/index.md) |
| look up a flag, an environment variable or a field of the headless line | [Development tools](reference/tools/_index.md), [Configuration](reference/configuration/index.md), [Headless output](reference/headless-output/index.md) |
| bring msct to another platform | [Adapters](how-msct-works/adapters/_index.md), [Add a port and an adapter](develop/extend-msct/add-port-and-adapter/index.md) |
| know how msct counts, as a user would be told | [Counting rules](use/counting-rules/index.md) |
| see how a page looks on the documentation site | [Preview the documentation site](develop/preview-documentation-site/index.md) |

## Keeping these pages true

The rules that keep each page matched to the code are in [Keeping pages true](develop/documentation-style-guide/index.md#keeping-pages-true), in the documentation style guide.
