# testdata/synth/filter

The piece of status bar the filter probe looks at, at four window sizes, as the game draws
it at "Default Ratio" and at "Default Ratio (Filter Applied)". Made from
`assets/filter_bar.npz` by the pinned test-scene generator (the stored bar enlarged
smoothly to the probe's size; for the filtered one its light greys pushed up until 11.5% of
the pixels are white), with the recorded answers of the pinned filter probe's measure and
vote on each, at the commit pinned in `tools/parity/README.md`. Written by `tools/parity`
(the set `probes`), which runs the pinned checkout's generators and reader functions, and
nothing else of it, with the network blocked (`tools/parity/README.md`).

`scenes.json` lists the 8 probes (`match`, `bright`, `vote`) and, under `boxes`, where the
probe is put at twelve window sizes.

The bar is the game's own art, the same for every player. No picture here shows a
character.
