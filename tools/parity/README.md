# tools/parity

Dev-only Python. Not part of the Go build, of `task`, or of any test: Go tests read only the
files these scripts have written, which are committed.

These are msct's own scripts. Two kinds:

**Scripts that run none of the reference's code.** They call OpenCV and numpy directly, on
inputs they make themselves, with the calls and parameters the reference makes.

| Script | Writes | Used by |
|---|---|---|
| `pixel_goldens.py` | `testdata/golden/pixel/`: inputs and OpenCV's outputs for every operation of `internal/pixel` | `internal/pixel/golden_test.go`, and `internal/core/domain/exppaint_test.go` for the font drawing |
| `exp_scenes.py` | `testdata/synth/exp/`: EXP bars drawn with OpenCV from `assets/exp_font.json`, and what each says | `internal/core/domain/expdigits_test.go`, `expreader_test.go`, `screen_test.go` |
| `shape_goldens.py` | `testdata/golden/shape/`: inputs and OpenCV's outputs for the operations Phase 5 added to `internal/pixel` | `internal/pixel/morph_test.go` |
| `glyph_goldens.py` | `testdata/golden/glyph/`: inputs and OpenCV's outputs for the operations Phase 6 added to `internal/pixel` (a grey dilation by an ellipse, an area shrink of a float picture, sums of a picture under a small template, a blur with nothing beyond the edge) | `internal/pixel/match_test.go` |
| `replay_scenes.py` | `testdata/replay/session-1x`, `window-2x`, `maps-1x`: three sessions as folders of whole-window pictures (drawn bars on a flat window with a title bar, named and spaced as `tools/capture` writes them), each with an `expected.json` of what every picture shows and what the session must add up to, worked out by hand in the script. `maps-1x` is for the log: a made-up map name in a drawn minimap box, on one map and then another, with the class from the copied `testdata/frames/status_gh7.png` in the status bar, and the lines the log must end with. Its `text.json` is not written by the script: it is what Vision answered, recorded with `GOOS=darwin go run ./tools/replay testdata/replay/maps-1x -record-text` after the pictures were drawn (delete it first when the pictures change) | `tools/replay/main_test.go`, `maps_test.go`, `tools/readframe` (`vision_test.go`, `main_test.go`), `internal/adapters/replay/adapter_test.go` |

**Scripts that run the reference** (`ref_*.py`). `CLAUDE.md` allows one thing: the
reference's test-scene generators and reader functions may be run to write test data, from a
checkout kept outside the repository, with the network blocked. Nothing else of the
reference is run: not its app, `main`, installer or updater, nor anything that shares or
uploads.

The pinned commit is `97049b7709f5c4d8f8805ff07b4432eb51d35428` (2026-11-01, v0.9.16-beta).
`ref_common.py` holds the same hash as `COMMIT`, and every JSON the two scripts write records
it under `commit`.

| Script | Writes | Used by |
|---|---|---|
| `ref_scenes.py` | `testdata/synth/badge/`, `percent_only/`, `filter/`: scenes from `tests/pics.py` (`badge_scene`, `percent_only`, `relabelled`) and the status bar probe, each with the reference reader's answer; `testdata/replay/percent-1x/`: a session on a bar with only a percentage, through a level-up, with `expected.json` worked out by hand in the script; `testdata/synth/mesos/`, `glyphs/`, `money/`: scenes from the generators inside `tests/test_v2.py` (`game_box`, `on_screen`, `fake_slot`, `sharpened`) and `tests/test_screen.py` (`money_window_picture`, `backgrounds`), each with the answer of `mesos_v2.read_mesos_v2`, `glyphs.read_run` or `maple_exp.find_money_window`; `testdata/replay/mesos-1x/`: a session with the mesos box, a misread and a shop visit, with `expected.json` worked out by hand in the script; `testdata/synth/party/`, `potions/`: party lists from `fake_party` and `synth_party_bar` (`tests/test_v2.py`) and potion bars from `make_window`, `make_cluster_window`, `draw_icon`, `test_table` (`tests/test_screen.py`) and `fake_slot`, each with the answer of `party_v3.read_party_v3` (and at the weak scales `maple_exp.find_party_bars`), `potion_bar.read_potions`, `potions.fingerprint` or `PotionTable.identify`; `testdata/replay/party-potions-1x/`: a session in which a party forms and leaves and potions are drunk, with `expected.json` worked out by hand in the script | `internal/core/domain/levelbadge_test.go`, `expshape_test.go`, `filterwatch_test.go`, `screen_parts_test.go`, `mesosbox_test.go`, `glyphrun_test.go`, `partybars_test.go`, `potionbar_test.go`; `tools/replay/main_test.go`, `party_test.go` |
| `ref_readers.py` | `testdata/golden/readers.json`: what the reference's readers return on every picture of `testdata/frames/` (both EXP finders and reader v2, the level badge, and for later phases mesos v2 and party v3) | `internal/core/domain/expshape_test.go`, `levelbadge_test.go` |
| `ref_common.py` | nothing: how the two load the reference | |
| `ref_stubs/tkinter/` | nothing: an empty stand-in for `tkinter`, which `maple_exp.py` imports for its window, so that importing it can open none | |

