---
title: "Show a new value"
linkTitle: "Show a new value"
description: "How to put a new number or text in front of the msct user, on the overlay's card, in the farming log, or in the headless line, from the Snapshot field to the layout, tests, and pictures."
keywords:
  - msct
  - snapshot
  - overlay
  - card
  - headless
weight: 100
---

# Show a new value

Follow this task to put a new number or text in front of the user.
It can go on the card, in the log, or in the line that `msct -headless` and `tools/replay` print.
It's the commonest change in this repository.
It doesn't cover reading something new off the game.
For that, refer to [Add a reader part](../add-reader-part/index.md).

## Before you begin

- [Session](../../../how-msct-works/session/index.md): what a Snapshot is and who fills it.
- [Overlay](../../../how-msct-works/overlay/index.md): the model, the layout, and the card's width classes.
- [Farming log](../../../how-msct-works/farming-log/index.md), when the value belongs to a log line.

## Where the value already is

Both worked examples changed less than their titles suggest, because the value was there.

| Where the value is now | What is left to do | Example |
|---|---|---|
| On `valobj.Snapshot` and in `overlay.Card`, not drawn | Layout, tests, pictures | 546d6e1: `Snapshot.ExpPerHourRecent` and `Card.Recent` were there; only the overlay changed |
| On `entity.Entry` and in the database, not shown | The overlay's log model and panel, the copied line | 9f1548b: `Entry.Potions` was stored already; no schema, no tracker changed |
| In a tracker, not on the Snapshot | A Snapshot field first, then the rows before this one | 9b9eb2f removed `Snapshot.NetPerHour`; its diff lists every place such a field reaches |
| Nowhere | A tracker or a reader first | [Add a reader part](../add-reader-part/index.md) |

So start with `grep` in `snapshot.go`, `entry.go`, and `model.go`.
`Card` holds fields that no layout file reads today: `PercentPerHour` and `Deaths` appear only in `model.go` and its tests.
So the text you need may be written out already.

```mermaid
flowchart LR
    TR["a tracker held by Session"] --> SN["Session.Snapshot fills valobj.Snapshot"]
    SN --> WP["Watch.publish puts it on the board"]
    WP --> NC["overlay.NewCard writes it out as text"]
    NC --> LY["card.go or panels.go lays it out"]
    WP --> HL["headless.Line prints it"]
    WP --> JT["Journal.Tick reads Snapshot.Log"]
    JT --> EN["entity.Entry in the database"]
    EN --> LM["logmodel.go and logpanel.go"]
    EN --> EL["domain.EntryLine, the copied line"]
```

## Show a value on the card

To show a value on the card, follow these steps:

