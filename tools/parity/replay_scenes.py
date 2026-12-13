"""Writes testdata/replay/: three sessions as folders of whole-window pictures, for
internal/adapters/replay and tools/replay.

msct's own script. Nothing of the reference is imported or run; the bars are drawn by
exp_scenes.bar_scene from assets/exp_font.json. No picture comes from a real game, so no
name is shown anywhere. (maps-1x pastes one committed picture of the reference's test
frames, testdata/frames/status_gh7.png, for the class in the status bar: see MAPS.)

Each picture is what tools/capture would write: the whole window, title bar included, named
by the time it was taken. The pictures are 1.5 seconds apart, the look loop's tick.

  session-1x/  a 1024 x 768 game under a 28 row title bar, one pixel per point: gains, an
               idle stretch long enough to pause, gains again, a look with the bar covered,
               a level-up.
  window-2x/   the owner's window: 1366 x 768 points under a 28 point title bar at two
               pixels per point (2732 x 1592 pixels), the interface block-scaled to 2x.
  maps-1x/     an 800 x 600 game under a 28 row title bar, a picture every 10 seconds: the
               minimap's info box with a map name in it and the class in the status bar,
               on one map for a little under six minutes and then on another. For the
               log: expected.json says which lines the log must end with.

expected.json in each says what every picture shows and what a session started before the
first picture must add up to. The sums are worked out here from the rules of the tracker,
not by running it (see the comments in SESSION).

Run from the repository root, see README.md:
    "$SCRATCH/venv/bin/python" -I tools/parity/replay_scenes.py
"""
import json
import sys
from datetime import datetime, timedelta
from pathlib import Path

import cv2
import numpy as np

sys.dont_write_bytecode = True                  # no __pycache__ beside the scripts
sys.path.insert(0, str(Path(__file__).resolve().parent))
from exp_scenes import bar_scene  # noqa: E402  (msct's own module, next to this file)

ROOT = Path(__file__).resolve().parent.parent.parent
OUT = ROOT / "testdata" / "replay"

NEED = {30: 95700, 31: 108480}                  # internal/core/entity/levels.go
START = datetime(2026, 1, 1, 12, 0, 0)
STEP = timedelta(milliseconds=1500)

GAME = (40, 36, 32)                             # the game's picture: a flat dark colour, BGR
TITLE = (58, 54, 52)                            # the title bar


