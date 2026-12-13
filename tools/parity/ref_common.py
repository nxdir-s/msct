"""What tools/parity's two reference-running scripts share: how the reference is loaded, and how its
answers are written down.

msct's own file. The owner allows `tools/parity` to run the reference's test-scene generators and reader
functions, and nothing else of it, with the network blocked (CLAUDE.md, "Limits"). So:

- the reference is a checkout of the commit pinned in tools/parity/README.md, kept outside the repository and handed
  over as an argument; nothing is read from the network here;
- only these modules are imported: maple_exp (find_exp, find_exp_v2, find_money_window, find_party_bars,
  EXP_TABLE), digits_v2, exp_font, level_ocr, filter_ui, ui_layout, glyphs, mesos_v2, party_shapes, party_v3,
  potion_bar, potions and tests/pics (the generators). Never
  run: maple_exp's App, main, check_for_update, post_*; build*.py, check_macos.py, release_plan.py, report.py's
  sending, server/;
- the generators the reference's tests define inside tests/test_v2.py and tests/test_screen.py (game_box,
  on_screen, fake_slot, money_window_picture...) cannot be imported: those files run every test when imported.
  test_functions() takes the named functions' own source out of the file and compiles only that;
- maple_exp imports tkinter for its window. ref_stubs/tkinter takes its place, so no window can be made;
- MAPLE_EXP_DATA points the reference's data folder at a scratch directory (it writes nothing at import, and
  with that variable set its own sharing is off).

Run through README.md's command line: sandbox-exec with the network denied, python -I.
"""
import os
import sys
from pathlib import Path

ROOT = Path(__file__).resolve().parent.parent.parent
COMMIT = "97049b7709f5c4d8f8805ff07b4432eb51d35428"         # tools/parity/README.md


def load_reference(ref, data):
    """Puts the reference checkout on sys.path behind the tkinter stand-in and imports what is used. -> a dict
    of the modules. `data`: a scratch folder for the reference's data directory."""
    ref, data = Path(ref).resolve(), Path(data).resolve()
    if ROOT in ref.parents or ref == ROOT:
        raise SystemExit("the reference checkout must not be inside the repository")
    if not (ref / "maple_exp.py").is_file() or not (ref / "tests" / "pics.py").is_file():
        raise SystemExit(f"{ref} is not a checkout of the reference")
    sys.dont_write_bytecode = True                          # nothing is written beside the reference's files
    os.environ["MAPLE_EXP_DATA"] = str(data)
    sys.path[:0] = [str(Path(__file__).resolve().parent / "ref_stubs"), str(ref), str(ref / "tests")]
    import cv2
    cv2.setNumThreads(1)
    import maple_exp
    import digits_v2
    import exp_font
    import filter_ui
    import glyphs
    import level_ocr
    import mesos_v2
    import party_shapes
    import party_v3
    import pics
    import potion_bar
    import potions
    import ui_layout
    if maple_exp.DATA_DIR != data:
        raise SystemExit("the reference did not take the scratch data folder")
    return {"maple_exp": maple_exp, "digits_v2": digits_v2, "exp_font": exp_font, "filter_ui": filter_ui,
            "glyphs": glyphs, "level_ocr": level_ocr, "mesos_v2": mesos_v2, "party_shapes": party_shapes,
            "party_v3": party_v3, "pics": pics, "potion_bar": potion_bar, "potions": potions, "ui_layout": ui_layout,
            "ref": ref}


def test_functions(mods, file, names, env):
    """The generators the reference's tests define in tests/<file>, by name: the source of those functions (and
    of the plain assignments that carry one of the names) is taken out of the file and compiled by itself, into
    `env`, which must hold what they use (np, cv2, glyphs...). Nothing else of the file runs: its tests do not.
    -> env."""
    import ast
    path = Path(mods["ref"]) / "tests" / file
    tree = ast.parse(path.read_text(encoding="utf-8"))

    def carried(node):
        if isinstance(node, ast.FunctionDef):
            return [node.name]
        if isinstance(node, ast.Assign) and len(node.targets) == 1:
            target = node.targets[0]
            parts = target.elts if isinstance(target, ast.Tuple) else [target]
            if all(isinstance(e, ast.Name) for e in parts):
                return [e.id for e in parts]
        return []

    picked, seen = [], set()
    for node in tree.body:
        got = carried(node)
        if got and all(name in names for name in got) and not seen & set(got):   # (the first of each name)
            picked.append(node)
            seen |= set(got)
    if seen != set(names):
        raise SystemExit(f"tests/{file} does not define {sorted(set(names) - seen)}")
    exec(compile(ast.Module(body=picked, type_ignores=[]), str(path), "exec"), env)
    return env


def about(mods, what):
    """The header every written JSON starts with."""
    import cv2
    import numpy as np
    return {"about": what, "commit": COMMIT, "opencv": cv2.__version__, "numpy": np.__version__,
            "python": sys.version.split()[0]}


def layout_facts(lay):
    """A Layout as plain numbers (no picture), or None."""
    if lay is None:
        return None
    return {"gh": float(lay.gh), "cy": float(lay.cy), "box": [int(v) for v in lay.box],
            "exp": [[round(float(c[0]), 3), round(float(c[1]), 3), c[2]] for c in lay.exp],
            "pct": [[round(float(c[0]), 3), round(float(c[1]), 3), c[2]] for c in lay.pct]}


def answer_facts(got):
    """A reader's (exp, pct) as {"exp": ..., "pct": "71.68"}, or None. The percentage is text, so it is exact."""
    if got is None:
        return None
    return {"exp": got[0], "pct": f"{got[1]:.2f}"}


def exp_facts(mods, bgr):
    """What the reference's two finders and reader v2 make of one picture."""
    m, d2, font = mods["maple_exp"], mods["digits_v2"], mods["exp_font"].load()
    out = {}
    for name, lay in (("colour", m.find_exp(bgr)), ("shape", m.find_exp_v2(bgr)),
                      ("shape_filtered", m.find_exp_v2(bgr, filtered=True))):
        info = {}
        got = d2.read_layout_v2(font, lay, info) if lay is not None else None
        scores = None
        if info:                                            # (best and lead are per digit: the worst of each is kept)
            scores = {"digits": info["digits"], "digit": round(float(min(info["best"])), 4),
                      "lead": round(float(min(info["lead"])), 4), "line": round(float(info["line"]), 4),
                      "label": round(float(info["label"]), 4), "blur": float(info["blur"]),
                      "scale": round(float(info["scale"]), 5)}
        out[name] = {"layout": layout_facts(lay), "read": answer_facts(got), "scores": scores}
    return out
