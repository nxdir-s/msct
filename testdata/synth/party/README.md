# testdata/synth/party

Party lists **drawn by the pinned test-scene generators** from `assets/party_shapes.json`
at the commit pinned in `tools/parity/README.md`, and the recorded answers of the pinned
readers on each: the party list reader, and at the weak scales the colour count that is
taken there instead. Written by `tools/parity` (the set `party`), which runs the pinned
checkout's generators and reader functions, and nothing else of it, with the network
blocked (`tools/parity/README.md`). The generators' own source is taken out of the test
file and compiled alone; the file is not imported.

The "names" on these lists are black strokes the generator draws; no name is ever read. The
reader counts HP bars.

`scenes.json` records the versions, the hold (`hold_looks`, 5) and the weak scales
(`weak_scales`, 1.01 to 1.35), and lists:

- `bars` (45): one HP bar drawn at five UI scales, three kernels and three backgrounds,
  with what the shape matcher says of every offset (`agree`).
- `scenes` (235), each with what must come out (`expect`) and the recorded answer
  (`answer`):
  - `count` (95): lists of 1 to 6 members at the UI scales the tests use, with and without
    the UI size as a hint;
  - `weak` (52): lists at 1.04 to 1.32, where the reader declines and the colour count is
    taken (`gh`, the EXP digit height it is asked at, is in each scene);
  - `unclear` (29): what looks like a list and cannot be counted: bars apart, a lone bar,
    seven of them, black strokes across or between, and noise;
  - `filtered` (25): sharpened as "Default Ratio (Filter Applied)" draws it, the reader told
    so;
  - `alone` (13): a world with no list: alone, 1;
  - `hold` (11): a list that goes or is covered, look after look (`last` names the scene
    whose answer is handed over): the count is held for four looks, then given up;
  - `cut` (9): a list cut short, or by the window's bottom or right edge;
  - `start` (1): the first look of a session.

Read by `internal/core/domain/partybars_test.go`, together with the real party row
cut-outs in `testdata/frames/party_row_*` (`readers.json`).

No picture here shows anything from a real game.