def pct_of(exp, level):
    """The percentage the bar shows: two decimals, cut off."""
    return int(exp * 10000 // NEED[level]) / 100


def window(width, height, title, scale, bar):
    """A whole-window picture: a title bar of `title` points over a width x height point game. -> BGR uint8"""
    w, h, top = width * scale, height * scale, title * scale
    img = np.empty((top + h, w, 3), np.uint8)
    img[:top] = TITLE
    img[top:] = GAME
    # what tools/doctor measured on the real window: a dark border column on the left, and the
    # first three rows under the title bar darkened by its shadow
    img[:, 0] = 0
    img[top:top + 3] = (np.array(GAME) * 0.6).astype(np.uint8)
    if bar is not None:
        # the bar sits where the game draws it: bottom middle, on the status bar
        x, y = int(538 * scale * width / 1024), top + h - 38 * scale
        img[y:y + bar.shape[0], x:x + bar.shape[1]] = bar
    return img


def write(folder, about, size, title, scale, steps, expect, step=STEP, dress=None):
    """steps: (exp, level) per picture, or None for a picture with the bar covered.
    dress(img, i) -> a dict for the picture's entry in expected.json: draws what else picture i shows."""
    out = OUT / folder
    out.mkdir(parents=True, exist_ok=True)
    for old in out.glob("*"):
        # text.json (maps-1x) is what Vision answered, recorded by tools/replay -record-text: it stays
        if old.suffix in (".png", ".json") and old.name != "text.json":
            old.unlink()
    frames = []
    for i, shown in enumerate(steps):
        at = START + i * step
        name = f"frame-{at:%Y%m%d-%H%M%S}.{at.microsecond // 1000:03d}.png"
        bar = None
        if shown is not None:
            exp, level = shown
            bar = bar_scene(exp, pct_of(exp, level), scale, True, 0)
        img = window(size[0], size[1], title, scale, bar)
        frame = {"file": name, "exp": shown and shown[0], "pct": shown and f"{pct_of(*shown):.2f}", "level": shown and shown[1]}
        if dress is not None:
            frame.update(dress(img, i))
        cv2.imwrite(str(out / name), img, [cv2.IMWRITE_PNG_COMPRESSION, 9])
        frames.append(frame)
    doc = {"about": about + "; written by tools/parity/replay_scenes.py",
           "opencv": cv2.__version__, "numpy": np.__version__, "python": sys.version.split()[0],
           "window_points": [size[0], size[1] + title], "title_bar_points": title, "scale": scale,
           "pixels": [size[0] * scale, (size[1] + title) * scale], "seconds_between": step.total_seconds(),
           "expect": expect, "frames": frames}
    (out / "expected.json").write_text(json.dumps(doc, indent=1) + "\n", encoding="utf-8")
    total = sum(p.stat().st_size for p in out.iterdir())
    print(f"{folder}: {len(frames)} frames, {total} bytes")


def session():
    """The long session. Picture i is taken at 1.5 * i seconds; the session is started at 0."""
    steps, exp = [], 93000
    steps += [(exp, 30)] * 2                    # 0-1    two clean readings: level 30 is known, 93,000 is the baseline
    for _ in range(10):                         # 2-11   ten kills of 120: +1,200, the last at 16.5 s
        exp += 120
        steps.append((exp, 30))
    steps += [(exp, 30)] * 13                   # 12-24  nothing: after 15 s without EXP the session pauses and the
    #                                                    clock goes back to the last gain, 16.5 s
    exp += 150                                  # 25     a kill starts the clock again at 37.5 s; it is not counted
    steps.append((exp, 30))
    for _ in range(5):                          # 26-30  five kills of 200: +1,000
        exp += 200
        steps.append((exp, 30))
    steps.append(None)                          # 31     a window covers the bar: no reading, nothing lost
    exp += 250                                  # 32     +250, counted across the gap: 95,600
    steps.append((exp, 30))
    steps.append((200, 31))                     # 33     a level-up, waiting for a second reading
    steps.append((320, 31))                     # 34     confirmed: the rest of level 30 (100) and 320 of level 31
    exp = 320
    for _ in range(6):                          # 35-40  six kills of 100: +600, the last at 60 s
        exp += 100
        steps.append((exp, 31))
    gained = 1200 + 1000 + 250 + (NEED[30] - 95600 + 320) + 600
    elapsed = 16.5 + (60.0 - 37.5)
    expect = {"looks": 41, "gained": gained, "levels_gained": 1, "deaths": 0, "elapsed_seconds": elapsed,
              "exp_per_hour": round(gained / elapsed * 3600, 2), "exp": exp, "pct": f"{pct_of(exp, 31):.2f}", "level": 31}
    return steps, expect


def retina():
    """The short one at two pixels per point."""
    steps, exp = [], 47850
    steps += [(exp, 30)] * 2                    # 0-1  level 30 known, baseline
    for gain in (120, 0, 230, 95, 0, 0):        # 2-7  +445; the last picture is at 10.5 s
        exp += gain
        steps.append((exp, 30))
    expect = {"looks": 8, "gained": 445, "levels_gained": 0, "deaths": 0, "elapsed_seconds": 10.5,
              "exp_per_hour": round(445 / 10.5 * 3600, 2), "exp": exp, "pct": f"{pct_of(exp, 30):.2f}", "level": 30}
    return steps, expect


# ---------------------------------------------------------------------------- maps-1x
#
# Two maps, for the log. Every name is made up. The class is real text of the game's own
# font: the status bar of the reference's test frame testdata/frames/status_gh7.png
# ("Bandit", a 1024 x 768 game at UI scale 1), pasted so that its class label stands where
# the game draws it from the EXP number (screen_parts.json: the number's first digit at
# x 462, the line's centre at y 21.5 of that picture).

MAPS_STEP = timedelta(seconds=10)
MAPS = (("Mossy Hills", "Quiet Glade"), ("Granite Pass", "Old Stone Bridge"))   # (region, map name)
MAP_BOX = (10, 12, 170, 40)                     # x, y under the title bar, w, h of the minimap's info box
BOX_HSV = (100, 64, 204)                        # the info box's light blue (domain.Rules.Map), OpenCV's HSV
STATUS = ROOT / "testdata" / "frames" / "status_gh7.png"
STATUS_X0, STATUS_CY = 462, 21.5
JOB = "Bandit"
# Where msct finds the drawn EXP number in these pictures (tools/readframe -inset-top 28: layout.box.x, and
# center_y plus the 28 rows of title bar)
NUMBER_X, NUMBER_CY = 460, 603.5


def maps_dress(title, where):
    """-> dress(img, i) for write: the info box of the map picture i is on, and the status bar's left part."""
    blue = cv2.cvtColor(np.uint8([[BOX_HSV]]), cv2.COLOR_HSV2BGR)[0, 0]
    status = cv2.imread(str(STATUS))

    def dress(img, i):
        region, name = MAPS[where[i]]
        x, y, w, h = MAP_BOX
        y += title
        img[y:y + h, x:x + w] = blue
        cv2.circle(img, (x + 17, y + h // 2), 11, (90, 140, 60), -1, cv2.LINE_AA)        # the map's icon
        cv2.putText(img, region, (x + 38, y + 15), cv2.FONT_HERSHEY_SIMPLEX, 0.4, (255, 255, 255), 1, cv2.LINE_AA)
        cv2.putText(img, name, (x + 38, y + 33), cv2.FONT_HERSHEY_SIMPLEX, 0.4, (255, 255, 255), 1, cv2.LINE_AA)
        sx, sy = NUMBER_X - STATUS_X0, int(round(NUMBER_CY - STATUS_CY))
        part = status[:img.shape[0] - sy, max(0, -sx):]         # what of it is inside the window
        sx = max(0, sx)
        img[sy:sy + part.shape[0], sx:sx + part.shape[1]] = part
        return {"map": name, "job": JOB}
    return dress


def maps():
    """Picture i is taken at 10 * i seconds; the session is started at 0. The log's rules (domain.Journal, the
    reference's AutoLog): a stretch starts at the first EXP the log is told of, which is not counted itself; after
    300 s it is written as a line and the next starts; a stretch is dropped when the map changes or no EXP came for
    15 s; what is open when the program stops is written if it is at least 60 s long."""
    steps, where, exp = [], [], 60000
    steps += [(exp, 30)] * 2                    # 0-1    0, 10 s: two clean readings, level 30, the baseline
    where += [0] * 2
    for _ in range(32):                         # 2-33   20 .. 330 s: 32 kills of 100 on the first map
        exp += 100
        steps.append((exp, 30))
        where.append(0)
    #   the session: the kill at 20 s comes 20 s after Start, more than the 15 s without EXP that pause a session:
    #   it starts the clock again and is not counted (as picture 25 of session-1x). The 31 after it are counted.
    #   the log is told of the EXP the session counts. The kill at 30 s is the first: it starts the first stretch and
    #   is not counted in it. At 330 s the stretch is 300 s old: the kills at 40 .. 330 s are in it, 30 x 100 = 3,000
    #   EXP in 300 s. That is the first map's line. The stretch that starts then gets no EXP on this map.
    steps += [(exp, 30)] * 3                    # 34-36  340, 350, 360 s: through the portal, no EXP. The other map's
    where += [1] * 3                            #        name is in the box from 340 s. The program sees the box
    #                                                    change at 340 s, finds it again a look later and reads it:
    #                                                    it pauses, "you left the map".
    for _ in range(40):                         # 37-76  370 .. 760 s: 40 kills of 100 on the second map
        exp += 100
        steps.append((exp, 30))
        where.append(1)
    #   the session: the kill at 370 s starts fresh numbers for the new map and is not counted; the 39 after it are:
    #   3,900 EXP in 760 - 370 = 390 s.
    #   the log: at 370 s the last EXP it knew of was 40 s ago (and the map is another): the open stretch is dropped.
    #   The kill at 380 s (the first the session counts) starts a stretch and is not counted in it. At 680 s it is
    #   300 s old: the kills at 390 .. 680 s, 30 x 100 = 3,000 EXP in 300 s. The kills at 690 .. 760 s are in the
    #   next stretch, 8 x 100 = 800 EXP; the program stops at 760 s, 80 s into it, and writes it onto the same line:
    #   3,800 EXP in 380 s.
    gained, elapsed = 3900, 390.0
    entries = [
        {"date": f"{START:%Y-%m-%d}", "map": MAPS[0][1], "level": 30, "job": JOB, "party": 1, "exp": 3000, "seconds": 300.0},
        {"date": f"{START:%Y-%m-%d}", "map": MAPS[1][1], "level": 30, "job": JOB, "party": 1, "exp": 3800, "seconds": 380.0},
    ]
    expect = {"looks": len(steps), "gained": gained, "levels_gained": 0, "deaths": 0, "elapsed_seconds": elapsed,
              "exp_per_hour": round(gained / elapsed * 3600, 2), "exp": exp, "pct": f"{pct_of(exp, 30):.2f}", "level": 30,
              "map": MAPS[1][1], "job": JOB, "entries": entries}
    return steps, where, expect


def main():
    cv2.setNumThreads(1)
    steps, where, expect = maps()
    write("maps-1x", "a drawn session on two maps in an 800 x 600 game window with a title bar, for the log",
          (800, 600), 28, 1, steps, expect, MAPS_STEP, maps_dress(28, where))
    steps, expect = session()
    write("session-1x", "a drawn session in a 1024 x 768 game window with a title bar", (1024, 768), 28, 1, steps, expect)
    steps, expect = retina()
    write("window-2x", "a drawn session in a 1366 x 768 point window captured at 2x", (1366, 768), 28, 2, steps, expect)


if __name__ == "__main__":
    main()
