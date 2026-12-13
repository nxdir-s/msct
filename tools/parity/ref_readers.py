"""Writes testdata/golden/readers.json: what the reference's readers return on each real fixture in
testdata/frames/ (the plan's third kind of parity data).

msct's own script; it runs the reference's reader functions and nothing else of it (ref_common.py says what
and how). For every picture:

- "exp": the colour finder (maple_exp.find_exp), the shape finder (find_exp_v2, also with filtered=True), each
  as its layout and as what reader v2 (digits_v2.read_layout_v2) reads from that layout;
- "badge" (status_gh*): level_ocr.read_level at the place screen_parts.json gives, with its reason;
- "mesos" (inventory_gh*): mesos_v2.read_mesos_v2 at the picture's own UI scale, for Phase 6;
- "party" (party_row_*): party_v3.read_party_v3 on the cut-out alone and, as the reference's test does, on four
  rows pasted onto a 1366 x 768 picture, for Phase 8.

The class name is OCR (Tesseract in the reference) and is not recorded.

    sandbox-exec -p '(version 1)(allow default)(deny network*)' "$SCRATCH/venv/bin/python" -I \
        tools/parity/ref_readers.py "$SCRATCH/ref" "$SCRATCH/ref-data"
"""
import json
import sys
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
import ref_common  # noqa: E402  (msct's own module, next to this file)

FRAMES = ref_common.ROOT / "testdata" / "frames"
OUT = ref_common.ROOT / "testdata" / "golden" / "readers.json"


def main():
    if len(sys.argv) != 3:
        raise SystemExit("usage: ref_readers.py REFERENCE_CHECKOUT SCRATCH_DATA_DIR")
    mods = ref_common.load_reference(sys.argv[1], sys.argv[2])
    import cv2
    import numpy as np
    level_ocr, mesos_v2, party_v3 = mods["level_ocr"], mods["mesos_v2"], mods["party_v3"]
    parts = json.loads((FRAMES / "screen_parts.json").read_text(encoding="utf-8"))
    frames = {}
    for path in sorted(FRAMES.glob("*.png")):
        raw = cv2.imread(str(path), cv2.IMREAD_UNCHANGED)
        bgr = np.ascontiguousarray(raw[:, :, :3])
        entry = {"size": [int(raw.shape[1]), int(raw.shape[0])], "channels": int(raw.shape[2]),
                 "exp": ref_common.exp_facts(mods, bgr)}
        if path.name in parts["status"]:
            info = parts["status"][path.name]
            scale = info["gh"] / 7
            look = {}
            level = level_ocr.read_level(bgr, info["x0"], info["cy"], info["gh"], [scale], look)
            entry["badge"] = {"x0": info["x0"], "cy": info["cy"], "gh": info["gh"], "scales": [scale],
                              "level": level, "why": look.get("why", "")}
        if path.name in parts["inventory"]:
            info = parts["inventory"][path.name]
            scale = info["gh"] / 7
            look, _ = mesos_v2.read_mesos_v2(bgr, [scale])
            entry["mesos"] = {"scales": [scale], "value": look.value, "why": look.why,
                              "boxes": [[[int(v) for v in rect], value] for rect, value in look.boxes],
                              "legacy_truth": info["mesos"]}
        if path.name.startswith("party_row_"):
            alone = party_v3.read_party_v3(bgr)
            alpha = raw[..., 3:] / 255.0
            step = int(raw.shape[0])                        # (rows one under the other, as tests/test_screen.py pastes them)
            win = np.full((768, 1366, 3), 60, np.uint8)
            rows = 0
            for i in range(4):
                y = 300 + i * step
                if y + raw.shape[0] > win.shape[0] or 900 + raw.shape[1] > win.shape[1]:
                    break
                reg = win[y:y + raw.shape[0], 900:900 + raw.shape[1]]
                reg[:] = (raw[..., :3] * alpha + reg * (1 - alpha)).astype(np.uint8)
                rows += 1
            pasted = party_v3.read_party_v3(win) if rows == 4 else None
            entry["party"] = {"alone": {"count": alone.count, "why": alone.why},
                              "four_rows_on_1366x768": pasted and {"count": pasted.count, "why": pasted.why},
                              "row_step": step}
        frames[path.name] = entry
    doc = ref_common.about(mods, "what the readers return on each picture of testdata/frames; "
                                 "written by tools/parity/ref_readers.py")
    doc["frames"] = frames
    OUT.parent.mkdir(parents=True, exist_ok=True)
    OUT.write_text(json.dumps(doc, indent=1) + "\n", encoding="utf-8")
    print(f"{len(frames)} frames, {OUT.stat().st_size} bytes in {OUT}")
    for name, entry in frames.items():
        e = entry["exp"]
        print(f"  {name:28s} colour {e['colour']['read']} shape {e['shape']['read']} filtered {e['shape_filtered']['read']}"
              + (f" badge {entry['badge']['level']} ({entry['badge']['why']})" if "badge" in entry else "")
              + (f" mesos {entry['mesos']['value']} ({entry['mesos']['why']})" if "mesos" in entry else "")
              + (f" party {entry['party']}" if "party" in entry else ""))


if __name__ == "__main__":
    main()
