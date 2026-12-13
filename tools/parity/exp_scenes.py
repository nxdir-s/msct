"""Writes testdata/synth/exp: EXP bars drawn from assets/exp_font.json with OpenCV, and what each one says.

msct's own script. It imports nothing from the reference and runs none of its code (CLAUDE.md: the
reference's files are data). The pictures are drawn here with cv2.remap and cv2.resize, so the Go reader is
tested on bars its own renderer did not draw. Two kinds, both made the way the reference's tests make theirs
(read from tests/test_screen.py and tests/test_v2.py, written again here):

- "bar": a piece of status bar in colour at design size (label, white digits, green brackets), scaled the way
  the game scales its interface: copied block for block at a whole step (cv2.INTER_NEAREST), smoothed
  otherwise (cv2.INTER_LINEAR). As test_v2.py's on_screen. Read by the colour finder and the digit reader.
- "layout": a grey bar and the layout a finder would hand over, as test_screen.py's fake_layout: the same
  numbers (random.Random(7)), scales, blur, noise (numpy default_rng(seed).normal) and covers. Read by the
  digit reader alone.

Run from the repository root, from the virtualenv described in pixel_goldens.py:

    "$SCRATCH/venv/bin/python" -I tools/parity/exp_scenes.py
"""
import json
import random
import sys
from pathlib import Path

import cv2
import numpy as np

ROOT = Path(__file__).resolve().parent.parent.parent
OUT = ROOT / "testdata" / "synth" / "exp"
FONT = json.loads((ROOT / "assets" / "exp_font.json").read_text(encoding="utf-8"))

BAR = np.array((62, 56, 50), np.float32)                # a dark status bar, BGR
WHITE = np.array((255, 255, 255), np.float32)
GREEN = np.array(FONT["bracket_bgr"], np.float32)


def line_text(exp, pct):
    """The line as the game writes it."""
    return (f"{exp:,} " if exp is not None else "") + f"[{pct:.2f}%]"


def positions(text):
    """[(char, cell start, ink start, glyph)] at design size; spaces are skipped."""
    pen, items = 0, []
    for ch in text.replace(" ", ""):
        g = FONT["glyphs"][ch]
        items.append((ch, pen, pen + g["x0"], g))
        pen += g["adv"]
    return items


def canvas(text):
    """The text at design size as coverage 0..1, 7 rows."""
    items = positions(text)
    pic = np.zeros((FONT["digit_height"], max(ink + g["w"] for _, _, ink, g in items)), np.float32)
    for _, _, ink, g in items:
        y = g["y0"] + FONT["digit_height"] - 1
        pic[y:y + g["h"], ink:ink + g["w"]] = np.array(g["rows"], np.float32) / 255
    return pic


def sample(pic, scale, tx, ty, shape):
    """A design-size picture at the screen's scale: bilinear at pixel centres, its corner at (tx, ty)."""
    h, w = shape
    xs = ((np.arange(w) + 0.5 - tx) / scale - 0.5).astype(np.float32)
    ys = ((np.arange(h) + 0.5 - ty) / scale - 0.5).astype(np.float32)
    mx, my = np.meshgrid(xs, ys)
    return cv2.remap(pic, mx, my, cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0)


def bar_scene(exp, pct, scale, block, shift):
    """A colour bar at design size, then scaled as the game does. -> BGR uint8"""
    text = line_text(exp, pct)
    lab = FONT["label"]
    tx, ty = 40 + shift, 10
    img = np.empty((30, 150 + shift, 3), np.float32)
    img[:] = BAR
    grey = np.array(lab["rows"], np.float32)
    img[ty + lab["dy"]:ty + lab["dy"] + lab["h"], tx + lab["dx"]:tx + lab["dx"] + lab["w"]] = grey[:, :, None]
    for ch, _, ink, g in positions(text):
        cover = (np.array(g["rows"], np.float32) / 255)[:, :, None]
        y = ty + g["y0"] + FONT["digit_height"] - 1
        part = img[y:y + g["h"], tx + ink:tx + ink + g["w"]]
        part[:] = part * (1 - cover) + (GREEN if ch in "[]" else WHITE) * cover
    img = img.astype(np.uint8)
    if scale == 1:
        return img
    how = cv2.INTER_NEAREST if block else cv2.INTER_LINEAR
    return cv2.resize(img, None, fx=scale, fy=scale, interpolation=how)


