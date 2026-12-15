# assets

Files msct reads at run time, embedded by `embed.go` as `assets.FS`. The licence notices
that cover them are in [NOTICE.md](NOTICE.md). Nothing here is parsed in this package:
`core/entity` gets a `Parse…([]byte)` constructor per file as the phases of `docs/plan.md`
need them.

| File | What it is | Read by (phase) |
|---|---|---|
| `exp_font.json` | The game's EXP bar font: 15 glyphs (digits, comma, brackets, `%`, `.`) at digit height 7 design pixels, the bracket colour, the "EXP." label and scale data | `entity.ExpFont` (2) |
| `fonts_v2/badge.json` | The level badge's digit font (10 glyphs on a tile) | `entity.BadgeFont` (5) |
| `fonts_v2/mesos.json` | The inventory mesos box font: fill, outline, 11 glyphs (digits and comma), box layout | `entity.GlyphFont` (6) |
| `fonts_v2/potion_count.json` | The potion bar's count font: fill, outline, 10 glyphs, three styles (`keyboard`, `controller`, and `inventory` for the Use tab's counts) | `entity.GlyphFont` (8, 14) |
| `party_shapes.json` | The party list's HP bar frame as a drawing, row pitch 17 design pixels, panel edges | `entity.PartyShape` (8) |
| `potion_table.json` | 97 items that can sit on the potion bar (51 consumables, 43 skills, 3 others: Pet Food and Return Scroll are counted like the consumables, Subi Throwing Stars are told apart and left to the Use tab; `entity.PotionItem.Counted`) with icon fingerprints. **Every `price` is 0**: the NPC prices are not redistributed (NOTICE.md) | `entity.PotionItem` (8) |
| `star_table.json` | The throwing stars the inventory's Use tab is told by: all 11 of the game's throwing stars (`kind` `star`, by `item_id` 2070000 to 2070010, names and IDs from the icons' public archive, see NOTICE.md) and 11 other Use items as decoys (plain descriptions, `item_id` 0). Every print is an icon fingerprint, numbers only, no game art. `seen` prints were measured on the owner's frames by `TestStarTableMatchesTheFixtures` (four kinds: Kumbi named from the game's tooltip; Tobi, Mokbi and Wolbi by the owner; and every decoy). Each star also has four `reference` prints made from its item icon drawn on a synthetic slot (`usetab_reference_test.go`), from the icons the owner saved in `assets/throwingstars/`, which is git-ignored and never shipped. `MSCT_WRITE_STARS=1` writes the whole table; `TestStarReferencesMatchTheIcons` checks the reference prints when the icons are there | `entity.StarTable` (14) |
| `filter_bar.bar.png` | The status bar with the game's filter off, at design size: 820 x 46, 8-bit grey. The filter check compares a crop of the screen with it | `domain.FilterWatch` (5) |
| `filter_bar.npz` | The original array of the picture above. Kept as the source of the PNG, **not embedded** | nothing |
| `fonts/*.ttf`, `fonts/OFL.txt` | Manrope, the overlay's typeface, and its licence | `internal/overlay` (4) |
| `NOTICE.md` | Licences and credits, embedded with the rest | |

## filter_bar.npz

One array:

| Array | dtype | Shape (rows, columns) | PNG |
|---|---|---|---|
| `bar` | uint8 | (46, 820) | `filter_bar.bar.png`, 820 x 46 grey |

The PNG was made once with:

```
GOOS=darwin go run ./tools/npz2png assets/filter_bar.npz
```

`tools/npz2png`'s tests check that the PNG's pixels equal the array's bytes.

## Not here

- `maps.txt` (the list of map names) is not shipped; see NOTICE.md. To try it locally, make
  one yourself from NiaDB's map list. It is a tab-separated list, `name<TAB>0|1` (423 lines,
  the flag marks towns), and must not be committed until NiaDB has agreed.
- `throwingstars/` (the 11 throwing stars' item icons, `<item ID>.png`, saved by the owner from a free-to-use public archive)
  is game art: measurement input for `star_table.json`'s reference prints only, git-ignored,
  never embedded or committed. The tests that need it skip when it is not there.
- Template files for the older template readers (`digits.npz`, `mesos_box.npz`,
  `mesos_digits.npz`) are out of scope.
