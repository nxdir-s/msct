# Architecture

msct is a hexagonal architecture: one `internal/ports` package, a core split into
`entity / valobj / domain`, one package per adapter, and a `main.go` that wires outbound
adapters → domains → inbound adapters. Two deliberate choices: there is **no `core/service` layer** (domain objects hold the
secondary ports themselves), and `pixel` lives at `internal/pixel`, outside the core.

This file is the short reference. The build plan, with what each phase adds, is
[plan.md](plan.md).

## The hexagon

```
        DRIVING (primary)                       CORE                       DRIVEN (secondary)

 internal/overlay ─► ports.API ─────► adapters/api ──┐ commands
 adapters/carbon  ─► ports.API (hotkeys)             ▼
                                              internal/engine  (one goroutine owns all core state)
                                                     │ ports.Watcher
                                              adapters/watcher
                                                     ▼
                                               core/domain ──────────► ports.Windows        ──► adapters/quartz
                                               (readers, trackers,     ports.Capture        ──► adapters/screencapturekit
                                                journal, game window,  ports.TextRecognizer ──► adapters/vision
                                                text reader, logbook,  ports.Database       ──► adapters/sqlite
                                                settings, desktop)     ports.Clipboard/Opener ► adapters/appkit
 internal/overlay ─► ports.OverlayWindow ────────────────────────────────────────────────────► adapters/appkit
                                                                       (Windows+Capture)    ──► adapters/replay (PNG folder)
                                                                       (TextRecognizer)     ──► adapters/textfile (recorded answers, for a replay)
```

Flow: inbound adapter → domain → secondary port. Nothing sits between the domain and a port.

**Which window is the game** is one rule, `valobj.WindowMatch` (`DefaultWindowMatch`, in
`domain.Rules.Window.Match`), applied by `ports.Windows.Find` (`adapters/quartz/match.go`).
Only a window whose owner names the game is taken by itself; a title alone never is
(`TitleMaxLayer` is `valobj.TitleOff`, so that a notes app or a browser tab with
"MapleStory" in its title is not pictured). A window the user picked is taken by its
application through `domain.GameRule`, whatever its name.
`GameWindow` and the hotkeys' gate (`adapters/carbon`) both ask `Find` with that rule, so
they agree; `Desktop.Dock` follows the window `GameWindow` last found, by its number
(`Snapshot.Game.WindowID`, `Windows.Bounds`), so the overlay docks on the window the
readers read; `Desktop.Windows` (the Pick window list) lists every
ordinary window, including those named like the game only in their title; `tools/doctor`
says it saw such a window and did not take it; `adapters/replay` serves its one window to
any rule.

## Project layout

```
cmd/msct/main.go                    composition root: the overlay app (-headless prints instead of drawing)
internal/
  ports/
    core.go                         domain interfaces
    primary.go                      API, Watcher, Mailbox
    secondary.go                    Windows, Capture, TextRecognizer, Database, DatabaseTx, OverlayWindow, Clipboard, Opener, Clock
  core/
    entity/                         things with identity or catalogue data
    valobj/                         value objects (incl. raw image types), commands, results, typed errors
    domain/                         the rules: readers, trackers, journal, and the objects that hold the secondary ports
  pixel/                            pure image maths over valobj image types (used by the domain; no I/O, no cgo)
  adapters/
    api/adapter.go                  inbound: ports.API (commands to the mailbox, reads from the board)
    watcher/adapter.go              inbound: ports.Watcher (look, command, stop)
    carbon/                         inbound: global hotkeys calling ports.API, registered while the game or msct is in front
    lockfile/                       one copy of msct per data directory (flock on msct.lock); used by cmd/msct only
    quartz/                         outbound: window list, one window's bounds, frontmost app, Screen Recording permission
    screencapturekit/               outbound: window-alone capture
    vision/                         outbound: text recognition
    appkit/                         outbound: overlay window level, place and activation, pasteboard, open folder; an alert for cmd/msct
    sqlite/                         outbound: log and settings; migrations/*.sql
    replay/                         outbound: Windows + Capture served from a folder of PNGs
    textfile/                       outbound: text recognition answered from a file of recorded answers (tools/replay)
  engine/                           look loop + mailbox; drives ports.Watcher; owns the clock
  headless/                         a ports.Watcher that prints one line per look, for msct -headless and tools/replay
  overlay/                          Ebitengine delivery: views + kit/ (widgets); uses ports.API and ports.OverlayWindow
  config/                           config.New(config.WithX()...) from env, typed errors
  logs/                             slog handler
assets/                             embed.go + game font JSON, potion table, party shapes, filter bar, Manrope, NOTICE.md
tools/{doctor,capture,readframe,replay,shot,npz2png}/main.go   Go dev tools
tools/parity/                       dev-only Python: msct's own scripts calling OpenCV, write goldens and drawn scenes (not part of the build; nothing downloaded is ever run, except the pinned test-scene generators and readers, in a network-blocked sandbox, to write test data)
docs/                               architecture.md, plan.md, rules.md (the tracking rules in plain words)
packaging/Info.plist                the bundle's Info.plist; `task app` builds build/msct.app (git-ignored) and signs it ad hoc
testdata/{frames,synth,golden,replay}/   test frames; scenes drawn by tools/parity (with OpenCV, and by the pinned test-scene generators); OpenCV's outputs and the recorded answers; drawn sessions to replay
```

