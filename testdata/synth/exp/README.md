# testdata/synth/exp

EXP bars drawn from `assets/exp_font.json` with OpenCV, and what each one says. Written by
`tools/parity/exp_scenes.py`, msct's own script (see `tools/parity/README.md`). Nothing
downloaded was run to make them. The point is that these bars are not drawn by the Go
renderer that reads them.

Made with OpenCV 4.12.0, numpy 2.5.5, Python 3.14.6 on macOS arm64. `scenes.json` lists the
170 scenes.

- `bar_<scale>_<block|smooth>_<n>.png` (120): a piece of status bar in colour, with the
  label, white digits and green brackets, at every size the game draws its interface at.
  `block` is copied pixel for pixel (`cv2.INTER_NEAREST`, a whole step), `smooth` is
  `cv2.INTER_LINEAR`. Three of every twelve show only a percentage. Read by the colour
  finder and the digit reader together.
- `layout_<scale>_<n>_<what>.png` (50): a grey bar with the layout a finder would hand over,
  with fixed numbers (`random.Random(7)`), scales, blur, noise and covers. Read by the digit
  reader alone.

No picture here shows anything from a real game.
