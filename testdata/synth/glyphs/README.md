# testdata/synth/glyphs

A potion slot with its count, **drawn by a pinned test-scene generator** from
`assets/fonts_v2/potion_count.json` at the commit pinned in `tools/parity/README.md`, and
the recorded answer of the pinned run reader on each. Written by `tools/parity` (the set
`glyphs`), which runs the pinned checkout's generators and reader functions, and nothing
else of it, with the network blocked (`tools/parity/README.md`). The generators' own source
is taken out of the test file and compiled alone; the file is not imported.

These scenes test `domain.GlyphRun`, the run reader Phase 6 built. The potion slots
themselves (where a slot is, what is in it) are Phase 8's.

`scenes.json` lists the 68 scenes and records the versions, the font, and the spread and
the longest run the reader was given. Each scene says what must come out (`expect`) and the
recorded answer (`answer`):

- `count` (36): counts of one to four digits at six UI scales (1, 1.40625, 1.875, 2,
  2.8125, 3.75), on the slot's plate and on three other backgrounds.
- `moved` (6): every digit, drawn a part of a pixel away from where the font puts it.
- `smooth` (1): a whole step enlarged smoothly.
- `filtered` (12): sharpened as "Default Ratio (Filter Applied)" draws it; the reader is
  told so.
- `hint` (3): a second read that starts from where the first one ended.
- `refused` (10): what must give no count: digits of another colour, an empty slot, a
  covered count, noise.

Each scene also carries the recorded first coarse look (`cheap_look`) and the glyphs of the
font as rows of dots, so that a difference can be told from the file alone. Read by
`internal/core/domain/glyphrun_test.go`.

No picture here shows anything from a real game.
