---
title: "Development tools"
linkTitle: "Tools"
description: "The development tools around msct: msct -headless, the seven Go tools under tools/, tools/parity, and tools/arch.sh, with which tool answers which question and how the Go tools exit."
keywords:
  - msct
  - tools
  - flags
  - headless
weight: 1500
---

# Development tools

These pages cover each development tool: `msct -headless`, the seven Go tools under `tools/`, `tools/parity`, and `tools/arch.sh`.
They're for anyone who wants to look at what msct sees without the overlay, to reproduce a session, or to check a change to a reader or a layout.
Each tool's page lists its flags with worked examples, [Configuration](../configuration/index.md) lists the environment variables, and [Headless output](../headless-output/index.md) explains every field of the headless line.

| Page | What you get from it |
|---|---|
| [msct command-line options](msct-command/index.md) | The three flags of `msct` itself, its output and log, its exit codes, and `msct.exe` on Windows |
| [Window and capture doctor](doctor-tool/index.md) | `tools/doctor`: the permission, every candidate game window, the window msct picks, and a timed capture |
| [Frame capture tool](capture-tool/index.md) | `tools/capture`: harvesting PNG frames of the game for replays and fixtures |
| [Single-frame reader tool](readframe-tool/index.md) | `tools/readframe`: every reader run on one picture, with JSON output and debug pictures |
| [Session replay tool](replay-tool/index.md) | `tools/replay`: a folder of frames run through the whole program, deterministically |
| [Overlay screenshot tool](shot-tool/index.md) | `tools/shot`: a PNG of every view of the card and panels, without the game |
| [NPZ to PNG converter](npz2png-tool/index.md) | `tools/npz2png`: the arrays of a NumPy `.npz` file as lossless PNGs |
| [Windows resource tool](winres-tool/index.md) | `tools/winres`: the icon, version, and manifest of `msct.exe`, written and checked |

## Which tool for what

| Tool | Page | Use it to | Needs the game | Needs Screen Recording | Writes |
|---|---|---|---|---|---|
| `msct -headless` | [msct](msct-command/index.md) | Follow a live session in a terminal | yes | yes | The log in the data folder |
| `tools/doctor` | [doctor](doctor-tool/index.md) | See which window msct picks and what a capture of it is like | yes | for the capture | One PNG under `frames/` (two on Windows) |
| `tools/capture` | [capture](capture-tool/index.md) | Harvest frames of the game | yes | yes | PNGs under `frames/` |
| `tools/readframe` | [readframe](readframe-tool/index.md) | Run every reader on one picture | no | no | Nothing, or debug pictures where you say |
| `tools/replay` | [replay](replay-tool/index.md) | Run a folder of captures through the whole program | no | no | Nothing (`text.json` with `-record-text`) |
| `tools/shot` | [shot](shot-tool/index.md) | Take a picture of every view of the overlay | no | yes, unless `-offscreen` | PNGs under `frames/shots/` |
| `tools/npz2png` | [npz2png](npz2png-tool/index.md) | Turn a NumPy array file into PNGs | no | no | PNGs beside the `.npz` |
| `tools/winres` | [winres](winres-tool/index.md) | Write `msct.exe`'s icon, version and manifest, and check them in the exe | no | no | A `.ico` or a `.syso` where you say |
| `tools/arch.sh` | [Dependency rule](../dependency-rule/index.md) | Check the dependency rule | no | no | Nothing |

The permission belongs to the terminal the tool runs in (**System Settings** > **Privacy & Security** > **Screen & System Audio Recording**).
A grant reaches only processes started after it.

> [!IMPORTANT]
> Captures of the game show character and player names.
> Everything that writes one writes under `./frames/` by default, which is git-ignored.
> Keep it there, and black out the name strips before a picture becomes a fixture under `testdata/`.

## Flags and exit codes

The tools take flags and read no `MSCT_` variable.
Every tool exits with 1 on an error.
On a flag it doesn't know, `tools/readframe` and `tools/replay` exit with 1 as well (`*ErrUsage`).
The other five print the `flag` package's usage and exit with 2.

`tools/parity` is Python scripts and `tools/arch.sh` a shell script; neither is a Go program with flags.

## tools/parity

`tools/parity` is dev-only Python that recorded the test data under `testdata/golden/` and `testdata/synth/` and drew the sessions under `testdata/replay/`.
It's no part of the build, of `task`, or of any test, and running it is rarely needed.
[Test data](../test-data/index.md) summarises what it wrote.

> [!CAUTION]
> Some of its scripts run the pinned reference's test-scene generators and reader functions.
> That's allowed only under the conditions in [tools/parity/README.md](../../../tools/parity/README.md).
> Read that file before you run anything in the folder.

## Related documentation

- [Configuration](../configuration/index.md): the environment variables.
- [Headless output](../headless-output/index.md): the fields of the headless line.
- [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md): the tools in the order a wrong reading calls for them.
- [Test msct](../../develop/test-msct/_index.md) and [Test data](../test-data/index.md): the test data, and the tests that run the tools' own code.
- [Set up your development environment](../../develop/set-up-development-environment/index.md) and [Task targets](../task-targets/index.md): the GOOS trap and the tasks.
- [Add test data](../../develop/test-msct/add-test-data/index.md): from a capture to a fixture.