Of these, Phase 0 built the ports, the `entity` and `valobj` type shells, `config`, `logs`,
`assets`, `tools/npz2png` and `cmd/msct`. Phase 1 built the four macOS adapters (`quartz`,
`screencapturekit`, `vision`, and the window part of `appkit`), the scratch shell in
`internal/overlay`, `tools/doctor` and `tools/capture` (with `tools/internal/frames`, which
the two share). Phase 2 built `internal/pixel` (checked against OpenCV's own outputs in
`testdata/golden/pixel`), the EXP reader in `core/domain` (`Rules`, `UILayout`, `ExpFinder`,
`ExpDigits`, `ExpReader`, `Levels`), `entity.ExpFont` and `entity.Level`, `tools/parity` and
`tools/readframe`. Phase 3 built the tracking core in `core/domain` (`ExpTracker`, `Session`,
`GameWindow` with `ClientArea`, `Screen`, `Board`, `Watch`, `NoJournal`), `adapters/watcher`,
`adapters/replay`, `internal/engine`, `internal/headless`, `tools/replay` and
`cmd/msct -headless`. Phase 4 built `adapters/sqlite` (with `migrations/0001`), the clipboard
and the folder opener in `adapters/appkit`, `Settings`, `Desktop` and `Logbook` in
`core/domain`, `adapters/api`, the overlay proper (`internal/overlay` and `overlay/kit`) and
`tools/shot`. Phase 5 built the second finder (by shape and contrast, `expshape.go`),
`FilterWatch` and `LevelBadge` in `core/domain` with `entity.BadgeFont` and
`entity.FilterBar`, tracking of a bar that shows only a percentage (`ExpTracker.ObservePercent`,
the level from the badge or typed in through `API.SetLevel`), the character check from a
picture of the name row, the block-doubled font drawing, and the parity data made by the
pinned test-scene generators. Phase 6 built the mesos: `GlyphRun` (the run reader, with
`entity.GlyphFont` and the glyph drawing), `MesosBox` (the mesos box of the inventory and
the shop, storage and trade windows) and `MesoTracker` in `core/domain`, the mesos part of
`Screen` and `Session`, mesos on the overlay's card and in the headless line, and
`ClientArea.Bands` for a game in full screen. Phase 7 built the map name, the class and the
log: `TextReader`, `MapName`, `JobName` and `Maps` in `core/domain` (with `entity.GameMap`,
`DefaultMaps`, which is empty, and `DefaultJobs`), the map rules of `Session`, `Journal`
over the database in the place of `NoJournal`, the log's commands in `Watch`, the map and
class parts of `Screen`, migration `0002` (the names a map was renamed from, and the mark
of a line worked out from percentages; both now in `0001`), `adapters/textfile`, the log panel of the overlay,
and `ClientArea.Repeat` with `Screen`'s thinning of a capture whose pixels are repeated.
Phase 8 built the party size and the potions: `PartyBars` (with `entity.PartyShape`),
`PotionBar` (with `entity.PotionTable`), `PotionTracker` and `PotionPrices` in
`core/domain`, the party and potion parts of `Screen`, the party size and the potion cost of
`Session` and `Journal` (the net mesos), the potion prices the user types in the overlay's
settings, and the party, potion and net fields of the headless line.
Phase 9 built the polish and the packaging: `adapters/carbon` (the hotkeys),
`adapters/lockfile` (one copy per data directory), the hotkeys and click-through in
`entity.Settings` and `domain.Settings` (`valobj.Hotkey`, `valobj.HotkeyStatus`), the four
hotkey methods of `ports.API`, the overlay's hotkeys panel, click-through and its mark, the
complete settings panel, an overlay that idles when nobody uses it, `task app` with
`packaging/Info.plist`, and `docs/rules.md`.
Phase 10 built the game's geometry and the dock, with no change to the overlay's look:
`valobj.GameGeometry` in `Snapshot.Game` (from `GameWindow.Geometry` and
`Screen.Geometry`), `Windows.Bounds` (one window's live bounds, in `adapters/quartz`,
`adapters/replay` and the stub), `Desktop.Dock` and `API.Dock` (which replaced
`API.GameLayer`), `OverlayWindow.Place` and `TopLeft`, the `HUDRight`, `HUDTop`,
`StripMin` and `MeasuredSlack` fields of `domain.LayoutRules`, and the spike that settled
how the overlay hides (`ebiten.SetWindowVisible`).
Phase 11 docked the overlay: the card in the game's strip (narrow, regular or wide by the
strip's width, or lifted over the interface), the map log's tab and drawer, the pill while
there is no game, every panel lifted onto the interface's top line, and the shell's dock
poller with the docking machine (`overlay/dock.go`). The shapes, Details and "always on
top" went; the compact-shape hotkey became the log hotkey.
Phase 14 counted the throwing stars: the port `ports.StarReader` (`Read(frame, box,
filtered) StarLook`, `valobj.StarLook`), `UseTab` (with `entity.StarTable` from
`assets/star_table.json`, and the icon fingerprint the potion bar uses, now `iconRules` and
`iconPrints`) and `StarTracker` in `core/domain`, the part `PartStars` of `Screen`
(`WithStars`), `Session.SetStars` and `LogFeed.Stars`, the stars of a log line
(`Entry.Stars`, `StarSeconds`, two columns of `entries`), the settings' Throwing stars
switch and the log panel's "Throwing stars used".

