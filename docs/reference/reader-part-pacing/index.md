---
title: "Reader part pacing"
menuTitle: "Pacing"
description: "How often msct runs each reader part of Screen during a look, when a part is skipped, the Rules fields that set each pace, and the tests and benchmarks that hold the paces."
keywords:
  - msct
  - pacing
  - screen
  - rules
  - reader
weight: 800
---

# Reader part pacing

This page lists how often `Screen` runs each reader part, the conditions a part waits for, and the `Rules` fields that set its pace.
What each part does is in [One look](../../how-msct-works/one-look/index.md).

## How the paces work

A look every 1.5 seconds must stay cheap, so only the EXP line is read at every look.
Every other part has a due time and runs at the first look at or after it.
With the default tick, "every 2 s" is in practice every second look.

Every number in the following table is the value in `DefaultRules()`.
The fields are in `Rules.Screen` unless the table says otherwise.

## Paces

| Part | How often | Runs only when | Fields |
|---|---|---|---|
| `PartExp` | Every look, at the remembered spot. After 3 looks in a row that did not read it there: the bottom 22% of the frame. When the strip has no line: the whole frame, at most every 10 s | Always. With a selected area, only inside it | `MissesToSearch`, `Rules.Layout.SearchStrip`, `WholeSearchSeconds` |
| `PartExp`, by shape | The spot it read last and the expected spots: at every such look. The bottom strip: at most every 10 s, and while the colour finder sees no bar at all, every 15 s | The colour finder gave no number that fits the EXP table | `ShapeStripSeconds`, `ShapeSearchSeconds` |
| `PartFilter` | Asked at every look; one probe every 2 s. No probe where the interface is drawn 1:1 or UI Size is Ideal | Not while the last EXP line read had a `FrameErr` | `Rules.Filter.EverySeconds`, `Rules.Filter.MinScale` |
| `PartName` | Every 5 s | An EXP line was read (the anchor), without a `FrameErr` | `NameSeconds` |
| `PartLevel` | 1.5 s after a level seen once, 30 s after one seen twice. After a failed read 2 s, from the third failure in a row 5 s, from the sixth 30 s | The bar shows only its percentage at this look; the anchor, no `FrameErr` | `LevelConfirmSeconds`, `LevelRecheckSeconds`, `LevelRetrySeconds`, `LevelRetrySlowSeconds`, `LevelRestSeconds`, `LevelFailsSlow`, `LevelFailsRest` |
| `PartMesos` | The whole frame every 2 s while no box is known, every 4 s while one is, every 1 s while a money window is open (it counts as open for 4 s after it was last seen). Between scans the part round the box, at every look | No `FrameErr` at this look or at the last EXP line. In a trade the box is not read | `MesosSearchSeconds`, `MesosScanSeconds`, `MoneyScanSeconds`, `MoneyGraceSeconds` |
| `PartStars` | At most every 1 s | The mesos part read the inventory's own box at this look (`Rules.Stars.LineWidth`, 144) and no money window is open | `StarsSeconds` |
| `PartMap` | The print of the box's text at every look. The search for the box every 3 s while it is not known (1 s once the name has been out of sight for 3 s, and 1 s after the text changed). The name is read when the print changed, and again after 5 s (2 s while out of sight) while it gave none | The anchor, no `FrameErr` | `MapSearchSeconds`, `MapSearchHiddenSeconds`, `MapHiddenSeconds`, `MapChangedSeconds`, `MapReadSeconds`, `MapReadHiddenSeconds` |
| `PartJob` | 60 s after the class was read, 10 s after a try that gave none | The anchor, no `FrameErr` | `JobSeconds`, `JobRetrySeconds` |
| `PartParty` | At the mesos scan's pace: 2 s, 4 s with a mesos box known, 1 s with a money window open | The anchor, no `FrameErr` | `MesosSearchSeconds`, `MesosScanSeconds`, `MoneyScanSeconds` |
| `PartPotion` | Every 3 s, 9 s after a look that saw no bar | The anchor, no `FrameErr` | `PotionSeconds`, `PotionNoBarSeconds` |

## Why the paces differ

A search of the whole frame is the dear part of a look, and a read at a known place is nearly free.
The two text parts ask the text recognizer, which is slow, so they're never read at every look (`TestScreenMapAndJobNeverReadAtEveryLook`).
`BenchmarkScreenLook` and `BenchmarkMesosSearch` measure the costs themselves.

## Tests and benchmarks

| Test | File |
|---|---|
| `TestScreenSearchesAgainAfterThreeMisses` | `internal/core/domain/screen_test.go` |
| `TestScreenSearchesTheWholeFrameAtMostEveryTenSeconds` | `internal/core/domain/screen_test.go` |
| `TestScreenSearchesTheStripByShapeNowAndThen` | `internal/core/domain/screen_parts_test.go` |
| `TestScreenPicturesTheNameRowEveryFiveSeconds` | `internal/core/domain/screen_parts_test.go` |
| `TestScreenBacksOffABadgeThatDoesNotRead` | `internal/core/domain/screen_parts_test.go` |
| `TestScreenReadsTheMesosAtItsPace` | `internal/core/domain/screen_mesos_test.go` |
| `TestScreenMapSearchesForTheBoxEveryThreeSeconds` | `internal/core/domain/screen_map_test.go` |
| `TestScreenJobIsReadOnceAMinute` | `internal/core/domain/screen_map_test.go` |
| `TestScreenLooksAtThePartyAndThePotionsAtTheirPace` | `internal/core/domain/screen_party_test.go` |
| `TestScreenMapAndJobNeverReadAtEveryLook` | `internal/core/domain/screen_map_test.go` |
| `BenchmarkScreenLook` | `internal/core/domain/screen_bench_test.go` |
| `BenchmarkMesosSearch` | `internal/core/domain/screen_bench_test.go` |

## Related documentation

- [One look](../../how-msct-works/one-look/index.md): the parts, what `Screen` remembers, and what happens when a part breaks.
- [Tunables](../tunables/index.md): every field of `Rules`.

## Source files

- `internal/core/domain/screen.go`
- `internal/core/domain/rules.go`: `ScreenRules`
- `internal/core/domain/screen_test.go`
- `internal/core/domain/screen_parts_test.go`
- `internal/core/domain/screen_mesos_test.go`
- `internal/core/domain/screen_map_test.go`
- `internal/core/domain/screen_party_test.go`
- `internal/core/domain/screen_bench_test.go`
