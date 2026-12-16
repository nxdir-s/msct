# msct

An always-on-top overlay for macOS (and, untested yet, Windows) that reads the MapleStory Classic game screen and shows
how fast you are levelling: EXP per hour, mesos per hour, time to the next level and a
per-map farming log. It looks at the game window, never at the game's memory or network,
and it makes no network calls of its own.

msct is written in Go, with a hexagonal architecture.

## Status

Every phase of [docs/plan.md](docs/plan.md) is built: msct finds the game window,
reads the EXP line (also a bar that shows only its percentage), the mesos, the map name,
your class, the party size and the items in your quick slots, keeps a farming log, and
has hotkeys, click-through, a `.app` bundle and a Windows `msct.exe` (built, not yet run on
Windows). What it counts and when is written out in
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

### Windows

msct also builds for Windows (10 or later, amd64), in pure Go with no cgo: the window list,
the overlay's window, the clipboard and Explorer through the Win32 API, the capture through
GDI's `PrintWindow`, the map name and class through Windows.Media.Ocr, and the hotkeys
through `RegisterHotKey`, where Option is called Alt. **It is still untested on Windows**: it
was built and vetted from a Mac, and nobody has run it against the game there yet. Whether
`PrintWindow` sees the game's pixels is the first thing to find out.

So on Windows, run the doctor first, with the game open, from a clone of this repository with
Go 1.27 installed:

```
go run ./tools/doctor > doctor.txt
```

It lists the windows it could take for the game, picks one, and takes two pictures of it into
`frames/` (they show names). [Dev tools](docs/guides/dev-tools.md#on-windows) says what to
look for and what to send back. Then `go run ./cmd/msct` runs msct itself. Windows asks no
permission for the capture or the hotkeys, and the data folder is `%AppData%\msct`.

`msct.exe` is built on a Mac, with `task exe`: `build/msct.exe` (git-ignored), for amd64, with
no console window, the app icon, a version (`task exe VERSION=1.2.3`) and a manifest that
makes it DPI aware on every monitor. It is not signed, so SmartScreen may warn the first time
a copy that came from the internet is started. Started from a terminal it prints there, but
the prompt comes back at once; redirect to a file for `-headless`
(`msct.exe -headless > looks.txt`). What has not been checked on Windows yet is listed in
[docs/subsystems/adapters.md](docs/subsystems/adapters.md#unverified-on-windows).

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

msct's data is in `~/Library/Application Support/msct` (`%AppData%\msct` on Windows, or in
`MSCT_DATA_DIR`), a folder made on first run for its owner alone:

- `overlay.db`: the settings and the log (SQLite).
- `backups/`: a copy of the database before the first log line of each day; the last seven.
- `msct.lock`: the single-instance lock, with the process id of the copy that holds it.

Settings > Data folder opens it. Nothing in it is ever sent anywhere.

## Options

msct takes three flags, given to the program itself
(`build/msct.app/Contents/MacOS/msct -accessory`, or `msct.exe -accessory` on Windows):

| Flag | What it does |
|---|---|
| `-headless` | No overlay: every look at the game is printed as one line on standard output |
| `-exit-after DURATION` | Stop by itself after this long, as a Go duration (`30s`); 0, the default, runs until closed |
| `-accessory` | Run as an accessory application: no Dock icon and no menu bar on macOS, no taskbar button on Windows |

Configuration comes from the environment:

| Variable | Meaning | Default |
|---|---|---|
| `MSCT_DATA_DIR` | Folder for the database, its backups and the lock | `~/Library/Application Support/msct` (`%AppData%\msct` on Windows) |
| `MSCT_TICK` | Time between two looks at the game, as a Go duration | `1500ms` |
| `MSCT_LOG_LEVEL` | `debug`, `info`, `warn` or `error` | `info` |

## Development

Building needs Go 1.27 (with the Xcode command line tools, for cgo), macOS 14 or later and
[Task](https://taskfile.dev). Every `go` command runs with `GOOS=darwin`, which `Taskfile.yml`
does for you. `task` alone lists the tasks.

```
task build   # compile everything
task test    # tests, with the race detector
task vet     # go vet
task fmt     # fails if a file is not gofmt-formatted
task arch    # the dependency rule of docs/architecture.md
task run     # start msct
task app     # build/msct.app, signed ad hoc
task icon    # packaging/icon/AppIcon.icns from its SVGs (needs rsvg-convert)
task exe     # build/msct.exe for Windows amd64, with its icon, version and manifest
task ico     # packaging/icon/msct.ico from the same SVGs (needs rsvg-convert)
task check   # the whole done check: also the Linux and Windows cross vets and the amd64 tests
```

Where to go from here:

- [docs/README.md](docs/README.md): the index of the developer documentation.
- [docs/guides/getting-started.md](docs/guides/getting-started.md): from a fresh clone to a
  first change that has passed every check.
- [docs/guides/dev-tools.md](docs/guides/dev-tools.md): `msct -headless` and the tools that
  look at the game, read a picture, replay a session and take pictures of the overlay.

## Documentation

- [docs/README.md](docs/README.md): the index of every page. Start there.
- [docs/rules.md](docs/rules.md): how msct counts, in plain words.
- [docs/architecture.md](docs/architecture.md): the short overview. The hexagon, where
  things are, the dependency rule, the threading model, and a map of the pages on each part
  of the program.
- [docs/guides/](docs/guides/): getting started, conventions, testing, the dev tools and
  debugging.
- [docs/plan.md](docs/plan.md) and [docs/history.md](docs/history.md): the build plan, phase
  by phase, and what each phase built.

## Licence and attribution

msct is licensed under the GNU Affero General Public License v3.0 ([LICENSE](LICENSE)).

It contains material under the MIT licence and the Manrope typeface (SIL Open Font License);
the notices are in [assets/NOTICE.md](assets/NOTICE.md).

msct is not made by or affiliated with Nexon.