## The overlay

`internal/overlay` talks to `ports.API` and `ports.OverlayWindow` and to nothing else. It is
built in layers, and only the last needs a window:

```
Snapshot ──► NewCard (format.go, model.go): every number written out, as text
Dock ──► docker.Step (dock.go): hide, place, show, card or pill; dockCard: width and Size
Card + UI state ──► Layout (layout.go, card.go, panels.go): a Scene of kit widgets, each with a Rect
Input ──► ui.Step (ui.go): what a click or a key does; every write is an API call
Scene ──► painter (draw.go) over kit.Canvas ──► the ebiten.Game (shell.go)
```

- `overlay/kit` holds the widgets (label, button, toggle, progress bar, panel, pill, dot,
  scroll list, text field) as plain structs, `Fonts` (text measured in pure Go from the
  embedded Manrope files) and `Canvas`, the only file that draws with Ebitengine.
- A layout is a pure function, laid out in points at one Size and scaled by it; text is
  measured at the size it will really have, because it stops shrinking at 8 points. The
  tests lay out every view with every kind of Snapshot at every Size (and the card at the
  board's strips, on games of several heights) and check that nothing overlaps and nothing
  leaves the window. The window has no ground of its own: only what the scene's panels
  cover shows, so the game shows round the card's corners and beside its tab.
- **The card** (`card.go`) is msct's own design (the TrackerE board):
  the status dot, the map and three small buttons (start or pause, reset, settings); the
  EXP an hour with the time to the next level; the level bar; and a line with the level,
  the mesos an hour and the net mesos. Its width is the strip less 10 points a side, at the
  Size setting: under 170 points it is narrow (one "more" button that opens the settings, no
  bottom line, no drawer), from 400 wide (the drawer has a mesos column). Where the strip
  is too narrow for a narrow card at that Size, the card is laid out at a smaller Size
  rather than narrower. A tab over it opens the **map log's drawer** (today's maps, newest
  first, the current one lit, as many as fit under the game's top; `Settings.LogOpen`
  keeps it open); the drawer's link opens the full log. With click-through on, the card has
  no buttons, no tab and no drawer, and shows the key that ends it in their place.
- **Docking** (`dock.go`, `shell.go`). A poller goroutine asks `API.Dock` every 100 ms and
  wakes the loop when it changed (and at every tick while it waits for the game to keep
  still). `docker.Step` is a pure machine over the dock and the time: a game window that
  moves or resizes hides the overlay, which docks again once the window has kept still for
  300 ms; a change of where to dock alone (a new UI scale, a band) moves it without hiding
  it; a minimised game hides it; no game turns it into the pill. The card's bottom-right
  corner stands 10 points in from the client area's right edge and 6 up from its bottom (or
  2 above the interface's top line when lifted); every panel stands on that line,
  right-aligned the same way, and slides down rather than leave the game's top. The window
  keeps that corner when it changes size (it is placed again after every fit), shows only
  once it has been placed at its size, and is raised above the game's `Layer` as it shows
  and when the layer changes. It is always floating; there is no "always on top" switch.
- **The pill** stands in for the card while there is no game: the status, Pick window
  (which opens the window list beside it) and Quit. It is the only thing that is dragged;
  its place (global points, `OverlayWindow.TopLeft`) is stored when it is let go and at
  close while it shows, and it starts at the main display's top right corner.
- Settings are stored read-modify-write through the API, because the API adapter stores two
  of them itself: the application of the picked window and the selected area.
- Mesos per hour stand on the card's bottom line, with the net mesos after them (the mesos
  earned while no potion is priced or potions are not counted), and "open inventory" in
  their place until the count has been seen, and while the session runs until it has been
  seen since Start. The
  capture view shows the part of the frame the mesos were read on, with the box drawn in.
- The log has a Net column; Settings has a Potions switch and a price editor
  (`prices.go`) that stores the prices through `API.SaveSettings`, and the session's No
  Reset and Log this run switches.
- **Hotkeys and click-through** (`hotkeys.go`). Settings has the hotkeys' switch and a door
  to their panel, where each action's key is chosen by pressing it. The overlay never
  registers a key itself: it stores the keys through `API.SaveSettings`, reads what the
  hotkey adapter reports through `API.Hotkeys` ("taken" keys), and holds the hotkeys off
  through `API.HoldHotkeys` while a field has the keyboard or a key is being chosen.
  Click-through (`ebiten.SetWindowMousePassthrough`) is on only while its hotkey is on and
  free, so there is always a way back; the card then shows that key. The pill always takes
  clicks.
