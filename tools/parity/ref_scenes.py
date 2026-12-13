"""Writes the test scenes that come from the reference's own generators (the plan's second kind of parity data),
each with what the scene shows and what the reference's reader answers on it:

  testdata/synth/badge/         tests/pics.py badge_scene: the "LV." badge at every UI scale the reference's
                                tests use, the scenes it must refuse, the sharpened ("filter applied") ones, and
                                the name rows its character check is tested on (names made up by the tests)
  testdata/synth/percent_only/  tests/pics.py percent_only and relabelled on the real EXP bars of
                                testdata/frames, and the recoloured copies tests/test_screen.py reads with
                                the shape finder
  testdata/synth/filter/        the status bar probe at a few window sizes, Default and "filter applied", made
                                from assets/filter_bar.npz the way tests/test_filter.py makes them, with
                                filter_ui.measure's answer
  testdata/replay/percent-1x/   a session on a bar that shows only its percentage, through a level-up, as a
                                folder of whole-window pictures for tools/replay: the status bar with its
                                "LV." badge is tests/pics.py badge_scene, the EXP line is msct's own drawn bar
                                (exp_scenes.bar_scene), because the reference's percent_only only blanks the
                                number of a real bar and cannot show another percentage

  testdata/synth/mesos/         tests/test_v2.py game_box and on_screen: the mesos box at the UI scales the
                                reference's tests use and a few more, see-through, covered, without its coin,
                                two at once, sharpened; with mesos_v2.read_mesos_v2's answer on each
  testdata/synth/glyphs/        tests/test_v2.py fake_slot: a potion slot with a count drawn from
                                assets/fonts_v2/potion_count.json, with glyphs.read_run's answer (the run reader
                                Phase 6 ports; the slots themselves are Phase 8's)
  testdata/synth/money/         tests/test_screen.py money_window_picture over its backgrounds: the buttons of
                                a shop, storage or trade window and what is none, with find_money_window's answer

  testdata/replay/mesos-1x/     a session with the mesos box, as a folder of whole-window pictures for
                                tools/replay: the inventory opens, drops are picked up, one look shows a wrong
                                number, potions are bought at a shop, the inventory closes. The box is
                                tests/test_v2.py game_box, the shop's buttons tests/test_screen.py
                                money_window_picture, the EXP line msct's own drawn bar; expected.json says what
                                every look and the whole session must add up to, worked out by hand here

  testdata/synth/party/         tests/test_v2.py fake_party and synth_party_bar: party lists at the UI scales the
                                reference's tests use, alone, unclear, cut, filtered, held as the list goes, and
                                at the weak scales; with party_v3.read_party_v3's answer and, at the weak scales,
                                maple_exp.find_party_bars' colour count (the "names" are drawn strokes)
  testdata/synth/potions/       tests/test_screen.py make_window, make_cluster_window, draw_icon and test_table
                                (its table of made-up icons, written as table.json), and tests/test_v2.py
                                fake_slot: the potion bar in both layouts, counts, noisy and missing bars; with
                                potion_bar.read_potions', potions.fingerprint's and PotionTable.identify's answers
  testdata/replay/party-potions-1x/
                                a session in which a party of three forms and leaves and red and blue potions
                                are drunk (and reds bought), as a folder of whole-window pictures for
                                tools/replay: the list is tests/test_v2.py fake_party, the bar tests/test_screen.py
                                make_window, the EXP line msct's own drawn bar; expected.json says what the
                                session and the log must add up to, worked out by hand here

msct's own script; it runs the reference's generators and reader functions and nothing else of it
(ref_common.py says what and how). What tests/test_screen.py and tests/test_filter.py do around the generators
(which levels and sizes, the sharpening, the recolouring) is written again here: those files run every test of
the reference when imported, so they are not imported. The generators that live inside those files are taken
out of them by name (ref_common.test_functions): their own source, compiled alone.

    sandbox-exec -p '(version 1)(allow default)(deny network*)' "$SCRATCH/venv/bin/python" -I \
        tools/parity/ref_scenes.py "$SCRATCH/ref" "$SCRATCH/ref-data" [SET...]

SET names what to write (badges bars probes session mesos glyphs money mesos_session party potions
party_session); none means all.
"""
import json
import sys
from pathlib import Path

sys.dont_write_bytecode = True
sys.path.insert(0, str(Path(__file__).resolve().parent))
import ref_common  # noqa: E402  (msct's own module, next to this file)

ROOT = ref_common.ROOT
FRAMES = ROOT / "testdata" / "frames"
SYNTH = ROOT / "testdata" / "synth"
EXP_FRAMES = ("exp_full-1280x720", "exp_full-1920x1080", "exp_win-1024x768", "exp_win-1280x720", "exp_win-1920x1080",
              "exp_win-1920x1200")
NAMES = ("Fox", "Pip", "Pip2", "Pip3", "moss", "Moss", "Moss2", "Ziggy", "XxSlayerxX", "marigold", "soymiso")


def fresh(folder):
    """An output folder with last time's pictures and lists gone (its README stays)."""
    folder.mkdir(parents=True, exist_ok=True)
    for old in folder.glob("*"):
        if old.suffix in (".png", ".json"):
            old.unlink()
    return folder


def save(cv2, path, img):
    cv2.imwrite(str(path), img, [cv2.IMWRITE_PNG_COMPRESSION, 9])


def save_small(cv2, path, img):
    """save, as a grey PNG when every pixel's three channels are the same (a third of the bytes; the readers read
    it back as the same colour picture)."""
    if img.ndim == 3 and (img[:, :, 0] == img[:, :, 1]).all() and (img[:, :, 0] == img[:, :, 2]).all():
        img = img[:, :, 0]
    save(cv2, path, img)


def fingerprint_text(fp):
    """A fingerprint as one line of numbers (4 decimals), or None."""
    return None if fp is None else " ".join(f"{float(v):.4f}" for v in fp)


def finish(folder, doc, scenes, compact=False):
    """Writes scenes.json. compact: one line per scene (and per entry of the doc's other lists), for big lists."""
    doc["scenes"] = scenes
    if compact:
        lines = ["{"]
        for i, (key, value) in enumerate(doc.items()):
            end = "," if i < len(doc) - 1 else ""
            if isinstance(value, list) and value and isinstance(value[0], dict):
                rows = [" " + json.dumps(v, separators=(",", ":")) for v in value]
                lines.append(f" {json.dumps(key)}: [\n" + ",\n".join(rows) + f"\n ]{end}")
            else:
                lines.append(f" {json.dumps(key)}: {json.dumps(value)}{end}")
        text = "\n".join(lines) + "\n}"
    else:
        text = json.dumps(doc, indent=1)
    (folder / "scenes.json").write_text(text + "\n", encoding="utf-8")
    total = sum(p.stat().st_size for p in folder.iterdir())
    print(f"{folder.relative_to(ROOT)}: {len(scenes)} scenes, {total} bytes")


def filtered_pic(cv2, np, pic, scale, sigma, amount):
    """A picture the way the game's filter draws it: an unsharp mask on every channel, the blur growing with the
    UI scale (tests/test_screen.py, filtered_pic, written again)."""
    f = pic.astype(np.float32)
    blur = cv2.GaussianBlur(f, (0, 0), sigma * scale, borderType=cv2.BORDER_REPLICATE)
    return np.clip(f + amount * (f - blur), 0, 255).astype(np.uint8)


