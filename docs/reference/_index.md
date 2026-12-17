---
title: "Reference"
linkTitle: "Reference"
description: "Lookup pages for msct: the glossary, project layout, dependency rule, ports, data model, commands, tunables, errors, logs, database, configuration, tools, tests, and reader accuracy."
keywords:
  - msct
  - reference
  - lookup
  - api
weight: 500
---

# Reference

These pages list facts for you to look up while you work on msct.
Each fact lives on one page, and the other pages link to it.

| Page | What you get from it |
|---|---|
| [Glossary](glossary/index.md) | The words msct's code and documents use for their own ideas, each with where it lives in the code |
| [Project layout](project-layout/index.md) | The repository tree, the top-level directories, and every package under `internal/` |
| [Dependency rule](dependency-rule/index.md) | What each package may import, and the five checks of `task arch` |
| [Ports](ports/index.md) | Every interface, who implements and calls it, and on which goroutine |
| [Data model](data-model/index.md) | `Snapshot`, `Reading`, `Dock`, `Entry`, `Settings`, and the catalogues |
| [Commands](commands/index.md) | Every `valobj.Command` kind, its payload, its sender, and what the domain does with it |
| [Tunables](tunables/index.md) | `domain.Rules` by group, and the constants that live outside it |
| [Reader part pacing](reader-part-pacing/index.md) | How often each part of `Screen` runs, and when a part is skipped |
| [Errors](errors/index.md) | Every typed error, its fields, and who returns it |
| [Log messages](log-messages/index.md) | The messages in the program log, with their level and attributes |
| [Database](database/index.md) | The schema, the `kv` keys, migrations, backups, and the data folder |
| [Configuration](configuration/index.md) | The environment variables, including the ones only tests read |
| [Headless output](headless-output/index.md) | The headless line, the summary line, and the replay's extra lines |
| [Task targets](task-targets/index.md) | Every target in `Taskfile.yml`, and the done check |
| [Development tools](tools/_index.md) | `msct` and the tools under `tools/`: their flags, output, and exit codes |
| [Pixel operations](pixel-operations/index.md) | Every image operation, the OpenCV or numpy call it reproduces, and the reader that calls it |
| [Test suites](test-suites/index.md) | Every kind of test, the tests that skip themselves and when, and the reader benchmarks |
| [Test data](test-data/index.md) | The folders under `testdata/`, who writes them, and the drawn replay sessions |
| [Reader accuracy](reader-accuracy/index.md) | How often each reader reads a picture right, declines it, or reads it wrong |
