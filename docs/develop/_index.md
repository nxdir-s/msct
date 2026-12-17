---
title: "Develop msct"
linkTitle: "Develop msct"
description: "How to work in the msct repository: set up a Mac to build it, make a first verified change, follow the limits and code conventions, build the Windows exe, test, and extend msct."
keywords:
  - msct
  - development
  - contributing
  - go
weight: 400
---

# Develop msct

These pages are for anyone who changes msct's code or documentation.
They go from a fresh clone to a change that has passed every check, then cover testing and the common kinds of change.

| Page | What you get from it |
|---|---|
| [Set up your development environment](set-up-development-environment/index.md) | The tools to install, the `GOOS=darwin` prefix, and a first run with a drawn session and with the game |
| [Make your first verified change](make-first-change/index.md) | A first change from its subsystem page to a test, the checks, and the working tree |
| [Contributor limits](contributor-limits/index.md) | No network calls, private captures, what isn't shipped, downloaded data, and the review workflow |
| [Code conventions](conventions/index.md) | Why the code looks the way it does: the reason for each rule of `CLAUDE.md`, with one real example |
| [Build the Windows exe](build-windows-exe/index.md) | How `task exe` builds `msct.exe` on the Mac with its icon, version, and manifest |
| [Documentation style guide](documentation-style-guide/index.md) | The rules for writing these pages: topic types, front matter, markup, voice, links, and source files |
| [Test msct](test-msct/_index.md) | What the tests are, how to run them, and how to add test data |
| [Extend msct](extend-msct/_index.md) | Recipes for the common changes, each from the first file to the last check |
| [Preview the documentation site](preview-documentation-site/index.md) | How to preview and build the Hugo site from `docs/`, how it's deployed to GitHub Pages, and how to update the Relearn pin |