1. **The Snapshot field** (skip when it's there).
   Add it to `valobj.Snapshot` in `internal/core/valobj/snapshot.go`, with a `Known` bool beside it when it can be unknown.
   The struct's other numbers do the same (`ExpPerHourRecent`, `ExpPerHourRecentKnown`).
   Fill it in `Session.Snapshot` (`session.go`), or in one of its helpers, `potionSnapshot` and `netSnapshot`.
   A field that describes the game's window or the log's own state is filled in `Watch.publish` instead, as `Game`, `Journal`, `LogWhere`, and `LogStatus` are.
   Test it in a `session_*_test.go` file with made-up readings and times.
2. **The model.**
   Add a field to `overlay.Card` in `internal/overlay/model.go` and fill it in `NewCard`, as text.
   546d6e1 added `RecentShort`, `RecentKnown`, `RecentTrend`, and `RecentTrendText`, and set the dash default in `NewCard`'s first literal (`RecentShort: dash`).
   The number formats are in `format.go`: `fmtNum`, `fmtShort`, `fmtCompact`, and `approxNum` for a value that may carry "≈".
3. **The model's tests.**
   In `internal/overlay/model_test.go`, 546d6e1 added `TestCardRecent` beside `TestCardTrend`.
   It covers unknown, rising, falling, steady, the rounding edge, zero, and estimated.
4. **The layout.**
   The card is `internal/overlay/card.go`: `cardBody` calls one function per row (`topRow`, `rateRow`, `recentRow`, `bottomLine`, `levelRow`).
   546d6e1 added `recentRow` and called it only when the card isn't narrow.
   A value for a panel goes in `panels.go`.
   Say what happens when the row doesn't fit: `recentRow` drops its parts from the end, as `bottomLine` does.
5. **The layout's tests.**
   In `internal/overlay/layout_test.go`, add Snapshots that stress the new value to `scenarios()`.
   546d6e1 added four: not known yet, steady, nothing gained lately, far faster.
   `TestEveryLayoutKeepsItsWidgetsApartAndInside` then lays each out in every view at every Size, and fails on an overlap or a spill.
   Add the row's own tests to `card_test.go` (`TestRecentRow`, `TestRecentRowTrend`, `TestRecentRowUnknown`, `TestRecentRowPaused`, `TestRecentRowCutFromTheEnd`).
6. **The pictures.**
   In `tools/shot/fake.go`, add a function that returns the Snapshot to show (`recentUnknown`, `recentFalling`, `recentSteady`).
   In `tools/shot/main.go`, add a scene in `scenes()` for each.
   `stage.go` is only the made-up game behind `-offscreen` pictures; neither commit touched it.

## Show a value in the log

To show a value in the log, follow these steps:

1. **The entry.**
   When the value isn't stored yet, it needs a column: follow [Add a migration](../add-migration/index.md).
   When it's stored, give `entity.Entry` a method that both sides can use.
   9f1548b added `PotionCount` and `(*Entry).PotionsUsed` in `internal/core/entity/entry.go`, with `entry_test.go` beside it.
   So the domain's copied line and the overlay's panel list the items in the same order.
2. **The copied line.**
   `EntryLine` in `internal/core/domain/logbook.go` is what Copy line puts on the clipboard.
   9f1548b added `EntryPotions` and one `if` in `EntryLine`; its tests are in `journal_potions_test.go`.
3. **The log model.**
   In `internal/overlay/logmodel.go`, add the text for one line (`potionsUsedText`).
   Add a method on `logLine` that also answers for a party row (`(*logLine).potions`, which sums the sizes through `merged`).
   `merged` adds lines together, so you must add a new numeric field up there too.
4. **The log panel.**
   It's `internal/overlay/logpanel.go`, in `logPanel`.
   9f1548b drew the text as a paragraph under the selected line's buttons and added no column.
   A column is a bigger change: `logTitles` and `logAligns` return `[10]` arrays, and `logCells` with its `list` must grow with them.
5. **Tests.**
   Add to `logmodel_test.go` (`TestPotionsUsedText`, `TestLogLinePotions`, `TestMergedAndGroupRow`).
   Add a `layoutCases` entry in `layout_test.go` with enough items to wrap (`manyPotions`).
6. **The pictures.**
   Give lines of `someEntries` in `tools/shot/fake.go` the new values.
   Add a scene that selects such a line (`35-log-solo-line-potions`).

## Add the value to the headless line

Do this only when the line should carry the value.
9f1548b and d60bae1 both left it alone, and [Counting rules](../../../use/counting-rules/index.md) says so for the stars.

To add the value to the headless line, follow these steps:

1. Add the field at the end of `Line` in `internal/headless/printer.go`, with a small function that prints `-` while it's unknown (`net`, `potionCost`).
   `Summary.String` is a second, shorter list: add it there only when the last line of a run should have it.
2. Update the doc comment of `Printer`, which describes every field.
3. Update `internal/headless/printer_test.go`.
   Its constants `noMesos`, `noMap`, and `noPotions` are the tails of a line.
   `TestLine`, `TestLineMesos`, `TestLineMapAndClass`, and `TestLinePartyAndPotions` compare whole lines.
4. Add the field to the table in [Headless output](../../../reference/headless-output/index.md), and to the sample lines there.
   Also add it to the sample lines in [msct command-line options](../../../reference/tools/msct-command/index.md) and [Session replay tool](../../../reference/tools/replay-tool/index.md).

## Update the documents

When what the user sees changes, update [Counting rules](../../../use/counting-rules/index.md), which says how msct counts.
Also update [Card and panels](../../../use/card-and-panels/index.md), which says what the card shows.
9f1548b changed both.

## Verify the change

Run the checks and the tools:

```sh
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=darwin go run ./tools/shot -offscreen      # then look at the PNGs under frames/shots
GOOS=darwin go run ./tools/replay testdata/replay/session-1x   # when the headless line changed
```

These tests fail by design until you update them:

- `layout_test.go` and `card_test.go`, wherever a test lists a scene's widget ids or texts.
- `printer_test.go`, for any new field of the line.
- The replay tests in `tools/replay`, when a field they read was renamed or removed.
  9b9eb2f had to drop an assertion in `party_test.go`.
  The `expected.json` files change only when the counting changes.
  `tools/parity` writes them; refer to [Add test data](../../test-msct/add-test-data/index.md).

## Common mistakes

- **`Card` must stay comparable**: `ui.poll` runs `NewCard(snap)` at every step and compares it with the one it holds (`card != u.st.card`).
  `TestCardsCompare` holds that.
  A slice or a map in `Card` doesn't compile.
  Write a list out as one string, as `Card.Potions` is.
- **Raw numbers redraw the card**: two Snapshots that look the same must give equal Cards.
  Otherwise the overlay lays out and draws at every look.
  Put the text in `Card`, not the float.
- **A sign the typeface lacks**: Manrope has no "▲" or "▼".
  546d6e1 had to add `SignUp` and `SignDown` to `internal/overlay/kit/fonts.go` (`signs`, `isSign`), draw them in `kit/canvas.go`, and extend `TestSignsAreMeasured`.
- **`labelWith` matches substrings**: it returns the first label that contains the text, so a test on "EXP/h" may find another row.
  Assert on texts that differ.
- **Scene numbers**: 9f1548b put its scene in the middle of `scenes()` and renumbered every later one.
  A scene added at the end, as 28915e6 did, renames nothing.
- **Writing into a shared map**: `merged` starts from a copy of the first line.
  9f1548b sets `m.Potions = nil` and builds a map of its own, so the first line's is never written to.
- **Not counted isn't zero**: `potionsUsedText` is empty when `PotionSeconds` is 0 (never counted).
  It's "No items counted" when it was counted and nothing was used.
  Keep the two apart for any new counted value.
- **The narrow card**: it has no bottom line, and 546d6e1 left the recent row off it too.
  Decide on purpose whether a new row shows there; `TestNarrowCard` in `card_test.go` holds what it shows.

## Next steps

- [Overlay](../../../how-msct-works/overlay/index.md) and [Session](../../../how-msct-works/session/index.md).
- [Add a reader part](../add-reader-part/index.md): when the value must first be read.
- [Add a migration](../add-migration/index.md): when a log value needs a column.
- [Overlay screenshot tool](../../../reference/tools/shot-tool/index.md): `tools/shot`.
- [Session replay tool](../../../reference/tools/replay-tool/index.md): `tools/replay`.
- [Test suites](../../../reference/test-suites/index.md): the overlay's layout tests.

## Source files

- `internal/core/valobj/snapshot.go`: commit 9b9eb2f, a Snapshot field taken out again, which touches the same files in reverse
- `internal/core/domain/session.go`
- `internal/core/domain/watch.go`
- `internal/core/domain/journal.go`
- `internal/core/domain/logbook.go`
- `internal/core/entity/entry.go`: commit 9f1548b, item counts in the log
- `internal/overlay/model.go`
- `internal/overlay/format.go`
- `internal/overlay/card.go`: commit 546d6e1, the last five minutes' EXP rate on the card
- `internal/overlay/logmodel.go`
- `internal/overlay/logpanel.go`
- `internal/overlay/ui.go`
- `internal/headless/printer.go`
- `tools/shot`