- **Settings stored by someone else.** A hotkey stores settings too (the log's drawer,
  click-through; the log hotkey is stored under the old compact-shape key "compact", and on
  a narrow card it opens the full log instead). `API.SettingsVersion` counts every store; the overlay reads the settings
  again when the count moved, keeping the text of a field being typed into.
- **Idling.** While nobody uses the window (the cursor does not move on it, no button or key is
  down, no field has the keyboard, for a second) the shell switches Ebitengine to
  `FPSModeVsyncOffMinimum`: the loop then runs only on an event or when a goroutine wakes
  it, four times a second, to show a new Snapshot. As soon as the user is at the window it
  runs at the display's rate again. A scripted overlay never idles. The dock is asked for on
  the clock (every 100 ms, by the poller), not by counting frames.
- A `Script` (an option) drives the overlay from the inside through a `Director`: a click is
  the press and release of a widget by its ID. `tools/shot` and the smoke test use it. A
  scripted overlay takes no real mouse or keyboard input. `Director.Picture` is the scene
  painted to an image of its own, for `tools/shot -offscreen`: a capture of the window
  shows nothing new while the display shows no windows (a game in full screen).

## Docking on the game

The overlay docks on the game's window: in the free strip right of the game's interface
along the bottom of its picture, or above that interface when the strip is too narrow.
What it needs comes from two places, and nothing in it reads a setting.

- **What the engine knows of the picture.** `valobj.GameGeometry`, published in every
  `Snapshot` as `Snapshot.Game` (`Watch.publish` asks `Screen.Geometry`): the window
  `GameWindow` last found (kept while it gives no picture, as when it is minimised, and
  cleared only when no window is the game), the black bands `ClientArea` cut off a
  full-screen game's picture (in points), the readers' pixels per point (the capture's
  scale over its repeat: a thinned picture is one pixel a point), and the last UI scale the
  readers matched (`checkScale`: the scale, the client height in points it was measured
  at, and its "UI Size" mode). A look that cannot say keeps what the last one knew.
- **Where the window is now.** `Windows.Bounds(id)` asks the window server for one window
  alone (`CGWindowListCreateDescriptionFromArray`, no owner or title), cheap enough for the
  overlay to ask ten times a second while the engine looks a few times a second.

