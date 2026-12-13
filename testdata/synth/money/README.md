# testdata/synth/money

The buttons of a shop, a storage and a trade window, **drawn by a pinned test-scene
generator** over its backgrounds at the commit pinned in `tools/parity/README.md`, and the
recorded answer of the pinned money window finder on each. Written by `tools/parity` (the
set `money`), which runs the pinned checkout's generators and reader functions, and nothing
else of it, with the network blocked (`tools/parity/README.md`). The generator's own source
is taken out of the test file and compiled alone; the file is not imported.

Mesos that move while one of these windows is open are not earned, so the tracker must
know when one is. `scenes.json` lists the 113 scenes and records the versions. Each says
what must come out (`expect`) and the recorded answer (`answer`):

- `shop`, `storage`, `trade` (17 each): the window's buttons. That window must be told.
- none (17): the background alone.
- `chat` (17): orange chat lines, which have a button's colour and not its shape.
- `lonely` (14): one button without its partner.
- `mismatch` (14): two buttons that are not a pair.

The last four must give no window. The generator draws screens 5120, 1920 and 1280 pixels
wide over ten backgrounds. Whole screens of noise do not belong in a repository, so the
calm backgrounds are whole at 1280 and a band at 1920 (which is shrunk before it is looked
at), and the busy ones are cut down to the part with the window in it; `cut` says which
part, and the recorded answer is the cut picture's. Read by
`internal/core/domain/mesosbox_test.go`.

No picture here shows anything from a real game.