def badges(mods):
    import cv2
    import numpy as np
    pics, level_ocr = mods["pics"], mods["level_ocr"]
    out = fresh(SYNTH / "badge")
    scenes = []

    def add(name, kind, pic, x0, cy, gh, scales, level, expect, filtered=False, **more):
        look = {}
        got = level_ocr.read_level(pic, x0, cy, gh, scales, look, filtered)
        save(cv2, out / name, pic)
        scenes.append({"file": name, "kind": kind, "level": str(level), "gh": gh, "x0": x0, "cy": cy,
                       "scales": scales, "filtered": filtered, "expect": expect, "answer": got,
                       "answer_why": look.get("why", ""), **more})

    # a complete badge, read by its own digits, at the digit heights the reference's tests go through
    for gh in (7, 11, 14, 22, 28):
        for level in (1, 7, 32, 58, 99, 100, 250):
            pic, x0, cy = pics.badge_scene(level, gh)
            add(f"badge_gh{gh:02d}_lv{level:03d}.png", "plain", pic, x0, cy, gh, [gh / 7], level, level)
    # the game's own sizes: block for block at a whole scale, smoothed at any other; every digit at every size
    for scale in (1.0, 1.40625, 1.5, 1.875, 2.0, 2.8125, 3.75):
        for level in (10, 25, 36, 47, 58, 69, 80, 91, 100, 234):
            pic, x0, cy = pics.badge_scene(level, 7 * scale, scale=scale)
            add(f"badge_x{scale:.4f}_lv{level:03d}.png", "size", pic, x0, cy, 7 * scale, [scale], level, level)
    # what is no level
    pic, x0, cy = pics.badge_scene(32, 11, box=False)
    add("badge_no_box.png", "refused", pic, x0, cy, 11, [11 / 7], 32, None)
    pic, x0, cy = pics.badge_scene(32, 11, label=False)
    add("badge_no_label.png", "refused", pic, x0, cy, 11, [11 / 7], 32, None)
    pic, x0, cy = pics.badge_scene("07", 14)
    add("badge_leading_zero.png", "refused", pic, x0, cy, 14, [2.0], "07", None)
    pic, x0, cy = pics.badge_scene(251, 14)
    add("badge_over_250.png", "refused", pic, x0, cy, 14, [2.0], 251, None)
    pic, x0, cy = pics.badge_scene(58, 14)
    add("badge_size_not_tried.png", "refused", pic, x0, cy, 14, [1.0, 1.4], 58, None)
    add("badge_odd_sizes.png", "plain", pic, x0, cy, 14, [0.0, -1.0, 1e-9, 1e9, 2.0], 58, 58)
    pic, x0, cy = pics.badge_scene(17, 14, label_width=1.3)
    add("badge_short_label.png", "refused", pic, x0, cy, 14, [2.0], 17, None)
    pic, x0, cy = pics.badge_scene(17, 14)
    cv2.rectangle(pic, (int(x0 - 70 * 14), int(cy + 0.2 * 14)), (int(x0 - 70 * 14) + 25, int(cy + 0.2 * 14) + 22), (17, 136, 255), -1)
    add("badge_second_icon.png", "plain", pic, x0, cy, 14, [2.0], 17, 17)
    # "Default Ratio (Filter Applied)": the picture sharpened, read with the digits drawn sharpened
    for scale in (1.40625, 1.5625, 1.875, 2.8125):
        for level in (10, 25, 36, 47, 58, 69, 80, 91, 100, 234):
            pic, x0, cy = pics.badge_scene(level, 7 * scale, scale=scale)
            sharp = filtered_pic(cv2, np, pic, scale, level_ocr.SHARP_SIGMA, level_ocr.SHARP_AMOUNT)
            plain = level_ocr.read_level(sharp, x0, cy, 7 * scale, [scale], {})
            add(f"badge_filtered_x{scale:.4f}_lv{level:03d}.png", "filtered", sharp, x0, cy, 7 * scale, [scale], level, level,
                filtered=True, answer_unfiltered=plain)
    # the name row: scenes with a made-up name under the class, and the print the reference takes of each
    prints, rows = {}, []
    for gh in (7, 11, 14, 22):
        for name in NAMES:
            for shift in (0, 1):
                pic, x0, cy = pics.badge_scene(32, gh, name=name, shift=shift)
                # (numbered, not named: "moss" and "Moss" are one file on a Mac's disk)
                file = f"name_gh{gh:02d}_n{NAMES.index(name):02d}_{shift}.png"
                save(cv2, out / file, pic)
                pr = level_ocr.name_print(pic, x0, cy, gh)
                prints[(gh, name, shift)] = pr
                scenes.append({"file": file, "kind": "name", "name": name, "shift": shift, "gh": gh, "x0": x0, "cy": cy,
                               "print_row": len(rows) if pr is not None else None})
                if pr is not None:
                    rows.append(pr)
    pic, x0, cy = pics.badge_scene(32, 11)
    save(cv2, out / "name_none.png", pic)
    scenes.append({"file": "name_none.png", "kind": "name", "name": None, "shift": 0, "gh": 11, "x0": x0, "cy": cy,
                   "print_row": None, "answer_print": level_ocr.name_print(pic, x0, cy, 11) is not None})
    # the prints, one under the other, as a 16-bit grey picture: 65535 = 4.0, the most a print holds
    stack = np.vstack(rows)
    save(cv2, out / "name_prints.png", np.clip(np.round(stack / 4.0 * 65535), 0, 65535).astype(np.uint16))
    same, match = [], []
    for gh in (7, 11, 14, 22):
        for a in NAMES:
            for b in NAMES:
                same.append({"gh": gh, "a": a, "b": b,
                             "same": bool(level_ocr.same_name(prints[(gh, a, 0)], prints[(gh, b, 0)])),
                             "same_shifted": bool(level_ocr.same_name(prints[(gh, a, 0)], prints[(gh, b, 1)])),
                             "match": level_ocr.name_match(prints[(gh, a, 0)], prints[(gh, b, 0)])})

    def covered(pr, left, right):
        pr = pr.copy()
        pr[:, int(left * pr.shape[1]):int(right * pr.shape[1])] = 0
        return pr

    for gh in (11, 14):                                     # (a name row partly covered is judged by what shows)
        for old, new in (("marigold", "marigold"), ("marigold", "soymiso")):
            for left, right in ((0.5, 1.0), (0.0, 0.5), (0.3, 0.7), (0.0, 0.8), (0.0, 0.95)):
                match.append({"gh": gh, "old": old, "new": new, "covered": [left, right],
                              "match": level_ocr.name_match(prints[(gh, old, 0)], covered(prints[(gh, new, 0)], left, right))})
    doc = ref_common.about(mods, "status bars with an LV badge, and the level, name print and name match read from "
                                 "each; written by tools/parity/ref_scenes.py")
    doc["print_size"] = [int(stack.shape[1]), 12]
    doc["same_name"] = same
    doc["name_match"] = match
    finish(out, doc, scenes)


def bars(mods):
    import cv2
    import numpy as np
    m, pics = mods["maple_exp"], mods["pics"]
    out = fresh(SYNTH / "percent_only")
    scenes = []

    def add(name, kind, source, pic, expect):
        save(cv2, out / name, pic)
        scenes.append({"file": name, "kind": kind, "from": source, "size": [int(pic.shape[1]), int(pic.shape[0])],
                       "expect": expect, "answer": ref_common.exp_facts(mods, pic)})

    whole = {"exp": 68601, "pct": "71.68"}
    cut = {"exp": None, "pct": "71.68"}
    for stem in EXP_FRAMES:
        bar = cv2.imread(str(FRAMES / (stem + ".png")))
        size = stem[4:]
        old = m.find_exp(bar)
        add(f"percent_only_{size}.png", "percent_only", stem, pics.percent_only(bar), cut)
        for text in ("HP", "MP"):
            add(f"relabelled_{text}_{size}.png", "relabelled", stem, pics.relabelled(bar, text), None)
        # the copies tests/test_screen.py reads with the shape finder (written again here)
        grey = cv2.cvtColor(cv2.cvtColor(bar, cv2.COLOR_BGR2GRAY), cv2.COLOR_GRAY2BGR)
        add(f"grey_{size}.png", "grey", stem, grey, whole)
        tint = np.clip(bar.astype(np.float32) * np.array((0.55, 0.85, 1.0), np.float32), 0, 255).astype(np.uint8)
        add(f"tinted_{size}.png", "tinted", stem, tint, whole)
        hsv = cv2.cvtColor(bar, cv2.COLOR_BGR2HSV)
        green = (hsv[..., 1] >= 90) & (hsv[..., 2] >= 110) & (hsv[..., 0] >= 26) & (hsv[..., 0] <= 50)
        hsv[..., 0] = (hsv[..., 0].astype(int) + 30) % 180
        add(f"hue_{size}.png", "hue", stem, cv2.cvtColor(hsv, cv2.COLOR_HSV2BGR), whole)
        pale = bar.copy()
        pale[green] = (225, 232, 225)
        add(f"pale_{size}.png", "pale", stem, pale, whole)
        x0, x1 = int(old.box[0] - 4 * old.gh), int(old.box[2] + 2 * old.gh)
        blank = bar.copy()
        blank[int(old.cy - 1.6 * old.gh):int(old.cy + 1.6 * old.gh), x0:x1] = np.median(bar[:, :2].reshape(-1, 3), axis=0)
        add(f"blank_{size}.png", "blank", stem, blank, None)
    doc = ref_common.about(mods, "the real EXP bars of testdata/frames with only the percentage left, relabelled, and "
                                 "recoloured; with what the colour finder, the shape finder and the digit reader answer "
                                 "on each; written by tools/parity/ref_scenes.py")
    finish(out, doc, scenes)


def probes(mods):
    import cv2
    import numpy as np
    fu = mods["filter_ui"]
    out = fresh(SYNTH / "filter")
    ref = fu.load_reference(mods["maple_exp"].FILTER_BAR_PATH)
    scenes = []
    for w, h in ((1920, 1080), (2560, 1440), (2732, 1536), (1600, 900)):
        left, top, cw, ch = fu.probe_box(w, h)
        for filtered in (False, True):
            # (tests/test_filter.py, bar_crop, written again: the reference bar enlarged to the probe's size; filtered
            # = its light greys pushed up until 11.5% of the pixels are white)
            up = cv2.resize(ref, (cw, ch), interpolation=cv2.INTER_CUBIC)
            if filtered:
                up = up * (250.0 / np.quantile(up, 0.885))
            pic = cv2.cvtColor(np.clip(up, 0, 255).astype(np.uint8), cv2.COLOR_GRAY2BGR)
            match, bright = fu.measure(pic, ref)
            name = f"probe_{w}x{h}_{'filtered' if filtered else 'default'}.png"
            save(cv2, out / name, pic[:, :, 0])
            scenes.append({"file": name, "window": [w, h], "box": [left, top, cw, ch], "filtered": filtered,
                           "match": round(match, 5), "bright": round(bright, 5), "vote": fu.vote(match, bright)})
    doc = ref_common.about(mods, "the filter's status bar probe: assets/filter_bar.npz enlarged to each probe box, plain "
                                 "and filtered, and the match, brightness and vote measured on each; "
                                 "written by tools/parity/ref_scenes.py")
    doc["boxes"] = [{"window": [w, h], "box": list(fu.probe_box(w, h)), "scale": fu.scale_of(h)}
                    for w, h in mods["ui_layout"].GAME_SIZES + ((5120, 2880), (1600, 900))]
    finish(out, doc, scenes)


# ---- a replayed session on a bar that shows only its percentage

NEED = {30: 95700, 31: 108480}                      # internal/core/entity/levels.go
STEP_SECONDS = 1.5                                  # the look loop's tick
TITLE, GAME_W, GAME_H = 28, 1024, 768               # a 1024 x 768 game under a 28 row title bar, one pixel per point
BAR_X, BAR_Y = 538, GAME_H - 38                     # where replay_scenes.py puts the bar in the game's picture
NAME = "Pip"                                        # (a name the reference's own tests make up)


def session_steps():
    """(pct, level) per picture, and what a session started before the first picture must add up to. The sums are
    worked out here from the rules, not by running msct:

    the level is read from the badge, and counts once two looks in a row agree; without it nothing is estimated.
    EXP is the level's EXP times the percentage, rounded. A percentage that falls by more than 30 is a wrap: the
    badge is read again at once, the next level has to be read twice by the badge (two looks) and then seen twice
    by the tracker (two more), and only then is the level-up counted: the rest of the old level and what the new
    one shows."""
    est = lambda pct, level: round(NEED[level] * pct / 100)
    steps = []
    steps += [(99.00, 30)] * 2                      # 0-1    the badge is read at 0 and agreed at 1: level 30, baseline
    for i in range(1, 7):                           # 2-7    six gains of 0.10%: 99.10 .. 99.60
        steps.append((round(99.00 + i / 10, 2), 30))
    before = est(99.60, 30) - est(99.00, 30)
    steps += [(0.30, 31)] * 4                       # 8-11   the level-up: wrap (8), badge sees 31 (9), agrees (10),
    #                                                        the tracker sees it the second time (11) and counts it
    level_up = NEED[30] - est(99.60, 30) + est(0.30, 31)
    for i in range(1, 7):                           # 12-17  six gains of 0.10%: 0.40 .. 0.90
        steps.append((round(0.30 + i / 10, 2), 31))
    after = est(0.90, 31) - est(0.30, 31)
    gained = before + level_up + after
    elapsed = (len(steps) - 1) * STEP_SECONDS       # no pause: never 15 s without EXP
    expect = {"looks": len(steps), "gained": gained, "levels_gained": 1, "deaths": 0, "elapsed_seconds": elapsed,
              "exp_per_hour": round(gained / elapsed * 3600, 2), "exp": est(0.90, 31), "pct": "0.90", "level": 31,
              "parts": {"before_the_level_up": before, "the_level_up": level_up, "after_it": after},
              "level_up_counted_at_look": 11}
    return steps, expect


