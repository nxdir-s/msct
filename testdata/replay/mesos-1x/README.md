# testdata/replay/mesos-1x

A session with the mesos box: 32 whole-window pictures of a 1024 x 768 game under a 28 row
title bar, 1.5 seconds apart, named as `tools/capture` names them. Written by
`tools/parity` (the set `mesos_session`; see `tools/parity/README.md`).

- The mesos box and the shop's buttons are **drawn by the pinned test-scene generators**,
  at the commit pinned in `tools/parity/README.md`, run with the network blocked. Their
  own source is taken out of the test files and compiled alone; the files are not imported.
- The EXP line and the window are msct's own (`tools/parity/exp_scenes.py`, `bar_scene`).

What happens: the inventory opens at the fourth picture with 52,000 mesos; drops are picked
up, 150 at a time; the twelfth picture shows 58,300 for one look, a misread; a shop opens,
3,000 mesos of potions are bought, and it closes; three more drops; the inventory closes.

`expected.json` says what every picture shows (`mesos_shown`, `shop_shown`), what msct must
say after it (`says`) and what the session must add up to. The sums are worked out in the
script from the rules, not by running msct:

- the first count needs three looks that agree and is only a start, so nothing is gained
  before the seventh picture;
- a drop counts at the second look that shows it: six drops, 900 mesos;
- the misread is seen once, so it counts for nothing and is not left out either;
- the 3,000 spent while the shop is open are left out, not lost: gained stays at 450
  through the visit, and the window still counts as open for four seconds after its
  buttons are gone;
- the rate runs from the first count (9 s) to the last look that read the box (42 s):
  900 mesos in 33 s, 98,182 an hour. The five-minute rate needs a minute and is not known.

`tools/replay/main_test.go` holds the replay to it, look by look.

No picture here shows anything from a real game.
