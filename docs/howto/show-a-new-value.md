# Show a new value

Use this recipe to put a new number or text in front of the user: on the card, in the log, or
in the line `msct -headless` and `tools/replay` print. It is the commonest change in this
repository. It does not cover reading something new off the game; that is
[add a reader part](add-a-reader-part.md).

Source: commits 546d6e1 (the last five minutes' EXP rate on the card), 9f1548b (item counts in
the log) and 9b9eb2f (a Snapshot field taken out again, which touches the same files in
reverse); `internal/core/valobj/snapshot.go`, `internal/core/domain/session.go`, `watch.go`,
`journal.go`, `logbook.go`, `internal/core/entity/entry.go`, `internal/overlay` (`model.go`,
`format.go`, `card.go`, `logmodel.go`, `logpanel.go`, `ui.go`), `internal/headless/printer.go`,
`tools/shot`.

## Read first

- [The session](../subsystems/session.md): what a Snapshot is and who fills it.
- [The overlay](../subsystems/overlay.md): the model, the layout and the card's width classes.
- [The farming log](../subsystems/journal.md), when the value belongs to a log line.

## Find out where the value already is

Both worked examples changed less than their titles suggest, because the value was there.

| Where the value is now | What is left to do | Example |
|---|---|---|
| On `valobj.Snapshot` and in `overlay.Card`, not drawn | Layout, tests, pictures | 546d6e1: `Snapshot.ExpPerHourRecent` and `Card.Recent` were there; only the overlay changed |
| On `entity.Entry` and in the database, not shown | The overlay's log model and panel, the copied line | 9f1548b: `Entry.Potions` was stored already; no schema, no tracker changed |
| In a tracker, not on the Snapshot | A Snapshot field first, then the rows above | 9b9eb2f removed `Snapshot.NetPerHour`; its diff lists every place such a field reaches |
| Nowhere | A tracker or a reader first | [add a reader part](add-a-reader-part.md) |

So start with `grep` in `snapshot.go`, `entry.go` and `model.go`. `Card` holds fields that no
layout file reads today (`PercentPerHour` and `Deaths` appear only in `model.go` and its
tests), so the text you need may be written out already.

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

## Steps: a value on the card

1. **The Snapshot field** (skip when it is there). Add it to `valobj.Snapshot` in
   `internal/core/valobj/snapshot.go`, with a `Known` bool beside it when it can be unknown:
   the struct's other numbers do the same (`ExpPerHourRecent`, `ExpPerHourRecentKnown`). Fill
   it in `Session.Snapshot` (`session.go`), or in one of its helpers `potionSnapshot` and
   `netSnapshot`. A field that describes the game's window or the log's own state is filled in
   `Watch.publish` instead, as `Game`, `Journal`, `LogWhere` and `LogStatus` are. Test it in a
   `session_*_test.go` file with made-up readings and times.
2. **The model.** Add a field to `overlay.Card` in `internal/overlay/model.go` and fill it in
   `NewCard`, as text. 546d6e1 added `RecentShort`, `RecentKnown`, `RecentTrend` and
   `RecentTrendText`, and set the dash default in `NewCard`'s first literal
   (`RecentShort: dash`). The number formats are in `format.go` (`fmtNum`, `fmtShort`,
   `fmtCompact`, `approxNum` for a value that may carry "≈").
3. **The model's tests.** `internal/overlay/model_test.go`: 546d6e1 added `TestCardRecent`
   beside `TestCardTrend`, for unknown, rising, falling, steady, the rounding edge, zero and
   estimated.
4. **The layout.** The card is `internal/overlay/card.go`: `cardBody` calls one function per
   row (`topRow`, `rateRow`, `recentRow`, `bottomLine`, `levelRow`). 546d6e1 added `recentRow`
   and called it only when the card is not narrow. A value for a panel goes in `panels.go`.
   Say what happens when the row does not fit: `recentRow` drops its parts from the end, as
   `bottomLine` does.
5. **The layout's tests.** In `internal/overlay/layout_test.go`, add Snapshots that stress the
   new value to `scenarios()` (546d6e1 added four: not known yet, steady, nothing gained
   lately, far faster). `TestEveryLayoutKeepsItsWidgetsApartAndInside` then lays each out in
   every view at every Size and fails on an overlap or a spill. Add the row's own tests to
   `card_test.go` (`TestRecentRow`, `TestRecentRowTrend`, `TestRecentRowUnknown`,
   `TestRecentRowPaused`, `TestRecentRowCutFromTheEnd`).
6. **The pictures.** In `tools/shot/fake.go`, add a function that returns the Snapshot to
   show (`recentUnknown`, `recentFalling`, `recentSteady`), and in `tools/shot/main.go` a scene
   in `scenes()` for each. `stage.go` is only the made-up game behind `-offscreen` pictures;
   neither commit touched it.

## Steps: a value in the log

1. **The entry.** When the value is not stored yet, it needs a column:
   [add a migration](add-a-migration.md). When it is stored, give `entity.Entry` a method that
   both sides can use. 9f1548b added `PotionCount` and `(*Entry).PotionsUsed` in
   `internal/core/entity/entry.go`, so that the domain's copied line and the overlay's panel
   list the items in the same order, with `entry_test.go` beside it.