`Desktop.Dock(game)` puts the two together and returns `valobj.Dock`, in global points from
the main display's top left: `Found`, `OnScreen` and `Layer`; `Window`, the live frame, only
to tell that the window moves; `Client`, without the title bar (measured on the live size)
or the bands; `Scale`, points per design pixel (the measured scale while the client height
is the one it was measured at, the measured mode's rule on a new height, Default's rule
without a mode); `Anchor`, the client area's bottom-right corner; `Strip`, the width right of
the interface's edge `Rules.Layout.HUDRight` (400 design pixels right of the bottom centre,
past both layouts of the quick slots); `Lift`, the right edge on the interface's top line
(`HUDTop`, 172.6 design pixels up); and `Lifted`, a strip narrower than `StripMin`. Desktop
holds no state, so `API.Dock` (Desktop.Dock over the Board's last `Snapshot.Game`) may be
called from the overlay's goroutines. `OverlayWindow.Place` and `TopLeft` move msct's window
in those same global points (AppKit's y is flipped against the first screen). The overlay
hides with `ebiten.SetWindowVisible`: a spike (`adapters/appkit`,
`TestOverlayVisibilitySpike`) showed that a hidden window keeps `Update` running, idle or
not, keeps its level, and is shown again without taking the focus.

## Settings and the engine

What the user changes is stored through `domain.Settings` as text in the `kv` table, one
row per setting; a value that is missing or damaged falls back to its default, alone. Only
the overlay's own reads and writes load them: `API.Dock`, which the overlay asks often,
reads none (the layer it used to take from the stored application now comes from the
window the engine found).
`API.SaveSettings`, `API.SelectArea` and `API.PickWindow` store first and then submit a
command, so the engine never writes settings. On `CommandApplySettings` (also sent once at
start) `Watch` loads the settings and hands the engine side what it owns: the pause-after
seconds to `Session`, the rule for the picked application to `Screen`, and the selected area
to `Screen`. A selected area replaces the search: `Screen` looks for the EXP line inside it
alone, and says so when it is not there. When no EXP line is found at all, the capture view
is the whole frame, shrunk, so that there is something to select an area on.

## One look

```
engine ──► (headless.Printer) ──► adapters/watcher ──► domain.Watch.HandleLook(now)
                                                          │
            Screen.Look ── GameWindow.Frame ── Windows.Find (once), Capture.Window (once per look)
              │                 └ ClientArea.Crop: the title bar is measured from the window's size and cut off
              │ ClientArea.Repeat, Thinned: a capture whose every pixel is repeated 2 or 3 times is thinned once,
              │   and every reader below is handed the game's own pixels
              │ ExpReader.Find at the remembered spot, else the bottom strip, else (every 10 s) the whole frame
              │ ExpReader.Read, the number checked against the EXP table, the scale against the frame's height
              │ ExpReader.FindShape when the colours gave no number: the expected spots, else (every 10 s) the strip
              │ FilterWatch.Look every 2 s: is "Default Ratio (Filter Applied)" on
              │ LevelBadge.Read when the bar shows no number; LevelBadge.NamePrint every 5 s
              │ MesosBox.Window and MesosBox.Read over the whole frame every 2 s (4 s with a box, 1 s at a shop),
              │   MesosBox.Read on the part round the box at the looks between
              │ MapName.FindBox every 3 s until the minimap's info box is found, MapName.Print at every look,
              │   MapName.Read (Vision) when the print changed, again after 5 s while it gave no name
              │ JobName.Read (Vision) every 60 s, every 10 s until the class is read
              │ PartyBars.Read at the mesos' pace (2 s, 4 s with a box, 1 s at a shop); read again as if
              │   filtered while the filter is unknown; at a weak UI scale an unclear list is counted by colour
              │ PotionBar.Read on the part of the frame the bar can be in, every 3 s (9 s after no bar)
              │ UseTab.Read beside the inventory's mesos box read at this look, no money window open, every 1 s
              ▼
            Session.Observe(reading, now) ── ExpTracker.Observe or ObservePercent ── gains, level-ups, deaths, idle pause
              │                            └ MesoTracker.SetWindowAt, Observe ── mesos gained, what a shop or a misread leaves out
              │                            └ the map: off the map the session waits, on a new one its numbers start over
              │                            └ the party size, believed at the second look that reads it
              │                            └ PotionTracker.Observe ── quick-slot items used while the clock runs, priced by PotionPrices
              │                            └ StarTracker.Observe ── stars thrown, slot by slot, while the clock runs (switch on)
              ▼
            Board.Publish(Snapshot, CaptureView) ── Journal.Tick(Snapshot) ── Database (a line of the log every 5 minutes)
```

What a look could not do is not an error of the loop: no game, a minimised game and a
missing permission become the Snapshot's status, a bar that is not found or not clear
becomes its detail, and the session carries on (its idle rule runs on every look, reading
or not). `Watch.HandleLook` returns an error only for what is worth a line in the log, such
as a capture the system refused; the engine logs one that repeats once.

Every part of a look after the capture (the EXP line, the filter probe, the level, the name
row, the mesos, the map name, the class, the party list, the potion bar) runs under its own `recover`: a part that breaks is named in `Reading.PartErrs`, which
`Watch` hands to the log, rests for a minute, and costs the look nothing else.

**A capture with repeated pixels.** On a Retina display the game draws at half the
display's pixels and every pixel of a capture is there two times across and down (the
blocks need not start at the picture's edge: the owner's window starts them one pixel in).
`Screen` finds that out once per look (`ClientArea.Repeat`: the repeat it knew is tried
first; a flat picture says nothing and keeps what was known; a size that was seen
un-repeated turns "repeated" only after `Rules.Window.RepeatLooks` looks in a row) and thins
the frame, so the readers work on a quarter of the pixels and on the game's own. Everything
in a `Reading` is in thinned pixels, and `Reading.Repeat` says how to get back: the capture
view's origin and shrink, and the area the user selected, stay in capture pixels.

**The map name and the class** are text, read by `ports.TextRecognizer` (Vision), which is
slow: they are never read at every look. The info box of the minimap is found by its colour
and then only pictured (a small print of its text); the name is read when the print changes.
Only the lower line of that box and the class word left of the HP bar are ever handed to the
recognizer: the name row under the class is never read. `TextReader` gives a batch of
pictures 15 seconds and leaves the recognizer alone for a minute after a failure; neither
part is tried while the frame is not to be trusted (`Reading.FrameErr`). A name is taken
when at least two of the six versions of its picture agree and it is on the game's list of
maps (`Maps`), spelt as the list spells it; a name the list does not have is taken only when
all versions agree. msct ships an empty list, so that last rule is the one in force.

**The log.** `Session` puts what the journal needs into the Snapshot (`Snapshot.Log`: the
EXP the look counted, the map, the level, the class, the mesos as the log sees them).
`Journal.Tick` times stretches of five minutes of EXP without a break on one map, at one
level, as one class, and writes each onto the line of its day, map, level, class and party
size. A stretch is dropped when the map changes or the EXP stops; what is open when the
program stops is written if it is a minute long. A write that fails keeps the stretch and
is tried again after 30 seconds. Before the first write of a day the database is backed up.
Rename, note and delete are commands the engine hands to the journal, which writes them
straight to the database; a rename that makes two lines one runs in a transaction.

**A bar that shows only its percentage.** The colour finder comes first. The shape finder
is asked only when the colours gave no number that fits the EXP table, and its answer
counts as "only a percentage" only when the colour finder saw no number either: a bar with
a digit covered stays in exact mode and simply reads nothing. With a percentage alone the
EXP is the level's EXP times the percentage, so the level is needed: it is read from the
"LV." badge (two looks in a row must agree), and after three failed reads the overlay opens
a Level field that goes through `API.SetLevel`. Everything worked out this way is marked in
the Snapshot (`PercentOnly`, `ExpEstimated`, `LevelEstimated`) and shown with `≈`.

**The character check.** The name row under the class is pictured every five seconds and
compared with the last picture, as pixels: a different one, seen twice, starts the level
over. The picture is a few hundred numbers held in memory by `Screen` and `Session`. It is
never read as text, never written to disk and never logged: `valobj.NamePrint` formats as
a fixed phrase under every `fmt` verb and in JSON, and it does not reach the Snapshot.

**A doubled picture.** On a display with two pixels per point a game that draws its
interface 1:1 arrives with every pixel doubled, block for block. Besides the smooth drawing
of its font at every size, msct also tries a nearest-neighbour drawing when the fitted
scale is within 0.5% of a whole number of 2 or more, and keeps the better score (no
threshold changed). For the same reason `FilterWatch` lets a bar that is block for block at
a whole scale never vote "filter on": the filter is a sharpened smooth enlargement, and the
doubled bar's share of white would otherwise pass for it.

**Mesos.** The count is read from the mesos box of the inventory, so it is known only while
the inventory is open; the overlay asks for it ("Open your inventory") until it has been
seen. `MesosBox` finds the box by its frame lines and its coin at the UI scales the window's
height allows (the scale the EXP digits fitted first), then fits each digit against a
drawing of the game's font (`assets/fonts_v2/mesos.json`), smooth or block for block, and
gives a number only when every digit is sure; a covered or unclear box reads nothing.
`Screen` keeps a set pace: the whole frame is searched every two seconds, every four once a
box is known and every second while a money window is open, and between searches only the
part of the frame round the box is read (under a millisecond). The mesos part is skipped on
a frame that could not be used (`Reading.FrameErr`). A search is the dear part of looking:
on the owner's Retina window it took 80 to 160 ms where a look without one takes 3
(`BenchmarkMesosSearch`, `BenchmarkScreenLook`), about half of it for the money windows.

`MesoTracker` turns the counts into mesos gained. The first count is only a start. A change
counts at the second look that shows it, a big one at the third, and a jump or a change in
the number of digits only when the very same number is read three times (eight for a
tenfold change), so one look that misreads counts for nothing. What changes while a shop,
storage or trade window is open (`MesosBox.Window` tells them by their buttons) is left
out, and so is a jump no window explains; the Snapshot says how much (`MesosLeftIn`,
`MesosLeftOut`) and the detail line says why. The rate runs on the EXP's clock from the
first count to the last look that read the box, so closing the inventory does not thin it.

**A picture with repeated pixels, a full-screen game.** Two things the owner's game showed
that the test frames do not, neither a changed threshold. `MesosBox` reads a picture whose
every pixel is repeated two or three times (a display with several pixels per point) at its
own size: one pixel of each block, at half or a third of each scale, and the place it found
is given back in the frame's pixels. The blocks may start on any pixel, and the outermost
eight are not asked, because a window's border and rounded corners are drawn over them. And
the comma between two groups of digits takes four design pixels in the font description but
three in the owner's game, so both are tried (`Rules.Mesos.CommaRooms`), four first. A game
in full screen on a taller display stands between two black bands: `ClientArea.Bands` cuts
them off when the capture holds no known resolution (pure black rows from edge to edge, as
many above as below).

**The party size.** `PartyBars` finds the party list by the shape of its HP bars
(`assets/party_shapes.json`) at the UI scales the window's height allows and counts the
bars; it never reads a name. No list is alone (1); a list it cannot count is unclear, and
the count of a moment ago is held for four looks when the list is covered or just gone.
While the filter is not known a count of one is checked by reading the list again as if it
were filtered, so a filtered list is not taken for alone. Between the UI scales 1.01 and
1.35 the bars are too smoothed for the shape, and an unclear list is counted by its colours
instead (`ColourCount`). `Session` believes a size read at two looks in a row; the Snapshot
says 0 until then, which the log takes as alone. A new party size drops the log's open
stretch, as a new map does.

**Potions.** `PotionBar` finds the quick-slot bar in its keyboard or controller layout on
the part of the frame where it can be (round the last bar first), tells each slot's item by
a fingerprint of its icon against `assets/potion_table.json`, and reads the count of every
item whose uses are counted (`entity.PotionItem.Counted`: potions, foods, Pet Food and the
Return Scroll; never skills, and never throwing stars, which the Use tab counts) with the
run reader; a slot whose icon is not clearly an item's gives no count. `PotionTracker` turns
the counts into items used: a drop is use while the session's clock runs, a rise (buying)
is not, and a drop while a shop, storage or trade window is open is not use. A star slot
has no count, so the tracker makes no stack of it. The prices are the user's own: msct
ships none, so every item costs 0 until a price is typed in Settings, and an item with no
price has no cost and never enters the net. The net mesos are the mesos earned
(`MesoTracker.Gained`) less what the priced items used between the first inventory count
after Start and the latest one cost: `Session` takes the potions used at those two counts,
so potions drunk while the inventory is closed join at the next count, with the mesos
earned meanwhile, so the net holds still while the inventory is closed. The net is known
once the mesos count has started (`Session.netSnapshot`), whatever the Potions switch says;
the cost counts only while Potions is on, so with no price, or Potions off, the net is the
mesos earned. Each line of the log keeps the potions of its stretch and their cost; the log
shows Net (the mesos less the cost scaled to the time the mesos were counted, the mesos
alone without a cost) next to the mesos, "?" only for a line with a cost whose mesos were
not read; `domain.EntryNetTotal` and the overlay's `netTotalText` keep the same rule. `Entry.PotionsUsed` lists a line's counts by name,
so the two places that show them agree without the overlay importing the domain: the
copied line (`domain.EntryLine`, through `EntryPotions`, "Red Potion x300" after the net)
and the log panel, which shows the selected row's counts under its buttons (every party
size added up on a party row, by `merged`).

