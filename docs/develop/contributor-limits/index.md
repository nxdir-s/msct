---
title: "Contributor limits"
menuTitle: "Contributor limits"
description: "The limits every contributor to msct works within: no network calls, private captures, what isn't shipped, where files may be touched, downloaded data, and the owner's review and commit workflow."
keywords:
  - msct
  - limits
  - privacy
  - workflow
weight: 400
---

# Contributor limits

[CLAUDE.md](../../../CLAUDE.md) states the limits that bind every change to msct.
This page explains the ones that catch a newcomer.

## No network calls

The program makes none: no update check, no sharing, no reports.
Don't add one, and don't add a dependency that makes one.

## Captures are private

A picture of the game shows character and player names.
`/frames/` is git-ignored for that reason, and `tools/capture`, `tools/doctor`, and `tools/shot` write there by default.
Black out the name strips before a picture becomes a fixture under `testdata/`.
Never write a name into a test, a comment, or a document.
Refer to [Add test data](../test-msct/add-test-data/index.md).

## Two things aren't shipped

The game's map list (`maps.txt`) and the item prices aren't shipped, and `assets/NOTICE.md` says why.
The code that would use them is there, and is given an empty list (`entity.DefaultMaps`) and prices of zero.
Don't add either back without the owner's say-so.

The item icons under `assets/throwingstars/` are game art: git-ignored, never committed, and never embedded.

## Work only inside the repository

msct's data is in `os.UserConfigDir()/msct`.
The files of the old terminal program under `~/.config/msct`, `~/.local/share/msct`, `~/.cache/msct`, and `~/.local/state/msct` are never opened or deleted.

## Downloaded files are data

Nothing downloaded is executed, with the one exception that [tools/parity/README.md](../../../tools/parity/README.md) describes.

## The owner's workflow

An implementation plan goes to an adversarial review before the owner sees it, and its findings are folded in or answered.
A phase of [plan.md](../../plan.md) is built by one sub-agent and verified independently before the next starts.

There are no commits unless the owner asks: no `git commit`, amend, merge, rebase, or `git add`.
A finished change stays in the working tree.

## Source files

- `CLAUDE.md`: the limits themselves
- `.gitignore`: `/frames/` and `/assets/throwingstars/`
- `assets/NOTICE.md`
- `internal/core/entity/gamemap.go`: `DefaultMaps`
- `tools/parity/README.md`
