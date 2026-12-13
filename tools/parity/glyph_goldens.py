"""Writes testdata/golden/glyph: inputs and OpenCV outputs for the operations Phase 6 added to internal/pixel
(what the mesos box reader and the glyph run reader need: a grey dilation by an ellipse, an area shrink of a
float picture by a factor, sums of a picture under a small template, a blur with nothing beyond the edge).

msct's own script, like pixel_goldens.py and shape_goldens.py: it calls cv2 and numpy directly on inputs it
makes itself and imports nothing from the reference. Each case uses the call, with the parameters, the reference
makes for that operation; the comment above each case names the reference file and function.

    "$SCRATCH/venv/bin/python" -I tools/parity/glyph_goldens.py

Arrays are raw little-endian float32 files (rows first), and manifest.json says the shape.
"""
import json
import math
import sys
from pathlib import Path

import cv2
import numpy as np

ROOT = Path(__file__).resolve().parent.parent.parent
OUT = ROOT / "testdata" / "golden" / "glyph"


def save(name, array):
    array = np.ascontiguousarray(array, np.float32)
    (OUT / (name + ".f32")).write_bytes(array.astype(array.dtype.newbyteorder("<")).tobytes())
    return {"file": name + ".f32", "type": "f32", "shape": list(array.shape)}


def main():
    cv2.setNumThreads(1)
    OUT.mkdir(parents=True, exist_ok=True)
    for old in OUT.glob("*.*"):
        if old.suffix in (".f32", ".json"):
            old.unlink()
    rng = np.random.default_rng(20261213)
    cases = []

    # ---- the lightest of a pixel's surroundings (mesos_v2.ink_picture: cv2.dilate by an ellipse 2r+1 across,
    # r = ceil(2.5 x UI scale))
    for scale in (1.0, 1.25, 1.40625, 1.875, 2.0, 2.8125, 3.0, 3.75):
        r = int(math.ceil(2.5 * scale))
        name = f"dilate_{r}"
        if any(c["name"] == name for c in cases):
            continue
        pic = rng.integers(0, 256, (3 * r + 7, 4 * r + 9)).astype(np.float32)
        out = cv2.dilate(pic, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1)))
        cases.append({"name": name, "op": "dilate", "r": r,
                      "call": "cv2.dilate(gray, cv2.getStructuringElement(cv2.MORPH_ELLIPSE, (2 * r + 1, 2 * r + 1)))",
                      "pic": save(name + "_in", pic), "out": save(name + "_out", out)})

    # ---- a float picture shrunk by 1/scale (mesos_v2.find_boxes and _spots: cv2.resize(gray, None, fx=1/scale,
    # fy=1/scale, interpolation=cv2.INTER_AREA))
    for n, (scale, shape) in enumerate(((1.25, (23, 41)), (1.40625, (30, 47)), (1.5625, (19, 50)), (1.875, (35, 38)),
                                        (2.0, (26, 40)), (2.0, (27, 41)), (2.5, (31, 46)), (2.8125, (30, 53)),
                                        (3.0, (24, 51)), (3.0, (25, 50)), (3.75, (40, 55)))):
        pic = rng.integers(0, 256, shape).astype(np.float32)
        name = f"shrink_{n:02d}"
        out = cv2.resize(pic, None, fx=1.0 / scale, fy=1.0 / scale, interpolation=cv2.INTER_AREA)
        cases.append({"name": name, "op": "shrink", "scale": scale,
                      "call": "cv2.resize(gray, None, fx=1.0 / scale, fy=1.0 / scale, interpolation=cv2.INTER_AREA)",
                      "pic": save(name + "_in", pic), "out": save(name + "_out", out)})

    # ---- a picture's sums under a small template (glyphs._coarse: cv2.matchTemplate(TM_CCORR); mesos_v2._spots:
    # TM_SQDIFF). OpenCV works these out through a Fourier transform, so they agree to rounding, not bit for bit.
    for n, (shape, tshape) in enumerate((((17, 16), (10, 5)), ((24, 45), (11, 8)), ((12, 9), (11, 8)), ((10, 5), (10, 5)))):
        pic = (rng.random(shape) * 1.2).astype(np.float32)
        tpl = (rng.random(tshape) < 0.4).astype(np.float32)
        name = f"match_{n:02d}"
        cases.append({"name": name, "op": "match",
                      "call": "cv2.matchTemplate(pic, tpl, cv2.TM_CCORR); cv2.matchTemplate(pic, tpl, cv2.TM_SQDIFF)",
                      "pic": save(name + "_in", pic), "tpl": save(name + "_tpl", tpl),
                      "ccorr": save(name + "_ccorr", cv2.matchTemplate(pic, tpl, cv2.TM_CCORR)),
                      "sqdiff": save(name + "_sqdiff", cv2.matchTemplate(pic, tpl, cv2.TM_SQDIFF))})

    # ---- a blur that reads nothing beyond the edge (glyphs.sharpened: cv2.GaussianBlur(plane, (0, 0), sigma,
    # borderType=cv2.BORDER_CONSTANT), sigma = 0.55 x UI scale)
    for scale in (1.40625, 1.875, 2.0, 2.8125, 3.75):
        pic = (rng.random((int(12 * scale) + 6, int(8 * scale) + 6)) * 255).astype(np.float32)
        name = f"blur_{scale:.4f}"
        out = cv2.GaussianBlur(pic, (0, 0), 0.55 * scale, borderType=cv2.BORDER_CONSTANT)
        cases.append({"name": name, "op": "blur", "sigma": 0.55 * scale,
                      "call": "cv2.GaussianBlur(plane, (0, 0), sigma, borderType=cv2.BORDER_CONSTANT)",
                      "pic": save(name + "_in", pic), "out": save(name + "_out", out)})

    manifest = {"about": "OpenCV outputs for internal/pixel's Phase 6 operations; written by tools/parity/glyph_goldens.py",
                "opencv": cv2.__version__, "numpy": np.__version__, "python": sys.version.split()[0],
                "threads": cv2.getNumThreads(), "cases": cases}
    (OUT / "manifest.json").write_text(json.dumps(manifest, indent=1) + "\n", encoding="utf-8")
    total = sum(p.stat().st_size for p in OUT.iterdir())
    print(f"{len(cases)} cases, {total} bytes in {OUT}")


if __name__ == "__main__":
    main()
