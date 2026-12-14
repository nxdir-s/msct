# Notices

msct is licensed under the GNU Affero General Public License v3.0 (see `LICENSE` at the
repository root). It contains material from other projects under their own terms, listed
here. This file is embedded in the program together with the assets it covers. The app icon
(`packaging/icon`) is original artwork made for msct.

## Manrope (SIL Open Font License 1.1)

`assets/fonts/Manrope.ttf`, `ManropeSemiBold.ttf`, `ManropeBold.ttf` and
`ManropeExtraBold.ttf` are the [Manrope](https://github.com/googlefonts/manrope) typeface,
Copyright 2018 The Manrope Project Authors, copied unchanged. They are licensed under the SIL
Open Font License, Version 1.1; the full text is in `assets/fonts/OFL.txt`, which is embedded
beside them.

## MapleStory

MapleStory and the game's names, text and interface belong to Nexon. msct is not made by or
affiliated with Nexon. The font descriptions, the party bar shape, the icon fingerprints
(`potion_table.json` and the throwing stars' `star_table.json`, numbers only, no game art) and
the status bar picture are measurements of the game's interface, and the test frames are
cut-outs of game screenshots; they are used here only so that the program can read the
player's own screen. `star_table.json` also holds fingerprints measured from the game's icons
of the 11 throwing stars, each drawn on a synthetic inventory slot: numbers only; the icons
themselves are not kept in msct. The icons, and the stars' names and item IDs, come from a
free-to-use public archive, not from NiaDB.

## NiaDB, formerly MeowDB (credit)

msct credits [meowdb.com](https://meowdb.com), a fan-made MapleStory Classic database now
called NiaDB, as the source of these pieces of data, which msct does not ship:

- the [list of map names](https://meowdb.com/msclassic/maps/all), as a file `maps.txt`;
- the NPC buy prices of the items in `assets/potion_table.json` ("Prices: MeowDB, MapleStory
  Classic").

NiaDB's Terms of Service (updated 2026-10-29) and Content Reuse Policy
(<https://meowdb.com/reuse>, updated 2026-11-09), as read on 2026-12-11, allow individual
facts and figures to be reused with credit and a link to the page used, and ask for
permission before an entire page, catalogue, database or data file is republished. msct has
not asked for that permission. Until it has:

- **`maps.txt` is not shipped.** Map names are used as they are read from the screen. The
  code that holds a read name against the list is there (`domain.Maps`), and the list it is
  given is empty (`entity.DefaultMaps`). Without the list, a name is taken only when every
  version of its picture reads the same, a small misreading of a name is not set right, and
  no map is known to be a town, so time spent in a town with EXP coming in is logged like
  any other.
- **The potion prices are not shipped.** Every `price` in `assets/potion_table.json` is `0`,
  and the user types in their own.

The EXP needed for each level is public game information. msct includes that table.

## MIT licence

msct contains material licensed under the MIT licence below.

```
MIT License

Copyright (c) 2026 beanguri

Permission is hereby granted, free of charge, to any person obtaining a copy
of this software and associated documentation files (the "Software"), to deal
in the Software without restriction, including without limitation the rights
to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
copies of the Software, and to permit persons to whom the Software is
furnished to do so, subject to the following conditions:

The above copyright notice and this permission notice shall be included in all
copies or substantial portions of the Software.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
SOFTWARE.
```
