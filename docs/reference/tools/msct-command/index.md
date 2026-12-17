---
title: "msct command-line options"
linkTitle: "msct"
description: "The command-line options of the msct program itself: its three flags, where its output and log go, its exit codes, how a headless run behaves, and how msct.exe prints on Windows."
keywords:
  - msct
  - flags
  - headless
  - command line
weight: 100
---

# msct command-line options

This page lists the flags of the `msct` program, where its output goes, and its exit codes.
It also describes a headless run, which follows a live session in a terminal without the overlay.

## Synopsis

```text
msct [-headless] [-exit-after DURATION] [-accessory]
```

You give the flags to the program itself: `build/msct.app/Contents/MacOS/msct -accessory`, or `msct.exe -accessory` on Windows.

## Flags

msct takes three flags.

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-headless` | bool | false | No overlay and no hotkeys: start the session at once and print one line per look on standard output |
| `-exit-after` | duration | `0` | Stop by itself after this long, as a Go duration (`30s`). Zero, the default, runs until closed |
| `-accessory` | bool | false | Run as an accessory application: no Dock icon and no menu bar on macOS, no taskbar button on Windows |

The overlay needs no flag for the game's window.
It asks for that window's layer itself and sits above it.

## Output

| Mode | Standard output | Standard error |
|---|---|---|
| Overlay | The program's log | Not used for the log |
| `-headless` | One line per look, then the summary | The program's log |

## Exit codes

- `0`: a clean stop, when the overlay closed, on Ctrl-C, on SIGTERM, or when `-exit-after` ran out.
- `1`: the start failed.
  A second copy also exits with 1 and says "msct is already running".

## Output on Windows

`msct.exe` from `task exe` is a GUI program, which Windows starts with no console.
When its standard output or standard error goes nowhere, msct attaches to the console of the terminal it was started from and prints there.
A stream redirected to a file or a pipe is left as it is.
Refer to [Console on Windows](../../../how-msct-works/engine/index.md#console-on-windows) for how.

So `msct.exe -headless` prints its lines in the terminal, but the terminal doesn't wait for a GUI program.
The prompt comes back at once, the lines land after it, and the exit code isn't the terminal's to see.

> [!IMPORTANT]
> A redirect to a file is the reliable way.

```sh
msct.exe -headless -exit-after 2m > looks.txt 2> log.txt
```

A `msct.exe` built without `-H=windowsgui` (plain `go build ./cmd/msct`, or `go run`) is a console program and behaves as on macOS.

## Headless run

`-headless` runs msct without its overlay, over the live game.

```sh
GOOS=darwin go run ./cmd/msct -headless                  # until Ctrl-C
GOOS=darwin go run ./cmd/msct -headless -exit-after 30s
```

- The session starts at once, as nobody is there to press **Start**.
- Every look (1.5 seconds apart, or `MSCT_TICK`) is one line on standard output.
- The program's log goes to standard error, and the last line is a summary.
- After 15 seconds without EXP the session pauses and takes that time back.
  The next gain starts it again.

A headless run is the whole program less the overlay and the hotkeys, so it's a real session.
It takes the single-instance lock, applies the stored settings, and writes the farming log in the data folder.
Give it a data folder of its own to keep it out of your log (`MSCT_DATA_DIR=/some/folder`).

### The headless line

The line has the same shape as the one `tools/replay` prints.
This one is from the drawn session `testdata/replay/session-1x`:

```text
time=12:00:57.000 status="Tracking · Lv 31" exp=720 pct=0.66 level=31 gained=3270 exp_hr=327000 exp_hr_5m=343636 to_level=18m49s elapsed=36s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
```

- A number that isn't known yet is `-`.
- A number worked out from a percentage alone has `~` in front.
- `exp_hr` and `mesos_hr` are the rates over the time counted.
- `exp_hr_5m` and `mesos_hr_5m` are the rates over the last five minutes.
- `net` is the mesos earned less what the priced items used cost.

The format of each field and the `Snapshot` field behind it are in [Headless output](../../headless-output/index.md).

## Related documentation

- [Headless output](../../headless-output/index.md): every field of the headless line and the summary.
- [Configuration](../../configuration/index.md): the environment variables msct reads, such as `MSCT_TICK` and `MSCT_DATA_DIR`.
- [Session replay tool](../replay-tool/index.md): the same lines over a folder of captures.

## Source files

- `cmd/msct/main.go`: the flags
- `internal/headless/printer.go`: the headless line
