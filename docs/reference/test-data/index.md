---
title: "Test data"
menuTitle: "Test data"
description: "The folders of msct's testdata tree, what each holds, who writes it and which tests read it, the README of each folder, and the six drawn replay sessions with what each replay ends with."
keywords:
  - msct
  - testdata
  - fixtures
  - goldens
  - replay
weight: 1800
---

# Test data

This page lists the folders under `testdata/` and the six drawn sessions that msct's replay tests run.
Go tests read these files and never write them.
Variables that make a test write are the two exceptions; [Configuration](../configuration/index.md) lists them.
Each folder's own `README.md` is the detail.

## The testdata tree

| Folder | What it holds | Who writes it | Which tests read it |
|---|---|---|---|
| `testdata/frames/` | Fixtures: cut-outs of real screenshots with the name strips blacked out (EXP bars at six window sizes, status bars, inventories, party rows, Use tabs), and `screen_parts.json` and `usetab.json`, which say what is where on them | Checked in by hand; no script makes them | The reader tests of `core/domain`, `tools/readframe`, `tools/internal/frames`, `adapters/vision`, `adapters/winocr` (on Windows) |
| `testdata/synth/` | Synth scenes: drawn pictures of one part of the game's interface, each with what it must read as in `scenes.json`. One folder per part: `exp`, `badge`, `percent_only`, `filter`, `mesos`, `glyphs`, `money`, `party`, `potions` | `tools/parity` | The reader tests of `core/domain`; a few tests of `tools/readframe`; `tools/replay` (`potions/table.json`) |
| `testdata/golden/` | Recorded outputs: OpenCV's for `internal/pixel` (`pixel`, `shape`, `glyph`), the reference's answers on 21 of the 25 fixtures (`readers.json`; the four `usetab_gh*.png` aren't in it), and the icon matcher's fingerprints (`potion_icons.json`) | `tools/parity`; `potion_icons.json` by a Go test that [Configuration](../configuration/index.md) names | `internal/pixel`, and `exppaint_test.go`, `expshape_test.go`, `levelbadge_test.go`, `mesosbox_test.go`, `partybars_test.go`, `potionicon_golden_test.go` in `core/domain` |
| `testdata/replay/` | Six drawn sessions: folders of whole-window pictures named by time, each with an `expected.json` | `tools/parity`; `maps-1x/text.json` by `tools/replay -record-text` | `tools/replay`, `tools/readframe`, `adapters/replay`, and two files of `core/domain` (`desktop_dock_test.go`, `screen_text_bench_test.go`) |

## Folder READMEs

- [synth/exp](../../../testdata/synth/exp/README.md)
- [synth/badge](../../../testdata/synth/badge/README.md)
- [synth/percent_only](../../../testdata/synth/percent_only/README.md)
- [synth/filter](../../../testdata/synth/filter/README.md)
- [synth/mesos](../../../testdata/synth/mesos/README.md)
- [synth/glyphs](../../../testdata/synth/glyphs/README.md)
- [synth/money](../../../testdata/synth/money/README.md)
- [synth/party](../../../testdata/synth/party/README.md)
- [synth/potions](../../../testdata/synth/potions/README.md)
- [golden/pixel](../../../testdata/golden/pixel/README.md)
- [golden/shape](../../../testdata/golden/shape/README.md)
- [golden/glyph](../../../testdata/golden/glyph/README.md)
- [replay/percent-1x](../../../testdata/replay/percent-1x/README.md)
- [replay/mesos-1x](../../../testdata/replay/mesos-1x/README.md)
- [replay/party-potions-1x](../../../testdata/replay/party-potions-1x/README.md)

`testdata/frames/` and the other three replay folders have none.
The six sessions are described in [Drawn sessions](#drawn-sessions), and adding a fixture in [Add test data](../../develop/test-msct/add-test-data/index.md).

## Drawn sessions

There are six folders under `testdata/replay/`, each with an `expected.json` of what every picture shows and what the session must add up to.
The pictures are drawn, not captured, and any name in them is made up.
`maps-1x` alone pastes one committed fixture (`testdata/frames/status_gh7.png`) into its status bar, for the class.
The tests of `tools/replay` hold each replay to its `expected.json`.

| Session | What it is | What the replay ends with |
|---|---|---|
| `session-1x` | 41 pictures, 1.5 s apart, of a 1024 x 768 game under a 28 row title bar: gains, an idle stretch long enough to pause, gains again, a look with the bar covered, a level-up | `gained=3470 levels=1 elapsed=39s` |
| `window-2x` | 8 pictures of the owner's window size: 1366 x 768 points at two pixels per point (2732 x 1592 pixels), the interface block for block at 2x | `scale=2 inset_top=56 gained=445` |
| `percent-1x` | 18 pictures of a percent-only bar through a level-up, with a drawn status bar and level badge | `gained=~1933 levels=1`, 17 of 18 looks read |
| `mesos-1x` | 32 pictures with the inventory open: drops picked up, one misread, a shop visit | `mesos_gained=900 mesos_left_out=+0/-3000` |
| `maps-1x` | 77 pictures, 10 s apart, of an 800 x 600 game on one map and then another, with a `text.json` | Two lines in the log, shown in [Session replay tool](../tools/replay-tool/index.md) |
| `party-potions-1x` | 60 pictures, 10 s apart: a party of three forms and leaves, potions are drunk and bought | `potion_cost=177`; a line with `party=3` and one with `party=1` |

`party-potions-1x` is drawn with made-up icons and prices, so it's run with both flags:

```sh
GOOS=darwin go run ./tools/replay testdata/replay/party-potions-1x -potion-table testdata/synth/potions/table.json \
    -price 'Red Potion=7' -price 'Blue Potion=20'
```

Three of the folders have a README of their own with the reasoning behind the numbers: [percent-1x](../../../testdata/replay/percent-1x/README.md), [mesos-1x](../../../testdata/replay/mesos-1x/README.md), and [party-potions-1x](../../../testdata/replay/party-potions-1x/README.md).

## Related documentation

- [Add test data](../../develop/test-msct/add-test-data/index.md): how to add a fixture, a scene, a session, or goldens.
- [Test strategy](../../develop/test-msct/test-strategy/index.md): parity, and how `tools/parity` recorded the data.
- [Session replay tool](../tools/replay-tool/index.md): `tools/replay` and its flags.

## Source files

- `testdata/frames`
- `testdata/synth`
- `testdata/golden`
- `testdata/replay`
- `tools/parity/README.md`
- `tools/replay/*_test.go`: the tests that hold each session to its `expected.json`
