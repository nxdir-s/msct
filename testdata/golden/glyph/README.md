# testdata/golden/glyph

Inputs and OpenCV's outputs for the operations Phase 6 added to `internal/pixel`: the grey
dilation by an ellipse that thickens the mesos box's ink, the area shrink of a float
picture by a factor, the sums of a picture under a small template (the box's frame lines
and the run reader's coarse look), and the blur with nothing beyond the edge that stands in
for the game's sharpening filter. Written by `tools/parity/glyph_goldens.py`, msct's own
script: like `pixel_goldens.py` and `shape_goldens.py` it calls OpenCV and numpy directly
on inputs it makes itself, with the calls and the parameters msct's readers need, and runs
nothing downloaded. `manifest.json` lists the 25 cases and records the versions.

Arrays are raw little-endian float32 files (`.f32`, rows first). Read by
`internal/pixel/match_test.go`.
