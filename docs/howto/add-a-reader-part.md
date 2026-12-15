# Add a reader part

Use this recipe when msct must read something new off the game's picture: a new part of the
look, with its own pace, its own guard, a tracker that counts from it and, usually, a column in
the log. It is the largest kind of change in the repository; d60bae1 touched 65 files. To show
a value that is already read, use [show a new value](show-a-new-value.md).

Source: commit d60bae1 ("feat: track throwing stars"), read file by file;
`internal/ports/core.go`, `internal/core/valobj/reading.go`, `internal/core/domain`
(`screen.go`, `usetab.go`, `rules_stars.go`, `startracker.go`, `session.go`, `journal.go`),
`internal/core/entity/startable.go`, `cmd/msct/main.go`, `tools/replay`, `tools/readframe`.

## Read first

- [One look](../subsystems/one-look.md): the parts, their pacing and the guard round each.
- [Party and items](../subsystems/party-and-items.md): what the stars part itself does. This
  page says only where each piece went.
- [Add test data](add-test-data.md): you need pictures before you need code.
- `docs/plan.md` keeps the reasons for the design, such as why a look in doubt counts nothing.

```mermaid
flowchart TD
    FR["a frame from the game window"] --> SC["Screen.Look"]
    SC --> PA["lookAtStars, under its partGuard"]
    PA --> RD["ports.StarReader, UseTab.Read"]
    RD --> LK["valobj.StarLook in Reading.Stars"]
    LK --> SE["Session.observeStars"]
    SE --> TK["StarTracker.Observe"]
    TK --> SN["Snapshot.Log.Stars"]
    SN --> JN["Journal.tick, a stretch"]
    JN --> EN["entity.Entry.Stars in the database"]
    EN --> OV["the overlay's log and the copied line"]
```

## Steps

Each step builds. The order is the one that keeps `task build` green: types first, then the
reader alone, then the part, then what counts from it.

1. **Test data.** d60bae1 committed four cut-outs of the owner's game, `usetab_gh1.png` to
   `usetab_gh4.png`, and `usetab.json` with the answer for every slot, under
   `testdata/frames/`. The reader was written against them.
2. **The look's type.** `internal/core/valobj/reading.go`: a type for what one look saw
   (`StarLook`: `Status`, `Slots`, `Total`, `Why`) and a field for it on `Reading`
   (`Reading.Stars`). Every part's type carries a `valobj.LookStatus`, so that "nothing
   there" (`LookNone`) and "something there that I cannot read" (`LookUnclear`) stay apart.
3. **The core port.** `internal/ports/core.go`: one interface for the reader, with a comment
   that says what each status means. d60bae1 added `StarReader`
   (`Read(frame, box, filtered) valobj.StarLook`). `Screen` holds the port, not the struct,
   which is what lets its tests fake the reader.
4. **The catalogue, if the reader needs one.** An asset under `assets/`, a parser in
   `internal/core/entity` that refuses a bad file with `*entity.ErrBadAsset`
   (`ParseStarTable` in `startable.go`, tests in `startable_test.go`), the file's name in the
   `//go:embed` line of `assets/embed.go` and in the list of `TestEmbeddedFiles`
   (`assets/embed_test.go`), and a section in `assets/README.md` and `assets/NOTICE.md`.
5. **The tunables.** A struct of rules with its defaults, and a field on `domain.Rules`
   set in `DefaultRules()`. d60bae1 put `StarRules` and `StarTrackerRules` in their own file,
   `rules_stars.go`, "only to keep rules.go readable", and added `Rules.Stars`,
   `Rules.StarTrack` and the pace `ScreenRules.StarsSeconds`. No number goes in the reader
   as a literal. List the new fields in [tunables](../reference/tunables.md).
6. **The reader.** A domain object whose constructor takes `Rules` first and has the
   catalogue and fonts injected: `NewUseTab(rules, table, font)` in `usetab.go`. It works on
   `valobj` pictures with `internal/pixel`, does no I/O and holds only hints. Its tests read
   the fixtures (`TestUseTabReadsTheFixtures`) and pictures spoilt on purpose
   (`TestUseTabCoveredStarIsUnclear`, `TestUseTabUnknownIconNearAStarIsUnclear`).
7. **The part of `Screen`.** In `internal/core/domain/screen.go`:
   - a name in the `Part…` constants (`PartStars string = "throwing stars"`);
   - a `ScreenOption` that hands the reader in (`WithStars`), so a `Screen` without it still
     works and old tests do not change;
   - fields for the reader, the next due time and a guard (`stars`, `starsNext`,
     `starsGuard partGuard`);
   - a `lookAt…` method called from `Screen.Look`. `lookAtStars` returns early when the part
     has no reader, is not due or has nothing to anchor on, sets the next due time, and runs
     the reader through `s.runPart(&s.starsGuard, PartStars, now, reading, func() {…})`. When
     `runPart` is false it clears `reading.Stars`, so a part that broke says nothing;
   - the reset: `forgetMesos` clears `starsNext`, so a forgotten box reads at once when it
     is found again.
8. **The part's tests.** `screen_stars_test.go` fakes the reader (`fakeStars`) and holds the
   conditions, the pace and the guard: `TestScreenReadsTheStarsBesideTheInventoryBox`,
   `TestScreenReadsNoStarsBesideTheShopBox`, `TestScreenReadsNoStarsWithAMoneyWindowOpen`,
   `TestScreenRestsAStarsPartThatBreaks`, `TestScreenForgetsWhenTheStarsAreDue`.
9. **The tracker.** A domain object that turns looks into a count: `StarTracker` in
   `startracker.go` (`Observe`, `Reset`, `Switch`, `SetWindow`, `ForLog`), tested alone in
   `startracker_test.go`. It never calls `time.Now()`; `now` comes in with the look.
