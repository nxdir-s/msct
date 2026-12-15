# msct

An always-on-top overlay for macOS that reads the MapleStory Classic game screen and shows
how fast you are levelling: EXP per hour, mesos per hour, time to the next level and a
per-map farming log. It looks at the game window, never at the game's memory or network,
and it makes no network calls of its own.

msct is written in Go, with a hexagonal architecture.

## Status

All nine phases of [docs/plan.md](docs/plan.md) are built: msct finds the game window,
reads the EXP line (also a bar that shows only its percentage), the mesos, the map name,
your class, the party size and the items in your quick slots, keeps a farming log, and
has hotkeys, click-through and a `.app` bundle. What it counts and when is written out in
[docs/rules.md](docs/rules.md).

## Install

msct is built from source. It needs macOS 14 or later, Go 1.27 (with the Xcode command
line tools, for cgo) and [Task](https://taskfile.dev) (`brew install go-task`).

```
task app      # builds build/msct.app, signed ad hoc
open build/msct.app
```

`task app` builds `build/msct.app` inside the repository (git-ignored), with its
`Info.plist` (bundle id `io.github.nxdir-s.msct`), the app icon and an ad-hoc signature
(`codesign -s -`). It installs nothing: copy the bundle to `/Applications` yourself if you
want it there. You can also run msct without the bundle, with `task run`. The icon is the
checked-in `packaging/icon/AppIcon.icns`; after editing its SVGs, `task icon` renders it
again (it needs `rsvg-convert`, `brew install librsvg`).

### Permissions

msct takes pictures of the game's window, so macOS asks for **Screen Recording** the first
time it looks (System Settings > Privacy & Security > Screen & System Audio Recording). Allow
msct (or, for `task run` and the tools, the terminal you started it from), then quit and open
msct again: a grant reaches only processes started after it. Nothing else is needed:
hotkeys use Carbon's `RegisterEventHotKey`, which needs no Accessibility or Input
Monitoring permission.

**After a rebuild.** macOS remembers the grant by the app's code signature. An ad-hoc
signature changes with every build, so a rebuilt `msct.app` may be asked again, or may
appear twice in the list. If that happens, remove the old entry, allow the new one, and
reopen msct. To keep one grant across rebuilds, sign with a stable identity of your own
instead of ad hoc: create a self-signed code-signing certificate once in Keychain Access
(Certificate Assistant > Create a Certificate, type Code Signing), then build with
`task app` and re-sign with `codesign --force --sign "Your Certificate Name" build/msct.app`.
msct's own build never touches your keychain.

### First run

1. Start MapleStory Classic, in a window or in full screen, and log in.
2. Open msct. The card floats above the game and says what it is doing: "Looking for the
   game" until it finds the window, then "Ready".
3. Keep the status bar (the EXP line) in view, and open the inventory once so msct sees
   your mesos. Keep the minimap and the quick slots in view for the map name and the
   items you use.
4. Press **Start** (or Shift+1 with the game in front). The card counts until you pause; it
   pauses by itself when no EXP comes in for 15 seconds, and carries on at the next gain.

## Using msct

### The card

A dark card that docks on the game's window, in the free strip right of the status bar and
the quick slots, and moves with it: the map, EXP per hour, the time to the next level, the
level bar, and a line with your level, the mesos per hour and the net mesos. The play
button starts and pauses, the round arrow resets, the sliders open Settings. While you move
or resize the game's window the card hides, and comes back once the window keeps still;
while the game is minimised it stays hidden. The card fills the strip: in a narrow strip it
keeps to the numbers (its "⋯" button opens Settings), in a wide one the drawer shows more.
When the game's window is too narrow for a strip, the card stands on top of the status bar
instead. Settings and the other panels open above the status bar, at the right.

With no game window, msct shows a small pill instead, with **Pick window** and a button to
quit. Drag the pill where you like; its place is stored.

Mesos per hour stand on the bottom line once msct has seen the mesos count: keep the
inventory open (the card says "open inventory" until then, and again once the session's
clock is running, until it has seen the count while it runs). The net mesos ("net +1.23M")
stand beside them from then on: the mesos earned between the first and the latest look at
the inventory, less what the priced items used over the same stretch cost, red when it
is a loss. With no item priced, or items not counted, the net is the mesos earned.

- **Party and quick-slot items.** Keep the quick slots in view: msct counts an item when
  its count drops while the session runs, not when you buy more. It counts every item it
  knows: potions, foods, Pet Food and Return Scrolls (a scroll on a best-effort basis, as
  it takes you to town). Throwing stars on the bar are left to the Use tab, below. Once an
  item is priced, its cost comes off the net mesos; an item with no price never does.
  Items used while the inventory is closed join it at the next look, with the mesos earned
  meanwhile. The log has a Net column. Click a log line to see how many of each item it
  used; **Copy line** carries the counts too.
- **Throwing stars.** Open the inventory on the Use tab now and then: msct reads each star
  stack's count there, and a line of the log says how many stars it used.
- **The map and the log.** The card shows the map on its top line. Leave the map and the
  session waits; your first EXP on another map starts fresh numbers for it. **No Reset**
  (in Settings) keeps one set of numbers across maps instead (the log line then names them
  all, "A/B"). **Log this run** (in Settings) switched off counts as before and writes
  nothing. Keep the minimap's name box in view: after 45 seconds without it the session
  pauses, because msct cannot tell whether you are still on the map.
- **Map log.** The tab over the card ("Log · 3 maps") opens a drawer of today's maps, the
  newest first and the one you are on lit, with the time and EXP per hour of each.
  **Open full log** opens the EXP log.
- **EXP log** (from the drawer, and in Settings) lists the lines,
  the newest first: one per day, map, level, class and party size, each grown five minutes
  of steady farming at a time. Lines that differ only in party size fold into one row.
  Click a line to write a note about it, copy it as text, rename its map (every line of
  that map is renamed, and the name is remembered when it is read again) or delete it.
- **When a line is written.** The log times a stretch from your first EXP gain and adds
  it to the day's line after five minutes of steady farming, then starts the next five.
  What is still open when you quit is written if it is at least a minute long. **Save to
  log** (the button in the drawer and in the EXP log, or Shift+2) writes what is open now,
  however short once the run has a minute of EXP gain in it, then stops the session as
  Reset does; the card says what happened. **Reset** does not save. **Pause** keeps the
  open stretch: Save to log still writes it, and Start writes it (if it is a minute long)
  before it starts again, so paused time is never counted. Nothing is logged in a town,
  while "Log this run" is off, or while the minimap's name is out of sight.
- **View capture** shows the last picture msct read, with a box around each digit it found,
  and under it the mesos box as it was read. If it cannot find the EXP numbers, the picture
  is the whole game window and **Select area** lets you drag a box around them; **Follow
  game** goes back to finding them.
- **Pick window** lists the open windows, to choose the game's from when it is not found by
  its name. msct remembers the application; **Find automatically** goes back.

### Settings

The sliders icon opens Settings. Every setting is stored at once and is back at the next
launch.

| Setting | What it does |
|---|---|
| Transparency | 0 to 40% |
| Size | 60 to 200% |
| Pause after no EXP for | Seconds without EXP after which the session pauses by itself (default 15) |
| No Reset | Keep one set of numbers across maps |
| Log this run | Write this session's lines to the log |
| Clicks pass through | Click-through, below; only with its hotkey on |
| Quick slot items | Count the items used from the quick slots and what they cost; **Prices** sets what each item costs you |
| Throwing stars | Count the throwing stars used, from the inventory's Use tab (on by default) |
| Hotkeys | Switch them off or on; **Keys** chooses the key of each |
| EXP log, View capture, Pick window | The panels above |
| Data folder | Opens msct's data folder in the Finder |
| Quit msct | Stores what is left and closes |

The last line of Settings says how the game's window is found: by its name, or as the
application you picked.

What is not in Settings: the time between two looks at the game (1.5 s) is set with
`MSCT_TICK` (below). The level field for a bar that shows only its percentage is on the
card, where it appears when it is needed. There is no update check, sharing or bug report:
msct makes no network calls.

### Hotkeys

| Default | Does |
|---|---|
| Shift+1 | Start / Pause |
| Shift+2 | Save to log (writes what is not in the log yet, then stops the session) |
| Shift+3 | Reset |
| Shift+4 | Don't log this run (switches "Log this run") |
| Shift+5 | The map log's drawer open or shut (on a narrow card, the EXP log) |
| (off) | No Reset on or off |
| Shift+6 | Click-through on or off |

Keys stored by an earlier msct that are still the old defaults (Shift+1 to 5 for Start,
Reset, Don't log, Map log and Click-through) move to these. If you changed any key, every
key you had is kept, and Save to log gets Shift+2 only when no other action has it.
Hotkeys work **only while MapleStory or msct is the app in front**: macOS hotkeys are
system-wide, so msct registers them when the game or msct comes to the front and lets them
go as soon as another app does (it looks four times a second). `!@#$%` then type normally
everywhere else. While you type into one of msct's fields the hotkeys are held off too.

**Settings > Hotkeys > Keys** changes them: click an action, then press the keys you want
(Ctrl, Option or Shift with a number or a letter, or an F key alone). Esc keeps the old key,
Backspace turns the action's key off, and a key belongs to one action only: giving it to
another takes it from the first. A key that another app already uses is marked "taken";
choose another. The switch at the top turns all of them off.

### Click-through

With click-through on, clicks pass through the card to the game, so you can leave the card
over the playing field. The card shows a mark at its bottom with the key that switches it off
("Clicks pass through · Shift+6 stops it"), and that hotkey is the only way back. So
click-through can be switched on only while hotkeys are on and the click-through key is set
and free; switching hotkeys off, or taking the key away, switches click-through off too, and
at the next launch it stays off unless its hotkey is there. The Dock icon's Quit also always
works (unless msct was started with `-accessory`, which has no Dock icon).

## Troubleshooting

- **"Looking for the game".** msct takes a window for the game only when its application is
  named like it ("MapleStory Classic World" for Nexon's client). A window that only has
  "MapleStory" in its title, such as a note, a browser tab or an editor, is never taken by
  itself, so msct does not picture it. If your game runs under an application with another
  name (a Windows layer such as CrossOver or wine), use Settings > Pick window and choose it;
  msct remembers the application. "Game minimized" means what it says.
- **"No permission".** Allow msct under Screen Recording (above) and reopen it. For
  `task run`, allow the terminal.
- **Windowed or full screen.** Both work. In full screen on a display with a different shape
  than the game, the black bands above and below are cut off. The card stays above the game,
  full screen too; it joins every Space.
- **"Can't find the EXP bar".** Something covers the status bar, or the game's interface is
  scaled in a way msct does not find. Open View capture to see what msct sees, and use Select
  area to drag a box around the EXP numbers.
- **Numbers marked ≈.** The bar shows only a percentage, so the EXP is worked out from your
  level. If the level badge cannot be read, the card asks for your level. A level the EXP
  table does not have cannot be estimated.
- **The EXP stops moving for a moment.** msct ignores a reading whose EXP and percentage do not
  agree with the level (a misread digit) instead of counting it. It recovers by itself.
- **No mesos.** Open the inventory once; the mesos box must be in view and not covered.
  What changes at a shop, storage or a trade is left out on purpose.
- **A wrong map name.** msct has no list of the game's maps to correct a misread name
  (below). Rename the line in the log; the name is remembered.
- **"msct is already running".** One copy of msct runs per data folder. Quit the other one
  (or, if it crashed, just start msct again: a lock left by a copy that is gone is taken
  over by itself).
- **A hotkey does nothing.** Check that the game or msct is in front, that hotkeys are on,
  and that the key is not marked "taken" under Settings > Hotkeys > Keys.

What msct declines to read, and why, is listed in [docs/rules.md](docs/rules.md#when-msct-declines-to-read):
it would rather show nothing than a wrong number.

## Accuracy

The readers are checked against drawn and real pictures, counted as read right, declined
(nothing read, on purpose) and wrong:

| Reader | Pictures | Read right | Declined | Wrong |
|---|---|---|---|---|
| EXP line, drawn variants | 192 | 118 | 74 | 0 |
| EXP line, hostile pictures (cut, covered, noisy) | 76 | 26 | 50 | 0 |
| Level badge | 153 | 147 | 6 | 0 |
| Mesos box | 87 | 67 | 20 | 0 |
| Digit runs (mesos and potion counts) | 68 | 57 | 11 | 0 |
| Party list | 234 | — | — | 0 |

These are the counts of the tests in `internal/core/domain` (`task test`), and every change to
a reader is held to them. `TestOnTheOwnersGame` also holds the readers against captures of a
real game on a 2x Retina display, and the drawn sessions under `testdata/replay/` must come out
the same in every build. A declined picture is simply a look that read nothing: the trackers
carry on from the readings they trusted. Rates are as good as the readings they come from;
an hour of steady farming gives a steady number, the first minutes do not.

## What is not shipped

- **The game's map list** (`maps.txt`). With it, a misread map name could be corrected and
  the towns would be known. Without it, msct takes a map name only when every reading of it
  agrees, cannot set a misread name right (you rename the line), and logs farming in towns
  like anywhere else.
- **Item prices.** Every item costs 0 until you type its price under Settings > Prices;
  without a price an item has no cost, and with none priced the net mesos are the mesos
  earned.

`assets/NOTICE.md` says why both are left out.

## Data

msct's data is in `~/Library/Application Support/msct` (or in `MSCT_DATA_DIR`), a folder made
on first run for its owner alone:

- `overlay.db`: the settings and the log (SQLite).
- `backups/`: a copy of the database before the first log line of each day; the last seven.
- `msct.lock`: the single-instance lock, with the process id of the copy that holds it.

Settings > Data folder opens it. Nothing in it is ever sent anywhere.

## Development

### What Phase 1 measured

Measured with `tools/doctor` on macOS 26.7, a 2x Retina display, Nexon's own client in a
1366x768 window:

| | |
|---|---|
| Game window | owner `MapleStory Classic World`, title `MapleStory`, **layer 26** (above the menu bar's 24), 1366x796 points |
| Title bar | 28 points; the client area is the rest, 1366x768 points |
| What the game draws at | **backing pixels**: the client area is 2732x1536 game pixels, with one-pixel glyph strokes. A capture at one pixel per point is a blurred half-size copy |
| Capture | ScreenCaptureKit at `SCCaptureResolutionBest`, 2732x1592 pixels for 1366x796 points (exactly 2.0 x 2.0, nothing resampled), sRGB, BGRA, the system's own bytes; no cursor, no shadow margin, nothing that sits above the game |
| Capture time | median 17 ms, worst 21 ms of 20 (first one about 65 ms, which includes finding the window) |
| Plain CLI | `doctor` and `capture` need no `NSApplication` and no run loop |
| Idle overlay | about 3.6% of one core (0.54 s of CPU in 15 s); Ebitengine runs its loop at 60 Hz even when nothing is drawn. Since Phase 9 an idle overlay runs only when woken, a few times a second: 0.5 to 1.2% |
| Overlay window | layer 27 when the game is on 26, on every Space, regular or accessory |
| Vision | the class name of every `status_gh*` fixture at 36, 48 and 60 px; a live map name from a 15 px line at all three sizes |
| While another app is in front | the client's window is listed as not on screen, and is still captured, animating |

The window's corners are rounded: a few pixels at each corner of a capture are transparent
(black in a PNG), and the leftmost pixel column is the window's border.

### Building

Needs Go 1.27, macOS and [Task](https://taskfile.dev). Every `go` command runs with
`GOOS=darwin` (`Taskfile.yml` does it). `task` alone lists the tasks.

```
task build   # compile everything
task test    # tests, with the race detector
task vet     # go vet
task fmt     # fails if a file is not gofmt-formatted
task arch    # the dependency rule of docs/architecture.md
task run     # start msct
task app     # build/msct.app, signed ad hoc
task icon    # packaging/icon/AppIcon.icns from its SVGs (needs rsvg-convert)
```

`msct` takes `-headless` (no overlay, see below), `-exit-after DURATION` (stop by itself)
and `-accessory` (no Dock icon). The overlay asks for the game window's layer itself and
sits above it.

#### Headless

```
GOOS=darwin go run ./cmd/msct -headless                  # until Ctrl-C
GOOS=darwin go run ./cmd/msct -headless -exit-after 30s
```

It needs the Screen Recording permission, like the tools below. The session is started at
once. Every look (1.5 s apart) is one line on standard output, and the log goes to standard
error:

```
time=12:00:55.500 status="Tracking · Lv 31" exp=620 pct=0.57 level=31 gained=3170 exp_hr=330783 exp_hr_5m=348571 to_level=18m34s elapsed=34.5s detail="Tracking your EXP." mesos=50400 mesos_gained=400 mesos_hr=41739 mesos_hr_5m=- mesos_left_out=+0/-0 window=- map="Mushroom Meadow II" job="Bandit" party=1 potion_cost=14 potions="Red Potion x2" net=386
```

`exp_hr` is the rate over the time counted, `exp_hr_5m` the rate over the last five minutes,
and a number that is not known yet is `-`. The mesos fields come last: the count, what was
gained, the two rates, what was left out (received and spent) and the money window that is
open (`shop`, `storage`, `trade` or `-`); after them the map and the class, in quotes, or
`-` while they are not read; then the party size (`~3` while a size is kept with the list out
of sight), the cost of the quick-slot items (`potion_cost=`), the items used (`potions=`),
in quotes, and the net mesos (`-` until the mesos count has started; the mesos earned while
no priced item was used). After 15 seconds without EXP the session pauses and takes that
time back; the next gain starts it again. The last line is a summary.

`tools/replay` does the same over a folder of whole-window captures (the ones
`tools/capture` writes), as fast as the machine goes, stamping each look with the time in
its picture's name, so a session comes out the same every time. It needs no game and no
permission.

```
GOOS=darwin go run ./tools/replay testdata/replay/session-1x   # a drawn session: 3,470 EXP in 39 s, one level-up
GOOS=darwin go run ./tools/replay testdata/replay/mesos-1x     # a drawn session with the inventory open: 900 mesos, a shop visit left out
GOOS=darwin go run ./tools/replay testdata/replay/maps-1x      # a drawn session on two maps: two lines in the log
GOOS=darwin go run ./tools/replay testdata/replay/party-potions-1x -potion-table testdata/synth/potions/table.json \
    -price 'Red Potion=7' -price 'Blue Potion=20'               # a party forms and leaves, potions drunk: 177 mesos of them
GOOS=darwin go run ./tools/replay frames                       # your own captures
GOOS=darwin go run ./tools/replay frames -scale 2              # say the pixels per point instead of having it found
GOOS=darwin go run ./tools/replay frames -inset-top 56         # cut exactly 56 rows of title bar off
```

A replay keeps its log in a temporary database and prints the lines it ends with after the
summary. It does not ask Vision: the map name and the class come from `text.json` beside the
frames, which holds what Vision answered on each picture when the answers were recorded
(`-record-text`, on a Mac, writes that file for a new folder). A folder without the file
replays without map and class. `-price ITEM=MESOS` gives an item a price for the replay
(the shipped table has none), and `-potion-table FILE` reads the items from another table
than the shipped one (the drawn sessions use made-up icons).

Two more tools look at the game without starting the overlay. Both need the Screen Recording
permission for the terminal they run in (System Settings > Privacy & Security > Screen &
System Audio Recording); a grant reaches only processes started after it.

```
GOOS=darwin go run ./tools/doctor              # permission, windows, the pick, one capture with checks and timing
GOOS=darwin go run ./tools/doctor -no-capture  # the window list alone; works without the permission
GOOS=darwin go run ./tools/capture -o frames -every 1.5s -n 20   # harvest frames
```

Captures show character and player names. They are written under `./frames/`, which is
git-ignored; black out the name strips before one becomes a fixture under `testdata/`.

`tools/shot` takes a picture of every view of the overlay, without the game: it runs the
real overlay over a scripted stand-in for the engine and a made-up game to dock on, clicks
through the card's widths and the panels from the inside, and writes one PNG per view under
`./frames/shots/`. The window is open for about half a minute and closes by itself.

```
GOOS=darwin go run ./tools/shot
GOOS=darwin go run ./tools/shot -offscreen    # the overlay paints the pictures itself
```

A picture is a capture of msct's own window. While the display shows no windows (a game in
full screen) such a capture shows nothing new, and `-offscreen` has the overlay paint each
view to an image instead.

`tools/readframe` reads the EXP line of pictures. It needs no game and no permission, and
prints one JSON object per file: whether the line was found and where, the EXP and the
percentage, the levels that fit them, the match scores, the smoothing used, the fitted UI
scale and the time taken. Its `mesos` object says what the mesos reader made of the same
picture: the count, or why there is none, the boxes found, the scores and the time. Its
`map` and `job` objects say where the minimap's name box and the class word were found;
with `-vision` they are read with Apple Vision, and `-text-debug DIR` writes the two parts
that are shown to it, and nothing else of the picture, into `DIR`. Its `party` object says
how many members the party list shows (and `colour_count`, the count by colour the program
falls back on at a weak UI scale), and `potions` what is in each quick slot and the count
read there; with `-debug` the quick slots alone go beside the debug picture. A picture whose pixels
are repeated (a capture from a Retina display) is thinned first, as the program does;
`repeat` says by how much.

```
GOOS=darwin go run ./tools/readframe testdata/frames/exp_win-1920x1080.png
GOOS=darwin go run ./tools/readframe frames/*.png -inset-top 56          # whole-window captures: cut the title bar off
GOOS=darwin go run ./tools/readframe frames/one.png -inset-top 56 -debug frames/debug/one.png -runs 5
GOOS=darwin go run ./tools/readframe frames/fullscreen.png -bands        # a game in full screen: cut the black bands off
GOOS=darwin go run ./tools/readframe frames/one.png -inset-top 56 -vision -text-debug frames/debug   # the map name and the class too
```

`-debug` writes the line, enlarged, with the boxes the reader worked from (keep it under
`./frames/` for a capture of the game). `-runs` repeats the look and reports the median time.

Configuration comes from the environment:

| Variable | Meaning | Default |
|---|---|---|
| `MSCT_DATA_DIR` | Folder for the database, its backups and the lock | `~/Library/Application Support/msct` |
| `MSCT_TICK` | Time between two looks at the game, as a Go duration | `1500ms` |
| `MSCT_LOG_LEVEL` | `debug`, `info`, `warn` or `error` | `info` |

## Documentation

- [docs/rules.md](docs/rules.md): how msct counts, in plain words.
- [docs/architecture.md](docs/architecture.md): the hexagon, the dependency rule, the
  threading model, and the ports a Windows backend would implement.
- [docs/plan.md](docs/plan.md): the build plan, phase by phase.

## Licence and attribution

msct is licensed under the GNU Affero General Public License v3.0 ([LICENSE](LICENSE)).

It contains material under the MIT licence and the Manrope typeface (SIL Open Font License);
the notices are in [assets/NOTICE.md](assets/NOTICE.md).

msct is not made by or affiliated with Nexon.