2. **The copied line.** `EntryLine` in `internal/core/domain/logbook.go` is what Copy line
   puts on the clipboard. 9f1548b added `EntryPotions` and one `if` in `EntryLine`; its tests
   are in `journal_potions_test.go`.
3. **The log model.** `internal/overlay/logmodel.go`: the text for one line
   (`potionsUsedText`), and a method on `logLine` that also answers for a party row
   (`(*logLine).potions`, which sums the sizes through `merged`). `merged` adds lines
   together; a new numeric field must be added up there too.
4. **The log panel.** `internal/overlay/logpanel.go`, in `logPanel`. 9f1548b drew the text as
   a paragraph under the selected line's buttons and added no column. A column is a bigger
   change: `logTitles` and `logAligns` return `[10]` arrays, and `logCells` with its `list`
   must grow with them.
5. **Tests.** `logmodel_test.go` (`TestPotionsUsedText`, `TestLogLinePotions`,
   `TestMergedAndGroupRow`) and a `layoutCases` entry in `layout_test.go` with enough items
   to wrap (`manyPotions`).
6. **The pictures.** Give lines of `someEntries` in `tools/shot/fake.go` the new values, and
   add a scene that selects such a line (`35-log-solo-line-potions`).

## Steps: the headless line

Do this only when the line should carry the value; 9f1548b and d60bae1 both left it alone,
and `docs/rules.md` says so for the stars.

1. Add the field at the **end** of `Line` in `internal/headless/printer.go`, with a small
   function that prints `-` while it is unknown (`net`, `potionCost`). `Summary.String` is a
   second, shorter list: add it there only when the last line of a run should have it.
2. Update the doc comment of `Printer`, which describes every field.
3. Update `internal/headless/printer_test.go`. Its constants `noMesos`, `noMap` and
   `noPotions` are the tails of a line; `TestLine`, `TestLineMesos`, `TestLineMapAndClass`
   and `TestLinePartyAndPotions` compare whole lines.
4. Add the field to the table under "The headless line" in
   [configuration](../reference/configuration.md), and to the sample lines there and in
   [dev tools](../guides/dev-tools.md).

## The documents

When what the user sees changes, `docs/rules.md` says how msct counts and `README.md` what
the card shows. 9f1548b changed both.

## Checks

```
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=darwin go run ./tools/shot -offscreen      # then look at the PNGs under frames/shots
GOOS=darwin go run ./tools/replay testdata/replay/session-1x   # when the headless line changed
```

Tests that fail by design until you update them:

- `layout_test.go` and `card_test.go`, wherever a test lists a scene's widget ids or texts.
- `printer_test.go`, for any new field of the line.
- The replay tests in `tools/replay`, when a field they read was renamed or removed (9b9eb2f
  had to drop an assertion in `party_test.go`). The `expected.json` files change only when
  the counting changes; they are written by `tools/parity`, see
  [add test data](add-test-data.md).

## Mistakes this code base makes easy

- **`Card` must stay comparable.** `ui.poll` runs `NewCard(snap)` at every step and compares
  it with the one it holds (`card != u.st.card`); `TestCardsCompare` holds that. A slice or a
  map in `Card` does not compile. Write a list out as one string, as `Card.Potions` is.
- **Raw numbers redraw the card.** Two Snapshots that look the same must give equal Cards,
  or the overlay lays out and draws at every look. Put the text in `Card`, not the float.
- **A sign the typeface lacks.** Manrope has no "▲" or "▼". 546d6e1 had to add `SignUp` and
  `SignDown` to `internal/overlay/kit/fonts.go` (`signs`, `isSign`), draw them in
  `kit/canvas.go` and extend `TestSignsAreMeasured`.
- **`labelWith` matches substrings.** It returns the first label that contains the text, so
  a test on "EXP/h" may find another row. Assert on texts that differ.
- **Scene numbers.** 9f1548b put its scene in the middle of `scenes()` and renumbered every
  later one. A scene added at the end, as 28915e6 did, renames nothing.
- **Writing into a shared map.** `merged` starts from a copy of the first line; 9f1548b sets
  `m.Potions = nil` and builds a map of its own, so the first line's is never written to.
- **Not counted is not zero.** `potionsUsedText` is empty when `PotionSeconds` is 0 (never
  counted) and "No items counted" when it was counted and nothing was used. Keep the two
  apart for any new counted value.
- **The narrow card.** It has no bottom line, and 546d6e1 left the recent row off it too.
  Decide on purpose whether a new row shows there; `TestNarrowCard` in `card_test.go` holds
  what it shows.

## See also

- [The overlay](../subsystems/overlay.md) and [the session](../subsystems/session.md).
- [Add a reader part](add-a-reader-part.md): when the value must first be read.
- [Add a migration](add-a-migration.md): when a log value needs a column.
- [Dev tools](../guides/dev-tools.md): `tools/shot` and `tools/replay`.
- [Testing](../guides/testing.md): the overlay's layout tests.
