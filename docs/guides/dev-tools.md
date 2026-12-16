# Dev tools

How to use each development tool, with one real example each: `msct -headless`, the seven Go
tools under `tools/`, `tools/parity` and `tools/arch.sh`. It is for anyone who wants to see
what msct sees without the overlay, to reproduce a session, or to check a change to a reader
or a layout.

Source: `cmd/msct/main.go`, `internal/headless/printer.go`, `tools/doctor`, `tools/capture`,
`tools/readframe`, `tools/replay`, `tools/shot`, `tools/npz2png`, `tools/winres`,
`tools/internal/frames`, `tools/arch.sh`, `Taskfile.yml` and `testdata/replay/`.

The full flag tables, the environment variables and the meaning of every field of the
headless line are in [configuration](../reference/configuration.md). This page shows usage.

## Which tool for what

| Tool | Use it to | Needs the game | Needs Screen Recording | Writes |
|---|---|---|---|---|
| `msct -headless` | Follow a live session in a terminal | yes | yes | The log in the data folder |
| `tools/doctor` | See which window msct picks and what a capture of it is like | yes | for the capture | One PNG under `frames/` (two on Windows) |
| `tools/capture` | Harvest frames of the game | yes | yes | PNGs under `frames/` |
| `tools/readframe` | Run every reader on one picture | no | no | Nothing, or debug pictures where you say |
| `tools/replay` | Run a folder of captures through the whole program | no | no | Nothing (`text.json` with `-record-text`) |
| `tools/shot` | Take a picture of every view of the overlay | no | yes, unless `-offscreen` | PNGs under `frames/shots/` |
| `tools/npz2png` | Turn a NumPy array file into PNGs | no | no | PNGs beside the `.npz` |
| `tools/winres` | Write `msct.exe`'s icon, version and manifest, and check them in the exe | no | no | A `.ico` or a `.syso` where you say |
| `tools/arch.sh` | Check the dependency rule | no | no | Nothing |

The permission belongs to the terminal the tool runs in (System Settings > Privacy &
Security > Screen & System Audio Recording), and a grant reaches only processes started
after it.

Captures of the game show character and player names. Everything that writes one writes
under `./frames/` by default, which is git-ignored. Keep it there, and black out the name
strips before a picture becomes a fixture under `testdata/`.

## Building

