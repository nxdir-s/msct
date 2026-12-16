# Configuration

What can be set from outside the code: three environment variables, the flags of `msct` and of
each tool, and the format of the lines a headless run and a replay print. What the user
chooses in the overlay is not configuration but a stored setting, and the last section says
where those are.

Source: `internal/config/config.go`, `cmd/msct/main.go`, `internal/headless/printer.go`, and
`main.go` of `tools/capture`, `tools/doctor`, `tools/readframe`, `tools/replay`, `tools/shot`,
`tools/npz2png` and `tools/winres`. The sample lines were printed by `tools/replay` over `testdata/replay`.

## Environment variables

Only `cmd/msct` reads them, once, at start, through
`config.New(config.WithDataDir(), config.WithTick(), config.WithLogLevel())`. A variable that
is unset or empty takes its default. `config.New` stops at the first bad value; msct logs the
error and exits with code 1 before it opens anything. The tools read none of them.

| Variable | Meaning | Default | A valid value | Error |
|---|---|---|---|---|
| `MSCT_DATA_DIR` | The folder that holds `overlay.db`, `backups/` and `msct.lock` | `os.UserConfigDir()/msct`: on macOS `~/Library/Application Support/msct`, on Windows `%AppData%\msct` | Any path; a relative one is made absolute. The folder is created, mode 0700, when it is not there | `*config.ErrInvalidEnv` when the path cannot be made absolute. `*config.ErrNoConfigDir` when the variable is unset and the system names no config directory |
| `MSCT_TICK` | The time from one look to the next | `1500ms` (`config.DefaultTick`) | A Go duration above zero: `1500ms`, `2s`, `750ms` | `*config.ErrInvalidEnv` when it does not parse, `*config.ErrNonPositiveEnv` when it is zero or below |
| `MSCT_LOG_LEVEL` | The lowest level the program's log writes | `info` | `debug`, `info`, `warn` or `error` in any case, with an offset if wanted (`info+2`): what `slog.Level.UnmarshalText` reads | `*config.ErrInvalidEnv` |

- The tick is the time from the start of one look to the start of the next, so a look that
  takes long shortens the wait; the engine still waits at least `engine.MinPause` (100 ms)
  between two looks. Most parts of a look run on their own slower pace, in seconds, which the
  tick does not change: see [one look](../subsystems/one-look.md).
- After it has read them msct logs one line, "config resolved", with the three values.
- The data folder holds no log file and no pictures: the program's log goes to standard output
  or standard error, and `frames/` is the tools' default output folder under the working
  directory.
- A data folder of your own is how to try msct without touching the owner's log:
  `MSCT_DATA_DIR=/some/folder task run`.

### Variables that only tests read

These are not configuration. They are listed so that nobody sets one by accident: the first
two **write tracked files**.

| Variable | Read by | What setting it does |
|---|---|---|
| `MSCT_WRITE_GOLDEN=1` | `TestPotionIconsAreUnchanged` | Overwrites `testdata/golden/potion_icons.json` |
| `MSCT_WRITE_STARS=1` | `TestStarTableMatchesTheFixtures` | Overwrites `assets/star_table.json`, an asset embedded in the program |
| `MSCT_TEST_CLIPBOARD=1` | `adapters/appkit` and `adapters/win32` tests | Lets a test overwrite the clipboard |
| `MSCT_TEST_OPEN=1` | `adapters/appkit` and `adapters/win32` tests | Lets a test open a Finder or an Explorer window |
| `MSCT_TEST_ALERT=1` | `adapters/win32` tests | Lets a test show a message box, which closes by itself |
| `MSCT_OVERLAY_SMOKE`, `MSCT_LOCKFILE_HELPER_DIR` | The overlay, `adapters/appkit` and `adapters/lockfile` tests | Set by a test for the child process it starts. Never set by hand |

When to use the first two, and how to check what they wrote, is in
[testing](../guides/testing.md).

## msct

