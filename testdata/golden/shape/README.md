# testdata/golden/shape

Inputs and OpenCV's outputs for the operations Phase 5 added to `internal/pixel`: the box
mean and the percentile of the shape finder's local contrast, the closing and the "any
pixel" shrink of the level badge's masks, the warp its tiles are drawn with, the grey
conversion and the top share of a picture. Written by `tools/parity/shape_goldens.py`,
msct's own script: like `pixel_goldens.py` it calls OpenCV and numpy directly on inputs it
makes itself, with the calls and the parameters msct's readers need, and runs nothing
downloaded. `manifest.json` lists the 46 cases and records the versions.

Arrays are raw little-endian files (`.u8`, `.f32`, rows first). Read by
`internal/pixel/morph_test.go`.
