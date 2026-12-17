---
title: "Update the star table"
linkTitle: "Update the star table"
description: "How to write msct's embedded star table, assets/star_table.json, again with MSCT_WRITE_STARS: what the writer does, the steps, the checks, and what this narrow procedure can't do."
keywords:
  - msct
  - star table
  - throwing stars
  - fixtures
weight: 400
---

# Update the star table

Write `assets/star_table.json` again after the Use tab fixtures or their answers changed, after the fingerprint maths changed on purpose, or after the owner's saved icons changed.
It's a narrow procedure.
The table is the one embedded asset a test writes, and only one test writes it.

## Before you begin

- Read [assets/README.md](../../../../assets/README.md): what the file holds and where each kind of fingerprint came from.
  `assets/NOTICE.md` says what may be shipped.
- Read "Throwing stars" in [Party and items](../../../how-msct-works/party-and-items/index.md): the three bands a slot's print falls into, and why the middle one makes a look unclear.
- Variables that make a test write: [Configuration](../../../reference/configuration/index.md) lists the two, with what each one writes.

## What the writer does

`TestStarTableMatchesTheFixtures` always starts the same way.
It builds a `UseTab`, finds the grid on `usetab_gh1.png` and on `usetab_gh2.png` (`UseTab.Grid`), and takes a fingerprint of every slot `testdata/frames/usetab.json` lists (`UseTab.SlotRect`, `UseTab.Print`).
The other two fixtures aren't used here: the test's comment says "gh3 and gh4 are gh1's pixels again".

Without the variable, it then checks the shipped table.
Each fixture slot's item must be in the table with the right `kind`, and one of the item's `seen` prints must be within `starTableRowTol` (0.01) of the slot's print.

With `MSCT_WRITE_STARS=1`, it first calls `writeStarTable`, which writes the whole file:

- **Every throwing star first**: in the order of `starIcons()` in `usetab_reference_test.go`, the game's 11, by item ID 2070000 to 2070010.
  Each gets its `reference` prints.
- **Reference prints**: these come from one of two places.
  When the folder `assets/throwingstars/` is there (`haveStarIcons`), they're made anew from the icons, four per star (`refPhases`).
  When it isn't, they're carried over from the table as shipped.
  A star with none fails the write: "no reference prints for …".
- **Seen prints**: the fixtures' prints, added to the item the slot names in `usetab.json`.
  A print within half of `starTableRowTol` of one the item already has is left out, so each item keeps only its distinct prints.
- **Decoys**: every other item the fixtures show, in the order they appear, with `item_id` 0 and no reference print.
- **Numbers**: rounded to four decimals (`refRound`), one item per line.

Then, unlike `MSCT_WRITE_GOLDEN`'s test, it doesn't return: it goes on to check the table it has written against the same prints.

## Write the table

To update the star table, follow these steps:

1. Start clean.
   `git status --short` should show nothing under `assets/`.
   The diff of `assets/star_table.json` is your only review of this change.
