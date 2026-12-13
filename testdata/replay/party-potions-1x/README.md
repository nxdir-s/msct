# testdata/replay/party-potions-1x

A session with a party and potions: 60 whole-window pictures of a 1024 x 768 game under a
28 row title bar, 10 seconds apart, named as `tools/capture` names them. Written by
`tools/parity` (the set `party_session`; see `tools/parity/README.md`).

- The party list and the keyboard potion bar with its made-up icons are **drawn by the
  pinned test-scene generators**, at the commit pinned in `tools/parity/README.md`, run with
  the network blocked. Their own source is taken out of the test files and compiled alone;
  the files are not imported. The icons are those of `testdata/synth/potions/table.json`,
  so the replay is run with `-potion-table testdata/synth/potions/table.json`.
- The EXP line and the window are msct's own (`tools/parity/exp_scenes.py`, `bar_scene`).
- Every picture is also read by the pinned party reader (each look handed the one before)
  and potion bar reader, and the recorded answers are in `expected.json` (`answer`). The
  script stops if a reader gives a count other than the one drawn.

What happens: a kill worth 100 EXP at every picture from the third; alone at first; a list of
three is drawn from 100 s to 440 s; red potions are drunk all along and 50 bought at 280 s,
blue ones at 220, 380 and 420 s.

`expected.json` says what every picture shows and what the session and the log must add up
to, worked out in the script from the rules, not by running msct (`party_session_steps`
says each step):

- a party size is believed at the second look that reads it: 3 at 110 s, alone again at
  500 s; while the list is just gone (450 to 480 s) the size is held, shown as `~3`;
- the log drops the stretch open when the party size changes, so there are two lines: the
  party of three, 3,000 EXP in 300 s, and the last stretch alone, 800 EXP in 80 s, written
  at the stop;
- a stretch's potions are those used after its first look up to its last: 6 reds and 5
  blues in the first line, 2 reds in the second; the reds bought are not use;
- at the test's own made-up prices (a red 7, a blue 20; the shipped table has none) the
  lines cost 142 and 14, the session 177. No mesos box is in sight, so there is no net.

`tools/replay/party_test.go` holds the replay to it.

No picture here shows anything from a real game.
