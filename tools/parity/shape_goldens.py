"""Writes testdata/golden/shape: inputs and OpenCV/numpy outputs for the operations Phase 5 added to
internal/pixel (the shape finder's local contrast, the level badge's masks and drawn tiles).

msct's own script, like pixel_goldens.py: it calls cv2 and numpy directly on inputs it makes itself and
imports nothing from the reference. Each case uses the call, with the parameters, the reference makes for that
operation; the comment above each case names the reference file and function.

    "$SCRATCH/venv/bin/python" -I tools/parity/shape_goldens.py

Arrays are raw little-endian files (uint8 or float32, rows first), and manifest.json says the type and shape.
"""
import json
import sys
from pathlib import Path

import cv2
import numpy as np

ROOT = Path(__file__).resolve().parent.parent.parent
OUT = ROOT / "testdata" / "golden" / "shape"
BADGE = json.loads((ROOT / "assets" / "fonts_v2" / "badge.json").read_text(encoding="utf-8"))


def save(name, array):
    array = np.ascontiguousarray(array)
    kind = {"uint8": "u8", "float32": "f32"}[str(array.dtype)]
    (OUT / (name + "." + kind)).write_bytes(array.astype(array.dtype.newbyteorder("<")).tobytes())
    return {"file": name + "." + kind, "type": kind, "shape": list(array.shape)}


