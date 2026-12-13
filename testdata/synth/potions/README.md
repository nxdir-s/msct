# testdata/synth/potions

Potion bars **drawn by the pinned test-scene generators** at the commit pinned in
`tools/parity/README.md`, with the recorded answers of the pinned readers on each: the
potion bar reader, the icon fingerprint and the table lookup. Written by `tools/parity`
(the set `potions`), which runs the pinned checkout's generators and reader functions, and
nothing else of it, with the network blocked (`tools/parity/README.md`). The generators'
own source is taken out of the test files and compiled alone; the files are not imported.

The icons are made up for the tests (a red, a blue and an orange drop, a scroll, a green
"skill"); `table.json` is the tests' own table of them, with no price. The shipped
`assets/potion_table.json` is only asked to identify its own rows (`table` in
`scenes.json`); its prices are all zero and stay so.

`scenes.json` records the versions and lists the following; every entry but an icon carries
the recorded answer (`answer`):

- `icons` (5): each made-up icon on a plain slot, with its fingerprint.
- `slots` (25): counts on a slot in the controller's style, with the recorded run.
- `table` (214): rows of the shipped table identified from their own recorded
  fingerprints, keyboard and controller, Default and filtered.
- `scenes` (92), each cut to the part of the window the bar can be in and read whole:
  - `keyboard` (19) and `controller` (17): the bar in its two layouts at the window sizes
    the tests use (1280 x 720 to 2560 x 1440, Default, Ideal or either), moved a few
    pixels;
  - `count` (49): counts of one to four digits in both layouts;
  - `noisy` (5): smeared bars, counts cut, a pop-up over the bar: covered or noisy slots
    must decline;
  - `none` (2): no bar at all (a flat dark picture, noise).

Read by `internal/core/domain/potionbar_test.go`.

No picture here shows anything from a real game.