Building needs Go 1.27, macOS and [Task](https://taskfile.dev). Every `go` command runs with
`GOOS=darwin`, which `Taskfile.yml` does for you; [getting started](getting-started.md) says
why. `task` alone lists the tasks.

```
task build   # compile everything
task test    # tests, with the race detector
task vet     # go vet
task fmt     # fails if a file is not gofmt-formatted
task arch    # the dependency rule of docs/architecture.md
task run     # start msct
task app     # build/msct.app, signed ad hoc
task icon    # packaging/icon/AppIcon.icns from its SVGs (needs rsvg-convert)
task exe     # build/msct.exe for Windows amd64, with its resources (tools/winres)
task ico     # packaging/icon/msct.ico from the same SVGs (needs rsvg-convert)
```

`msct` itself takes three flags: `-headless` (no overlay, below), `-exit-after DURATION`
(stop by itself) and `-accessory` (no Dock icon and no menu bar; on Windows, no taskbar button). The overlay needs no flag
for the game's window: it asks for that window's layer itself and sits above it.

## msct -headless

```
GOOS=darwin go run ./cmd/msct -headless                  # until Ctrl-C
GOOS=darwin go run ./cmd/msct -headless -exit-after 30s
```

msct without its overlay, over the live game. The session is started at once, as nobody is
there to press Start. Every look (1.5 seconds apart, or `MSCT_TICK`) is one line on standard
output, the program's log goes to standard error, and the last line is a summary. After 15
seconds without EXP the session pauses and takes that time back; the next gain starts it
again.

It is the whole program less the overlay and the hotkeys, so it is a real session: it takes
the single-instance lock, applies the stored settings and writes the farming log in the data
folder. Give it a data folder of its own to keep it out of your log
(`MSCT_DATA_DIR=/some/folder`).

The line has the same shape as the one `tools/replay` prints. This one is from the drawn
session `testdata/replay/session-1x`:

```
time=12:00:57.000 status="Tracking · Lv 31" exp=720 pct=0.66 level=31 gained=3270 exp_hr=327000 exp_hr_5m=343636 to_level=18m49s elapsed=36s detail="Tracking your EXP." mesos=- mesos_gained=0 mesos_hr=- mesos_hr_5m=- mesos_left_out=+0/-0 window=- map=- job=- party=1 potion_cost=0 potions=- net=-
```

A number that is not known yet is `-`, and one worked out from a percentage alone has `~`
in front. `exp_hr` and `mesos_hr` are the rates over the time counted, `exp_hr_5m` and
`mesos_hr_5m` the rates over the last five minutes, and `net` is the mesos earned less what
the priced items used cost. The format of each field and the `Snapshot` field behind it are
in [configuration](../reference/configuration.md).

## tools/doctor

```
GOOS=darwin go run ./tools/doctor              # permission, windows, the pick, one capture with checks and timing
GOOS=darwin go run ./tools/doctor -no-capture  # stop after the window list; works without the permission
GOOS=darwin go run ./tools/doctor -all         # list every window, not only those named like the game
```

A plain command line process (no window, no run loop) that says what msct can see of the
game on this machine, in four parts:

- **Permission**: whether Screen Recording is granted. Without it window titles are blank
  and nothing can be captured. `-request` asks macOS for it.
- **Windows**: every window that could be the game, with its id, owner, title, layer,
  bounds and display scale, and what the matching rule made of it. `->` marks the one
  picked, `+` one that was accepted.
- **Pick**: the picked window, why it won, its client area and title bar as the domain
  measures them, and the layer the overlay must be raised above. A window named like the
  game only in its title is listed as "seen, not taken"; `-window ID` takes it, as Pick
  window does in msct.
- **Capture**: the picture's size against the window's (a whole number of pixels per point
  means nothing was resampled), the colour space, whether the game draws at points or at
  backing pixels, the transparent corners, the rows the look loop would crop, and the
  median, worst and best time of `-n` more captures (20 by default).

The capture is saved as `frames/doctor-<time>.png`, or where `-o` says. `-resolution
nominal` captures at one pixel per point, `-legacy` uses `CGWindowListCreateImage` instead
of ScreenCaptureKit, and `-ocr X,Y,W,H` reads that line of the capture with Vision at 36, 48
and 60 pixels tall.

### On Windows

msct is not yet tested on Windows; the doctor is how a first run there is checked. With the
game open, in a terminal (PowerShell or Command Prompt) at the repository's root:

```
go run ./tools/doctor > doctor.txt                     # everything below, into one file
go run ./tools/doctor -ocr X,Y,W,H > doctor.txt        # and read a line of the client area's picture
go run ./tools/doctor -no-capture                      # stop after the window list
```

It prints, in order:

- **Process**: the doctor's DPI awareness (it makes itself per-monitor aware, as msct does)
  and a reminder that Windows asks no capture permission.
- **Windows**: every window that could be the game (`-all`: every window), with what the
  rule made of it and what the system says: the program's description and exe, the window
  class and title, topmost, cloaked, visible and minimised, the whole window and the client
  area in screen pixels, the display with its scale and DPI, and the DPI awareness of the
  window and of the doctor.
- **Pick**: the picked window, why it won, its client area in points and pixels, where a
  minimised one comes back, and the game resolution the domain measures. On Windows the frame
  is the client area, so there is no title bar to measure (`MaxTitleBar` is 0, from
  `internal/platformrules`).
- **Capture**, twice: the client area (`PrintWindow` with `PW_CLIENTONLY`, what msct reads),
  then the whole window, frame included, to compare. Each prints the picture's size, the
  client area in pixels, the window in points, the pixels per point with the window's and the
  display's DPI, the share of pure-black pixels (a warning above 90%: `PrintWindow` did not get
  the game's pixels), the first capture's time and the median, worst and best of `-n` more.
  The client area is saved as `frames/doctor-<time>.png` and the whole window beside it as
  `frames/doctor-<time>-window.png`.
- **Text**, with `-ocr X,Y,W,H`: that area of the client area's picture read with
  Windows.Media.Ocr at 36, 48 and 60 pixels tall, as on macOS. Without an OCR language
  installed (en-US first, then the profile's languages) it fails with `*winocr.ErrNoLanguage`.

`-resolution`, `-legacy` and `-request` are macOS only; given on Windows, they are ignored and
the doctor says so first.

**What to send back:** `doctor.txt`, and the two PNGs with the character and player names
blacked out (or say what they show: the game, a black picture, an old picture). Whether the
client-area picture is the game and not black decides whether msct needs another capture on
Windows (Phase 25 of `docs/plan.md`).

## tools/capture

```
GOOS=darwin go run ./tools/capture -o frames -every 1.5s -n 20   # harvest frames
GOOS=darwin go run ./tools/capture -o frames/shop-visit -n 0     # until Ctrl-C
```

One PNG of the whole window, title bar included, every interval, named by local time
(`frame-20060102-150405.000.png`). The values above are the defaults: `./frames`, 1.5
seconds, 20 frames. It prints each file's path, size and capture time. A folder it wrote is
what `tools/replay` replays.

The game is found by its application's name (`valobj.DefaultWindowMatch`). For a game that
msct finds only through Pick window, give `-window ID` with the id `tools/doctor` lists.
`-resolution nominal` captures at one pixel per point.

On Windows (`go run ./tools/capture -o frames -n 20`) each PNG is the game's client area,
taken through GDI as msct takes it, with no title bar to cut off: `tools/readframe` reads them
as they are (its default), and `tools/replay` needs `-inset-top 0` for them. `-resolution` is macOS only;
given on Windows, it is ignored and the tool says so. Send a few of these back after the
doctor's run when the doctor's picture was the game.

A subfolder per session keeps sessions apart, and keeps your captures out of a test that
replays whatever lies directly in `frames/` ([testing](testing.md)).

## tools/readframe

```
GOOS=darwin go run ./tools/readframe testdata/frames/exp_win-1920x1080.png
GOOS=darwin go run ./tools/readframe frames/*.png -inset-top 56          # whole-window captures: cut the title bar off
GOOS=darwin go run ./tools/readframe frames/one.png -inset-top 56 -debug frames/debug/one.png -runs 5
GOOS=darwin go run ./tools/readframe frames/fullscreen.png -bands        # a game in full screen: cut the black bands off
GOOS=darwin go run ./tools/readframe frames/one.png -inset-top 56 -vision -text-debug frames/debug   # the map name and the class too
```

Runs the readers on pictures and prints one JSON object per file. It wires only the domain,
so it needs no game and no permission. The first command prints one line, wrapped and cut
short here:

```
{"file":"testdata/frames/exp_win-1920x1080.png","width":212,"height":44,"inset_top":0,
 "ui_scale_from_height":1,"found":true,"search":"whole","finder":"colour",
 "layout":{"box":{"x":66,"y":11,"w":113,"h":22},"glyph_height":11,"center_y":22.5,"exp_cells":5,"pct_cells":5,"percent_only":false},
 "read":true,"exp":68601,"pct":"71.68","percent_only":false,"levels":[30],"fits_table":true,
 "digits":"686017168","scores":{"line":0.969,"digit":0.956,"lead":0.067,"label":0.988},
 "blur":0,"fitted_scale":1.41077664423275, ...}
```

What the objects say:

- The top level is the EXP line: whether it was found (`found`), where (`layout`, and
  `search`: `strip` or `whole` for the colour finder, `shape spot`, `shape strip` or
  `shape whole` for the shape finder) and by which finder (`finder`), the EXP and the
  percentage, the levels that fit them, the match scores, the smoothing used (`blur`) and
  the fitted UI scale. `ui_scale_from_height` is the scale UI Size "Default" gives a picture
  this tall.
- `filter` is what the filter probe makes of the status bar, and `level` what the level
  badge reads or why it reads nothing, and whether the name row shows anything (never
  what).
- `mesos` is what the mesos reader made of the same picture: the count, or why there is none
  (`not found`, `unclear`), the boxes found, the scores, the money window that is open, and
  the time.
- `map` and `job` say where the minimap's name box and the class word were found. They are
  read only with `-vision`, which asks Apple Vision; `-text-debug DIR` writes the two parts
  that are shown to it, and nothing else of the picture, into `DIR` (`NAME.map.png`,
  `NAME.job.png`).
- `party` is how many members the party list shows, with `colour_count`, the count by
  colour the program falls back on at a weak scale. `potions` is what is in each quick slot
  and the count read there.
- `stars` is the throwing stars of the inventory's Use tab, read beside the inventory's own
  mesos box: `null` when there was no such box or a money window is open.
- `ms` is the time each part took, in milliseconds.

The flags:

- `-inset-top N` cuts `N` rows of title bar off a capture of the whole window. Without it
  the picture is taken for the client area as it is. The owner's game in a window has 56.
- `-bands` cuts the black bands off a capture of a game in full screen, as the program does;
  `bands` then says how many rows went, top and bottom. A full-screen capture needs it for
  the mesos box, and so the stars, to be found.
- A picture whose pixels are repeated (a capture from a Retina display) is thinned first,
  as the program does: `repeat` says how many times and from which pixel, and `width` and
  `height` are then the thinned picture's. `-no-thin` reads it as it is.
- `-debug OUT.png` writes the part round the line, enlarged, with what the reader worked
  from: the layout's box in yellow, the cells of the number in cyan and of the percentage
  in magenta, and a white tick where the fit put the first cell. The quick slots alone go
  beside it as `NAME.potions.png`. With several files the name of each is added to `OUT`.
  Keep it under `./frames/` for a capture of the game.
- `-runs N` repeats the colour look and reports the median time; the first look also draws
  the digits it compares with.
- `-filtered` takes the game's filter for on whatever the probe says, for a picture that is
  only a part of the window.

## tools/replay

```
GOOS=darwin go run ./tools/replay testdata/replay/session-1x   # a drawn session: 3,470 EXP in 39 s, one level-up
GOOS=darwin go run ./tools/replay frames                       # your own captures
GOOS=darwin go run ./tools/replay frames -scale 2              # say the pixels per point instead of having it found
GOOS=darwin go run ./tools/replay frames -inset-top 56         # cut exactly 56 rows of title bar off
```

Does what `msct -headless` does, over a folder of whole-window captures (the ones
`tools/capture` writes), as fast as the machine goes. It wires what `cmd/msct -headless`
wires with `adapters/replay` in the place of the window list, the capture and the clock:
each look is stamped with the time in its picture's name, so a session comes out the same
every time. It needs no game and no permission. The session is started before the first
picture.

After the lines of the looks it prints a summary, then the lines the log ended with, the
oldest first, then how the recorded text answers were used. The end of
`testdata/replay/maps-1x`:

```
summary: frames=77 scale=1 inset_top=28 looks=77 read=77 failed=0 gained=3900 levels=0 deaths=0 elapsed=6m30s exp_hr=36000 exp=67200 pct=70.21 level=30 status="Tracking · Lv 30" mesos=- mesos_gained=0 mesos_hr=- mesos_left_out=+0/-0 map="Old Stone Bridge" job="Bandit"
entry: date=2026-01-01 map="Quiet Glade" level=30 job="Bandit" party=1 exp=3000 seconds=300.0 mesos=0
entry: date=2026-01-01 map="Old Stone Bridge" level=30 job="Bandit" party=1 exp=3800 seconds=380.0 mesos=0
text: asked=90 missed=0 added=0
```

The summary's `scale` and `inset_top` say how the pictures were cropped: check them first
when a replay of your own captures reads nothing.

What a replay does differently from the program:

- **The log** is kept in a database in a temporary folder, which is deleted when the replay
  ends. Your own log is never touched.
- **Text.** A replay does not ask Vision. The map name and the class come from `text.json`
  beside the frames (or `-text FILE`), which holds what Vision answered on each picture when
  the answers were recorded. A folder without the file replays without map and class.
  `-record-text` asks Vision about every picture the file does not know yet and writes the
  file; it needs macOS, and is how the file of a new folder is made.
- **The crop.** A PNG does not say how many pixels a point of its window was, which the
  title bar is measured from. `-scale` says it (2 for a Retina display). Left out, 1, 2 and
  3 are tried and the first at which the picture is a game resolution under a title bar is
  taken. `-inset-top N` skips the measuring and cuts exactly `N` rows (0: the pictures are
  the client area already).
- **Settings.** A replay has no stored settings: quick-slot items and throwing stars are
  counted, with no prices. `-price ITEM=MESOS` gives an item a price for the replay, once
  per item (the shipped table has none). `-potion-table FILE` reads the items from another
  table than the shipped one; the drawn sessions use made-up icons.
- **Its own log** (the program's messages) is at `warn` on standard error, whatever
  `MSCT_LOG_LEVEL` says.

The other flags:

- `-limit N` replays only the first `N` pictures.
- `-save-at SECONDS` presses Save to log at the first look that many seconds into the
  frames, and Start right after it when the save stopped the session. A `save:` line says
  what came of it. On `maps-1x`, `-save-at 200` prints
  `save: at=200.0s note="Saved to the log. Press Start to track again."` and the first
  entry becomes `exp=1600 seconds=160.0`.

Flags may stand before or after the folder.

### The drawn sessions

Six folders under `testdata/replay/`, each with an `expected.json` of what every picture
shows and what the session must add up to. The pictures are drawn, not captured, and any
name in them is made up; `maps-1x` alone pastes one committed fixture
(`testdata/frames/status_gh7.png`) into its status bar, for the class. The tests of
`tools/replay` hold each replay to its `expected.json`.

| Session | What it is | What the replay ends with |
|---|---|---|
| `session-1x` | 41 pictures, 1.5 s apart, of a 1024 x 768 game under a 28 row title bar: gains, an idle stretch long enough to pause, gains again, a look with the bar covered, a level-up | `gained=3470 levels=1 elapsed=39s` |
| `window-2x` | 8 pictures of the owner's window size: 1366 x 768 points at two pixels per point (2732 x 1592 pixels), the interface block for block at 2x | `scale=2 inset_top=56 gained=445` |
| `percent-1x` | 18 pictures of a percent-only bar through a level-up, with a drawn status bar and level badge | `gained=~1933 levels=1`, 17 of 18 looks read |
| `mesos-1x` | 32 pictures with the inventory open: drops picked up, one misread, a shop visit | `mesos_gained=900 mesos_left_out=+0/-3000` |
| `maps-1x` | 77 pictures, 10 s apart, of an 800 x 600 game on one map and then another, with a `text.json` | Two lines in the log, shown above |
| `party-potions-1x` | 60 pictures, 10 s apart: a party of three forms and leaves, potions are drunk and bought | `potion_cost=177`; a line with `party=3` and one with `party=1` |

`party-potions-1x` is drawn with made-up icons and prices, so it is run with both flags:

```
GOOS=darwin go run ./tools/replay testdata/replay/party-potions-1x -potion-table testdata/synth/potions/table.json \
    -price 'Red Potion=7' -price 'Blue Potion=20'
```

Three of the folders have a README of their own with the reasoning behind the numbers:
[percent-1x](../../testdata/replay/percent-1x/README.md),
[mesos-1x](../../testdata/replay/mesos-1x/README.md) and
[party-potions-1x](../../testdata/replay/party-potions-1x/README.md).

## tools/shot

```
GOOS=darwin go run ./tools/shot
GOOS=darwin go run ./tools/shot -offscreen    # the overlay paints the pictures itself
```

Takes a picture of every view of the overlay, without the game. It runs the real overlay
over a scripted stand-in for the engine (a fake `ports.API`) and a made-up game to dock on,
clicks through the card's widths and the panels from the inside (no input is sent to the
system), and writes one PNG per view, 60 of them, under `./frames/shots/` (`-out` says
where). The window closes by itself when the script ends (about half a minute, by the earlier
notes; not timed again for this page). Run it after a change to a layout
or to how something is drawn, and look at the pictures.

A picture is a capture of msct's own window, so the tool needs a login session with a
display and the Screen Recording permission. The window server stops showing a window nobody
can see: with the display asleep, or another application in full screen (the game, say),
every capture shows the picture from before. `-offscreen` is for then: the overlay paints
each view to an image of its own, through the same painter, on a made-up picture of the
game. Nothing is captured, so it needs no permission.

`-settle N` is how many ticks each step waits before its picture is taken (40 by default):
the overlay waits 300 ms for a game that moved before it docks on it again.

## tools/npz2png

```
GOOS=darwin go run ./tools/npz2png assets/filter_bar.npz    # writes assets/filter_bar.bar.png
```

Converts the `uint8` arrays of a NumPy `.npz` file to PNG files without loss, so that the Go
build can read them with `image/png`. Each array becomes `DIR/<file>.<array>.png`; `-o DIR`
says where (by default beside the `.npz`), and `-bgr` takes three- and four-channel arrays
as B, G, R(, A), OpenCV's order. Only C-ordered `uint8` arrays are supported. The NPY header
is parsed by the tool; no array is ever unpickled or executed.

The example is how `assets/filter_bar.bar.png` was made, once. That PNG is checked in and
embedded, so running the example rewrites a tracked file; `TestFilterBarAsset` holds its
pixels to the array's bytes.

## tools/winres

```
task exe                                                      # what it is for
GOOS=darwin go run ./tools/winres -check build/msct.exe
build/msct.exe: amd64, windows GUI
icon: 7 pictures, 16, 24, 32, 48, 64, 128, 256 px
version: 0.9.0.0
  FileDescription: msct
  FileVersion: 0.9.0
  InternalName: msct
  OriginalFilename: msct.exe
  ProductName: msct
  ProductVersion: 0.9.0
manifest: 1935 bytes, dpiAwareness PerMonitorV2
```

msct's own resource tool for the Windows exe, so that nothing downloaded is run to build it.
It has three modes:

- **`-ico OUT.ico PNG|DIR...`** packs square PNGs of at most 256 px (files, or every `*.png`
  of a folder), one per size, into a `.ico`. Each picture stays a PNG, which Windows Vista and
  later read at every size. `task ico` renders the 16, 24 and 32 px pictures from
  `msct-small.svg` and the 48, 64, 128 and 256 px ones from `msct.svg`, as `task icon` does
  for the `.icns`.
- **`-icon ICO|PNG|DIR -manifest FILE -version X.Y.Z -o OUT.syso`** writes a COFF object for
  amd64 with one `.rsrc` section: the pictures as `RT_ICON` 1 to n, the `RT_GROUP_ICON` 1 that
  lists them (the icon Explorer shows), an `RT_VERSION` 1 and the manifest as `RT_MANIFEST` 1,
  all in US English. The version resource has the fixed part (the version's one to four
  numbers) and the strings `FileDescription`, `FileVersion`, `InternalName`,
  `OriginalFilename`, `ProductName` and `ProductVersion`; no company, and no copyright, because
  `LICENSE` names no holder. Each data entry's address gets an `IMAGE_REL_AMD64_ADDR32NB`
  relocation against the section's symbol, so the Go linker writes the section's address plus
  the offset (its `loadpe` and `addpersrc`). The manifest must be well-formed XML with an
  `<assembly>` root, or the tool refuses it: Windows will not start an exe whose manifest is
  broken.
- **`-check EXE`** opens a linked exe with `debug/pe`, finds the resource directory and walks
  it with code of its own (none of the writer's), then checks that the group icon's pictures
  are there at the sizes it lists, that the version block parses and has every string above,
  and that the manifest parses. It prints what it found, or fails.

`task exe` puts the `.syso` at `cmd/msct/rsrc_windows_amd64.syso`, where only a Windows amd64
build of `cmd/msct` takes it, builds with `-trimpath -ldflags -H=windowsgui`, removes the
`.syso` whether the build worked or not, and runs `-check`. A `.syso` left behind by an
interrupted run is git-ignored; delete it, or every Windows amd64 build of `cmd/msct` carries
the old resources. The workflow does the same on the Windows runner.

The tests (`tools/winres/*_test.go`) work out the version block's and the resource tree's
offsets by hand, read the `.syso` back with `debug/pe`, round-trip the `.ico`, and link a tiny
Windows exe with the local toolchain to run `-check` on it (skipped with `-short` or without a
`go` command).

## tools/parity

Dev-only Python that recorded the test data under `testdata/golden/` and `testdata/synth/`
and drew the sessions under `testdata/replay/`. It is no part of the build, of `task` or of
any test, and running it is rarely needed. Some of its scripts run the pinned reference's
test-scene generators and reader functions, which is allowed only under the conditions in
[tools/parity/README.md](../../tools/parity/README.md): read that file before running
anything in the folder. [Testing](testing.md) summarises what it wrote.

## tools/arch.sh

```
task arch        # or: sh tools/arch.sh
arch: ok (darwin, windows)
```

The dependency rule as five checks over `go list`, run for `GOOS=darwin` and again for
`GOOS=windows`: what `internal/core` may depend on, that `core/entity` and `core/valobj`
import only the standard library, what `internal/pixel` may use, that nothing under
`internal/` imports an adapter, and that `internal/hotkeys`, `internal/windowmatch` and
`internal/platformrules` reach no adapter, overlay, engine, Ebitengine or cgo. The rule and
the five checks are written out in [architecture](../architecture.md).

A violation prints a line starting `arch (darwin):` or `arch (windows):` that names the
packages, and the script exits
non-zero. Run it after adding an import to anything under `internal/`. It is a script and
not a task body because Task reads `{{...}}` as its own template, and `go list -f` needs
those braces.

## See also

- [Configuration](../reference/configuration.md): every flag, the environment variables and
  the fields of the headless line.
- [Debugging](debugging.md): the tools in the order a wrong reading calls for them.
- [Testing](testing.md): the test data, and the tests that run the tools' own code.
- [Getting started](getting-started.md): the tasks and the GOOS trap.
- [Add test data](../howto/add-test-data.md): from a capture to a fixture.
