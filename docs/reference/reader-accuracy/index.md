---
title: "Reader accuracy"
linkTitle: "Reader accuracy"
description: "How often each of msct's readers reads a picture right, declines it, or reads it wrong, the six tests in internal/core/domain that produce those counts, and which counts the tests assert."
keywords:
  - msct
  - accuracy
  - readers
  - testing
weight: 1900
---

# Reader accuracy

This page lists the accuracy counts of msct's readers and the tests that produce them.
The readers are checked against drawn and real pictures, counted as read right, declined (nothing read, on purpose), and wrong.

## Accuracy counts

| Reader | Pictures | Read right | Declined | Wrong |
|---|---|---|---|---|
| EXP line, drawn variants | 192 | 118 | 74 | 0 |
| EXP line, hostile pictures (cut, covered, noisy) | 76 | 26 | 50 | 0 |
| Level badge | 153 | 147 | 6 | 0 |
| Mesos box | 87 | 67 | 20 | 0 |
| Digit runs (mesos and potion counts) | 68 | 57 | 11 | 0 |
| Party list | 234 | — | — | 0 |

These are the counts of the tests in `internal/core/domain` (`task test`), and every change to a reader is held to them.
`TestOnTheOwnersGame` also holds the readers against captures of a real game on a 2x Retina display, and the drawn sessions under `testdata/replay/` must come out the same in every build.

A declined picture is a look that read nothing: the trackers carry on from the readings they trusted.
Rates are as good as the readings they come from.
An hour of steady farming gives a steady number; the first minutes don't.

## Wrong stays at zero

The fifth rule of [Change a tunable](../../develop/extend-msct/change-tunable/index.md) is held by numbers.
The wrong column is zero in every row, and it must still be zero after a change.

## Tests behind the counts

The counts table is the output of six tests in `internal/core/domain`.
Run one with `-v` to see its counts.

| Row of the table | Test | File | Pictures |
|---|---|---|---|
| EXP line, drawn variants | `TestExpReaderNeverReadsADamagedBarWrong` | `expreader_test.go` | The six real bars of `testdata/frames/`, shrunk, enlarged, blurred and noised by `variants`, with and without their number |
| EXP line, hostile pictures | `TestExpReaderOnHostilePictures` | `expreader_test.go` | One real bar cut, masked, mirrored and stacked, and noise |
| Level badge | `TestLevelBadgeReadsTheRecordedScenes` | `levelbadge_test.go` | `testdata/synth/badge` |
| Mesos box | `TestMesosBoxReadsTheRecordedScenes` | `mesosbox_test.go` | `testdata/synth/mesos` |
| Digit runs | `TestGlyphRunReadsTheRecordedSlots` | `glyphrun_test.go` | `testdata/synth/glyphs` |
| Party list | `TestPartyBarsOnTheRecordedScenes` | `partybars_test.go` | `testdata/synth/party` |

Every one of them asserts that nothing is read wrong.

Four of them also assert their picture counts: the EXP variants, the badge, the mesos box, and the digit runs ("the scene set changed: write the new counts down here").
So a change that moves a picture from "read right" to "declined" fails until the test and the [Accuracy counts](#accuracy-counts) are brought up to date on purpose.
So does any other change to the scenes.

The hostile pictures' counts and the party list's 234 are logged, not asserted.
The party test asserts more than 200 scenes read, and at most one answer in fifty different from the recorded one.

## Tests behind the sentences

The paragraph under the [Accuracy counts](#accuracy-counts) table names more tests.

- "The drawn sessions must come out the same in every build" is `tools/replay`: `TestReplayIsDeterministic`, and one test per session that holds it to its `expected.json`:
  - `TestReplayOfTheDrawnSessionGivesTheRecordedTotal`
  - `TestReplayOfAWindowAtTwoPixelsPerPoint`
  - `TestReplayOfAPercentOnlySessionThroughALevelUp`
  - `TestReplayOfTheMesosSessionGivesTheHandWorkedTotal`
  - `TestReplayOfTwoMapsGivesTheHandWorkedLog`
  - `TestReplayOfThePartyAndPotionSessionGivesTheHandWorkedLog`
- `TestOnTheOwnersGame` is a live test.

## Related documentation

- [Test suites](../test-suites/index.md): every kind of test, and the tests that need the game.
- [Test data](../test-data/index.md): the pictures these tests read.
- [Change a tunable](../../develop/extend-msct/change-tunable/index.md): the rules for changing a value in `Rules`.

## Source files

- `internal/core/domain/expreader_test.go`: `TestExpReaderNeverReadsADamagedBarWrong`, `TestExpReaderOnHostilePictures`, and `variants`
- `internal/core/domain/levelbadge_test.go`: `TestLevelBadgeReadsTheRecordedScenes`
- `internal/core/domain/mesosbox_test.go`: `TestMesosBoxReadsTheRecordedScenes`
- `internal/core/domain/glyphrun_test.go`: `TestGlyphRunReadsTheRecordedSlots`
- `internal/core/domain/partybars_test.go`: `TestPartyBarsOnTheRecordedScenes`
- `internal/core/domain/live_test.go`: `TestOnTheOwnersGame`
- `tools/replay/*_test.go`: `TestReplayIsDeterministic` and one test per drawn session