**Throwing stars.** `Screen`'s part `PartStars` runs `ports.StarReader` (`UseTab`) right
after the mesos part, only when that part read the inventory's own mesos box at this look
(`LineWidth` 144, never a shop's) and no money window is open, at most every
`StarsSeconds`. It reads the picture the look thinned and does not thin again. `UseTab`
places the Use grid at design offsets from the box, snaps it to the white gutters, checks
that the Use tab is the open one and the grid scrolled to the top, brings the grid's
colours to the star table's, tells each slot's icon against `assets/star_table.json`
(all 11 throwing stars and some decoys, each with prints seen on real slots, made from its
item icon, or both; three bands: a star, no star, or the whole look unclear) and reads each
star slot's count with the run reader and the potion counts' font. `StarTracker`, held by
`Session`, believes a look seen twice in a row and counts the drops of the slots that hold
the same kind in both, capped by the total's drop and by time; it counts nothing while the
clock is paused, a money window is open or across a flip of the switch, which the session
honours (`Screen` always reads). `Journal` takes a stretch's stars as it takes its mesos
(`LogFeed.Stars`, the first and last believed looks in one epoch); the log line keeps
`Stars` and `StarSeconds`, the log panel says "Throwing stars used: N" and the copied line
"Stars xN". The headless line is unchanged.

## A Windows backend

The core, the engine, the overlay and the API adapter are plain Go. A port of msct to
Windows needs these adapters, and nothing else:

| Port | What it does | macOS adapter |
|---|---|---|
| `ports.Windows` | list the windows, find the game's, one window's live bounds, say which application is in front, check the capture permission | `adapters/quartz` |
| `ports.Capture` | a picture of one window alone, at the game's own pixels | `adapters/screencapturekit` |
| `ports.TextRecognizer` | read the map name and the class from small pictures | `adapters/vision` |
| `ports.OverlayWindow` | keep msct's window above the game's, place it in global points, the activation policy | `adapters/appkit` |
| `ports.Clipboard` | copy a log line | `adapters/appkit` |
| `ports.Opener` | show the data folder | `adapters/appkit` |
| a hotkey adapter | drive `ports.API` from global hotkeys while the game or msct is in front | `adapters/carbon` |

`ports.Database` (`adapters/sqlite`, pure Go) and the single-instance lock
(`adapters/lockfile`, `flock` on Unix) are not platform code in that sense: SQLite runs as is,
and the lock needs a Windows twin of `lock_unix.go` (`LockFileEx`), not a new port. Ebitengine
draws the overlay on Windows already; the shell's `SetWindowMousePassthrough` and
`FPSModeVsyncOffMinimum` work there too.

## Dependency rule

Checked by `task arch` in every phase.

- `core/entity` and `core/valobj` import only the standard library.
- `internal/pixel` is a pure helper library outside the core. It imports only the standard
  library and `core/valobj` (the image types it operates on), and has no cgo.
- `core/domain` imports only the standard library, `ports`, `entity`, `valobj` and
  `internal/pixel`, the one sibling package the core may use. No cgo anywhere in core.
- Adapters import `ports`, `core/entity` and `core/valobj` (and `internal/pixel` if they need
  image maths). Nothing imports an adapter except `cmd/` and `tools/`.

`task arch` turns this into four checks over `GOOS=darwin go list -deps`:

1. `./internal/core/...` lists no `internal/adapters`, `internal/overlay`, `internal/engine`,
   `ebiten` or cgo (`C`, `runtime/cgo`), and outside the standard library only
   `internal/core/...`, `internal/ports` and `internal/pixel`.
2. `core/entity` and `core/valobj` each list nothing outside the standard library but
   themselves (so no `internal/ports`, and neither imports the other).
3. `internal/pixel` lists nothing outside the standard library but itself and `core/valobj`,
   and no cgo.
4. No package under `internal/` imports `internal/adapters/...`.

## Threading model

- **The engine goroutine is the only owner of the stateful domain objects**: `Screen`,
  `GameWindow`, `TextReader`, `Session` (with its `ExpTracker`, `MesoTracker`,
  `PotionTracker` and `StarTracker`), `Journal`
  and `Watch`. No
  mutexes in the core, and no lock is ever held across a port call.
- **Three domain objects are stateless** (they hold only a port) and are therefore safe to
  call from the UI thread: `Logbook` (read log rows), `Settings` (typed get/save) and
  `Desktop` (list windows, the dock from a window's live bounds and a published
  `GameGeometry`, copy text, open the data folder).
- The UI never touches a domain object. Writes are `valobj.Command` values submitted to the
  engine's mailbox (`Start`, `Pause`, `Reset`, `SaveLog`, `SetNoReset`, `SetLogRun`, `SetLevel`,
  `SelectArea`, `PickWindow`, `RenameMap`, `SetNote`, `DeleteEntry`, `ApplySettings`). The engine runs them between looks, stamped
  with its own clock, so they take effect within one frame, not one look: while it waits
  for the next tick it runs each command the moment it arrives, and the ones sent during a
  look run in the order they were sent as soon as the look is over.