def layout_scene(exp, pct, scale, noise=0.0, blur=0.0, cover=None, seed=1):
    """A grey bar drawn from the font alone and the layout a finder would hand over. -> (grey uint8, layout)"""
    text = line_text(exp, pct)
    lab = FONT["label"]
    h, w = round(40 * scale) + 20, round(150 * scale) + 20
    tx, ty = 40 + 30 * scale, 10 + 5 * scale
    ink = sample(canvas(text), scale, tx, ty, (h, w))
    label = np.array(lab["rows"], np.float32) / 255
    at = (tx + lab["dx"] * scale, ty + lab["dy"] * scale)
    drawn = sample(label, scale, at[0], at[1], (h, w))
    inside = sample(np.ones_like(label), scale, at[0], at[1], (h, w))
    grey = np.full((h, w), 70.0, np.float32) * (1 - inside) + drawn * 255 * inside
    grey = grey + (255 - grey) * ink
    if blur:
        grey = cv2.GaussianBlur(grey, (0, 0), blur)
    if noise:
        grey = grey + np.random.default_rng(seed).normal(0, noise, grey.shape)
    grey = np.clip(grey, 0, 255).astype(np.uint8)
    if cover:
        grey[int(ty):int(ty + 7 * scale), int(tx + cover[0] * scale):int(tx + cover[1] * scale)] = 60
    items = positions(text)
    digits = [it for it in items if it[0].isdigit()]
    n_exp = len(digits) - len(f"{pct:.2f}".replace(".", ""))
    cell = lambda it: {"cx": tx + scale * (it[1] + 2.5), "w": 5 * scale, "wide": False}
    last = items[-1]
    layout = {"gh": 7 * scale * 1.05, "cy": ty + 3.5 * scale,
              "exp": [cell(it) for it in digits[:n_exp]],
              "pct": [cell(it) for it in digits[n_exp:]] + [{"cx": tx + scale * (items[-2][1] + 3.5), "w": 7 * scale, "wide": True}],
              "box": [tx + scale * items[0][2], ty, tx + scale * (last[2] + last[3]["w"]), ty + 7 * scale]}
    return grey, layout


def main():
    cv2.setNumThreads(1)
    OUT.mkdir(parents=True, exist_ok=True)
    for old in OUT.glob("*"):
        if old.suffix in (".png", ".json"):
            old.unlink()
    scenes = []

    # ---- colour bars at every size the game draws its interface at
    sizes = [(1.0, True), (1.25, False), (1.40625, False), (1.5625, False), (1.875, False), (2.0, True), (2.0, False),
             (2.8125, False), (3.0, True), (3.75, False)]
    numbers = [(68601, 71.68), (38849, 61.02), (32813, 3.02), (7, 0.05), (999999, 99.99), (1204567, 10.00),
               (None, 36.62), (None, 71.68), (None, 6.03)]
    rnd = random.Random(20261211)
    for scale, block in sizes:
        for i, (exp, pct) in enumerate(numbers + [(rnd.randint(1, 999999), rnd.randint(0, 9999) / 100) for _ in range(3)]):
            name = f"bar_{scale:.4f}_{'block' if block else 'smooth'}_{i:02d}.png"
            cv2.imwrite(str(OUT / name), bar_scene(exp, pct, scale, block, shift=i % 4), [cv2.IMWRITE_PNG_COMPRESSION, 9])
            scenes.append({"file": name, "kind": "bar", "scale": scale, "block": block, "exp": exp, "pct": f"{pct:.2f}"})

    # ---- grey bars with their layouts, as the reference's tests make them (tests/test_screen.py, fake_layout)
    rng = random.Random(7)
    for scale in (1.0, 1.5, 2.0, 3.0, 4.0):
        cases = [("random", rng.randint(1, 9_999_999), rng.randint(0, 9999) / 100, {}) for _ in range(6)]
        cases += [("plain", 38849, 61.02, {}),
                  ("blurred_noisy", 38849, 61.02, {"noise": 14, "blur": 0.8 * scale}),
                  ("first_digits_covered", 38849, 61.02, {"cover": (0, 14)}),
                  ("middle_digit_covered", 38849, 61.02, {"cover": (16.5, 23)})]
        for i, (what, exp, pct, how) in enumerate(cases):
            grey, layout = layout_scene(exp, pct, scale, **how)
            name = f"layout_{scale:.1f}_{i:02d}_{what}.png"
            cv2.imwrite(str(OUT / name), grey, [cv2.IMWRITE_PNG_COMPRESSION, 9])
            scenes.append({"file": name, "kind": "layout", "what": what, "scale": scale, "exp": exp, "pct": f"{pct:.2f}",
                           "layout": layout})

    about = {"about": "EXP bars drawn with OpenCV from assets/exp_font.json; written by tools/parity/exp_scenes.py",
             "opencv": cv2.__version__, "numpy": np.__version__, "python": sys.version.split()[0], "scenes": scenes}
    (OUT / "scenes.json").write_text(json.dumps(about, indent=1) + "\n", encoding="utf-8")
    total = sum(p.stat().st_size for p in OUT.iterdir())
    print(f"{len(scenes)} scenes, {total} bytes in {OUT}")


if __name__ == "__main__":
    main()
