---
title: "Headless output"
linkTitle: "Headless output"
description: "The lines msct -headless and tools/replay print on standard output: the 23-field headless line for each look, the summary line, and the replay's extra save, entry, and text lines."
keywords:
  - msct
  - headless
  - replay
  - output
weight: 1300
---

# Headless output

This page lists the lines that `msct -headless` and `tools/replay` print: one line per look, a summary line after the last look, and the replay's extra lines.
The sample lines were printed by `tools/replay` over `testdata/replay`.

## The headless line

`msct -headless` and `tools/replay` print one line per look, made by `headless.Line` from the snapshot the look published.
A look that published nothing prints nothing.
The fields are `name=value` pairs, separated by one space, always all 23 and always in this order:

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

There are two marks:

| Mark | Meaning | Where it can stand |
|---|---|---|
| `-` | Not known, or nothing | `exp` and `pct` until a bar was read. `level` while unknown. The four rates until their `...Known` flag. `to_level` while unknown. `mesos` until the box was read. `window` with none open. `map` and `job` until read. `party` until read. `potion_cost` and `potions` while items are not counted, and `potions` while none was used. `net` until `NetKnown` |
| `~` in front | An estimate | `exp` on a percent-only bar. `gained` when some of the EXP was estimated and it is not zero. `level` when it was typed in or carried over. `party` while the list cannot be read and the size is the one of a moment ago |

`~` is the overlay's "≈" in plain ASCII.
The flags behind both marks are in [Flags a caller must check](../data-model/index.md#flags-a-caller-must-check).

After 15 seconds without an EXP gain (the stored "pause after" setting; in a replay `Rules.Session.GapSeconds`) the session pauses and takes that time back.
`elapsed` goes back to the last gain.
The next gain starts it again.

### Sample lines

A first look, a look after the level was found, and the last look, from `testdata/replay/session-1x`:

```text
time=12:00:00.000 status="Reading your EXP bar" exp=93000 pct=97.17 level=- gained=0 exp_hr=- exp_hr_5m=- to_level=- elapsed=0s detail="Found your EXP bar. Working out your level..." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=- potion_cost=0 potions=- net=-
time=12:00:03.000 status="Tracking · Lv 30" exp=93120 pct=97.30 level=30 gained=120 exp_hr=- exp_hr_5m=- to_level=- elapsed=3s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
time=12:01:00.000 status="Tracking · Lv 31" exp=920 pct=0.84 level=31 gained=3470 exp_hr=320308 exp_hr_5m=335000 to_level=19m16s elapsed=39s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
```

Mesos, with a shop window open and then with what it took left out (`testdata/replay/mesos-1x`):

```text
time=12:00:22.500 status="Tracking · Lv 30" exp=41400 pct=43.26 level=30 gained=1400 exp_hr=224000 exp_hr_5m=- to_level=14m33s elapsed=22.5s detail="Tracking your EXP.\nNPC shop window open." mesos=52450 mesos_gained=450 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=shop map=- job=- party=1 potion_cost=0 potions=- net=450
time=12:00:45.000 status="Tracking · Lv 30" exp=42900 pct=44.82 level=30 gained=2900 exp_hr=232000 exp_hr_5m=240000 to_level=13m12s elapsed=45s detail="Tracking your EXP.\nLeft out -3,000 mesos (the NPC shop, not earned)." mesos=49900 mesos_gained=900 mesos_hr=98182 mesos_hr_5m=- mesos_left_out=+0/-3000 window=- map=- job=- party=1 potion_cost=0 potions=- net=900
```

An estimate from a percent-only bar (`testdata/replay/percent-1x`), and a held party size with items used.
The second comes from `testdata/replay/party-potions-1x` with `-potion-table testdata/synth/potions/table.json`, `-price 'Red Potion=7'` and `-price 'Blue Potion=20'`: items and prices made up for the test.

```text
time=12:00:07.500 status="Tracking · Lv 30" exp=~95126 pct=99.40 level=30 gained=~383 exp_hr=- exp_hr_5m=- to_level=- elapsed=7.5s detail="Tracking your EXP. Estimated from the % (the bar shows no number; your level was read from the badge)." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
time=12:07:30.000 status="Tracking · Lv 30" exp=64400 pct=67.29 level=30 gained=4300 exp_hr=36000 exp_hr_5m=36000 to_level=52m10s elapsed=7m10s detail="Tracking your EXP.\nCan't see the party list: party size kept at 3." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=~3 potion_cost=156 potions="Blue Potion x5, Red Potion x8" net=-
```

## The summary line

After the last look both programs print one line that starts `summary: `.
msct prints the fields of `headless.Summary`; a replay puts three of its own in front.

| Field | Meaning |
|---|---|
| `frames`, `scale`, `inset_top` | Replay only: the pictures replayed, the pixels per point found or given, and the rows cut off the top |
| `looks` | The looks taken |
| `read` | The looks that ended with an EXP reading on the board |
| `failed` | The looks that ended with an error worth logging. A line that could not be written is logged but not counted |
| `gained`, `levels`, `deaths` | `ExpGained` (with `~` as in the line), `LevelsGained`, `Deaths` |
| `elapsed` | `Elapsed`, rounded to the millisecond |
| `exp_hr`, `exp`, `pct`, `level`, `status` | As in the line |
| `mesos`, `mesos_gained`, `mesos_hr`, `mesos_left_out`, `map`, `job` | As in the line |

When no snapshot was ever published the summary ends after `failed`.
The fields from `gained` on are those of the last snapshot published.

```text
summary: frames=41 scale=1 inset_top=28 looks=41 read=41 failed=0 gained=3470 levels=1 deaths=0 elapsed=39s exp_hr=320308 exp=920 pct=0.84 level=31 status="Tracking · Lv 31" mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0 map=- job=-
```

## The replay's extra lines

| Line | When | Fields |
|---|---|---|
| `save:` | Among the looks, at the look where `-save-at` pressed "Save to log" | `at`: seconds into the frames. `note`: what the log said of the save |
| `entry:` | After the summary, one per line of the log the replay ended with, the oldest first | `date`, `map`, `level`, `job`, `party`, `exp` (with `~` when estimated), `seconds`, `mesos` |
| `text:` | Last, when the replay had an answers file (or `-record-text`) | `asked`: the pictures the readers showed the recognizer. `missed`: those the file did not know. `added`: those `-record-text` asked Vision about |

From `testdata/replay/maps-1x` with `-save-at 200` (the map names are made up for the test):

```text
save: at=200.0s note="Saved to the log. Press Start to track again."
entry: date=2026-01-01 map="Quiet Glade" level=30 job="Bandit" party=1 exp=1600 seconds=160.0 mesos=0
entry: date=2026-01-01 map="Old Stone Bridge" level=30 job="Bandit" party=1 exp=3800 seconds=380.0 mesos=0
text: asked=102 missed=0 added=0
```

## Related documentation

- [msct command-line options](../tools/msct-command/index.md): `-headless` and where its output goes.
- [Session replay tool](../tools/replay-tool/index.md): the replay's flags, such as `-save-at`, `-price` and `-record-text`.
- [Data model](../data-model/index.md): the snapshot fields behind the headless line.
- [Configuration](../configuration/index.md): the environment variables, such as `MSCT_TICK`.

## Source files

- `internal/headless/printer.go`: `headless.Line`, `headless.Summary`
- `cmd/msct/main.go`
- `tools/replay/main.go`
- `testdata/replay`: the sessions the sample lines come from