- Reads are immutable copies the engine publishes after every look and command through an
  atomic pointer (`Board`): the `Snapshot` and the last capture view. Log rows are read from
  SQLite through `Logbook`.
- Ebitengine owns the main thread. AppKit calls (window level, activation policy,
  pasteboard, opening the data folder) run through `ebiten.RunOnMainThread`. ScreenCaptureKit and Vision completion
  handlers are bridged with a semaphore and a timeout on the engine goroutine.
- **Hotkeys** run on a goroutine of their own (`adapters/carbon`): every 250 ms it asks
  `ports.Windows.Frontmost` what is in front and registers or lets go of the keys. Carbon is
  called on the main thread only: the shim hands each call to the main dispatch queue and
  waits for it (two seconds at most; a call not answered in time is made again at the next
  look), and Ebitengine's event loop serves that queue. A press comes back on the main
  thread, through a `cgo.Handle`, as a non-blocking send to the goroutine, which calls
  `ports.API` like a click would. The adapter and the overlay share their state (the
  reported status, the hold) only through the API adapter.
- SQLite: WAL, `busy_timeout`, one write connection (writes queue behind each other in Go
  and begin with `BEGIN IMMEDIATE`) and a few read connections. The engine writes log rows;
  the UI thread writes settings.
- **Start:** `cmd/msct` takes the single-instance lock (`adapters/lockfile`, `msct.lock` in
  the data directory) before it opens the database; a second copy says so (and shows an
  alert when it would have opened the overlay) and exits having opened nothing. A lock left
  by a copy that is gone is the system's to release, so the next copy simply takes it.