10. **The session.** `Session` holds the tracker. d60bae1 added `observeStars`, called from
    `observe` after `observePotions`; a reset in `resetMoney`; and in `Session.Snapshot` the
    fields `Snapshot.StarsOn` and `Snapshot.Log.Stars` (a `valobj.LogStars` in
    `valobj/text.go`). `Session.SetStars` went onto the `ports.Session` interface, so every
    fake of it had to grow: `fakeSession` in `watch_test.go`.
11. **The journal and the entry.** `entity.Entry` gained `Stars` and `StarSeconds`.
    `journal.go` keeps a base per stretch (`star0`, `hasStar0`) in `tick` and carries the two
    fields through `write`, `add`, `rename` and `ResetClock`. Tests: `journal_stars_test.go`.
12. **The database.** Two columns and the adapter's queries: follow
    [add a migration](add-a-migration.md).
13. **The switch.** The stars part can be turned off in Settings. That is a recipe of its
    own: [add a setting](add-a-setting.md).
14. **The overlay and the copied line.** `logmodel.go`, `logpanel.go` and `EntryLine` in
    `logbook.go`: follow [show a new value](show-a-new-value.md).
15. **Wiring.** `cmd/msct/main.go`: the asset's name (`starTable`), a loader
    (`loadStarTable`), a field of `assetSet`, then
    `domain.NewUseTab(rules, loaded.stars, loaded.count)` and `domain.WithStars(useTab)` in
    the call to `domain.NewScreen`.
16. **The tools.** They wire their own domain objects, so the compiler does not remind you.
    - `tools/replay/main.go` builds the same `Screen`: add the option there. It also calls
      `session.SetStars(true)`, because a replay has no stored settings to switch the part
      on.
    - `tools/readframe/main.go` prints what every reader says of one picture: d60bae1 added
      `reader.stars`, `readStars` and the `"stars"` key of its JSON.
    - `tools/shot/fake.go` and `main.go`: an entry with the new value and a scene for it.
17. **The documents.** The row of the part in the Parts table and in the Pacing table of
    [one look](../subsystems/one-look.md) (`PartStars`, "At most every 1 s", `StarsSeconds`),
    the rule in `docs/rules.md`, the user's view in `README.md`, the subsystem page.

## Checks

```
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=darwin go run ./tools/readframe frames/some-session/one.png -inset-top 56
GOOS=darwin go run ./tools/replay testdata/replay/mesos-1x
```

`tools/readframe` on a harvested frame that shows the new thing prints the part's own answer
(the `"stars"` key, for d60bae1) beside every other reader's. `tools/replay` on the drawn
sessions shows that nothing else moved: d60bae1 left every `expected.json` as it was, because
no drawn session shows an open Use tab. A part that the drawn sessions can exercise needs a
session of its own; see [add test data](add-test-data.md).

Tests that fail by design: the settings tests and the overlay's widget lists (step 13), the
sqlite schema test (step 12), `TestEmbeddedFiles` (step 4).

## Mistakes this code base makes easy

- **Calling the reader without `runPart`.** A reader that panics on an odd picture would end
  the look. Under its guard it costs only its own part, which rests for
  `Rules.Screen.PartPauseSeconds` and is reported in `Reading.PartErrs`
  (`TestScreenRestsAStarsPartThatBreaks`).
- **Counting from a look in doubt.** `UseTab` has three bands: a star, not a star, and in
  between, which makes the whole look `LookUnclear`. `StarTracker` believes a state only after
  `ConfirmLooks` looks agree. A reader with only yes and no would let an unknown item drop out
  of the total unnoticed; the bands are in [party and items](../subsystems/party-and-items.md).
- **Changing a shared matcher.** The stars reuse the potion bar's icon matcher
  (`potionicon.go`). d60bae1 first pinned the old behaviour: `TestPotionIconsAreUnchanged`
  compares every recorded potion print with `testdata/golden/potion_icons.json`. Pin before
  you share.
- **A second user of a rule.** The two values of `MesosRules.LineWidths` became the named
  constants `inventoryLineWidth` and `shopLineWidth` (in `rules_stars.go`), because the stars
  part must know which box is the inventory's (`TestScreenReadsNoStarsBesideTheShopBox`).
- **A base that expires.** A stretch of the log counts from a base look (`star0`). At first
  the base was dropped when it was older than a limit, so stars thrown while the inventory
  was closed were lost at the next stretch. ebfb581 changed `Journal.write` to carry the
  last look into the next stretch of the same run, however old, for the mesos and the stars
  alike. A new counted value in the log needs the same care; `journal_stars_test.go` holds
  it.
- **Forgetting the tools.** `tools/replay` without the new option still builds and still
  passes; it just never runs the part.
- **A part that is on before the settings say so.** The session starts with the stars off
  (`TestSessionCountsTheStarsWhileSwitchedOn`); `Watch.applySettings` switches them on from
  the stored setting.
- **A new count font style.** The Use tab's digits needed an `inventory` style in
  `assets/fonts_v2/potion_count.json`, and `glyphfont_test.go` holds it. A reader that reuses
  a font at another place should check the style exists.
- **Names in fixtures.** `usetab.json` says of its crops "They hold no names". Check every
  picture before it goes under `testdata/`.

## See also

- [One look](../subsystems/one-look.md) and
  [party and items](../subsystems/party-and-items.md).
- [Add a setting](add-a-setting.md), [add a migration](add-a-migration.md),
  [show a new value](show-a-new-value.md): steps 12 to 14 in full.
- [Add test data](add-test-data.md) and [update the star table](update-the-star-table.md).
- [Ports](../reference/ports.md) and [tunables](../reference/tunables.md).