def main():
    cv2.setNumThreads(1)
    OUT.mkdir(parents=True, exist_ok=True)
    for old in OUT.glob("*.*"):
        if old.suffix in (".u8", ".f32", ".json"):
            old.unlink()
    rng = np.random.default_rng(20261212)
    cases = []

    # ---- box mean, 8 bit, replicated border (maple_exp._v2_text_mask: cv2.blur(V, (k, k), borderType=cv2.BORDER_REPLICATE)),
    # and the saturating difference from it (cv2.subtract)
    for name, shape, k in (("box_small", (20, 37), 31), ("box_mid", (48, 200), 45), ("box_wide", (70, 300), 63),
                           ("box_tiny", (9, 12), 33)):
        pic = rng.integers(0, 256, shape, dtype=np.uint8)
        pic[shape[0] // 3:shape[0] // 2, shape[1] // 4:shape[1] // 2] = 250         # (a bright patch: saturation both ways)
        blur = cv2.blur(pic, (k, k), borderType=cv2.BORDER_REPLICATE)
        cases.append({"name": name, "op": "box", "k": k,
                      "call": "cv2.blur(V, (k, k), borderType=cv2.BORDER_REPLICATE); cv2.subtract(V, blur)",
                      "pic": save(name + "_in", pic), "out": save(name + "_out", blur),
                      "diff": save(name + "_diff", cv2.subtract(pic, blur))})

    # ---- how bright text is: the 99.7th percentile of a contrast picture, off its histogram
    for name, shape in (("top_plain", (40, 300)), ("top_sparse", (64, 520))):
        pic = np.clip(rng.normal(8, 6, shape), 0, 255).astype(np.uint8)
        pic[10:17, 30:90:3] = 190
        tops = []
        for tile in (0, 128):
            top = 0
            for x in range(0, pic.shape[1], tile or pic.shape[1]):
                part = pic[:, x:x + tile] if tile else pic
                hist = cv2.calcHist([part], [0], None, [256], [0, 256]).ravel().cumsum()
                top = max(top, int(np.searchsorted(hist, 0.997 * hist[-1])))
            tops.append(top)
        cases.append({"name": name, "op": "top", "share": 0.997, "tile": 128,
                      "call": "np.searchsorted(cv2.calcHist([part], [0], None, [256], [0, 256]).ravel().cumsum(), 0.997 * total)",
                      "pic": save(name + "_in", pic), "whole": tops[0], "tiled": tops[1]})

    # ---- closing a mask with a k x k square (level_ocr.find_badge, label_letters: cv2.morphologyEx(MORPH_CLOSE))
    for k in (2, 3, 4, 5, 7, 14):
        mask = (rng.random((40, 90)) < 0.35).astype(np.uint8)
        mask[5:30, 10:60] |= (rng.random((25, 50)) < 0.8).astype(np.uint8)
        name = f"close_{k}"
        cases.append({"name": name, "op": "close", "k": k,
                      "call": "cv2.morphologyEx(mask, cv2.MORPH_CLOSE, np.ones((k, k), np.uint8))",
                      "mask": save(name + "_in", mask),
                      "out": save(name + "_out", cv2.morphologyEx(mask, cv2.MORPH_CLOSE, np.ones((k, k), np.uint8)))})

    # ---- np.percentile (level_ocr.read_digits: the 10th and 99.5th of the badge's blue channel)
    for name, n in (("pct_small", 37), ("pct_tiles", 30 * 52)):
        values = rng.integers(0, 256, n).astype(np.float32)
        cases.append({"name": name, "op": "percentile",
                      "call": "np.percentile(values, q)", "values": save(name + "_in", values),
                      "q": [10, 99.5, 0, 100, 50], "want": [float(np.percentile(values, q)) for q in (10, 99.5, 0, 100, 50)]})

    # ---- a badge digit's tile drawn at a scale that is not whole (level_ocr.render_tile: cv2.warpAffine, bilinear)
    n = 0
    for scale in (1.40625, 1.5, 1.5625, 1.875, 2.8125, 3.75):
        for digit, x0, ox, oy in (("8", 1.0, 0.0, 0.0), ("4", 1.0, -0.5, 1.0), ("7", 1.0, 0.375, -0.625)):
            mask = np.array([[c == "X" for c in row] for row in BADGE["glyphs"][digit]["rows"]], np.float32)
            h, w = int(13 * scale) + 2, int(11 * scale) + 2
            m = np.array([[1 / scale, 0, 0.5 / scale - 0.5 - (x0 + ox) / scale],
                          [0, 1 / scale, 0.5 / scale - 0.5 - (1 + oy) / scale]], np.float32)
            out = cv2.warpAffine(mask, m, (w, h), flags=cv2.WARP_INVERSE_MAP | cv2.INTER_LINEAR,
                                 borderMode=cv2.BORDER_CONSTANT, borderValue=0)
            name = f"warp_{n:02d}"
            n += 1
            cases.append({"name": name, "op": "warp", "scale": scale, "tx": x0 + ox, "ty": 1 + oy, "width": w, "height": h,
                          "call": "cv2.warpAffine(mask, m, (w, h), flags=cv2.WARP_INVERSE_MAP | cv2.INTER_LINEAR, "
                                  "borderMode=cv2.BORDER_CONSTANT, borderValue=0)",
                          "pic": save(name + "_in", mask), "out": save(name + "_out", out)})

    # ---- INTER_AREA to a fixed size, also where a side grows (maple_exp._v2_is_percent: a blob's mask to 7 x 7;
    # level_ocr.name_print: the name row's white to 96 x 12)
    for name, shape, size in (("area_blob_small", (6, 9), (7, 7)), ("area_blob_tall", (9, 6), (7, 7)),
                              ("area_blob_tiny", (5, 5), (7, 7)), ("area_blob_same", (7, 8), (7, 7)),
                              ("area_blob_big", (13, 12), (7, 7)), ("area_blob_whole", (14, 21), (7, 7)),
                              ("area_row_small", (11, 87), (96, 12)), ("area_row_mixed", (12, 90), (96, 12)),
                              ("area_row_mixed2", (13, 93), (96, 12)), ("area_row_big", (18, 137), (96, 12)),
                              ("area_row_huge", (47, 350), (96, 12))):
        pic = (rng.random(shape) < 0.45).astype(np.float32)
        cases.append({"name": name, "op": "area_any", "width": size[0], "height": size[1],
                      "call": "cv2.resize(plane, (w, h), interpolation=cv2.INTER_AREA)", "pic": save(name + "_in", pic),
                      "out": save(name + "_out", cv2.resize(pic, size, interpolation=cv2.INTER_AREA))})

    # ---- BGR -> grey, and an 8-bit picture shrunk the way the filter probe is (filter_ui._grey and shrink: to 820 x 46
    # there; smaller here, by the same factors, so the committed files stay small)
    for name, shape, size in (("grey_1080", (20, 281), (200, 14)), ("grey_2x", (28, 400), (200, 14)),
                              ("grey_1440", (26, 375), (200, 14))):
        bgr = rng.integers(0, 256, shape + (3,), dtype=np.uint8)
        bgr[:, ::7] = 255
        grey = cv2.cvtColor(bgr, cv2.COLOR_BGR2GRAY)
        cases.append({"name": name, "op": "grey", "width": size[0], "height": size[1],
                      "call": "cv2.resize(cv2.cvtColor(bgr, cv2.COLOR_BGR2GRAY), (w, h), interpolation=cv2.INTER_AREA)",
                      "bgr": save(name + "_in", bgr), "grey": save(name + "_grey", grey),
                      "out": save(name + "_out", cv2.resize(grey, size, interpolation=cv2.INTER_AREA))})

    manifest = {"about": "OpenCV and numpy outputs for internal/pixel's Phase 5 operations; written by tools/parity/shape_goldens.py",
                "opencv": cv2.__version__, "numpy": np.__version__, "python": sys.version.split()[0],
                "threads": cv2.getNumThreads(), "cases": cases}
    (OUT / "manifest.json").write_text(json.dumps(manifest, indent=1) + "\n", encoding="utf-8")
    total = sum(p.stat().st_size for p in OUT.iterdir())
    print(f"{len(cases)} cases, {total} bytes in {OUT}")


if __name__ == "__main__":
    main()
