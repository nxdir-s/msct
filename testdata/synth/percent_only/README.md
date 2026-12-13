# testdata/synth/percent_only

EXP bars that show only their percentage, **made by the pinned test-scene generators** from
the real bars of `testdata/frames/`, at the commit pinned in `tools/parity/README.md`, with
the recorded answers of the pinned two finders and digit reader on each. Written by
`tools/parity` (the set `bars`), which runs the pinned checkout's generators and reader
functions, and nothing else of it, with the network blocked (`tools/parity/README.md`).

`scenes.json` lists the 48 scenes and records the versions. Each says what must come out
(`expect`) and the recorded answer (`answer`):

- `percent_only` (6): each real bar with its number painted out. They read as a percentage
  alone, 71.68.
- `relabelled` (12): the same, with the "EXP." label wiped and "HP" or "MP" written in its
  place. Not the EXP bar: nothing is read.
- `blank` (6): the whole line painted out. Nothing is found.
- `grey`, `tinted`, `hue`, `pale` (6 each): recoloured copies, read with the shape finder,
  where the colour finder sees no green bracket.

The pictures are cut-outs of the test frames in `testdata/frames/`; none shows a
character's or a player's name.