def session(mods):
    """testdata/replay/percent-1x."""
    import cv2
    import numpy as np
    from datetime import datetime, timedelta
    from exp_scenes import bar_scene                # (msct's own module, next to this file)
    pics = mods["pics"]
    out = fresh(ROOT / "testdata" / "replay" / "percent-1x")
    steps, expect = session_steps()
    start = datetime(2026, 1, 1, 12, 0, 0)
    frames = []
    for i, (pct, level) in enumerate(steps):
        img = np.empty((TITLE + GAME_H, GAME_W, 3), np.uint8)
        img[:TITLE] = (58, 54, 52)                  # the title bar, the game's flat picture: as replay_scenes.window
        img[TITLE:] = (40, 36, 32)
        img[:, 0] = 0
        img[TITLE:TITLE + 3] = (24, 21, 19)
        status, x0, cy = pics.badge_scene(level, 7, name=NAME)
        bar = bar_scene(None, pct, 1, True, 0)      # its "[" starts at x 40, its digits are rows 10 to 16
        # the status bar goes where its EXP number would start at the bar's "[", on the bar's centre line; what
        # of it hangs below the window is cut off
        sx, sy = BAR_X + 40 - x0, TITLE + BAR_Y + 14 - cy
        rows = min(status.shape[0], img.shape[0] - sy)
        img[sy:sy + rows, sx:sx + status.shape[1]] = status[:rows]
        by = TITLE + BAR_Y
        img[by:by + bar.shape[0], BAR_X:BAR_X + bar.shape[1]] = bar
        at = start + timedelta(seconds=i * STEP_SECONDS)
        name = f"frame-{at:%Y%m%d-%H%M%S}.{at.microsecond // 1000:03d}.png"
        save(cv2, out / name, img)
        frames.append({"file": name, "exp": None, "pct": f"{pct:.2f}", "level": level})
    doc = ref_common.about(mods, "a drawn session on a bar that shows only its percentage, through a level-up, in a "
                                 "1024 x 768 game window with a title bar: a drawn status bar with its level badge, "
                                 "the EXP line from tools/parity/exp_scenes.py; written by tools/parity/ref_scenes.py")
    doc.update({"window_points": [GAME_W, GAME_H + TITLE], "title_bar_points": TITLE, "scale": 1,
                "pixels": [GAME_W, GAME_H + TITLE], "seconds_between": STEP_SECONDS, "expect": expect, "frames": frames})
    (out / "expected.json").write_text(json.dumps(doc, indent=1) + "\n", encoding="utf-8")
    total = sum(f.stat().st_size for f in out.iterdir())
    print(f"{out.relative_to(ROOT)}: {len(frames)} frames, {total} bytes")


# ---- the mesos box (Phase 6)

MESOS_SCALES = (1.0, 1.40625, 1.875, 2.0, 3.0)      # tests/test_v2.py: the whole steps and two of Default's sizes
MESOS_VALUES = (0, 7, 1234, 24697, 9999999, 123456789)


def mesos(mods):
    import cv2
    import numpy as np
    mv2 = mods["mesos_v2"]
    env = ref_common.test_functions(mods, "test_v2.py", ("game_box", "on_screen", "sharpened"),
                                    {"np": np, "cv2": cv2, "glyphs": mods["glyphs"]})
    game_box, on_screen, sharpened = env["game_box"], env["on_screen"], env["sharpened"]
    out = fresh(SYNTH / "mesos")
    scenes = []

    def add(name, kind, pic, value, drawn, scales, expect, **more):
        """expect: "value" (the reference's tests demand the number), "none" (they demand no number),
        "not_found" (no box at all), "unclear" (boxes, no number), "value_or_none" (the number or nothing: never
        another one)."""
        look, found = mv2.read_mesos_v2(pic, scales)
        save(cv2, out / name, pic)
        scenes.append({"file": name, "kind": kind, "value": value, "drawn_at": drawn, "scales": scales,
                       "size": [int(pic.shape[1]), int(pic.shape[0])], "expect": expect,
                       "answer": {"value": look.value, "why": look.why,
                                  "boxes": [[[int(v) for v in rect], val] for rect, val in look.boxes],
                                  "spot": found and [round(float(found[1][0]), 3), round(float(found[1][1]), 3), found[1][2]]},
                       **more})

    def around(pic, sc):
        """The part of a game_box picture with the box in it (the box at its usual place, 40, 30): pictures full of
        scenery are cut down to it, to keep the repository small. The reference's answer is the cut picture's."""
        return np.ascontiguousarray(pic[int(14 * sc):int(62 * sc), int(6 * sc):int(204 * sc)])

    # tests/test_v2.py's own checks, scene for scene
    for sc in MESOS_SCALES:
        for v in MESOS_VALUES:
            add(f"box_x{sc:.4f}_{v}.png", "plain", on_screen(game_box(v), sc), v, sc, [sc], "value")
        add(f"seethrough_x{sc:.4f}.png", "seethrough", around(on_screen(game_box(21890, bg=170, noise=12), sc), sc), 21890,
            sc, [sc], "value_or_none")
        add(f"covered_x{sc:.4f}.png", "covered", on_screen(game_box(24697, covered=110), sc), 24697, sc, [sc], "none")
        add(f"no_coin_x{sc:.4f}.png", "no_coin", on_screen(game_box(24697, coin=False), sc), 24697, sc, [sc], "not_found")
    add("two_scales.png", "scales", on_screen(game_box(1234), 1.0), 1234, 1.0, [2.0, 1.0], "value")
    add("two_boxes.png", "pair", np.concatenate([game_box(1234), game_box(5678)], axis=0), None, 1.0, [1.0], "unclear")
    add("nothing.png", "nothing", np.full((200, 300, 3), 128, np.uint8), None, 1.0, [1.0], "not_found")
    add("inverted.png", "inverted", 255 - on_screen(game_box(24697), 1.0), 24697, 1.0, [1.0], "none")

    # the same generators with arguments the reference's tests do not use: every digit, long and short numbers,
    # the box elsewhere in the picture, the game's other sizes
    more = ((1.0, 1234567890, 40, 30), (1.0, 908172635, 41, 31), (1.25, 5600, 43, 29), (1.40625, 86420, 41, 30),
            (1.5625, 100000, 40, 31), (1.5625, 13579, 42, 30), (1.875, 908172635, 41, 31), (1.875, 40, 40, 29),
            (2.0, 1234567890, 43, 30), (2.0, 100000, 41, 31), (2.5, 86420, 40, 30), (2.8125, 5600, 42, 31),
            (2.8125, 1234567890, 40, 30), (3.0, 908172635, 41, 29), (3.0, 13579, 43, 31), (3.75, 86420, 40, 30),
            (3.75, 1111111, 41, 31), (1.40625, 1000000, 40, 30), (1.875, 777, 42, 30), (2.8125, 44444, 41, 30))
    for sc, v, x0, y0 in more:
        add(f"more_x{sc:.4f}_{v}.png", "more", on_screen(game_box(v, x0=x0, y0=y0), sc), v, sc, [sc], "value_or_none")
    # a whole step smoothed, as UI Size Default draws it in a window exactly 1536 or 2304 tall
    for sc in (2.0, 3.0):
        for v in (24697, 1234567890):
            pic = cv2.resize(game_box(v), None, fx=sc, fy=sc, interpolation=cv2.INTER_LINEAR)
            add(f"smooth_x{sc:.4f}_{v}.png", "smooth", pic, v, sc, [sc], "value_or_none")
    # what must give no number: scenery as busy as the digits behind the box, and plain noise
    for sc in (1.0, 1.875, 2.0):
        for seed in (1, 2):
            add(f"noisy_x{sc:.4f}_{seed}.png", "noisy", around(on_screen(game_box(24697, bg=150, noise=60, seed=seed), sc), sc),
                24697, sc, [sc], "value_or_none")
    rng = np.random.RandomState(5)
    add("noise.png", "noise", rng.randint(0, 256, (60, 220, 3)).astype(np.uint8), None, 1.0, [1.0, 2.0], "none")
    add("noise_grey.png", "noise", np.repeat(rng.randint(0, 256, (60, 220, 1)).astype(np.uint8), 3, axis=2), None, 1.0,
        [1.0, 2.0], "none")
    # "Default Ratio (Filter Applied)": the picture sharpened. The mesos reader has no drawing of its own for it
    # (tests/test_screen.py: "the mesos read does not depend on the filter state"), so: the number or nothing
    for sc in (1.40625, 1.875, 2.8125):
        for v in (24697, 9999999):
            add(f"filtered_x{sc:.4f}_{v}.png", "filtered", sharpened(on_screen(game_box(v), sc), sc), v, sc, [sc],
                "value_or_none")
    doc = ref_common.about(mods, "mesos boxes drawn at the game's UI scales, seen through, covered, without their coin, "
                                 "sharpened and among noise, and what the mesos reader answers on each; "
                                 "written by tools/parity/ref_scenes.py")
    finish(out, doc, scenes)