How they keep to the rule:

- **Only these modules are imported by name:** `maple_exp` (for `find_exp`, `find_exp_v2`,
  `find_money_window`, `EXP_TABLE`), `digits_v2`, `exp_font`, `filter_ui`, `glyphs`,
  `level_ocr`, `mesos_v2`, `party_shapes`, `party_v3`, `potion_bar`, `potions`, `ui_layout`, and `tests/pics.py`. `maple_exp` is the whole app in one file, so importing
  it also loads the modules it imports (`capture`, `glyphs`, `healthlog`, `ocr`,
  `party_shapes`, `platforms`, `potion_bar`, `potions`, `report`, `shadow`, `ui_gfx`,
  `ui_kit`, `ui_main`): their definitions only. Each was read first: none starts a window
  or a thread, touches the network or writes a file when imported, and `maple_exp`'s `main`
  sits behind `if __name__ == "__main__"`. Only the generators and reader functions are
  called. `tests/test_*.py` run every test when imported, so they are not imported; what
  they do around the generators is written again in `ref_scenes.py`.
- **Generators that live inside a test file are taken out of it by name.** `game_box`,
  `on_screen`, `fake_slot`, `fake_party`, `synth_party_bar`, `sharpened` (`tests/test_v2.py`)
  and `money_window_picture`, `backgrounds`, `make_window`, `make_cluster_window`,
  `draw_icon`, `test_table` (`tests/test_screen.py`) are defined in files that cannot be
  imported.
  `ref_common.test_functions` reads the file as text, keeps only the named functions and
  constants, and compiles those alone: no test and nothing else of the file runs.
- **The network is denied by the system**, not by good behaviour: every run goes through
  `sandbox-exec -p '(version 1)(allow default)(deny network*)'`. Check it first; inside the
  sandbox a connection must fail:

  ```
  sandbox-exec -p '(version 1)(allow default)(deny network*)' "$SCRATCH/venv/bin/python" -I -c \
      'import socket; socket.create_connection(("1.1.1.1", 443), 3)'    # PermissionError: Operation not permitted
  ```

- **Nothing is written beside the reference.** `MAPLE_EXP_DATA` points its data folder at an
  empty scratch directory (it stays empty), and no bytecode is written.
- `python -I` keeps the environment and the current directory out of the import path.

```
mkdir "$SCRATCH/ref" "$SCRATCH/ref-data"       # the checkout at the pinned commit, and an empty folder
"$SCRATCH/venv/bin/python" -I -m pip install --no-deps "mss==10.2.0" "pillow==13.0.0"   # maple_exp imports them
sandbox-exec -p '(version 1)(allow default)(deny network*)' "$SCRATCH/venv/bin/python" -I \
    tools/parity/ref_scenes.py "$SCRATCH/ref" "$SCRATCH/ref-data" [SET...]
sandbox-exec -p '(version 1)(allow default)(deny network*)' "$SCRATCH/venv/bin/python" -I \
    tools/parity/ref_readers.py "$SCRATCH/ref" "$SCRATCH/ref-data"
```

`ref_scenes.py` writes every set when none is named. The sets are `badges`, `bars`, `probes`,
`session` (Phase 5), `mesos`, `glyphs`, `money`, `mesos_session` (Phase 6) and `party`,
`potions`, `party_session` (Phase 8); naming some
rewrites only those folders.

## Running

From the repository root, from a throwaway virtualenv outside the repository:

```
python3 -m venv "$SCRATCH/venv"
"$SCRATCH/venv/bin/python" -I -m pip install "opencv-python-headless==4.12.0.88"
"$SCRATCH/venv/bin/python" -I -m pip install --no-deps "numpy==2.5.5"
"$SCRATCH/venv/bin/python" -I tools/parity/pixel_goldens.py
"$SCRATCH/venv/bin/python" -I tools/parity/exp_scenes.py
"$SCRATCH/venv/bin/python" -I tools/parity/replay_scenes.py
"$SCRATCH/venv/bin/python" -I tools/parity/shape_goldens.py
"$SCRATCH/venv/bin/python" -I tools/parity/glyph_goldens.py
```

The committed files were written with Python 3.14.6, OpenCV 4.12.0 (the reference asks for
`opencv-python-headless>=4.8,<5` and was built with 4.12), numpy 2.5.5, one OpenCV thread, on
macOS arm64. Each folder's `manifest.json` or `scenes.json` records the versions.

**Use numpy 2.3 or later on Python 3.14.** The OpenCV 4.12 wheel asks for numpy below 2.3,
and pip then picks 2.2.6, which on Python 3.14 changed an array in place behind a plain
expression while these scripts were being written. That is why numpy is installed second,
with `--no-deps`. (The arrays written with 2.2.6 and with 2.5.5 turned out byte for byte the
same, so the bug did not reach the goldens; do not rely on that.)

Running them again on the same platform rewrites the same bytes. On another platform a few
values can differ in the last place (see `testdata/golden/pixel/README.md`); the Go tests'
tolerances are stated for the committed files.
