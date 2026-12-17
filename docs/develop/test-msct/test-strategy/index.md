---
title: "Test strategy"
linkTitle: "Test strategy"
description: "The ideas behind msct's tests: parity with OpenCV and with the reference program, why every run uses the race detector, and how captures of the game are kept private in tests and fixtures."
keywords:
  - msct
  - testing
  - parity
  - race
  - privacy
weight: 100
---

# Test strategy

msct's tests rest on three ideas.
The image maths and the readers are held to recorded answers, every run looks for data races, and no test ever shows a player's name.

## Parity

*Parity* means msct's image maths and readers give the same answers as OpenCV and as the reference, the Python program the readers are checked against.
`tools/parity` is the dev-only Python that recorded those answers.
It's no part of the Go build, of `task`, or of any test: the Go tests read only the files it wrote, which are committed.

Its scripts are of two kinds:

- Some run nothing of the reference.
  They call OpenCV and numpy on inputs they make themselves, and write `testdata/golden/pixel`, `shape` and `glyph`, `testdata/synth/exp`, and three of the replay sessions.
- The `ref_*.py` scripts run the pinned checkout's test-scene generators and reader functions, and nothing else of it, with the network blocked by the system.
  They write the other synth scenes, `readers.json`, and the other three sessions.

The `ref_*.py` scripts are one of the two exceptions to "nothing downloaded is executed", and the only one in the tests.
The other, Hugo and its theme for the documentation site, is in [Contributor limits](../../contributor-limits/index.md).
[tools/parity/README.md](../../../../tools/parity/README.md) says exactly how the exception is kept: the pinned commit, the modules imported, the sandbox command, and the versions.

A scene made with the reference carries two answers: `expect`, what must come out, and `answer`, what the reference's reader said.
The Go tests hold msct to the first without exception (never a wrong number), and list every difference from the second.

## The race detector

`task test` always runs with `-race`, and with `-count=1` so that no result comes from the cache.
The core has no mutex: one goroutine owns the stateful domain objects, and the others reach them through the mailbox and the board.
Refer to [Engine and runtime](../../../how-msct-works/engine/index.md).
With `-race`, a test that crosses goroutines and finds two of them at the same memory fails.

It has a cost.
Decoding a Retina capture takes over a second under it, which is why `TestReplayOfTheLiveCaptures` replays three pictures and not the folder.

## Frames are private

A capture of the game shows character and player names.
The rule, from [CLAUDE.md](../../../../CLAUDE.md):

- Harvested frames stay under `/frames/`, which is git-ignored.
  The tools write there by default.
- Before a picture becomes a fixture under `testdata/`, the name strips are blacked out.
- No test prints, saves, or compares a name.
  The name row is only ever turned into a print and compared with another.
  `TestANamePrintNeverPrintsItsPicture` holds that a `valobj.NamePrint` formats as a fixed phrase under every `fmt` verb and in JSON.
- The names on the drawn scenes are made up, or are strokes a generator draws.

One more guard of a limit is a test: `TestPotionTableShipsNoPrices` in `assets/` fails if a price finds its way into the shipped item table.

## Related documentation

- [Add test data](../add-test-data/index.md) and [Update the star table](../update-star-table/index.md).
- [Session replay tool](../../../reference/tools/replay-tool/index.md), [Single-frame reader tool](../../../reference/tools/readframe-tool/index.md), and the six drawn sessions in [Test data](../../../reference/test-data/index.md).
- [Code conventions](../../conventions/index.md): fakes, and time as `now`.
- [tools/parity/README.md](../../../../tools/parity/README.md): how the recorded data is made.
- [Reader accuracy](../../../reference/reader-accuracy/index.md): the Accuracy counts table itself.

## Source files

- `tools/parity/README.md`
- `tools/parity/*.py`: the scripts that recorded the test data
- `internal/core/domain/levelbadge_test.go`: `TestANamePrintNeverPrintsItsPicture`
- `assets/embed_test.go`: `TestPotionTableShipsNoPrices`
- `.gitignore`: `/frames/`
- `tools/replay/main_test.go`: `TestReplayOfTheLiveCaptures`
- `Taskfile.yml`: the `-race` and `-count=1` flags of `task test`