def glyph_runs(mods):
    import cv2
    import numpy as np
    glyphs = mods["glyphs"]
    env = ref_common.test_functions(mods, "test_v2.py", ("COUNT_FONT", "PLATE", "FRAME", "fake_slot", "sharpened"),
                                    {"np": np, "cv2": cv2, "glyphs": glyphs})
    fake_slot, sharpened, font = env["fake_slot"], env["sharpened"], env["COUNT_FONT"]
    out = fresh(SYNTH / "glyphs")
    scenes = []
    runs = {}

    def cheap_look(pic, scale, origin, spread, max_chars, chars):
        """What read_run's cheap look at game size suggests: its three characters and where (the lines of
        glyphs.read_run up to `spots`, with its own _coarse and _peak), to hold the port's first step against."""
        import math
        ih, iw = pic.shape[:2]
        pad = spread + 1.0
        x0, y0 = max(int(math.floor(origin[0] - pad * scale)), 0), max(int(math.floor(origin[1] - pad * scale)), 0)
        x1 = min(int(math.ceil(origin[0] + (pad + max_chars * font.max_adv + 1) * scale)), iw)
        y1 = min(int(math.ceil(origin[1] + (pad + font.height + 1) * scale)), ih)
        dw, dh = int(round((x1 - x0) / scale)), int(round((y1 - y0) / scale))
        if dw < font.max_adv + 2 or dh < font.height + 2:
            return None
        small = cv2.resize(pic[y0:y1, x0:x1], (dw, dh), interpolation=cv2.INTER_AREA)
        fx, fy = dw / (x1 - x0), dh / (y1 - y0)
        maps = glyphs._coarse(small.mean(axis=2), font, chars)
        ex, ey, r = (origin[0] - x0) * fx, (origin[1] - y0) * fy, spread + 0.5
        spots = sorted(((v, ch, x0 + i / fx, y0 + j / fy) for ch in chars
                        for v, i, j in [glyphs._peak(maps[ch], ex - r, ex + r, ey - r, ey + r)]), reverse=True)[:glyphs.FIRST_TRIES]
        return [[ch, round(float(x), 3), round(float(y), 3), round(float(v), 4)] for v, ch, x, y in spots]

    def add(name, kind, pic, rect, scale, text, expect, filtered=False, style="keyboard", hint=None, **more):
        ox, oy = font.styles[style]["origin"]
        origin = (rect[0] + ox * scale, rect[1] + rect[3] + oy * scale)       # (as glyphs.read_count places it)
        more["cheap_look"] = cheap_look(pic, scale, origin, 3.0, glyphs.MAX_DIGITS, "0123456789")
        run = glyphs.read_run(pic, font, scale, origin, 3.0, glyphs.MAX_DIGITS, "0123456789", runs.get(hint), filtered)
        count = glyphs.read_count(pic, rect, scale, style=style, filtered=filtered)[0]
        runs[name] = run
        save(cv2, out / name, pic)
        scenes.append({"file": name, "kind": kind, "text": text, "scale": scale, "rect": [int(v) for v in rect],
                       "origin": [round(float(origin[0]), 4), round(float(origin[1]), 4)], "filtered": filtered,
                       "hint": hint, "expect": expect,
                       "answer": {"text": run.text, "why": run.why, "kernel": run.kernel,
                                  "at": [round(float(run.tx), 3), round(float(run.ty), 3)], "count": count},
                       **more})

    backs = {"plate": env["PLATE"], "dark": (30, 30, 120), "lemon": (20, 230, 250), "grey": (120, 118, 116)}
    for scale in (1.0, 1.40625, 1.875, 2.0, 2.8125, 3.75):
        for i, text in enumerate(("0", "7", "23", "305", "4096", "1888")):
            back = list(backs)[i % len(backs)]
            pic, rect = fake_slot(text, scale, back=backs[back])
            add(f"count_x{scale:.4f}_{text}.png", "count", pic, rect, scale, text, text, back=back)
    for scale in (1.40625, 2.0):                            # every digit, away from where the font asset puts it
        for text, dx, dy in (("1234", -0.6, 0.2), ("5678", 0.9, -0.7), ("90", 0.1, 0.95)):
            pic, rect = fake_slot(text, scale, dx=dx, dy=dy)
            add(f"moved_x{scale:.4f}_{text}.png", "moved", pic, rect, scale, text, text, shift=[dx, dy])
    pic, rect = fake_slot("306", 2.0, kernel="bilinear")
    add("smooth_x2.0000_306.png", "smooth", pic, rect, 2.0, "306", "306")
    # what is no count
    yellow = glyphs.Font({"name": "yellow", "fill": [[0, 255, 255]] * font.rows, "outline": {"rule": "cross", "color": [0, 0, 0]},
                          "glyphs": {d: {"rows": ["".join("X" if c else "." for c in r) for r in font.glyphs[d]],
                                         "adv": font.adv[d]} for d in font.chars}})
    for scale in (1.0, 1.875, 2.0):
        pic, rect = fake_slot("22", scale, font=yellow)
        add(f"yellow_x{scale:.4f}.png", "refused", pic, rect, scale, "22", None)
        pic, rect = fake_slot("", scale)
        add(f"empty_x{scale:.4f}.png", "refused", pic, rect, scale, "", None)
        pic, rect = fake_slot("253", scale, cover=0.6)
        add(f"covered_x{scale:.4f}.png", "refused", pic, rect, scale, "253", None)
    pic, rect = fake_slot("", 1.4)
    pic[:] = np.random.RandomState(5).randint(0, 256, pic.shape)
    add("noise_x1.4000.png", "refused", pic, rect, 1.4, "", None)
    # "filter applied": the picture sharpened, read with the characters drawn sharpened
    for scale in (1.40625, 1.875, 2.8125):
        for text in ("7", "23", "305", "4096"):
            pic, rect = fake_slot(text, scale)
            add(f"filtered_x{scale:.4f}_{text}.png", "filtered", sharpened(pic, scale, 0.55, 1.1), rect, scale, text, text,
                filtered=True)
    # a spot that read once is tried first: the same spot with another number, then the slot moved
    pic, rect = fake_slot("23", 1.4)
    add("hint_first.png", "hint", pic, rect, 1.4, "23", "23")
    pic, rect = fake_slot("24", 1.4)
    add("hint_same_spot.png", "hint", pic, rect, 1.4, "24", "24", hint="hint_first.png")
    pic, rect = fake_slot("24", 1.4, dx=2.0, dy=-1.0)
    add("hint_moved.png", "hint", pic, rect, 1.4, "24", "24", hint="hint_first.png")
    doc = ref_common.about(mods, "potion slots with a count drawn in the potion count font, and what the glyph run "
                                 "reader answers at the place the count reader looks (the count reader's own answer is "
                                 "'count'); written by tools/parity/ref_scenes.py")
    doc["font"] = "assets/fonts_v2/potion_count.json"
    doc["spread"], doc["max_chars"], doc["chars"] = 3.0, int(glyphs.MAX_DIGITS), "0123456789"
    finish(out, doc, scenes)


