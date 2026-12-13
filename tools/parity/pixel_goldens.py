"""Writes testdata/golden/pixel: inputs and OpenCV/numpy outputs for every operation of internal/pixel.

msct's own script. It calls cv2 and numpy directly on inputs it makes itself (random pictures, drawings of
assets/exp_font.json, and the reference's fixture pictures that are already in testdata/frames). It imports
nothing from the reference and runs none of its code: the reference's files are data (CLAUDE.md).

Each case uses the OpenCV call, with the parameters, that the reference makes for that operation; the
comment above each case names the reference file and function. cv2.setNumThreads(1) as in maple_exp.py.

Run from the repository root, from a throwaway virtualenv outside the repository:

    python3 -m venv "$SCRATCH/venv"
    "$SCRATCH/venv/bin/python" -I -m pip install "opencv-python-headless==4.12.0.88"
    "$SCRATCH/venv/bin/python" -I -m pip install --no-deps "numpy==2.5.5"
    "$SCRATCH/venv/bin/python" -I tools/parity/pixel_goldens.py

numpy is installed second and without dependencies because the OpenCV wheel asks for numpy < 2.3, and
numpy 2.2 on Python 3.14 corrupts arrays in place (seen while writing this script). See README.md.

Arrays are written as raw little-endian files (uint8, int32 or float32, rows first, channels last), and
manifest.json says the type and shape of each.
"""
import json
import math
import sys
from pathlib import Path

import cv2
import numpy as np

ROOT = Path(__file__).resolve().parent.parent.parent
OUT = ROOT / "testdata" / "golden" / "pixel"
FRAMES = ROOT / "testdata" / "frames"
FONT = json.loads((ROOT / "assets" / "exp_font.json").read_text(encoding="utf-8"))

S_STEP = 1.005          # digits_v2.S_STEP: the scale grid of the digit reader


def save(name, array, _seen={}):
    """Write one array; -> its manifest entry. An array already written is not written twice."""
    array = np.ascontiguousarray(array)
    kind = {"uint8": "u8", "int32": "i32", "float32": "f32"}[str(array.dtype)]
    data = array.astype(array.dtype.newbyteorder("<")).tobytes()
    key = (kind, array.shape, data)
    if key not in _seen:
        _seen[key] = name + "." + kind
        (OUT / _seen[key]).write_bytes(data)
    return {"file": _seen[key], "type": kind, "shape": list(array.shape)}


def fixture(name):
    """A reference fixture as cv2.imread gives it (BGR, uint8)."""
    pic = cv2.imread(str(FRAMES / name))
    assert pic is not None, name
    return pic


def glyph_canvas(text):
    """The text at design size as a 0..1 float32 picture, 7 rows (drawn from assets/exp_font.json)."""
    pen, items = 0, []
    for ch in text.replace(" ", ""):
        g = FONT["glyphs"][ch]
        items.append((pen + g["x0"], g))
        pen += g["adv"]
    width = max(x + g["w"] for x, g in items)
    pic = np.zeros((FONT["digit_height"], width), np.float32)
    for x, g in items:
        y = g["y0"] + FONT["digit_height"] - 1
        pic[y:y + g["h"], x:x + g["w"]] = np.array(g["rows"], np.float32) / 255
    return pic


def grid(n, t, scale):
    """Source coordinates of n screen pixels: pixel centres, the picture's corner at t (exp_font.sample)."""
    return ((np.arange(n) + 0.5 - t) / scale - 0.5).astype(np.float32)


