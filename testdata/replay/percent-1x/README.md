# testdata/replay/percent-1x

A session on a bar that shows only its percentage, through a level-up: 18 whole-window
pictures of a 1024 x 768 game under a 28 row title bar, 1.5 seconds apart, named as
`tools/capture` names them. Written by `tools/parity` (the set `session`; see
`tools/parity/README.md`).

- The status bar with its "LV." badge is **drawn by a pinned test-scene generator** at the
  commit pinned in `tools/parity/README.md`, run with the network blocked. The name in it
  is made up.
- The EXP line is msct's own drawn bar (`tools/parity/exp_scenes.py`, `bar_scene`): the
  pinned generator that makes a bar show only its percentage can only paint out the number
  of a real bar, so it cannot show a percentage that changes.

`expected.json` says what every picture shows and what the session must add up to. The sums
are worked out in the script from the rules (the level's EXP times the percentage, rounded;
a level-up counted once the badge has shown the next level twice and the tracker has seen it
twice), not by running msct: 574 before the level-up, 708 for it, 651 after it, 1933 in
25.5 seconds. `tools/replay/main_test.go` holds the replay to it.

No picture here shows anything from a real game.