def money(mods):
    import random
    import cv2
    import numpy as np
    m = mods["maple_exp"]
    env = ref_common.test_functions(mods, "test_screen.py", ("ORANGE", "LIME", "BLUE", "backgrounds", "money_window_picture"),
                                    {"np": np, "cv2": cv2, "rnd": random.Random(1)})
    backgrounds, picture = env["backgrounds"], env["money_window_picture"]
    out = fresh(SYNTH / "money")
    scenes = []
    kinds = ("shop", "storage", "trade", None, "chat", "lonely", "mismatch")
    # tests/test_screen.py goes through 5120, 1920 and 1280 px wide screens over ten backgrounds. Whole screens of
    # noise do not belong in a repository, so: the calm backgrounds whole at 1280 and (shrunk before it is looked
    # at) 1920, and the busy ones cut down to the part with the window in it.
    calm = ("black", "white", "dark gray", "light gray", "gold", "stripes", "gradient")
    for width in (1280, 1920):
        for kind in kinds:
            for bg_name, bg in backgrounds(width * 9 // 16, width).items():
                s = width / 5120
                x, y = int(0.3 * width), int(0.2 * width * 9 / 16)
                pic = picture(kind, width, bg, at=(x, y))
                cut = None
                if bg_name not in calm:
                    if width != 1280 or kind in ("lonely", "mismatch"):
                        continue
                    # (the window's panel and a rim of the background; without a panel, the buttons' corner)
                    cut = [x - int(80 * s), y - int(80 * s), int(1240 * s), int(380 * s)]
                    if kind in (None, "chat"):
                        cut[2:] = int(420 * s), int(300 * s)
                    pic = np.ascontiguousarray(pic[cut[1]:cut[1] + cut[3], cut[0]:cut[0] + cut[2]])
                elif width == 1920:
                    cut = [0, max(y - int(200 * s), 0), width, int(700 * s)]       # (a band: the width is what shrinks it)
                    pic = np.ascontiguousarray(pic[cut[1]:cut[1] + cut[3]])
                name = f"money_{width}_{kind or 'none'}_{bg_name.replace(' ', '_')}.png"
                save(cv2, out / name, pic)
                scenes.append({"file": name, "kind": kind, "background": bg_name, "screen_width": width, "cut": cut,
                               "size": [int(pic.shape[1]), int(pic.shape[0])],
                               "expect": kind if kind in ("shop", "storage", "trade") else None,
                               "answer": m.find_money_window(pic)})
    doc = ref_common.about(mods, "the buttons of the shop, storage and trade windows drawn over calm and busy "
                                 "backgrounds, and which window the money window finder names on each; "
                                 "written by tools/parity/ref_scenes.py")
    finish(out, doc, scenes)


# ---- a replayed session with mesos (Phase 6)

MESOS_AT = (600, 300)                               # where the game_box picture goes in the game's picture
SHOP_AT, SHOP_SCALE = (120, 140), 0.3               # the shop's buttons: top left, and their size against 5120 px


def mesos_session_steps():
    """(exp, mesos shown or None, shop window drawn) per picture, what every look must say, and what a session
    started before the first picture must add up to. Worked out here from the rules, not by running msct.

    The look loop takes a picture every 1.5 s; picture i is taken at 1.5 * i seconds.

    Screen (the reference's cadence): without a box the whole picture is searched when two seconds have passed since
    the last search, with one every four seconds, and the box is read on its own crop at the looks in between; while
    a shop window is open (and for four seconds after it was last seen) every look searches.

    MesoTracker: the first count needs three looks that show the very same number, and is only a start. A change
    counts at the second look that shows it. A change while a shop window is open is left out. A number shown at one
    look only is never counted."""
    exp, steps, says = 40000, [], []

    def look(mesos_shown, shop, count, gained, window, left_out=0):
        nonlocal exp
        if len(steps) >= 2:                         # two clean readings give the level and the baseline; then a kill
            exp += 100                              # worth 100 EXP at every look, so the session never idles
        steps.append((exp, mesos_shown, shop))
        says.append({"mesos": count, "mesos_gained": gained, "window": window, "mesos_left_out": left_out})

    # 0-2    the inventory is closed. Searches at 0 s and 3 s find nothing.
    for _ in range(3):
        look(None, False, None, 0, None)
    # 3      it opens, showing 52,000. The search of 3 s was the last, the next is due at 5 s: this look (4.5 s)
    #        does not search, and there is no box to read in between.
    look(52000, False, None, 0, None)
    # 4-6    the search at 6 s finds the box; the looks at 7.5 s (its crop) and 9 s (a search) read it again. Three
    #        looks agree at 9 s: the count is known, and the mesos side of the session starts there.
    look(52000, False, None, 0, None)
    look(52000, False, None, 0, None)
    look(52000, False, 52000, 0, None)
    start = 9.0
    # 7-10   two drops of 150, each counted at the second look that shows it
    look(52150, False, 52000, 0, None)
    look(52150, False, 52150, 150, None)
    look(52300, False, 52150, 150, None)
    look(52300, False, 52300, 300, None)
    # 11     one look shows 58,300: a 2 taken for an 8. It is never seen a second time, so nothing is counted
    look(58300, False, 52300, 300, None)
    # 12     52,300 again
    look(52300, False, 52300, 300, None)
    # 13-14  a drop of 150
    look(52450, False, 52300, 300, None)
    look(52450, False, 52450, 450, None)
    # 15-16  the shop opens. Searches were at 6, 9, 13.5 and 18 s; the one due at 22 s is this look's (22.5 s), and
    #        it sees the shop's buttons. From here every look searches.
    look(52450, True, 52450, 450, "shop")
    look(52450, True, 52450, 450, "shop")
    # 17-19  potions for 3,000. Counted at the second look, and left out: it happened at a shop.
    look(49450, True, 52450, 450, "shop")
    look(49450, True, 49450, 450, "shop", 3000)
    look(49450, True, 49450, 450, "shop", 3000)
    # 20-21  the shop closes. It was last seen at 28.5 s and counts as open until 32.5 s.
    look(49450, False, 49450, 450, "shop", 3000)
    look(49450, False, 49450, 450, "shop", 3000)
    # 22     33 s: the window is gone. The box read while it was open is searched for again, and found.
    look(49450, False, 49450, 450, None, 3000)
    # 23-28  three drops of 150
    look(49600, False, 49450, 450, None, 3000)
    look(49600, False, 49600, 600, None, 3000)
    look(49750, False, 49600, 600, None, 3000)
    look(49750, False, 49750, 750, None, 3000)
    look(49900, False, 49750, 750, None, 3000)
    look(49900, False, 49900, 900, None, 3000)
    last_read = 1.5 * (len(steps) - 1)              # 42 s
    # 29-31  the inventory closes: the count stays as it was last seen
    for _ in range(3):
        look(None, False, 49900, 900, None, 3000)

    gained = 150 * 2 + 150 + 150 * 3                # the misread and the potions are not in it
    exp_gained = 100 * (len(steps) - 2)
    elapsed = 1.5 * (len(steps) - 1)                # no pause: EXP at every look
    # mesos per hour runs from the first count to the last look that read the box; it needs 30 s (33 here). The
    # five-minute rate needs 60 s, so it is not known.
    expect = {"looks": len(steps), "gained": exp_gained, "levels_gained": 0, "deaths": 0, "elapsed_seconds": elapsed,
              "exp_per_hour": round(exp_gained / elapsed * 3600, 2), "exp": exp, "pct": f"{int(exp * 10000 // NEED[30]) / 100:.2f}",
              "level": 30,
              "mesos": 49900, "mesos_gained": gained, "mesos_per_hour": round(gained / (last_read - start) * 3600, 2),
              "mesos_per_hour_recent": None, "mesos_left_in": 0, "mesos_left_out": 3000,
              "parts": {"first_count_at_seconds": start, "last_read_at_seconds": last_read, "misread_shown": 58300,
                        "misread_at_look": 11, "spent_at_the_shop": 3000, "shop_seen_at_looks": [15, 21]}}
    return steps, says, expect


def mesos_session(mods):
    """testdata/replay/mesos-1x."""
    import random
    import cv2
    import numpy as np
    from datetime import datetime, timedelta
    from exp_scenes import bar_scene                # (msct's own module, next to this file)
    box_env = ref_common.test_functions(mods, "test_v2.py", ("game_box",), {"np": np, "cv2": cv2, "glyphs": mods["glyphs"]})
    shop_env = ref_common.test_functions(mods, "test_screen.py", ("ORANGE", "LIME", "BLUE", "money_window_picture"),
                                         {"np": np, "cv2": cv2, "rnd": random.Random(1)})
    game_box, picture = box_env["game_box"], shop_env["money_window_picture"]
    out = fresh(ROOT / "testdata" / "replay" / "mesos-1x")
    steps, says, expect = mesos_session_steps()
    start = datetime(2026, 1, 1, 12, 0, 0)
    frames = []
    for i, (exp, shown, shop) in enumerate(steps):
        game = np.empty((GAME_H, GAME_W, 3), np.uint8)
        game[:] = (40, 36, 32)                      # the game's flat picture, as replay_scenes.window draws it
        game[:, 0] = 0
        game[:3] = (24, 21, 19)
        if shop:
            game = picture("shop", GAME_W, game, scale=SHOP_SCALE, at=SHOP_AT)
        if shown is not None:
            box = game_box(shown)                   # 300 x 80: the box with its coin on the inventory's grey
            game[MESOS_AT[1]:MESOS_AT[1] + box.shape[0], MESOS_AT[0]:MESOS_AT[0] + box.shape[1]] = box
        pct = int(exp * 10000 // NEED[30]) / 100
        bar = bar_scene(exp, pct, 1, True, 0)
        game[BAR_Y:BAR_Y + bar.shape[0], BAR_X:BAR_X + bar.shape[1]] = bar
        img = np.empty((TITLE + GAME_H, GAME_W, 3), np.uint8)
        img[:TITLE] = (58, 54, 52)
        img[:TITLE, 0] = 0
        img[TITLE:] = game
        at = start + timedelta(seconds=i * STEP_SECONDS)
        name = f"frame-{at:%Y%m%d-%H%M%S}.{at.microsecond // 1000:03d}.png"
        save(cv2, out / name, img)
        frames.append({"file": name, "exp": exp, "pct": f"{pct:.2f}", "level": 30, "mesos_shown": shown, "shop_shown": shop,
                       "says": says[i]})
    doc = ref_common.about(mods, "a drawn session with the mesos box in a 1024 x 768 game window with a title bar: the "
                                 "inventory opens, drops are picked up, one look shows a wrong number, potions are "
                                 "bought at a shop, the inventory closes. The mesos box and the shop's buttons are "
                                 "drawn as in testdata/synth/mesos and testdata/synth/money, the EXP line by "
                                 "tools/parity/exp_scenes.py; written by tools/parity/ref_scenes.py")
    doc.update({"window_points": [GAME_W, GAME_H + TITLE], "title_bar_points": TITLE, "scale": 1,
                "pixels": [GAME_W, GAME_H + TITLE], "seconds_between": STEP_SECONDS, "expect": expect, "frames": frames})
    (out / "expected.json").write_text(json.dumps(doc, indent=1) + "\n", encoding="utf-8")
    total = sum(f.stat().st_size for f in out.iterdir())
    print(f"{out.relative_to(ROOT)}: {len(frames)} frames, {total} bytes")


def party_look_facts(look):
    """A party_v3.PartyLook as plain numbers."""
    return {"count": look.count, "why": look.why, "scale": None if look.scale is None else round(float(look.scale), 5),
            "box": None if look.box is None else [int(v) for v in look.box], "gone": int(look.gone)}


def party(mods):
    """testdata/synth/party: whole party lists drawn by tests/test_v2.py fake_party, single bars by synth_party_bar,
    with what party_v3.read_party_v3 (and, at the weak scales, maple_exp.find_party_bars) answers on each. The
    pictures are cut to the list's part of fake_party's canvas, which leaves the readers' answers as they are on
    the whole canvas (checked here: a scene whose answer changes with the cut is not written)."""
    import cv2
    import numpy as np
    p3, psh, glyphs, ui = mods["party_v3"], mods["party_shapes"], mods["glyphs"], mods["ui_layout"]
    m = mods["maple_exp"]
    sh = psh.Shape.load()
    env = ref_common.test_functions(mods, "test_v2.py", ("SH_FRAME", "BAR_W", "BAR_H", "P3_CW", "P3_CH", "fake_party",
                                                          "synth_party_bar", "sharpened"),
                                    {"np": np, "cv2": cv2, "glyphs": glyphs, "psh": psh, "json": json, "SH": sh})
    fake_party, synth_party_bar, sharpened = env["fake_party"], env["synth_party_bar"], env["sharpened"]
    out = fresh(SYNTH / "party")
    scenes = []
    looks = {}

    def cut(img, scale, info, alien=None, extra_bars=()):
        """The list's part of the canvas (design pixels: from the top left to a little right of the bars and below
        the last row, and round a world bar or a stray bar drawn too), never more than the canvas."""
        x1, y1 = info["ox"] + 84, (info["ys"][-1] if info["ys"] else 40) + 30
        for x, y in ([alien] if alien else []):
            x1, y1 = max(x1, x + 84), max(y1, y + 22)
        for x, y in extra_bars:
            x1, y1 = max(x1, x + 75), max(y1, y + 19)
        x1, y1 = int(round(min(env["P3_CW"], x1) * scale)), int(round(min(env["P3_CH"], y1) * scale))
        return np.ascontiguousarray(img[:y1, :x1])

    def add(name, kind, img, scale, expect, hint=True, last=None, filtered=False, gh=None, whole=None, **more):
        look = p3.read_party_v3(img, ("default", scale) if hint else None, looks.get(last), None, filtered)
        if whole is not None:
            other = p3.read_party_v3(whole, ("default", scale) if hint else None, looks.get(last), None, filtered)
            if (other.count, other.why) != (look.count, look.why):
                print(f"   {name}: the cut changes the answer ({other.count}, {other.why}) -> ({look.count}, {look.why}); "
                      "written whole")
                img, look = whole, other
        looks[name] = look
        save_small(cv2, out / name, img)
        sc = {"file": name, "kind": kind, "scale": scale, "hint": hint, "last": last, "filtered": filtered,
              "expect": expect, "answer": party_look_facts(look), **more}
        if gh is not None:
            bars = m.find_party_bars(img, gh)
            sc["gh"] = round(float(gh), 5)
            sc["colour_count"] = max(1, len(bars))
            sc["colour_bars"] = [[int(v) for v in b] for b in bars]
        scenes.append(sc)

    def scene(name, kind, scale, kernel, n, expect, **kw):
        more = {k: kw.pop(k) for k in ("hint", "last", "filtered", "gh") if k in kw}
        img, info = fake_party(scale, kernel, n, **kw)
        bg = kw.get("bg", 200)
        add(name, kind, cut(img, scale, info, kw.get("alien"), kw.get("extra_bars", ())), scale, expect, whole=img,
            kernel=kernel, n=n, bg=str(bg), **more)

    rng3 = np.random.default_rng(11)                    # (as the reference's test draws its phases)
    p3_scales = ((1.0, "point"), (1.40625, "bilinear"), (2.0, "point"), (2.8125, "bilinear"), (1.875, "bilinear"))
    for scale, kernel in p3_scales:
        for bg in (200, 235, 20, "busy"):
            for n in (2, 3, 4, 5, 6):
                ph = ((float(rng3.random()), float(rng3.random())) if kernel == "bilinear"
                      else (float(rng3.integers(0, 2)), float(rng3.integers(0, 2))))
                grey = (n - 1,) if n % 2 else ()
                if bg == "busy" and (n in (3, 5) or scale > 1.5 and (n != 4 or kernel == "bilinear")):
                    continue                            # (busy pictures are big: fewer of them)
                if bg == 235 and n in (3, 4, 5):
                    continue                            # (much the same as 200)
                scene(f"count_x{scale:.4f}_{bg}_{n}.png", "count", scale, kernel, n, n, bg=bg, ph=ph, grey=grey)
    # not a whole list: never a number
    for scale, kernel in ((1.0, "point"), (1.40625, "bilinear"), (2.8125, "bilinear")):
        ox, ys = 12 + 98, [30 + 17 * k for k in range(5)]
        cases = {"first": dict(covers=((ox - 4, ys[0] - 3, ox + 76, ys[0] + 14, 120),)),
                 "last": dict(covers=((ox - 4, ys[4] - 3, ox + 76, ys[4] + 22, 120),)),
                 "middle": dict(covers=((ox - 4, ys[2] - 3, ox + 76, ys[2] + 14, 120),)),
                 "bottom": dict(covers=((ox - 20, ys[3] - 6, ox + 80, ys[4] + 30, 90),)),
                 "black_between": dict(covers=((ox + 8, ys[1] + 12, ox + 46, ys[1] + 16, 0),)),
                 "black_across": dict(covers=((ox - 4, ys[2] - 3, ox + 76, ys[2] + 14, 0),)),
                 "seven": dict(n=7), "lone": dict(n=1), "apart": dict(extra_bars=((20, 140),))}
        for what, kw in cases.items():
            n = kw.pop("n", 5)
            scene(f"none_x{scale:.4f}_{what}.png", "unclear", scale, kernel, n, None, **kw)
    for scale, kernel in ((1.40625, "bilinear"),):                       # (pixel noise does not shrink: one size)
        for seed in (0, 7):
            img, info = fake_party(scale, kernel, 5, seed=seed)
            g = np.random.default_rng(seed)
            y = int((info["ys"][3] - 3) * scale)
            x0, x1 = int((info["ox"] - 30) * scale), int((info["ox"] + 80) * scale)
            img[y:, x0:x1] = g.integers(0, 256, (img.shape[0] - y, x1 - x0, 3))
            add(f"noisy_x{scale:.4f}_{seed}.png", "unclear", cut(img, scale, info), scale, None, whole=img, n=5)
    # a list partly off the picture: unclear alone, the count held after a party of 5
    for scale, kernel in ((1.0, "point"), (1.40625, "bilinear"), (2.8125, "bilinear")):
        img, info = fake_party(scale, kernel, 5)
        ox, ys = info["ox"], info["ys"]
        looks[f"party5_x{scale:.4f}"] = p3.PartyLook(5, "ok", scale, (0, 0, 10, 10), 0)
        for what, part in (("right", img[:, :int((ox + 40) * scale)]), ("short", img[:, :int((ox + 69) * scale)]),
                           ("bottom", img[:int((ys[3] + 5) * scale)])):
            part = np.ascontiguousarray(part)
            add(f"cut_x{scale:.4f}_{what}.png", "cut", part, scale, None, n=5)
            look = p3.read_party_v3(part, ("default", scale), looks[f"party5_x{scale:.4f}"])
            scenes[-1]["held"] = party_look_facts(look)
    # what is not the list changes nothing
    for scale, kernel in p3_scales[:4]:
        scene(f"far_block_x{scale:.4f}.png", "count", scale, kernel, 4, 4, covers=((0, 100, 8, 130, 0),))
        if scale < 1.5:
            scene(f"world_beside_x{scale:.4f}.png", "count", scale, kernel, 4, 4, bg="busy", alien=(12 + 98 + 80, 30 + 17))
        scene(f"world_below_x{scale:.4f}.png", "count", scale, kernel, 4, 4, alien=(150, 140))
        if scale < 2.5:
            scene(f"world_alone_x{scale:.4f}.png", "alone", scale, kernel, 0, 1, bg="busy", alien=(60, 60))
    for scale, kernel in p3_scales:
        for bg in (200, 20):
            scene(f"alone_x{scale:.4f}_{bg}.png", "alone", scale, kernel, 0, 1, bg=bg)
    # no hint: the window's own scales
    for scale, kernel in ((1.0, "point"), (2.0, "point")):
        scene(f"nohint_x{scale:.4f}.png", "count", scale, kernel, 5, 5, hint=False)
    # moved and grew, moved back (each look hands its answer to the next)
    scene("moved_a.png", "count", 1.0, "point", 3, 3)
    scene("moved_b.png", "count", 1.0, "point", 5, 5, x0=61, y0=17, last="moved_a.png")
    scene("moved_c.png", "count", 1.0, "point", 5, 5, last="moved_b.png")
    # sizes a fullscreen desktop can give
    for scale in (1.5625, 2.083, 3.0, 3.75):
        for bg in (200, "busy"):
            if bg == "busy" and scale > 2:
                continue
            for n in ((2, 4, 6) if bg == 200 else (4,)):
                scene(f"size_x{scale:.4f}_{bg}_{n}.png", "count", scale, "bilinear", n, n, bg=bg, ph=(0.31, 0.77))
    # holding a count: a party of 4, then no list, then a covered list
    looks["party4"] = p3.PartyLook(4, "ok", 1.0, (10, 10, 190, 100), 0)
    scenes.append({"file": None, "kind": "start", "name": "party4", "answer": party_look_facts(looks["party4"])})
    img, info = fake_party(1.0, "point", 0)
    nolist = cut(img, 1.0, info)
    last = "party4"
    for i in range(p3.HOLD_LOOKS + 1):
        add(f"hold_nolist_{i}.png", "hold", nolist, 1.0, None, last=last)
        last = f"hold_nolist_{i}.png"
    img, info = fake_party(1.0, "point", 4, covers=((106, 78, 186, 103, 120),))
    covered = cut(img, 1.0, info)
    last = "party4"
    for i in range(3):
        add(f"hold_covered_{i}.png", "hold", covered, 1.0, None, last=last)
        last = f"hold_covered_{i}.png"
    img, info = fake_party(1.0, "point", 5)
    add("hold_back.png", "hold", cut(img, 1.0, info), 1.0, 5, last="hold_nolist_0.png")
    add("hold_once.png", "hold", covered, 1.0, None)
    # the game's filter: the picture sharpened, read the filtered way, and a Default picture read the filtered way
    rngf = np.random.default_rng(23)
    for scale in (1.40625, 1.875, 2.8125, 3.75):
        for bg in (200, 20, "busy"):
            for n in ((2, 5) if bg != "busy" else (4,)):
                ph = (float(rngf.random()), float(rngf.random()))
                if bg == "busy" and scale > 1.5:
                    continue
                img, info = fake_party(scale, "bilinear", n, bg, ph=ph)
                shown = sharpened(img, scale, *((0.5, 1.3), (0.6, 1.1))[n % 2])
                add(f"filtered_x{scale:.4f}_{bg}_{n}.png", "filtered", cut(shown, scale, info), scale, n, filtered=True,
                    whole=shown, n=n, bg=str(bg))
                if bg == 200:
                    add(f"default_read_filtered_x{scale:.4f}_{n}.png", "filtered", cut(img, scale, info), scale, n,
                        filtered=True, whole=img, n=n, bg=str(bg))
    # weak scales: the shape reader may say unclear; the colour count (find_party_bars) at the EXP digit height
    # of that window
    for scale in (1.04, 1.1, 1.17, 1.25, 1.3, 1.32):
        gh = ui.default_gh(768 * scale)
        for bg in (200, 120, "busy"):
            for n in (0, 2, 4, 6):
                if bg == "busy" and (n in (2, 6) or scale not in (1.1, 1.32)):
                    continue
                img, info = fake_party(scale, "bilinear", n, bg, ph=(0.55, 0.2))
                add(f"weak_x{scale:.4f}_{bg}_{n}.png", "weak", cut(img, scale, info), scale, max(1, n), gh=gh,
                    whole=img, n=n, bg=str(bg))
    doc = ref_common.about(mods, "party lists drawn at the game's UI scales, with what the party reader answers on each "
                                 "(hint ('default', scale) unless 'hint' is false; 'last' names the scene whose answer "
                                 "is handed over), and at the weak scales what the colour count of party bars finds at "
                                 "the EXP digit height 'gh' (the Default UI's digit height of a window 768 x scale "
                                 "tall); written by tools/parity/ref_scenes.py")
    doc["hold_looks"] = int(p3.HOLD_LOOKS)
    doc["weak_scales"] = [float(v) for v in p3.WEAK_SCALES]
    # single bars, and how well the drawn frame explains them (party_shapes.agree)
    bars = []
    for scale in (1.0, 1.40625, 1.5625, 1.875, 2.0, 2.0833, 2.8125, 3.75):
        for kernel in psh.kernels_for(scale):
            for bg in (200, "busy"):
                for qx, qy in ((0, 0), (3, 5), (7, 1)):
                    if bg == "busy" and (qx, qy) == (7, 1):
                        continue
                    tx, ty = 12 + qx / 8, 12 + qy / 8
                    shape = (int(np.ceil(sh.h * scale)) + 30, int(np.ceil(sh.w * scale)) + 30)
                    img = synth_party_bar(scale, kernel, tx, ty, shape, bg)
                    name = f"bar_x{scale:.4f}_{kernel}_{bg}_{qx}{qy}.png"
                    save_small(cv2, out / name, img)
                    tries = {}
                    for dx, dy in ((0, 0), (0.25 * scale, 0), (0, 0.25 * scale), (1.0, 0)):
                        got = psh.agree(img, tx + dx, ty + dy, scale, kernel)
                        tries[f"{dx:.4f},{dy:.4f}"] = None if got is None else [got[0], got[1], round(got[2], 4)]
                        got = psh.agree(img, tx + dx, ty + dy, scale, kernel, True)
                        tries[f"{dx:.4f},{dy:.4f},filtered"] = None if got is None else [got[0], got[1], round(got[2], 4)]
                    fr, off = psh.frame(scale, kernel, qx, qy)
                    bars.append({"file": name, "scale": scale, "kernel": kernel, "bg": str(bg), "at": [tx, ty],
                                 "trusted": int(len(fr.ys)), "canvas": [int(fr.h), int(fr.w)], "off": int(off),
                                 "agree": tries})
    doc["bars"] = bars
    finish(out, doc, scenes, compact=True)


def potion_scenes(mods):
    """testdata/synth/potions: the potion bar drawn the way tests/test_screen.py draws it (make_window,
    make_cluster_window, draw_icon: made-up icons, the game's count glyphs), each cut to what potion_bar.grab_box
    takes of the window, with what potion_bar.read_potions answers on it over the reference test's own table of
    the made-up icons (written here as table.json, fingerprints made by potions.fingerprint); the slots of
    tests/test_v2.py fake_slot in the controller's style with glyphs.read_count's answer; and what the real
    potion table (assets/potion_table.json) says of its own recorded fingerprints."""
    import cv2
    import numpy as np
    pb, pt, glyphs, ui = mods["potion_bar"], mods["potions"], mods["glyphs"], mods["ui_layout"]
    env = ref_common.test_functions(mods, "test_screen.py", ("COUNT_FONT", "PLATE", "FRAME", "BUTTON", "draw_icon",
                                                             "make_window", "make_cluster_window", "test_table"),
                                    {"np": np, "cv2": cv2, "glyphs": glyphs, "potion_bar": pb, "potions": pt})
    make_window, make_cluster_window, table = env["make_window"], env["make_cluster_window"], env["test_table"]()
    out = fresh(SYNTH / "potions")
    scenes = []
    icons = []
    for name, icon in (("Red Potion", "red"), ("Blue Potion", "blue"), ("Orange", "orange"), ("Return Scroll", "scroll"),
                       ("Star skill", None)):
        slot = np.full((44, 46, 3), (250, 249, 248), np.uint8)
        if icon:
            env["draw_icon"](slot, icon)
        else:
            cv2.circle(slot, (23, 22), 13, (60, 200, 60), -1)
        file = f"icon_{name.replace(' ', '_').lower()}.png"
        save(cv2, out / file, slot)
        icons.append({"file": file, "name": name,
                      "fingerprint": fingerprint_text(pt.fingerprint(cv2.cvtColor(slot, cv2.COLOR_BGR2RGB), True))})
    items = [{k: v for k, v in i.items()} for i in table.items]
    (out / "table.json").write_text(json.dumps({"items": items, "aliases": {}}, indent=1) + "\n", encoding="utf-8")

    def facts(look, img, at):
        slots = []
        for s in look.slots:
            x, y, w, h = s.rect
            crop = img[y - at[1]:y - at[1] + h, x - at[0]:x - at[0] + w]
            fp = pt.fingerprint(cv2.cvtColor(crop, cv2.COLOR_BGR2RGB), style=s.style) if crop.shape[:2] == (h, w) else None
            slots.append({"index": int(s.index), "rect": [int(v) for v in s.rect], "style": s.style, "item": s.item,
                          "kind": s.kind, "count": s.count, "dist": round(float(s.dist), 5) if s.dist is not None else None,
                          "dropped": bool(s.dropped),
                          "fingerprint": fingerprint_text(fp)})
        return {"seen": bool(look.seen), "layout": look.layout, "mode": look.mode,
                "scale": None if look.scale is None else round(float(look.scale), 6), "slots": slots}

    def add(name, kind, window, ww, wh, expect, hint=None, filtered=False, **more):
        bx, by, bw, bh = pb.grab_box(ww, wh)
        part = np.ascontiguousarray(window[by:by + bh, bx:bx + bw])
        look = pb.read_potions(part, ww, wh, (bx, by), assets=table, filtered=filtered)
        whole = pb.read_potions(window, ww, wh, assets=table, filtered=filtered)
        if facts(whole, window, (0, 0)) != facts(look, part, (bx, by)):
            raise SystemExit(f"{name}: the grab box changes the answer")
        save_small(cv2, out / name, part)
        scenes.append({"file": name, "kind": kind, "window": [ww, wh], "at": [bx, by], "filtered": filtered,
                       "expect": expect, "answer": facts(look, part, (bx, by)), **more})

    layout = {0: ("orange", 5), 1: ("red", 18), 2: ("blue", 100), 3: ("red", 0), 4: ("skill", None), 5: ("blue", 37),
              6: ("scroll", 500), 7: ("orange", 321), 8: ("red", 17), 9: ("blue", 85), 10: ("orange", 9), 11: ("red", 21)}
    want = {0: ("Orange", 5), 1: ("Red Potion", 18), 2: ("Blue Potion", 100), 3: ("Red Potion", 0), 5: ("Blue Potion", 37),
            7: ("Orange", 321), 8: ("Red Potion", 17), 9: ("Blue Potion", 85), 10: ("Orange", 9), 11: ("Red Potion", 21)}
    clayout = {0: ("orange", 326), 1: ("red", 18), 2: ("blue", 59), 3: ("red", 188), 5: ("button", None),
               6: ("skill", None), 7: ("button", None)}
    cwant = {0: ("Orange", 326), 1: ("Red Potion", 18), 2: ("Blue Potion", 59), 3: ("Red Potion", 188)}

    def wanted(w):
        return {str(k): list(v) for k, v in w.items()}
    sizes = (((1920, 1080), "default"), ((1920, 1080), "ideal"), ((2560, 1440), "default"), ((2560, 1440), "ideal"),
             ((1280, 720), None), ((3840, 2160), "ideal"), ((1366, 768), None), ((1800, 1014), "default"))
    for (ww, wh), mode in sizes:
        scale = ui.default_scale(wh) if mode in ("default", None) else float(ui.ideal_step(wh))
        for shift in ((0, 0), (2, -2) if mode != "ideal" else (-2, 1)):
            tag = f"{ww}x{wh}_{mode or 'either'}_{shift[0]}_{shift[1]}"
            add(f"keyboard_{tag}.png", "keyboard", make_window(layout, ww, wh, scale, shift), ww, wh, wanted(want),
                scale=scale, mode=mode)
            add(f"cluster_{tag}.png", "controller", make_cluster_window(clayout, ww, wh, scale, shift), ww, wh,
                wanted(cwant), scale=scale, mode=mode)
    ww, wh = 1920, 1080
    scale = ui.default_scale(wh)
    add("keyboard_two_rows.png", "keyboard", make_window({i: v for i, v in layout.items() if i >= 4}, ww, wh, scale, rows=2),
        ww, wh, wanted({i: v for i, v in want.items() if i >= 4}))
    add("keyboard_empty.png", "keyboard", make_window({}, ww, wh, scale), ww, wh, {})
    add("cluster_empty.png", "controller", make_cluster_window({}, ww, wh, scale), ww, wh, {})
    add("flat_dark.png", "none", np.full((wh, ww, 3), 20, np.uint8), ww, wh, None)
    noise = np.random.default_rng(3).integers(0, 255, (720, 1280, 1), dtype=np.uint8).repeat(3, axis=2)   # (grey: a third of the bytes)
    add("noise_1280x720.png", "none", noise, 1280, 720, None)
    add("no_number.png", "keyboard", make_window({0: ("red", None), 1: ("blue", None)}, ww, wh, scale), ww, wh,
        {"0": ["Red Potion", None], "1": ["Blue Potion", None]})
    for count in (0, 1, 2, 5, 7, 8, 9, 10, 11, 16, 20, 33, 44, 59, 60, 71, 88, 99, 100, 101, 123, 200, 321, 450, 666, 987,
                  1234, 4567):
        add(f"keyboard_count_{count}.png", "count", make_window({5: ("blue", count)}, ww, wh, scale), ww, wh,
            {"5": ["Blue Potion", count]})
    for count in (0, 1, 2, 5, 7, 8, 9, 10, 16, 33, 59, 71, 88, 99, 100, 123, 321, 450, 987, 1234, 4567):
        add(f"cluster_count_{count}.png", "count", make_cluster_window({3: ("blue", count)}, ww, wh, scale), ww, wh,
            {"3": ["Blue Potion", count]})
    add("keyboard_smeared.png", "noisy", cv2.GaussianBlur(make_window({5: ("blue", 37)}, ww, wh, scale), (0, 0), 4),
        ww, wh, {"5": ["Blue Potion", 37]})
    add("keyboard_cut_counts.png", "noisy",
        make_window({5: ("blue", 224), 6: ("red", 153)}, ww, wh, scale, cover=0.45), ww, wh,
        {"5": ["Blue Potion", None], "6": ["Red Potion", None]})
    hidden = make_cluster_window({3: ("blue", 224)}, ww, wh, scale)
    x, y, w, h = pb.controller_rects(ww, wh, scale)[3]
    hidden[int(y + 0.5 * h):y + h, int(x + 0.45 * w):x + w] = 60
    add("cluster_cut_count.png", "noisy", hidden, ww, wh, {"3": ["Blue Potion", None]})
    covered = make_cluster_window(clayout, ww, wh, scale)
    rc = pb.controller_rects(ww, wh, scale)
    covered[rc[0][1] - 6:rc[2][1] + rc[2][3] + 6, rc[0][0] - 6:rc[1][0] + rc[1][2] + 6] = (120, 120, 120)
    add("cluster_popup.png", "noisy", covered, ww, wh, {"3": ["Red Potion", 188]})
    add("cluster_smeared.png", "noisy", cv2.GaussianBlur(make_cluster_window(clayout, ww, wh, scale, (1, -1)), (0, 0), 4),
        ww, wh, None)
    # the controller's count place: fake_slot in the controller's style
    slot_env = ref_common.test_functions(mods, "test_v2.py", ("COUNT_FONT", "PLATE", "FRAME", "fake_slot"),
                                         {"np": np, "cv2": cv2, "glyphs": glyphs})
    fake_slot = slot_env["fake_slot"]
    slots = []
    for scale in (1.0, 1.40625, 1.875, 2.0, 2.8125):
        for text in ("0", "8", "59", "188", "4567"):
            pic, rect = fake_slot(text, scale, style="controller")
            name = f"slot_controller_x{scale:.4f}_{text}.png"
            save(cv2, out / name, pic)
            got = glyphs.read_count(pic, rect, scale, style="controller")[0]
            slots.append({"file": name, "text": text, "scale": scale, "rect": [int(v) for v in rect], "style": "controller",
                          "answer": got})
    # the real table: every recorded fingerprint, identified the plain and the filtered way, in both styles
    real = pb.load_assets(mods["ref"] / "assets")
    own = []
    for k, item in enumerate(real.items):
        for key, style in (("seen", "keyboard"), ("seen_controller", "controller"), ("seen_filtered", "keyboard"),
                           ("seen_controller_filtered", "controller")):
            for j, fp in enumerate(item.get(key) or ()):
                vec = np.array(fp, np.float32)
                for filtered in (False, True):
                    got = real.identify(vec, style, filtered)
                    d = real.distances(vec, style, filtered)
                    own.append({"item": item["name"], "rows": key, "row": j, "style": style, "filtered": filtered,
                                "answer": None if got is None else [got[0], got[1], round(got[2], 5)],
                                "nearest": [round(float(v), 5) for v in np.sort(d)[:2]]})
    doc = ref_common.about(mods, "potion bars drawn in the keyboard and the controller layout with made-up icons, cut "
                                 "to the potion bar's grab box, with the potion bar reader's answer over table.json "
                                 "(a table of the made-up icons); potion slot counts in the controller's style; the "
                                 "real table's identify on its own rows; written by tools/parity/ref_scenes.py")
    doc["icons"] = icons
    doc["slots"] = slots
    doc["table"] = own
    finish(out, doc, scenes, compact=True)


# ---------------------------------------------------------------------------- party-potions-1x
#
# A session in a 1024 x 768 game at UI scale 1, a picture every 10 seconds, for the party size and the potions:
# alone at first, a party of three forms, stays for more than one five-minute stretch and leaves; red and blue
# potions are drunk from the keyboard bar all along, and reds are bought once. The pictures carry no names: the
# party list's "names" are the black strokes of tests/test_v2.py fake_party, the potions are its made-up icons.

PARTY_STEP = 10.0
PARTY_AT = (8, 100)                                 # where fake_party's canvas goes in the game's picture
RED_SLOT, BLUE_SLOT, SKILL_SLOT = 4, 5, 6           # keyboard slots (the second row)


def party_session_steps():
    """(exp, party members drawn, red count, blue count) per picture, and what the session and the log must add up
    to. Worked out here from the rules, not by running msct.

    Picture i is taken at 10 * i seconds; the session is started at 0. At every picture the party list is looked at
    (its scan is due every 2 s) and so is the potion bar (every 3 s).

    Session: a party size is believed once two looks in a row read it. Potions count only while the clock runs: a
    drop is use, a rise (buying) is not. Journal (the reference's AutoLog): a stretch starts at the first EXP the log
    is told of, which is not counted itself; after 300 s it is a line and the next starts; the party size changing
    drops the open stretch; a stretch's potions are those used after its first look up to its last; what is open at
    the stop is written if it is at least 60 s long. Prices are the replay test's own, made up: a red 7, a blue 20."""
    steps, exp = [], 60000
    red, blue = 60, 25
    drinks = {5: (1, 0), 12: (1, 0), 15: (1, 0), 20: (1, 0), 22: (0, 2), 25: (1, 0), 30: (1, 0), 35: (1, 0),
              38: (0, 2), 40: (1, 0), 42: (0, 1), 46: (1, 0), 55: (2, 0)}
    for i in range(60):
        if i >= 2:
            exp += 100                              # a kill worth 100 EXP at every picture from 20 s
        r, b = drinks.get(i, (0, 0))
        red, blue = red - r, blue - b
        if i == 28:
            red += 50                               # bought: a rise, not a use
        members = 3 if 10 <= i <= 44 else 0         # the list is drawn from 100 s to 440 s
        steps.append((exp, members, red, blue))
    #   0, 10 s     two clean readings: level 30, the baseline. The party list is not there: alone, believed at 10 s.
    #   20 s        the kill comes 20 s after Start, more than the 15 s that pause a session: it starts the clock
    #               again and is not counted (maps-1x). From 30 s every kill is counted.
    #   30 s        the first EXP the log is told of: a stretch starts.
    #   50 s        a red drunk while the clock runs: counted (1 red).
    #   100 s       the list of three is read once; at 110 s again: the party is 3. The log drops the stretch of
    #               30 .. 110 s (alone, 80 s).
    #   120 s       the first EXP the log is told of in the party: a stretch starts. The red drunk at this look is
    #               not the stretch's (it is in the stretch's first look).
    #   150 .. 420  reds at 150, 200, 250, 300, 350, 400 s (6); 50 reds bought at 280 s (not use); blues 2 at 220 s
    #               and 2 at 380 s, and 1 at 420 s (5).
    #   420 s       the stretch is 300 s old: a line, party 3, 30 kills = 3,000 EXP in 300 s, potions 6 reds and 5
    #               blues = 6 x 7 + 5 x 20 = 142 over 300 s. The next stretch starts.
    #   450 .. 480  the list is gone: the size of a moment ago is held for four looks (party_v3: HOLD_LOOKS 5); a red
    #               drunk at 460 s.
    #   490 s       alone read once; at 500 s again: the party is 1. The log drops the stretch of 420 .. 500 s.
    #   510 s       the first EXP the log is told of, alone: a stretch starts.
    #   550 s       2 reds.
    #   590 s       the last picture; the program stops. The open stretch is 80 s old: a line, alone, kills at
    #               520 .. 590 s = 800 EXP in 80 s, 2 reds = 14 over 80 s.
    gained = 100 * (60 - 3)                         # the kills at 30 .. 590 s
    elapsed = 590.0 - 20.0                          # the clock ran from the kill at 20 s on, without a pause
    used = {"Red Potion": 11, "Blue Potion": 5}     # every drink from 50 s on (the clock ran at each)
    entries = [
        {"date": "2026-01-01", "map": "Unknown map", "level": 30, "party": 3, "exp": 3000, "seconds": 300.0,
         "potion_cost": 142, "potions": {"Red Potion": 6, "Blue Potion": 5}, "potion_seconds": 300.0},
        {"date": "2026-01-01", "map": "Unknown map", "level": 30, "party": 1, "exp": 800, "seconds": 80.0,
         "potion_cost": 14, "potions": {"Red Potion": 2}, "potion_seconds": 80.0},
    ]
    expect = {"looks": len(steps), "gained": gained, "levels_gained": 0, "deaths": 0, "elapsed_seconds": elapsed,
              "exp_per_hour": round(gained / elapsed * 3600, 2), "exp": exp,
              "pct": f"{int(exp * 10000 // NEED[30]) / 100:.2f}", "level": 30, "party": 1,
              "prices": {"Red Potion": 7, "Blue Potion": 20}, "potions_used": used,
              "potion_cost": 11 * 7 + 5 * 20, "entries": entries}
    return steps, expect


def party_session(mods):
    """testdata/replay/party-potions-1x."""
    import cv2
    import numpy as np
    from datetime import datetime, timedelta
    from exp_scenes import bar_scene                # (msct's own module, next to this file)
    pb, pt, p3, psh, glyphs = mods["potion_bar"], mods["potions"], mods["party_v3"], mods["party_shapes"], mods["glyphs"]
    sh = psh.Shape.load()
    party_env = ref_common.test_functions(mods, "test_v2.py", ("SH_FRAME", "BAR_W", "BAR_H", "P3_CW", "P3_CH", "fake_party"),
                                          {"np": np, "cv2": cv2, "glyphs": glyphs, "psh": psh, "json": json, "SH": sh})
    bar_env = ref_common.test_functions(mods, "test_screen.py", ("COUNT_FONT", "PLATE", "FRAME", "draw_icon", "make_window",
                                                                 "test_table"),
                                        {"np": np, "cv2": cv2, "glyphs": glyphs, "potion_bar": pb, "potions": pt})
    fake_party, make_window, table = party_env["fake_party"], bar_env["make_window"], bar_env["test_table"]()
    out = fresh(ROOT / "testdata" / "replay" / "party-potions-1x")
    steps, expect = party_session_steps()
    canvas, _ = fake_party(1.0, "point", 3, bg=20)
    start = datetime(2026, 1, 1, 12, 0, 0)
    frames = []
    last = None
    for i, (exp, members, red, blue) in enumerate(steps):
        layout = {RED_SLOT: ("red", red), BLUE_SLOT: ("blue", blue), SKILL_SLOT: ("skill", None)}
        game = make_window(layout, GAME_W, GAME_H, 1.0)
        if members:
            y, x = PARTY_AT[1], PARTY_AT[0]
            game[y:y + canvas.shape[0], x:x + canvas.shape[1]] = canvas
        pct = int(exp * 10000 // NEED[30]) / 100
        bar = bar_scene(exp, pct, 1, True, 0)
        game[BAR_Y:BAR_Y + bar.shape[0], BAR_X:BAR_X + bar.shape[1]] = bar
        # what the reference reads on the game's picture: the party list, and the potion bar on its grab box
        look = last = p3.read_party_v3(game, None, last)
        bx, by, bw, bh = pb.grab_box(GAME_W, GAME_H)
        bar_look = pb.read_potions(np.ascontiguousarray(game[by:by + bh, bx:bx + bw]), GAME_W, GAME_H, (bx, by),
                                   assets=table)
        read = {str(s.index): [s.item, s.count] for s in bar_look.slots if s.kind == "consumable"}
        if read != {str(RED_SLOT): ["Red Potion", red], str(BLUE_SLOT): ["Blue Potion", blue]}:
            raise SystemExit(f"picture {i}: the reference reads the bar as {read}")
        img = np.empty((TITLE + GAME_H, GAME_W, 3), np.uint8)
        img[:TITLE] = (58, 54, 52)
        img[:TITLE, 0] = 0
        img[TITLE:] = game
        at = start + timedelta(seconds=i * PARTY_STEP)
        name = f"frame-{at:%Y%m%d-%H%M%S}.{at.microsecond // 1000:03d}.png"
        save(cv2, out / name, img)
        frames.append({"file": name, "exp": exp, "pct": f"{pct:.2f}", "level": 30, "party_drawn": members,
                       "red": red, "blue": blue, "answer": {"party": party_look_facts(look), "potions": read}})
    doc = ref_common.about(mods, "a drawn session in a 1024 x 768 game window with a title bar, a picture every 10 s: "
                                 "a party of three forms and leaves, red and blue potions are drunk from the keyboard "
                                 "bar and reds bought. The list and the bar are drawn as in testdata/synth/party and "
                                 "testdata/synth/potions, with its made-up icons (their table is "
                                 "testdata/synth/potions/table.json), the EXP line by tools/parity/exp_scenes.py; "
                                 "written by tools/parity/ref_scenes.py")
    doc.update({"window_points": [GAME_W, GAME_H + TITLE], "title_bar_points": TITLE, "scale": 1,
                "pixels": [GAME_W, GAME_H + TITLE], "seconds_between": PARTY_STEP, "expect": expect, "frames": frames})
    (out / "expected.json").write_text(json.dumps(doc, indent=1) + "\n", encoding="utf-8")
    total = sum(f.stat().st_size for f in out.iterdir())
    print(f"{out.relative_to(ROOT)}: {len(frames)} frames, {total} bytes")


def main():
    sets = {"badges": badges, "bars": bars, "probes": probes, "session": session, "mesos": mesos, "glyphs": glyph_runs,
            "money": money, "mesos_session": mesos_session, "party": party, "potions": potion_scenes,
            "party_session": party_session}
    if len(sys.argv) < 3 or any(name not in sets for name in sys.argv[3:]):
        raise SystemExit("usage: ref_scenes.py REFERENCE_CHECKOUT SCRATCH_DATA_DIR [" + " ".join(sets) + "]...")
    mods = ref_common.load_reference(sys.argv[1], sys.argv[2])
    for name in sys.argv[3:] or list(sets):
        sets[name](mods)


if __name__ == "__main__":
    main()
