# testdata/synth/mesos

The mesos box of the inventory, **drawn by the pinned test-scene generators** at the commit
pinned in `tools/parity/README.md`, and the recorded answer of the pinned mesos reader on
each. Written by `tools/parity` (the set `mesos`), which runs the pinned checkout's
generators and reader functions, and nothing else of it, with the network blocked
(`tools/parity/README.md`). The test file that holds the generators runs every test when
imported, so it is not imported: the generators' own source is taken out of the file and
compiled alone.

`scenes.json` lists the 87 scenes and records the versions. Each says what the box shows,
the UI scale it was drawn at, the scales the reader is given, what must come out (`expect`)
and the recorded answer (`answer`):

- `plain` (30): the box at five UI scales (1, 1.40625, 1.875, 2.8125, 3.75) with six
  numbers each, from `0` to `123,456,789`. The number must be read.
- `seethrough` (5), `covered` (5), `no_coin` (5): at each of those scales, a see-through
  box over scenery (the number or nothing), a box with its number covered (no number), and
  a box without its coin (no box).
- `scales` (1), `pair` (1), `nothing` (1), `inverted` (1): two scales to choose from, two
  boxes at once (which is unclear), a flat picture, and a box with its colours inverted.
- `more` (20): the same generators with further arguments: every digit, long and short
  numbers, the box a pixel or two elsewhere, the game's other sizes. The number or
  nothing, never another number.
- `smooth` (4): a whole step (2, 3) enlarged smoothly, as UI Size Default draws it in a
  window exactly 1536 or 2304 tall.
- `noisy` (6), `noise` (2): scenery as busy as the digits behind the box, and plain noise.
- `filtered` (6): the picture sharpened as "Default Ratio (Filter Applied)" draws it.

Pictures full of scenery are cut down to the part with the box in it, to keep the
repository small; the recorded answer is the cut picture's. Read by
`internal/core/domain/mesosbox_test.go`, which also draws its own doubles of these scenes
(every pixel repeated two and three times, a comma with three pixels of room).

No picture here shows anything from a real game.
