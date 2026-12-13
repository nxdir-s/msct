# testdata/synth/badge

The status bar with its "LV." badge, **drawn by a pinned test-scene generator** at the
commit pinned in `tools/parity/README.md`, and the recorded answers of the pinned level and
name readers on each. Written by `tools/parity` (the set `badges`), which runs the pinned
checkout's generators and reader functions, and nothing else of it, with the network
blocked (`tools/parity/README.md`).

`scenes.json` lists the 242 scenes and records the versions. Each scene carries what must
come out (`expect`) and the recorded answer (`answer`, why in `answer_why`; for a filtered
scene also `answer_unfiltered`, the answer when the reader is not told of the filter):

- `plain` (37): the badge at digit heights 7, 11, 14, 22 and 28, levels from one digit to
  three; one read with odd sizes among those to try, one with a second orange box in reach.
- `size` (70): every UI scale the badge is tested at (1, 1.40625, 1.5, 1.875, 2, 2.8125,
  3.75), ten levels each.
- `filtered` (40): the same badge sharpened as the game's "Default Ratio (Filter Applied)"
  draws it, at the four scales the filter exists for.
- `refused` (6): what must not be read as a level: no orange box, no "LV." label, a label
  that is too short, a leading zero, a level over 250, a badge of none of the sizes tried.
- `name` (89): the name row under the class, for the character check, with
  `name_prints.png` (the recorded prints, 16 bit, one row each; `print_row` names a scene's
  row, and `answer_print` says whether a print was taken of the row with no name) and the
  `same_name` / `name_match` tables of what the recorded answers say of every pair.

The names in these pictures are made up. No picture here shows anything from a real game.