```
msct [-headless] [-exit-after DURATION] [-accessory]
```

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-headless` | bool | false | No overlay and no hotkeys: start the session at once and print one line per look |
| `-exit-after` | duration | `0` | Stop by itself after this long. Zero: run until closed |
| `-accessory` | bool | false | Run as an accessory application: no Dock icon or menu bar on macOS, no taskbar button on Windows |

Where the output goes:

| Mode | Standard output | Standard error |
|---|---|---|
| Overlay | The program's log | Not used for the log |
| `-headless` | One line per look, then the summary | The program's log |

The exit code is 0 after a clean stop (the overlay closed, Ctrl-C, SIGTERM, or `-exit-after`
running out) and 1 when the start failed. A second copy exits with 1 and says "msct is
already running".

### Output on Windows

`msct.exe` from `task exe` is a GUI program, which Windows starts with no console. When its
standard output or standard error goes nowhere, msct attaches to the console of the terminal
it was started from and prints there; a stream redirected to a file or a pipe is left as it is
([the console on Windows](../subsystems/engine.md#the-console-on-windows)). So
`msct.exe -headless` prints its lines in the terminal, but the terminal does not wait for a GUI
program: the prompt comes back at once, the lines land after it, and the exit code is not the
terminal's to see. **A redirect to a file is the reliable way**:

```
msct.exe -headless -exit-after 2m > looks.txt 2> log.txt
```

A `msct.exe` built without `-H=windowsgui` (plain `go build ./cmd/msct`, or `go run`) is a
console program and behaves as on macOS.

## The tools

The tools take flags and read no `MSCT_` variable. What each tool is for, with worked
examples, is in [dev tools](../guides/dev-tools.md); the tables here are the flags and
nothing else. Every tool exits with 1 on an error. On a flag it does not know,
`tools/readframe` and `tools/replay` exit with 1 as well (`*ErrUsage`); the other five print
the `flag` package's usage and exit with 2.

### tools/capture

```
GOOS=darwin go run ./tools/capture [flags]
go run ./tools/capture [flags]          # on Windows
```

On Windows each PNG is the game's client area, through GDI, as msct takes it.

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-o` | string | `frames` | The folder to write the PNGs to |
| `-every` | duration | `1500ms` | The time between two frames |
| `-n` | int | `20` | The number of frames to take. Zero: until interrupted |
| `-resolution` | string | `best` | macOS only: `best` (the display's backing pixels) or `nominal` (one pixel per point). Anything else: `*ErrBadFlag`. On Windows it is ignored, and says so |
| `-window` | uint | `0` | A window id to capture instead of the one the rule picks |

### tools/doctor

```
GOOS=darwin go run ./tools/doctor [flags]
go run ./tools/doctor [flags]           # on Windows
```

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-o` | string | empty | The PNG to save the capture as. Empty: `frames/doctor-<time>.png`. On Windows it is the client area's, and the whole window's goes beside it as `<name>-window.png` |
| `-n` | int | `20` | The number of captures to time (on Windows, of each of the two kinds) |
| `-resolution` | string | `best` | macOS only: `best` or `nominal`, as for `tools/capture` |
| `-legacy` | bool | false | macOS only: capture with `CGWindowListCreateImage` instead of ScreenCaptureKit |
| `-window` | uint | `0` | A window id to take for the game instead of the one the rule picks |
| `-all` | bool | false | List every window, not only those named like the game |
| `-request` | bool | false | macOS only: ask for the Screen Recording permission when it is missing |
| `-no-capture` | bool | false | Stop after the window list |
| `-ocr` | string | empty | `X,Y,W,H` in capture pixels: read that line of text at 36, 48 and 60 px, with Vision on macOS and Windows.Media.Ocr on Windows. A value that is not four numbers: `*ErrBadFlag` |

On Windows a macOS-only flag that is given is ignored, and the doctor says so first.

### tools/readframe

```
GOOS=darwin go run ./tools/readframe [flags] FILE...
```

Flags may stand anywhere among the files. At least one file is needed.

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-debug` | string | empty | Write the line with its boxes to this PNG |
| `-inset-top` | int | `0` | Rows of title bar to cut off the top of each picture. Not negative |
| `-bands` | bool | false | Cut off the black bands above and below a full-screen game's picture |
| `-no-thin` | bool | false | Read a picture whose pixels are repeated as it is, not thinned to the game's own pixels |
| `-runs` | int | `1` | Times to repeat the look for the timing. At least 1 |
| `-filtered` | bool | false | Take the game's filter for on, whatever the probe says |
| `-vision` | bool | false | Read the map name and the class with macOS's Vision |
| `-text-debug` | string | empty | Write the map's info box and the class word, as they are shown to Vision, into this folder |

A bad command line is `*ErrUsage`, whose text ends with the usage line.

### tools/replay

```
GOOS=darwin go run ./tools/replay [flags] DIR
```

Exactly one folder of frames. Flags may stand before or after it.

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-inset-top` | int | `-1` | Pixel rows of title bar to cut off each picture. `-1`: measured. `0`: the pictures are the client area already |
| `-scale` | float | `0` | Pixels per point of the captured window. Zero: found by trying 1, 2 and 3 |
| `-limit` | int | `0` | Replay only the first N pictures. Zero: all |
| `-text` | string | empty | The recorded answers of the text recognizer. Empty: `text.json` in DIR, when it is there |
| `-record-text` | bool | false | Ask Vision about the pictures the answers file does not know, and write the file. macOS only |
| `-potion-table` | string | empty | The quick slots' items. Empty: the shipped `assets/potion_table.json` |
| `-save-at` | seconds | not set | Press "Save to log", then Start, at the first look this many seconds into the frames. Zero or more |
| `-price` | `ITEM=MESOS` | none | An item's price. Repeat it for more items. A whole number, zero or more |

A replay logs at `warn` on standard error, keeps its database in a temporary folder that it
removes, and has no stored settings: items and throwing stars are counted, with no prices but
those of `-price`.

### tools/shot

```
GOOS=darwin go run ./tools/shot [flags]
```

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-out` | string | `frames/shots` | The folder the pictures are written to |
| `-settle` | int | `40` | Ticks to wait after each step before its picture is taken |
| `-offscreen` | bool | false | Paint each picture in the overlay itself instead of capturing its window |

### tools/npz2png

```
GOOS=darwin go run ./tools/npz2png [flags] FILE.npz...
```

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-o` | string | empty | The folder to write the PNGs to. Empty: next to each `.npz` |
| `-bgr` | bool | false | 3- and 4-channel arrays are stored B, G, R(, A) |

Without a file it prints its usage and exits with 2.

### tools/winres

```
GOOS=darwin go run ./tools/winres -ico OUT.ico PNG|DIR...
GOOS=darwin go run ./tools/winres -icon ICO|PNG|DIR -manifest FILE -version X.Y.Z -o OUT.syso
GOOS=darwin go run ./tools/winres -check EXE
```

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-ico` | string | empty | Write a `.ico` here from the PNG files and folders given as arguments |
| `-icon` | string | empty | The icon to put in the `.syso`: a `.ico`, one PNG, or a folder of PNGs |
| `-manifest` | string | empty | The application manifest to put in the `.syso` |
| `-version` | string | empty | The version resource's version: one to four numbers of 0 to 65535 joined by dots, a leading `v` dropped (`0.9.0`) |
| `-o` | string | empty | The `.syso` to write; needs `-icon`, `-manifest` and `-version` |
| `-check` | string | empty | Read the icon, the version and the manifest out of a linked exe, print them, and fail when one is missing or malformed |

Exactly one of `-ico`, `-o` and `-check` is given; anything else prints the usage and exits
with 2. `task exe` passes `VERSION` (0.9.0 unless given) as `-version`.

`tools/parity` is Python scripts and `tools/arch.sh` a shell script; neither is a Go program
with flags. Both are described in [dev tools](../guides/dev-tools.md).

## The headless line

`msct -headless` and `tools/replay` print one line per look, made by `headless.Line` from the
snapshot the look published. A look that published nothing prints nothing. The fields are
`name=value` pairs, separated by one space, always all 23 and always in this order:

| # | Field | Format | From `Snapshot` |
|---|---|---|---|
| 1 | `time` | `15:04:05.000`, the engine clock's time of the look | (the look) |
| 2 | `status` | Quoted text | `Status` |
| 3 | `exp` | A whole number | `Exp` |
| 4 | `pct` | Two decimals | `Percent` |
| 5 | `level` | A whole number | `Level` |
| 6 | `gained` | A whole number | `ExpGained` |
| 7 | `exp_hr` | A whole number: the rate over the time counted | `ExpPerHour` |
| 8 | `exp_hr_5m` | A whole number: the rate over the last five minutes | `ExpPerHourRecent` |
| 9 | `to_level` | A Go duration, rounded to the second | `ToLevel` |
| 10 | `elapsed` | A Go duration, rounded to 100 ms | `Elapsed` |
| 11 | `detail` | Quoted text. A line break in it is written `\n` | `Detail` |
| 12 | `mesos` | A whole number | `Mesos` |
| 13 | `mesos_gained` | A whole number | `MesosGained` |
| 14 | `mesos_hr` | A whole number: the rate over the session | `MesosPerHour` |
| 15 | `mesos_hr_5m` | A whole number: the rate over the last five minutes | `MesosPerHourRecent` |
| 16 | `mesos_left_out` | `+in/-out`: mesos received and spent without being earned | `MesosLeftIn`, `MesosLeftOut` |
| 17 | `window` | `shop`, `storage` or `trade` | `Window` |
| 18 | `map` | Quoted text | `Map` |
| 19 | `job` | Quoted text | `Job` |
| 20 | `party` | A whole number | `Party` |
| 21 | `potion_cost` | A whole number | `PotionCost` |
| 22 | `potions` | Quoted text: `"Item xN, Item xN"` | `Potions` |
| 23 | `net` | A whole number, which may be negative: the mesos earned less the cost of the priced items used, and the mesos earned alone while none was or items are not counted | `Net` |

Two marks:

| Mark | Meaning | Where it can stand |
|---|---|---|
| `-` | Not known, or nothing | `exp` and `pct` until a bar was read. `level` while unknown. The four rates until their `...Known` flag. `to_level` while unknown. `mesos` until the box was read. `window` with none open. `map` and `job` until read. `party` until read. `potion_cost` and `potions` while items are not counted, and `potions` while none was used. `net` until `NetKnown` |
| `~` in front | An estimate | `exp` on a percent-only bar. `gained` when some of the EXP was estimated and it is not zero. `level` when it was typed in or carried over. `party` while the list cannot be read and the size is the one of a moment ago |

`~` is the overlay's "≈" in plain ASCII. The flags behind both marks are in
[the data model](data-model.md).

After 15 seconds without an EXP gain (the stored "pause after" setting; in a replay
`Rules.Session.GapSeconds`) the session pauses and takes that time back: `elapsed` goes
back to the last gain. The next gain starts it again.

A first look, a look after the level was found, and the last look, from
`testdata/replay/session-1x`:

```
time=12:00:00.000 status="Reading your EXP bar" exp=93000 pct=97.17 level=- gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail="Found your EXP bar. Working out your level..." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=- potion_cost=0 potions=- net=-
time=12:00:03.000 status="Tracking · Lv 30" exp=93120 pct=97.30 level=30 gained=120 exp_hr=- exp_hr_5m=- to_level=- elapsed=3s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
time=12:01:00.000 status="Tracking · Lv 31" exp=920 pct=0.84 level=31 gained=3470 exp_hr=320308 exp_hr_5m=335000 to_level=19m16s elapsed=39s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
```

Mesos, with a shop window open and then with what it took left out
(`testdata/replay/mesos-1x`):

```
time=12:00:22.500 status="Tracking · Lv 30" exp=41400 pct=43.26 level=30 gained=1400 exp_hr=224000 exp_hr_5m=- to_level=14m33s elapsed=22.5s detail="Tracking your EXP.\nNPC shop window open." mesos=52450 mesos_gained=450 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=shop map=- job=- party=1 potion_cost=0 potions=- net=450
time=12:00:45.000 status="Tracking · Lv 30" exp=42900 pct=44.82 level=30 gained=2900 exp_hr=232000 exp_hr_5m=240000 to_level=13m12s elapsed=45s detail="Tracking your EXP.\nLeft out -3,000 mesos (the NPC shop, not earned)." mesos=49900 mesos_gained=900 mesos_hr=98182 mesos_hr_5m=- mesos_left_out=+0/-3000 window=- map=- job=- party=1 potion_cost=0 potions=- net=900
```

An estimate from a percent-only bar (`testdata/replay/percent-1x`), and a held party size
with items used (`testdata/replay/party-potions-1x` with
`-potion-table testdata/synth/potions/table.json`, `-price 'Red Potion=7'` and
`-price 'Blue Potion=20'`: items and prices made up for the test):

```
time=12:00:07.500 status="Tracking · Lv 30" exp=~95126 pct=99.40 level=30 gained=~383 exp_hr=- exp_hr_5m=- to_level=- elapsed=7.5s detail="Tracking your EXP. Estimated from the % (the bar shows no number; your level was read from the badge)." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
time=12:07:30.000 status="Tracking · Lv 30" exp=64400 pct=67.29 level=30 gained=4300 exp_hr=36000 exp_hr_5m=36000 to_level=52m10s elapsed=7m10s detail="Tracking your EXP.\nCan't see the party list: party size kept at 3." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=~3 potion_cost=156 potions="Blue Potion x5, Red Potion x8" net=-
```

## The summary line

After the last look both programs print one line that starts `summary: `. msct prints the
fields of `headless.Summary`; a replay puts three of its own in front.

| Field | Meaning |
|---|---|
| `frames`, `scale`, `inset_top` | Replay only: the pictures replayed, the pixels per point found or given, and the rows cut off the top |
| `looks` | The looks taken |
| `read` | The looks that ended with an EXP reading on the board |
| `failed` | The looks that ended with an error worth logging. A line that could not be written is logged but not counted |
| `gained`, `levels`, `deaths` | `ExpGained` (with `~` as above), `LevelsGained`, `Deaths` |
| `elapsed` | `Elapsed`, rounded to the millisecond |
| `exp_hr`, `exp`, `pct`, `level`, `status` | As in the line |
| `mesos`, `mesos_gained`, `mesos_hr`, `mesos_left_out`, `map`, `job` | As in the line |

When no snapshot was ever published the summary ends after `failed`. The fields from `gained`
on are those of the last snapshot published.

```
summary: frames=41 scale=1 inset_top=28 looks=41 read=41 failed=0 gained=3470 levels=1 deaths=0 elapsed=39s exp_hr=320308 exp=920 pct=0.84 level=31 status="Tracking · Lv 31" mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0 map=- job=-
```

## The replay's extra lines

| Line | When | Fields |
|---|---|---|
| `save:` | Among the looks, at the look where `-save-at` pressed "Save to log" | `at`: seconds into the frames. `note`: what the log said of the save |
| `entry:` | After the summary, one per line of the log the replay ended with, the oldest first | `date`, `map`, `level`, `job`, `party`, `exp` (with `~` when estimated), `seconds`, `mesos` |
| `text:` | Last, when the replay had an answers file (or `-record-text`) | `asked`: the pictures the readers showed the recognizer. `missed`: those the file did not know. `added`: those `-record-text` asked Vision about |

From `testdata/replay/maps-1x` with `-save-at 200` (the map names are made up for the test):

```
save: at=200.0s note="Saved to the log. Press Start to track again."
entry: date=2026-01-01 map="Quiet Glade" level=30 job="Bandit" party=1 exp=1600 seconds=160.0 mesos=0
entry: date=2026-01-01 map="Old Stone Bridge" level=30 job="Bandit" party=1 exp=3800 seconds=380.0 mesos=0
text: asked=102 missed=0 added=0
```

## What is not configuration

| Thing | Where it lives | Page |
|---|---|---|
| What the user chooses in the overlay: opacity, size, hotkeys, the pause after no EXP, the picked window, the selected area, item prices | `entity.Settings`, stored in `overlay.db` through `domain.Settings` | [data model](data-model.md), [database](database.md) |
| The thresholds the readers and trackers decide by | `domain.Rules`, in the code | [tunables](tunables.md) |
| The fonts, shapes and item tables | `assets/`, embedded in the binary | [data model](data-model.md) |
| The build: `GOOS=darwin`, cgo, the tasks | `Taskfile.yml` | [getting started](../guides/getting-started.md) |

msct has no configuration file, and it makes no network calls, so there is nothing of that
kind to configure.

## See also

- [Dev tools](../guides/dev-tools.md): what each tool is for, with examples.
- [Debugging](../guides/debugging.md): using the log level and the headless line.
- [Testing](../guides/testing.md): the variables that make a test write.
- [Database](database.md): the data folder and the stored keys.
- [Data model](data-model.md): the snapshot fields behind the headless line.