- **Shutdown:** `Update` returns `ebiten.Termination` when the context is cancelled, the
  user quits or the window closes, after storing the window's place → the hotkeys are let
  go (on the main thread, which pumps its run loop while it waits) → the engine's own
  context is cancelled (it outlives the overlay's, so what the overlay stores on its way
  out still reaches it) → wait for the engine → the engine flushes the open log stretch
  through `Watcher.ProcessStop` → close the capture → close the database → release the
  lock. The engine runs the
  commands still in its mailbox, then calls `ProcessStop` exactly once, with a context that
  is not the cancelled one (it has five seconds); `Submit` after that answers
  `*engine.ErrStopped`.
- **Containment:** each reader part runs under a `recover` that turns a panic into
  `*valobj.ErrPartFailed{Part}` and pauses that part; the engine also recovers around a
  whole look and retries after 5 s.

## Time

The core takes time only as `now` arguments; nothing in `core/` calls `time.Now()`, so
replay is deterministic. `ports.Clock` is injected into the engine and nowhere else:
`engine.SystemClock` in production, and in a replay `adapters/replay` itself, whose time is
the one in the name of the picture the next capture will serve. The engine's own waiting
(the tick, the pause after a panic) is on the machine's clock, and a replay switches it off
(`engine.WithoutPacing`).

## Data

Data lives in `os.UserConfigDir()/msct/` (`~/Library/Application Support/msct/`), or in
`MSCT_DATA_DIR` when set: `overlay.db`, `backups/` and `msct.lock`. `cmd/msct`
makes the folder on first run with mode 0700. The database's schema is versioned with
`PRAGMA user_version` and the embedded `migrations/NNNN_*.sql`; `Database.Backup` writes
`backups/overlay-YYYYMMDD.db` with `VACUUM INTO` and keeps the newest seven (`Journal` calls
it before the first line it writes on a day, when the log has lines). The pill's
place, the drawer, opacity, settings and remembered reader spots persist across launches;
session numbers start from zero each launch. The old terminal's files under `~/.config/msct`
and `~/.local/share/msct` are never opened or deleted.