2. Make the change that needs a new table.
   In practice, one of:
   - `testdata/frames/usetab.json` (a slot's `item` or `star` corrected), or the two fixtures it's read on; refer to [Add test data](../add-test-data/index.md).
   - `Rules.Stars` or the print code, changed on purpose.
   - The owner's icons in `assets/throwingstars/`, which only the owner has.
3. Run the test without the variable, and read what fails.
   This tells you what the write is about to change:

   ```sh
   GOOS=darwin go test -count=1 -run 'TestStarTable|TestStarReferences|TestUseTab' ./internal/core/domain/
   ```

4. Write the table:

   ```sh
   MSCT_WRITE_STARS=1 GOOS=darwin go test -count=1 -run 'TestStarTableMatchesTheFixtures' ./internal/core/domain/
   ```

5. Read the diff of `assets/star_table.json`, line by line; an item is one line.
   - Without the icons folder, no `reference` array may change.
     If one did, stop.
   - With the icons folder and unchanged icons, the references should come out the same too: `TestStarReferencesMatchTheIcons` holds the shipped ones to within 1.5 in the fourth decimal.
   - A `seen` print that appeared or went is the change you made in step 2.
     Anything else is a surprise to explain before going on.
6. Run everything again without the variable:

   ```sh
   task test
   ```

   These tests hold the table:
   - `TestStarTableMatchesTheFixtures`.
   - `TestStarReferencesStandApart`: every seen print of a star within `refSeenMax`, 0.20, of one of its references, and the references far from the fixtures' other slots.
   - `TestUseTabReadsTheFixtures`.
   - `TestStarTrackerOverTheOwnerFrames`.
   - In `internal/core/entity`, `TestParseStarTableReadsTheShippedTable`, which counts 11 stars and 11 decoys and checks each star's name against its item ID.
     A fixture that shows a new decoy changes that count by design.

   With the icons folder there, `TestStarReferencesMatchTheIcons` and `TestUseTabTellsEveryStarIcon` run too; without it they skip.
7. Update the words when the counts changed: the row of `star_table.json` in `assets/README.md`, and the numbers in [Party and items](../../../how-msct-works/party-and-items/index.md).

## Verify the change

```sh
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
git status --short        # assets/star_table.json and what you changed in step 2, nothing else
```

`TestEmbeddedFiles` in `assets/embed_test.go` also reads the file: it must stay valid JSON.

## What this procedure can't do

Be plain about the limits; the code is.

- **It can't learn a star from a new frame without a code change**: The two fixture names are written into `TestStarTableMatchesTheFixtures` and into `TestStarReferencesStandApart`.
  `usetab.json` holds one `slots` list and one `mesos_box` for all its frames: every frame in it shows the same inventory.
  A harvested frame of another inventory needs its own answers and a change to both tests before the writer sees it.
- **It can't add a twelfth star**: The stars are the list in `starIcons()`.
  A fixture slot marked `"star": true` whose item isn't in that list fails the write ("is a star the table does not list").
  And `ParseStarTable`'s test counts 11.
- **It writes no `seen_filtered` prints**: The writer always writes that array empty, and every item in the shipped table has it empty.
  The field is read by the matcher; nothing in the repository produces it.
- **It can't make reference prints without the icons**: `assets/throwingstars/` is git-ignored game art that only the owner has.
  Without it, the old references are copied through, which is right for a change to the fixtures and wrong for a change to the print maths.
  The references would then describe the old maths.
  That case needs the owner.

## `assets/potion_table.json` has no producer

Don't look for the same switch for the potion bar.
Nothing in this repository writes `assets/potion_table.json`: no test, no tool, no script.
`tools/parity/ref_scenes.py` only reads it, to record what the table says of its own fingerprints, and writes a separate `testdata/synth/potions/table.json`.
`MSCT_WRITE_GOLDEN=1` writes `testdata/golden/potion_icons.json`, which pins the matcher's behaviour, not the table.
The plan records the decision: "Icons the table does not know stay unnamed and uncounted; learning new icons is out of scope."
Its prices are all 0 and stay so; refer to `assets/NOTICE.md`.

## Common mistakes

- **Using the variable to turn a red test green**: After a write, the test passes by definition.
  If you didn't mean to change a print, the red test was telling you that the print code moved.
  `TestPotionIconsAreUnchanged` guards the potion bar against the same thing, because both readers share one matcher (`potionicon.go`).
- **Leaving the variable set**: Set it on the one command line, never with `export`.
  A later `task test` would write the asset again.
- **Committing the icons**: `/assets/throwingstars/` is in `.gitignore`.
  It's never committed, never embedded, and its pictures aren't described in a document or a test name.
  The table holds numbers only.
- **A character name in `usetab.json`**: Its item names are descriptions of items.
  Nothing about a player belongs there.
- **Trusting a reference-only star**: Seven of the 11 stars have no seen print today, only references made from an icon.
  `assets/README.md` and the subsystem page say what that costs.
  Such a star may read unclear at an odd placement or another UI scale until a real frame gives it a seen print.
  That needs the code change named in [What this procedure can't do](#what-this-procedure-cant-do).

## Next steps

- [Party and items](../../../how-msct-works/party-and-items/index.md): the Use tab reader and the bands.
- [assets/README.md](../../../../assets/README.md) and `assets/NOTICE.md`.
- [Configuration](../../../reference/configuration/index.md): the two variables that make a test write.
- [Add test data](../add-test-data/index.md): fixtures from real frames.
- [Add a reader part](../../extend-msct/add-reader-part/index.md): the commit that added all of this.

## Source files

All from commit d60bae1; the write itself wasn't run for this page.

- `internal/core/domain/usetab_test.go`: `TestStarTableMatchesTheFixtures` and `writeStarTable`
- `internal/core/domain/usetab_reference_test.go`: `starIcons()`
- `internal/core/entity/startable.go`
- `internal/core/entity/startable_test.go`: `TestParseStarTableReadsTheShippedTable`
- `testdata/frames/usetab.json`
- `assets/README.md`
- `assets/embed_test.go`: `TestEmbeddedFiles`
- `internal/core/domain/potionicon.go`
- `tools/parity/ref_scenes.py`