def main():
    cv2.setNumThreads(1)
    OUT.mkdir(parents=True, exist_ok=True)
    for old in OUT.glob("*.*"):
        if old.suffix in (".u8", ".i32", ".f32", ".json"):
            old.unlink()
    rng = np.random.default_rng(20261211)
    cases = []

    # ---- BGR -> HSV, 8 bit (maple_exp.find_exp: cv2.cvtColor(bgr, cv2.COLOR_BGR2HSV))
    near_grey = np.clip(rng.integers(0, 256, (48, 64, 1)) + rng.integers(-3, 4, (48, 64, 3)), 0, 255).astype(np.uint8)
    ramp = np.zeros((16, 256, 3), np.uint8)
    for row in range(16):
        ramp[row, :, row % 3] = np.arange(256)
        ramp[row, :, (row + 1) % 3] = (row * 17) % 256
        ramp[row, :, (row + 2) % 3] = 255 - np.arange(256) if row >= 8 else (row * 31) % 256
    for name, bgr in (("hsv_random", rng.integers(0, 256, (64, 96, 3), dtype=np.uint8)), ("hsv_near_grey", near_grey),
                      ("hsv_ramp", ramp), ("hsv_fixture", fixture("exp_win-1920x1080.png"))):
        cases.append({"name": name, "op": "hsv", "call": "cv2.cvtColor(bgr, cv2.COLOR_BGR2HSV)",
                      "bgr": save(name + "_in", bgr),
                      "hsv": save(name + "_out", cv2.cvtColor(bgr, cv2.COLOR_BGR2HSV))})
    cases[-1]["png"] = "testdata/frames/exp_win-1920x1080.png"      # (the Go test also decodes the PNG itself)

    # ---- connected components, 8-connected, with statistics (maple_exp._blobs)
    masks = {f"cc_random_{int(d * 100)}": rng.random((48, 64)) < d for d in (0.2, 0.45, 0.6)}
    masks["cc_tall"] = rng.random((200, 37)) < 0.35
    checker = np.indices((20, 30)).sum(axis=0) % 2 == 0
    masks["cc_checker"] = checker
    lines = np.zeros((40, 60), bool)
    lines[::4, :] = True
    lines[:, ::7] ^= True
    masks["cc_lines"] = lines
    masks["cc_empty"] = np.zeros((9, 11), bool)
    masks["cc_full"] = np.ones((9, 11), bool)
    bar = fixture("exp_win-1920x1200.png")
    hue, sat, val = cv2.split(cv2.cvtColor(bar, cv2.COLOR_BGR2HSV))
    masks["cc_fixture_green"] = (sat >= 90) & (val >= 110) & (hue >= 26) & (hue <= 50)
    masks["cc_fixture_white"] = (sat < 70) & (val >= 140)
    for name, mask in masks.items():
        n, labels, stats, _ = cv2.connectedComponentsWithStats(mask.astype(np.uint8), connectivity=8)
        cases.append({"name": name, "op": "components",
                      "call": "cv2.connectedComponentsWithStats(mask.astype(np.uint8), connectivity=8)",
                      "mask": save(name + "_in", mask.astype(np.uint8)),
                      "count": int(n), "labels": save(name + "_labels", labels.astype(np.int32)),
                      "stats": save(name + "_stats", stats.astype(np.int32))})

    # ---- bilinear sampling at pixel centres (exp_font.sample: cv2.remap, INTER_LINEAR, constant border 0)
    pictures = {"digits": glyph_canvas("0123456789"), "line": glyph_canvas("68,601 [71.68%]"),
                "label": np.array(FONT["label"]["rows"], np.float32) / 255,
                "noise": rng.random((9, 13)).astype(np.float32)}
    samples = [("digits", 1.0, 2.0, 3.0), ("digits", 1.40625, 2.25, 1.5), ("digits", 2.0, 3.0, 2.0),
               ("digits", 2.0, 3.25, 2.75), ("digits", S_STEP ** 137, 4.5, 3.25), ("digits", 2.8125, 5.75, 4.0),
               ("line", 1.875, 3.3, 2.7), ("line", S_STEP ** 69, 2.123, 1.877), ("line", 2.5, 6.0, 6.5),
               ("label", 2.0, 1.0, 1.5), ("label", 1.40625, 0.4, 0.9), ("noise", 0.7, 1.0, 1.0),
               ("noise", 5.3, -3.2, 7.9), ("noise", 1.0, 0.5, 0.5)]
    drawn = {}
    for i, (which, scale, tx, ty) in enumerate(samples):
        pic = pictures[which]
        h, w = math.ceil(pic.shape[0] * scale + 2 * ty) + 1, math.ceil(pic.shape[1] * scale + 2 * abs(tx)) + 1
        xs, ys = grid(w, tx, scale), grid(h, ty, scale)
        mx, my = np.meshgrid(xs, ys)
        out = cv2.remap(pic, mx, my, cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0)
        name = f"sample_{i:02d}_{which}"
        drawn[name] = out
        cases.append({"name": name, "op": "sample",
                      "call": "cv2.remap(pic, mx, my, cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0)",
                      "scale": scale, "tx": tx, "ty": ty,
                      "pic": save(name + "_in", pic), "xs": save(name + "_xs", xs), "ys": save(name + "_ys", ys),
                      "out": save(name + "_out", out)})

    # ---- Gaussian blur of a float picture
    # digits_v2._soften: cv2.GaussianBlur(pic, (0, 0), blur, borderType=cv2.BORDER_REPLICATE), blur 0.7 and 1.2;
    # the reference's tests blur with the default border (tests/test_screen.py fake_layout: 0.8 x scale).
    blurs = [("sample_02_digits", 0.7, "replicate"), ("sample_02_digits", 1.2, "replicate"),
             ("sample_06_line", 0.7, "replicate"), ("sample_06_line", 1.2, "replicate"),
             ("sample_10_label", 1.2, "replicate"), ("sample_13_noise", 0.7, "replicate"),
             ("sample_06_line", 0.8 * 1.875, "reflect101"), ("sample_02_digits", 1.6, "reflect101"),
             ("sample_08_line", 2.0, "reflect101"), ("sample_13_noise", 3.2, "reflect101")]
    borders = {"replicate": cv2.BORDER_REPLICATE, "reflect101": cv2.BORDER_REFLECT_101}
    for i, (src, sigma, border) in enumerate(blurs):
        pic = drawn[src]
        name = f"blur_{i:02d}"
        cases.append({"name": name, "op": "blur",
                      "call": "cv2.GaussianBlur(pic, (0, 0), sigma, borderType=cv2.BORDER_" + border.upper() + ")",
                      "sigma": sigma, "border": border, "pic": save(name + "_in", pic),
                      "out": save(name + "_out", cv2.GaussianBlur(pic, (0, 0), sigma, borderType=borders[border]))})
    # ...and of an 8-bit colour picture (tests/test_screen.py "a heavy blur": cv2.GaussianBlur(p, (0, 0), 2.0))
    small = fixture("exp_win-1024x768.png")
    for i, sigma in enumerate((0.8, 2.0)):
        name = f"blur8_{i:02d}"
        cases.append({"name": name, "op": "blur8", "call": "cv2.GaussianBlur(bgr, (0, 0), sigma)",
                      "sigma": sigma, "border": "reflect101",
                      "bgr": save(name + "_in", small), "out": save(name + "_out", cv2.GaussianBlur(small, (0, 0), sigma))})

    # ---- area resize (maple_exp.build_templates: cv2.resize(bgr, None, fx=f, fy=f, interpolation=cv2.INTER_AREA))
    mid = fixture("exp_win-1920x1080.png")
    rnd8 = rng.integers(0, 256, (35, 43, 3), dtype=np.uint8)     # (odd sizes: a block cut by the edge)
    for which, pic in (("fixture", mid), ("random", rnd8)):
        for f in (0.75, 0.55, 0.4, 0.3, 0.5, 0.25):
            name = f"area_{which}_{int(f * 100)}"
            cases.append({"name": name, "op": "area", "call": "cv2.resize(bgr, None, fx=f, fy=f, interpolation=cv2.INTER_AREA)",
                          "fx": f, "fy": f, "bgr": save(name + "_in", pic),
                          "out": save(name + "_out", cv2.resize(pic, None, fx=f, fy=f, interpolation=cv2.INTER_AREA))})
    # ...of a float picture to a given size (maple_exp.py: cv2.resize(_whiteness(...), (64, 16), interpolation=cv2.INTER_AREA))
    plane = rng.random((45, 190)).astype(np.float32)
    for w, h in ((64, 16), (95, 15), (7, 7)):
        name = f"area_plane_{w}x{h}"
        cases.append({"name": name, "op": "area_plane", "call": "cv2.resize(plane, (w, h), interpolation=cv2.INTER_AREA)",
                      "width": w, "height": h,
                      "pic": save(name + "_in", plane),
                      "out": save(name + "_out", cv2.resize(plane, (w, h), interpolation=cv2.INTER_AREA))})

    # ---- linear resize, 8 bit (tests/test_screen.py: cv2.resize(bar, None, fx=s, fy=s, interpolation=cv2.INTER_LINEAR))
    for which, pic in (("fixture", small[:, 60:]), ("random", rnd8[:23, :31])):
        for f in (1.25, 1.5, 1.875, 2.8125, 0.6):
            name = f"linear_{which}_{int(f * 10000)}"
            cases.append({"name": name, "op": "linear", "call": "cv2.resize(bgr, None, fx=f, fy=f, interpolation=cv2.INTER_LINEAR)",
                          "fx": f, "fy": f, "bgr": save(name + "_in", pic),
                          "out": save(name + "_out", cv2.resize(pic, None, fx=f, fy=f, interpolation=cv2.INTER_LINEAR))})

    # ---- cubic resize of a float picture (maple_exp._ocr_votes: cv2.resize(whiteness, None, fx=s, fy=s, interpolation=cv2.INTER_CUBIC))
    white = rng.random((9, 21)).astype(np.float32)
    text = np.clip(cv2.GaussianBlur(cv2.resize(glyph_canvas("[1.02%]"), None, fx=2, fy=2,
                                               interpolation=cv2.INTER_NEAREST), (0, 0), 0.6), 0, 1)
    for which, pic, gh in (("random", white, 11.0), ("text", text, 14.0), ("text", text, 30.0)):
        for target in (36, 48, 60):
            s = target / gh
            name = f"cubic_{which}_{int(gh)}_{target}"
            cases.append({"name": name, "op": "cubic", "call": "cv2.resize(plane, None, fx=s, fy=s, interpolation=cv2.INTER_CUBIC)",
                          "fx": s, "fy": s, "pic": save(name + "_in", pic),
                          "out": save(name + "_out", cv2.resize(pic, None, fx=s, fy=s, interpolation=cv2.INTER_CUBIC))})

    # ---- unit rows and their dot products (digits_v2._unit and "_unit(window) @ bank.T")
    rows = np.stack([drawn["sample_02_digits"].reshape(-1)[:150], rng.random(150).astype(np.float32),
                     (rng.random(150) * 255).astype(np.float32), np.full(150, 0.25, np.float32),
                     np.zeros(150, np.float32)])
    unit = rows - rows.mean(axis=-1, keepdims=True)
    unit = unit / np.maximum(np.linalg.norm(unit, axis=-1, keepdims=True), 1e-6)
    cases.append({"name": "unit_rows", "op": "unit",
                  "call": "a - a.mean(axis=-1, keepdims=True); a / np.maximum(np.linalg.norm(a, axis=-1, keepdims=True), 1e-6)",
                  "rows": save("unit_rows_in", rows), "unit": save("unit_rows_out", unit),
                  "dots": save("unit_rows_dots", (unit @ unit.T).astype(np.float32))})

    manifest = {"about": "OpenCV and numpy outputs for internal/pixel; written by tools/parity/pixel_goldens.py",
                "opencv": cv2.__version__, "numpy": np.__version__, "python": sys.version.split()[0],
                "threads": cv2.getNumThreads(), "cases": cases}
    (OUT / "manifest.json").write_text(json.dumps(manifest, indent=1) + "\n", encoding="utf-8")
    total = sum(p.stat().st_size for p in OUT.iterdir())
    print(f"{len(cases)} cases, {total} bytes in {OUT}")


if __name__ == "__main__":
    main()
