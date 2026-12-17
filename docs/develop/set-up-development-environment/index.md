---
title: "Set up your development environment"
linkTitle: "Set up"
description: "How to set up a Mac to build msct from a fresh clone: the tools to install, why every go command carries the GOOS=darwin prefix, and a first run with a drawn session and with the game."
keywords:
  - msct
  - setup
  - go
  - task
  - goos
weight: 100
---

# Set up your development environment

Set up your Mac before you change anything in msct, so that what you build is the program that can see the game.
This page is for an engineer who's new to the repository.
It covers what to install, the one trap in the Go commands, and a first run with and without the game.

## What you need

| Requirement | Why |
|---|---|
| macOS 14 or later | The capture adapter uses ScreenCaptureKit's `SCScreenshotManager`, which macOS 14 brought (`LSMinimumSystemVersion` in `packaging/Info.plist`) |
| Go 1.27 | The `go` line of `go.mod` |
| The Xcode command line tools (`xcode-select --install`) | cgo: every macOS adapter compiles a small Objective-C shim |
| [Task](https://taskfile.dev) (`brew install go-task`) | The build tool; there is no Makefile |
| `rsvg-convert` (`brew install librsvg`) | Only for `task icon` and `task ico` |
| [Hugo](https://gohugo.io) 0.172.3 or later (`brew install hugo`) | Only for `task docs` and `task docs:build`, which build the documentation site |

The game isn't needed to build, to test, or to replay a drawn session.
It's needed for `task run`, `msct -headless`, `tools/doctor`, and `tools/capture`.

## The `GOOS=darwin` trap

Every `go` command in this repository is written with `GOOS=darwin` in front:

```sh
GOOS=darwin go build ./...
```

The owner's Go env file pins `GOOS=linux`.
On that machine a bare `go build` cross-compiles for Linux, and cross-compiling switches cgo off.
Every macOS adapter is behind `//go:build darwin && cgo`, so all of them drop out of the build, and their `_other.go` stubs are compiled in their place.
The build still passes: nothing tells you that the program you built can see no window.

`GOOS=darwin` restores the native build with `CGO_ENABLED=1`.
On a machine whose Go environment is untouched, the prefix changes nothing (`go env GOOS` says what yours is).
So it's written everywhere: in `Taskfile.yml`, in `tools/arch.sh`, and in every example of these documents.
The tasks put it there for you.

## Check your build with a drawn session

Without the game, the quickest proof that your build works is a drawn session, which needs no game and no permission.

To check your build with a drawn session, follow these steps:

1. Replay the drawn session `session-1x`:

   ```sh
   GOOS=darwin go run ./tools/replay testdata/replay/session-1x
   ```

2. Check the output.
   It prints one line per look and ends with a summary:

   ```text
   summary: frames=41 scale=1 inset_top=28 looks=41 read=41 failed=0 gained=3470 levels=1 deaths=0 elapsed=39s exp_hr=320308 exp=920 pct=0.84 level=31 status="Tracking · Lv 31" mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0 map=- job=-
   ```

## Run msct with the game

msct takes pictures of the game's window, so macOS asks for the Screen Recording permission.
For `task run` and for the tools, the permission belongs to the terminal you start them from, not to msct.
[Grant the Screen Recording permission](../../get-started/grant-screen-recording/index.md) says where to grant it and what a rebuild does to the grant.

To run msct with the game, follow these steps:

1. Open the game and log in.
2. Start msct:

   ```sh
   task run
   ```

3. Watch the card.
   msct says "Looking for the game" until it finds the window, "Reading your EXP bar" until it knows the level, then "Ready".
   With no game, it shows the pill, with **Pick window** and a button to quit.

[Start your first session](../../get-started/start-first-session/index.md) carries on from there.
The program's log is on standard output.
`MSCT_LOG_LEVEL=debug task run` makes it say more; refer to [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md).

## Keep a development copy's data apart

msct keeps its settings and its log in a data folder, and one copy of msct runs per data folder.

To keep a development copy's data apart from your own, follow these steps:

1. Give the development copy another data folder:

   ```sh
   MSCT_DATA_DIR=/some/folder task run
   ```

The variables are in [Configuration](../../reference/configuration/index.md).

## Next steps

- [Make your first verified change](../make-first-change/index.md): from this setup to a change that has passed every check.
- [Code conventions](../conventions/index.md): why the code looks the way it does.
- [Test msct](../test-msct/_index.md): what `task test` runs, and the test data.
- [Development tools](../../reference/tools/_index.md): the tools, each with an example.
- [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md): a wrong or missing reading, step by step.
- [Architecture](../../how-msct-works/architecture/index.md) and the [Glossary](../../reference/glossary/index.md).

## Source files

- `go.mod`: the Go version
- `packaging/Info.plist`: `LSMinimumSystemVersion`
- `Taskfile.yml`: the `GOOS=darwin` prefix on every task
- `tools/arch.sh`
- `cmd/msct/main.go`: the program that `task run` starts
- `tools/replay`: the drawn session replay
