# The overlay

This page explains the window msct shows on the game: how a Snapshot becomes the card, how a
panel is laid out, what a click does, and how the window is docked on the game's window. Read
it before changing the card, a panel or the docking. What the user sees is in
[the README](../../README.md); how msct counts is in [rules.md](../rules.md).

Source: `internal/overlay/*.go`, `internal/overlay/kit/*.go`, and for the dock
`internal/core/domain/desktop.go`, `internal/core/valobj/dock.go`,
`internal/core/entity/settings.go`, `internal/ports/primary.go`, `internal/ports/secondary.go`
and the window parts of `internal/adapters/appkit` and `internal/adapters/win32`. `tools/shot`
takes its pictures.

## The boundary

`internal/overlay` talks to two ports and to nothing else: `ports.API` (every number it shows
and every write it makes) and `ports.OverlayWindow` (the window's level, place and activation
policy, which Ebitengine does not offer). It never touches a domain object or an adapter.

- `task arch` holds the adapter half: its fourth check fails when any package under
  `internal/` imports `internal/adapters/...` (`tools/arch.sh`).
- The imports hold the rest. `GOOS=darwin go list -f '{{join .Imports "\n"}}' ./internal/overlay`
  lists, of msct's own packages, only `core/entity`, `core/valobj`, `ports` and `overlay/kit`;
  `kit` imports none of them. `core/domain` is not there.

The cost of the boundary is that a rule the overlay needs is written twice rather than
imported: `netTotalText` in `logmodel.go` keeps the rule of `domain.EntryNetTotal`, and says so.
The gain is that the whole overlay runs against a hand-written `fakeAPI`
(`overlay_test.go`), with no engine, no database and no game.

## The layers

The overlay is built in layers, and only the last needs a window.

```mermaid
flowchart TD
    Snap["Snapshot (API.Snapshot)"] --> NewCard["NewCard (model.go, format.go)"]
    Lines["log lines (API.Entries)"] --> LogModel["logLines, drawerRows (logmodel.go)"]
    Poller["poller: API.Dock every 100 ms"] --> DockStep["docker.Step (dock.go)"]
    Input["cursor, button, wheel, keys"] --> UIStep["ui.Step (ui.go, logui.go, prices.go, hotkeys.go)"]
    UIStep -->|"every write"| API["ports.API"]
    NewCard --> State["state: Card, settings, dock, what is open"]
    LogModel --> State
    DockStep --> State
    UIStep --> State
    State --> Layout["Layout (layout.go, card.go, panels.go, logpanel.go)"]
    DockCard["dockCard (dock.go): width and Size"] --> Layout
    Layout --> Scene["Scene of kit widgets (scene.go)"]
    Scene --> Painter["painter (draw.go) over kit.Canvas"]
    Painter --> Shell["shell, the ebiten.Game (shell.go)"]
    DockStep -->|"hide, place, show"| Shell
    Shell --> Window["ports.OverlayWindow"]
```

- **Snapshot to Card.** `NewCard` writes a `valobj.Snapshot` out: every number as the text the
  card shows ("1.24M", "≈", "LV 58", a dash for what is not known). `Card` holds only values
  that compare with `==`, and `ui.poll` lays the scene out again only when the new `Card`
  differs from the last, so a Snapshot that reads the same draws nothing
  (`TestCardsCompare`, `TestUIRedrawsOnlyWhenSomethingChanged`).
- **State to Scene.** `Layout(fonts, theme, st)` is a pure function from the `state` struct
  (`layout.go`) to a `Scene`: the window's size and every widget with its `Rect`.
- **Input to state.** `ui.Step` takes one `Input` (cursor, button, wheel, typed characters,
  keys), changes the state and calls the API. A click is a press and a release on the same
  widget (`TestUIAClickNeedsBothEnds`); `ui.act` maps the widget's ID to what it does.

Three files import Ebitengine: `draw.go`, `shell.go` and `kit/canvas.go`. Everything else is
pure Go and is tested with no window. Only `shell.go` is a platform file, built where msct has
a window adapter (`(darwin && cgo) || windows`); its pair `shell_other.go`
(`(!darwin || !cgo) && !windows`) answers `*valobj.ErrUnsupported`. `shell_test.go` and
`stub_test.go` follow the same split, so the shell's tests build on Windows and the stub's on
Linux.

### File by file

| File | What it holds |
|---|---|
| `overlay.go` | `Overlay`, `NewOverlay`, the options, `Run`; `Script` and `Director`; `drag`; the loop's constants (`ticksPerSecond`, `idleAfter`, `idleFrame`) |
| `shell.go` | the `ebiten.Game`: input, `Update`, `Draw`, the dock poller, placing, showing, hiding, idling |
| `shell_other.go` | the stub `run` where there is no window adapter (neither macOS nor Windows) |
| `ui.go` | `ui` and `Input`: polling the API, clicks, keys, fields, `save`, what each widget ID does (`act`) |
| `scene.go` | `Scene`, `View`, `Picture`, hit testing (`At`, `Find`, `IDs`), `Parts` for the tests |
| `layout.go` | `Layout`, the `state` struct, the `builder` and its text measuring, the panels' sizes, every widget ID |
| `card.go` | the docked card, its tab, the drawer and the pill |
| `panels.go` | the settings, View capture and Pick window panels |
| `logpanel.go` | the EXP log panel: its table and what stands under it |
| `logmodel.go` | log lines to table rows (party sizes folded), notes, the drawer's rows |
| `logui.go` | what the log panel's clicks do: select, note, copy, rename, delete |
| `prices.go` | the item price editor: its rows, its panel, parsing and storing a price |
| `hotkeys.go` | the hotkeys panel, choosing a key, and when click-through may be on |
| `dock.go` | `docker` (the docking machine), `dockCard`, `panelCorner`, `topLeft`, the width classes |
| `model.go` | `Card` and `NewCard` |
| `format.go` | numbers and times as text (`fmtCompact`, `fmtEta`, `groupDigits`) |
| `draw.go` | `painter`: a `Scene` onto an image, the capture pictures as textures |
| `kit/geometry.go` | `Point` and `Rect` in points, with `Overlaps`, `Within`, `Scaled` |
| `kit/theme.go` | `Theme` and `DefaultTheme`, the colours; `Alpha` |
| `kit/fonts.go` | `Fonts`: faces, measuring, `Elide`, `Wrap`; `MinTextSize` |
| `kit/widgets.go` | the widgets as structs: `Label`, `Button`, `Toggle`, `Progress`, `Panel`, `Pill`, `Dot`, `Line`, `List` |
| `kit/textfield.go` | `TextField`: one line of text, its caret and its keys |
| `kit/canvas.go` | `Canvas`: draws each widget with Ebitengine |

## The kit

`overlay/kit` holds the widgets as plain structs: where each is (a `Rect`, in points from the
window's top left) and what it shows. A widget has no behaviour beyond geometry: a `Button` is
an ID, a text, an icon and whether the cursor is on it. Laying out and drawing are apart so
that a layout can be built and checked without a window.

- **`Fonts`** measures text in pure Go from the four Manrope files, which `cmd/msct` reads from
  the embedded assets and hands in as a `kit.Typeface`. Faces are made on first use, unhinted,
  at quarter-point steps. The kerning is asked of the font at the face's own size (`kerned`),
  because the stock face answers it in font units: text measured in points was otherwise
  narrower than the same text drawn on a Retina display (`TestKerningGrowsWithTheSize`).
- **`Canvas`** is the only file that draws. It works in points and is told the image's pixels
  per point (`Target`), so text and curves come out at the display's own resolution. The
  marks "▸ ▾ ✎ ▲ ▼" are not in the typeface; the canvas draws them and `Fonts.Width` counts
  each as `signEm` of the text's size (`TestSignsAreMeasured`).
- **`Theme`** is the colours (`DefaultTheme`, one dark theme). **`geometry.go`** is `Rect` and
  `Point`. **`TextField`** is one line of text: typing, the caret, Home and End, Enter to
  commit (`FieldCommitted`), Escape to take the change back (`FieldCancelled`), an optional
  `Max` length and `Digits` only.

A new widget is a struct in `widgets.go` with a `Scaled` method, a draw method on `Canvas`, a
slice on `Scene`, and a line in `Scene.scaled`, `Scene.Parts` and `painter.paint`.

## Layout

`Layout` picks a view (`state.view`, a `View`: `ViewCard`, `ViewSettings`, `ViewCapture`,
`ViewPick`, `ViewLog`, `ViewPrices`, `ViewHotkeys`) and builds its scene.

- **Points at one Size, then scaled.** A `builder` writes every position in points as at Size
  100% and `Scene.scaled` multiplies the scene by `k` at the end (`k` is the Size setting,
  `entity.Settings.UIScale` over 100, or the card's own smaller K).
- **Text is measured at its real size.** `Font.Scaled` never goes below `kit.MinTextSize`, 8
  points, so small text stops shrinking while the rest goes on. `builder.width` therefore
  measures `fnt.Scaled(k)` and divides by `k`, and `Label.Scaled` measures again: a label's
  `Rect` is always as wide as its text will be drawn.
- **No ground of its own.** The window is see-through (`ScreenTransparent`); only what the
  scene's panels cover shows. `builder.ground` puts one rounded panel under a panel view; the
  card, the tab, the drawer and the pill bring their own, so the game shows round the card's
  corners and beside its tab.
- **Opacity** is not the layout's: `shell.Draw` paints the scene on a buffer and draws that
  with `Settings.Opacity` as alpha, so the whole window fades at once.

The layout tests hold every scene to the same promises, in `checkScene` (`layout_test.go`):
every widget inside the window, no two overlapping, a button's words fitting on it, a label as
wide as its text and never under 8 points, a list's columns in order, no two widgets with one
ID.

- `TestEveryLayoutKeepsItsWidgetsApartAndInside` runs it over every view in every state
  (`layoutCases`), with every kind of Snapshot (`scenarios`, from nothing read to numbers and
  sentences longer than the game gives), at every Size of `entity.UIScales()`: over a thousand
  scenes. The card is there at four strips (112, 283, 372 and 560 points) on games 768, 720 and
  600 points high.
- `TestCardAtEveryWidthAndSize` checks the card's width, class and corner at those strips,
  `TestPanelsLiftedOnEveryGame` where every panel stands, and `TestDrawerKeepsToTheGame` that
  the drawer never reaches over the game's top.

## The card

The card (`card.go`) is msct's own design, the TrackerE board. `builder.cardBody` stacks its
rows:

1. `topRow`: the status dot, the map ("Paused · Map" while paused, the status's words while
   the map is not known) and three small buttons: start or pause, reset, settings.
2. `rateRow`: the EXP an hour, big, with "EXP/h", and the time to the next level with its
   caption at the right of the same line, or under the rate where there is no room.
3. `recentRow`: "LAST 5 MIN", that rate, and how it compares with the session ("▲ 11%",
   "▼ 18%", "steady").
4. The level bar (`kit.Progress`).
5. `bottomLine`: "LV 58 · 20.29%", the mesos an hour and "net" with the net mesos; or
   "open inventory" in the mesos' place while `Card.MesosAsk` is true (the count was never
   read, or not since Start while the clock ran).
6. `message`, only when there is something to say (`needsSaying`): the overlay's own notice,
   what a "Save to log" just said, or the Snapshot's sentence, cut after three lines.
7. `levelRow`, only while `Card.LevelNeeded`: a field and "Use", which calls `API.SetLevel`.

A row that is too wide drops parts from its end rather than overlap
(`TestRecentRowCutFromTheEnd`).

**Widths.** `dockCard` gives the card the strip less `dockSide` (10 points) a side, at the
Size setting, and `classOf` names what a card of that width shows. The widths are in points at
the Size the card is laid out at, so a bigger Size makes the same strip's card narrower in
those points.

| Class | Width | What changes |
|---|---|---|
| `classNarrow` | under `narrowBelow`, 170 | one "more" button that opens the settings; no last-five-minutes row, no bottom line, no tab, no drawer |
| `classRegular` | from 170 | the card as above |
| `classWide` | from `wideFrom`, 400 | the drawer has a mesos column |

A card is never laid out under `narrowMin`, 92 points. Where the strip is too narrow for that
at the Size setting, the card is laid out at a smaller Size K (the strip over 112, and never
under `minK`, 0.5) rather than narrower. With no dock, and when lifted, it is `cardRegular`
wide, 263 points (`TestWidthClasses`, `TestNarrowCard`, `TestDockCardLifted`).

**The tab and the drawer.** A tab on the card's top edge says "Log · 4 maps" and opens the map
log's drawer: today's maps, newest first, the current one lit, with their time, EXP an hour and
(wide) mesos an hour, a "Save" button (`API.SaveLog`) and a link to the full log. It lists at
most `drawerMost` rows, 12, and only as many as fit between the card and the top of the game's
picture (`cardDock.MaxH`). Open or shut is a stored setting, `Settings.LogOpen`, so it is the
same at the next launch and a hotkey can switch it (`TestUIDrawer`). The rows come from
`drawerRows` over the log lines, which `ui.poll` reads again through `API.Entries` only when
`Snapshot.Journal.Version` moved (`TestUILogIsReadWhenItChanged`).

**Click-through's look.** While clicks pass through, the card has no buttons, no tab, no
drawer and no level field: nothing on it could be clicked. In the buttons' place it shows the
key that ends click-through (`throughKey`), so the way back is always in sight
(`TestCardClickingThrough`).

## The panels

A panel takes the card's place in the same window. Settings, Pick window, the prices and the
hotkeys are `panelW` wide (360 points), View capture `captureW` (640), the log `logW` (680).
Each has a heading and a button that leaves it (`builder.heading`); Escape does the same. The
prices and the hotkeys were opened from the settings and go back there. The hotkeys panel has
a section of its own below.

- **Settings** (`settingsPanel`). Transparency and Size steppers, the "Pause after no EXP for"
  field, the session's No Reset and Log this run switches (they show what the Snapshot says and
  go through `API.SetNoReset` and `API.SetLogRun`, not through the stored settings), the
  click-through row, the quick slot items' switch and the door to their prices, the throwing
  stars' switch, the hotkeys' switch and the door to their keys, and buttons for the EXP log,
  View capture, Pick window, the data folder and Quit. There is no "always on top" switch: the
  overlay is always above the game.
- **The EXP log** (`logpanel.go`, `logmodel.go`, `logui.go`). A table of ten columns (Date,
  Map, Lv, Class, Party, Time, EXP/hr, Mesos/hr, Net, Note), eight rows before it scrolls.
  `partyGroups` folds the party sizes (2 and up) of one map on one day, at one level and class,
  into one row ("4–5ppl ▸") whose numbers are over all their time (`merged`); a click opens it
  into a row for each size. A click selects a row; the selection is kept by `logKey` when the
  log is read again (`TestUILogSelectionOverAReload`). Under the table stands the selected
  row's note with its buttons, its items and throwing stars used, or the rename field, or the
  question before a delete: buttons under the table, not a right-click menu. The note is
  saved at Enter, with its button, and when the field, the row or the panel is left
  (`flushNote`), through `API.SetNote` on every line the row stands for. Copy is
  `API.CopyEntry`, on the main thread; a party row copies its smallest party's line and says
  so. Rename is `API.RenameMap` with the first line's ID, since the journal renames every line
  of a map. Delete asks first, then calls `API.DeleteEntry` for each line of the row.
- **Item prices** (`prices.go`). One row for each counted item of `API.PotionItems`, ten at a
  time, with the default price and a field for the user's own. A price is a whole number of up
  to ten digits, commas allowed (`parsePrice`); an empty field takes the user's price away.
  Prices are stored in `Settings.PotionPrices` through `ui.save`.
- **View capture** (`capturePanel`). The last `valobj.CaptureView` from `API.LastCapture`,
  blown up at most `captureZoom` times, with a box round each digit of the EXP number and the
  percentage, and under it the picture round the mesos box with that box drawn in. It is asked
  for only while this panel is open. **Select area** turns the picture into something to drag
  on: the dragged box, turned into frame pixels by `CaptureView.FrameRect`, goes to
  `API.SelectArea` unless it is under 10 by 5 pixels (`minAreaW`, `minAreaH`). "Follow game"
  sends the empty area. When no EXP line was found the picture is the whole frame and Select
  area is the gold button (`TestCapturePanelLayout`, `TestUICaptureAndSelectArea`).
- **Pick window** (`pickPanel`). The windows of `API.Windows`; a click on one calls
  `API.PickWindow`, "Find automatically" calls it with the zero window, Refresh reads the list
  again (`TestUIPickWindow`).

## Docking

The overlay docks on the game's window: in the free strip right of the game's interface along
the bottom of its picture, or above that interface when the strip is too narrow. Nothing in
docking reads a setting but the Size.

### What it is given

- **What the engine knows of the picture.** `valobj.GameGeometry`, published in every Snapshot
  as `Snapshot.Game` (`Watch.publish` asks `Screen.Geometry`): the window `GameWindow` last
  found (kept while it gives no picture, as when minimised, and cleared only when no window is
  the game), the black bands cut off a full-screen game's picture, in points, the readers'
  pixels per point (the capture's scale over its repeat), and the last UI scale the readers
  matched (`checkScale`: the scale, the client height in points it was measured at, and its
  "UI Size" mode). A look that cannot say keeps what the last one knew.
- **Where the window is now.** `Windows.Bounds(id)` asks the window server for that one window
  (`CGWindowListCreateDescriptionFromArray`, no owner or title). It is cheap enough to ask ten
  times a second, so the dock follows a window that moves between two looks, which come
  every 1.5 seconds (`engine.DefaultTick`).

`Desktop.Dock(game)` puts the two together. `Desktop` holds no state, so `API.Dock`
(`Desktop.Dock` over the board's last `Snapshot.Game`, with no settings read) may be called
from the overlay's poller goroutine.

### The dock's fields

`valobj.Dock` is in global points, from the main display's top left. The full type is in
[the data model](../reference/data-model.md); this is what docking does with each field.

| Field | What it is | Who uses it |
|---|---|---|
| `Found` | a window is the game | false is the pill |
| `OnScreen` | false while minimised, hidden or on another Space | false hides the overlay |
| `Layer` | the game's window level | the shell raises the overlay above it |
| `Window` | the live frame, title bar included | only compared, to tell that the window moves |
| `Client` | the frame without the title bar (measured on the live size) or the bands | nothing leaves it; the drawer's room |
| `Scale` | points per design pixel of the game's interface | `Strip` and `Lift` are worked out from it |
| `Anchor` | the client area's bottom-right corner | the card's corner |
| `Strip` | the free width right of the interface, never negative | the card's width |
| `Lift` | the client's right edge on the interface's top line | a lifted card's and every panel's corner |
| `Lifted` | `Strip` is under `StripMin` | the card stands at `Lift` |

`Scale` is the measured scale over the pixels per point while the client is as tall as it was
measured at (within `Rules.Layout.MeasuredSlack`, 1.5 points); after a resize the measured
mode's rule on the new height; and Default's rule while no mode is known. The interface's
edges are two tunables in design pixels from the client's bottom centre: `HUDRight`, 400 to
the right, past both layouts of the quick slots, and `HUDTop`, 172.6 up. So
`Strip = Client.W/2 − HUDRight × Scale` and `Lift.Y = Anchor.Y − HUDTop × Scale`. `StripMin`
is 80 points. A 1366 point wide client at scale 1 leaves 683 − 400 = 283 points, a regular
card; a 1024 wide one leaves 112, a narrow card; an 800 wide one leaves none and the card is
lifted. The values are in [tunables](../reference/tunables.md); `TestDesktopDockTable`,
`TestDesktopDockCases` and `TestHUDEdgesHoldTheQuickSlots` (`core/domain`) hold them.

### The poller and the docking machine

`shell.watchDock` is a goroutine that asks `API.Dock` every `dockEvery`, 100 ms. It keeps the
answer in an atomic pointer and wakes the loop when it changed, and at every ask while the
machine waits for the window to keep still, so that an idle overlay docks on time. An ask that
fails keeps the last answer. The dock is asked for on the clock, not by counting frames.

`docker.Step(now, dock)` (`dock.go`) is a pure machine over that answer and the time. It
returns a `dockStep`: `Hide`, `Place`, `Show`, and `Pill`.

```mermaid
stateDiagram-v2
    state "Hidden, waiting for the window to keep still" as Settling
    state "Shown where the dock says" as Shown
    state "Hidden while the game is off screen" as Away
    [*] --> Settling: the first answer
    Settling --> Settling: the window moved again
    Settling --> Shown: still for settleFor so place then show
    Shown --> Shown: only where to dock changed so place again
    Shown --> Settling: the window moved or the game came or went so hide
    Shown --> Away: the game is not on screen so hide
    Settling --> Away: the game is not on screen
    Away --> Settling: the game is back on screen or gone
```

- **A window that moves or resizes hides the overlay**, which docks again once the window has
  kept still for `settleFor`, 300 ms. "Moved" is a change of `Window`, of `Found`, or
  `OnScreen` coming back. Hiding rather than following is the owner's design
  (`TestDockerMoving`; `TestDockerSettlesWithinATick`: never more than one poll late).
- **A change of where to dock alone** (`Anchor`, `Lift`, `Strip`, `Lifted`, `Client` or `Scale`
  with the same `Window`: a UI scale measured anew, a band found) places the overlay again
  without hiding it (`TestDockerGeometryOnly`).
- **A minimised game**, or one on another Space, hides it at once; back on screen it settles
  first (`TestDockerOffScreen`).
- **No game** (a nil dock, or `Found` false) is the pill, in every state above.
  It waits for the same settle, so a game that is only a moment away does not flash the pill
  (`TestDockerMissingAndPill`). The choice between card and pill comes from the dock alone,
  not from `Snapshot.GameMissing`.

### Where the corner stands

The overlay is placed by its bottom-right corner.

- **The card** (`dockCard`): `dockSide`, 10 points, in from `Anchor.X` and `dockBottom`, 6
  points, up from `Anchor.Y`, both times the Size it is laid out at.
- **A lifted card**: 10 points (times the Size) in from `Lift.X` and `liftGap`, 2 global
  points, above `Lift.Y`. The gap is not scaled: the quick slots' outline stands about 1.4
  pixels above the line the dock measures.
- **Every panel** (`panelCorner`): on that same lifted corner, whatever the strip.
- **The window's top left** (`topLeft`) is the corner less the scene's size, kept inside
  `Client`: a panel too tall for the room above the interface slides down over it rather than
  leave the game's top, and one too wide is kept off the left edge (`TestTopLeft`,
  `TestPanelsLiftedOnEveryGame`).

### Placing, raising and hiding the window

`shell.dock` steps the machine in every `Update` and `shell.settle` acts on it.

- **`OverlayWindow.Place`** puts the window's top-left corner at a point in the same global
  points as the dock; `TopLeft` reads it back (AppKit's y is flipped against the first screen,
  and on Windows the points are Ebitengine's per display, which is the adapter's business: see
  [the adapters](adapters.md)). Ebitengine resizes a
  window from its top left, so after every `fit` the window is placed again and keeps its
  bottom-right corner.
- **Shown only once placed.** The window starts hidden and is shown only after it has been
  placed at a size it kept for one `Update`, so it never appears somewhere it is about to
  leave.
- **`OverlayWindow.Raise(layer)`** puts it above the game's `Layer`: as it shows, and when the
  layer changes. `ebiten.SetWindowFloating` resets the level, so `shell.raise` is the one place
  that calls either. The window is always floating. Windows has no levels: there `Raise` is
  `HWND_TOPMOST`, and the layer is not used.
- **Hiding is `ebiten.SetWindowVisible(false)`**, with clicks let through meanwhile. A spike
  settled it before the dock was built: `TestOverlayVisibilitySpike` (`adapters/appkit`) opens
  a real window and shows that a hidden window keeps `Update` running, idle or not, keeps the
  level `Raise` gave it, and is shown again without taking the focus. A port method of msct's
  own for hiding was therefore never needed.

## The pill

While there is no game to dock on, the overlay is the pill (`builder.pillView`): a dot, the
status's few words (or the overlay's own notice), **Pick window** and **Quit**. Pick window
opens the window list, which hangs from the pill's top-right corner (`shell.target`).

The pill is the only thing that is dragged. A press on its background sets `ui.grab`;
`shell.follow` then moves the window with the cursor (`drag.step`, `TestDragStep`) and asks the
window where it is only during a press, so an idle pill costs no main-thread call. Its place is
`Settings.X`, `Y` and `Placed`, in global points: stored when it is let go (`ui.moved`) and at
close while the pill shows (`shell.close`, which asks `OverlayWindow.TopLeft`). At the next
launch it goes back there if that is still on the main display (`ui.place`, `TestUIPlace`),
and otherwise to the display's top right corner, `pillInset` (40 points) in. Where the card
docks is never stored (the smoke test checks that `Placed` stays false).

## Settings

The overlay keeps a copy of `entity.Settings` in its state and stores every change
read-modify-write (`ui.save`): it reads the stored settings through `API.Settings`, applies
the one change to them, and writes them with `API.SaveSettings`. It must not write its own
copy whole, because it is not the only writer. The API adapter stores three settings itself:
the application of the picked window (`PickWindow`), the selected area (`SelectArea`) and No
Reset (`SetNoReset`). A hotkey stores settings too (the drawer, click-through). `TestUIDrawer`
holds this: a picked window and an area stored behind the overlay's back survive the
overlay's next save.

**Settings stored by someone else.** `API.SettingsVersion` counts every store made through the
API. `ui.pollSettings` compares it at every step and reads the settings again when it moved,
keeping the text of a field being typed into (`TestUIReadsSettingsStoredElsewhere`). That is
how the log hotkey opens the drawer in a window that never saw the key. A new setting is
walked through in [add a setting](../howto/add-a-setting.md).

## Hotkeys and click-through

The overlay never registers a key. The hotkey adapter does (see [the adapters](adapters.md)),
and the two share state only through the API:

- **The keys** are stored like any setting (`Settings.HotkeysOn`, `Settings.Hotkeys`), through
  `API.SaveSettings`. In the hotkeys panel a click on an action's button waits for a press
  (`ui.chosen`): keys that make a valid hotkey become its key and are taken from any other
  action that had them, Backspace takes the key away, Escape keeps the old one.
- **`API.Hotkeys`** is what the adapter last reported (`valobj.HotkeyStatus`). An action in
  `Failed` is shown as "taken": another application has that key. Where `Supported` is false
  the panel says hotkeys are not available.
- **`API.HoldHotkeys`** holds the hotkeys off while a text field has the keyboard or a key is
  being chosen (`ui.hold`), so that "!" can be typed and the chosen keys reach the overlay
  (`TestUIHoldsTheHotkeysWhileTyping`).
- **The Option key's name.** A key is stored with the Mac's names (`Ctrl+Option+R`,
  `valobj.Hotkey`) on every system. What the overlay shows calls the modifier by the name
  `WithOptionKeyName` gives it (`DefaultOptionKey`, "Option", unless told otherwise; "Alt" on
  Windows from Phase 23): the key buttons, the summary row, the click-through row, the key on
  a card that lets clicks through and the words for keys that make no hotkey (`shownHotkey`,
  `TestOptionKeyName`). On Windows, Alt is the key that sets `Option`.

**Click-through** is `ebiten.SetWindowMousePassthrough`. Its hotkey is the only way back, so
`canClickThrough` allows it only while the hotkeys are on, the click-through action has a
valid key, hotkeys are supported and that key was not refused. Everything that could break the
rule switches click-through off: a start without the key, the hotkeys switched off, the key
taken away, the key reported as taken (`TestUIClickThrough`, `TestUIClickThroughAtTheStart`).
The pill always takes clicks (`state.clickingThrough`): with no game in front the hotkey
cannot be pressed. When click-through comes on, the overlay goes back to the card.

**The legacy "compact" key.** The log hotkey, `entity.HotkeyLog`, is stored under the name
`"compact"`: it took the place of the compact shape's hotkey when the overlay was docked, and
keeping the name keeps the key a user chose. A press flips `Settings.LogOpen`. A narrow card
has no drawer, so there `pollSettings` takes each flip as "open the full log" or "back to the
card".

## Idling

`Update` runs 30 times a second (`ticksPerSecond`) while someone is at the window, and `Draw`
draws only after the scene changed (`firstDraws` frames, then nothing: the screen is not
cleared every frame). `shell.pace` goes further. When for `idleAfter`, one second, the cursor
has not moved on the window, no button or key is down, no field has the keyboard, no key is
being chosen and the pill is not dragged, it switches Ebitengine to `FPSModeVsyncOffMinimum`
with one `Update` a frame. The loop then runs only when woken: by an event, by `wake` (a
goroutine that asks for a frame every `idleFrame`, 250 ms, so a new Snapshot shows within a
quarter of a second), and by the dock poller when the dock changed and at every ask while it
settles.

A cursor that only rests on the window does not count: the card sits on the game, where the
cursor often is. As soon as the user does something the loop is back at `FPSModeVsyncOn`. A
scripted overlay never idles, so its pictures do not wait.

## On Windows

The same shell runs on Windows, over `adapters/win32`'s `ports.OverlayWindow`, with these
differences:

- **No taskbar button.** With `WithAccessory`, `RunGameOptions.SkipTaskbar` takes the button
  away when the window is made (Ebitengine ignores it on macOS), and `SetActivation(true)`
  gives the window `WS_EX_TOOLWINDOW`, which keeps it away across a hide and a show: the
  shell sets it while the window is still hidden, in `start`.
- **The names.** The Option modifier is shown as Alt (above), and the note title says "kept
  on this computer only" on both systems.
- **OpenGL 3.2.** A transparent window cannot use Ebitengine's DirectX driver, so on Windows
  the overlay runs on OpenGL 3.2; a machine without it (no GPU driver, as on a CI runner)
  cannot open the window. The smoke test then skips: its child process prints a line of its
  own (`smokeNoGraphics`) and the parent calls `t.Skip`. Whether a desktop is there at all is
  asked per system (`guiSession`: launchd on macOS, a `internal/wintest` window on Windows).
- **Points** are Ebitengine's on each display (see [the adapters](adapters.md#win32)); the
  first monitor Ebitengine lists is the main one, as on macOS, so the pill's first spot
  (`pillSpot`) is worked out the same way.
- **DPI awareness** is per monitor (v2) from the first instruction in `msct.exe`, whose
  manifest asks for it (`packaging/windows/msct.exe.manifest`, linked in by `task exe`); in a
  build without the manifest (`go run`) `win32.NewAdapter` and GLFW ask for the same at start.
- **The icon.** Explorer shows the exe's icon (`packaging/icon/msct.ico`), but the window's
  own (its taskbar button, when there is one, and Alt+Tab) is Windows' default application
  icon: Ebitengine registers its window class with `IDI_APPLICATION` and does not look for an
  icon resource, and the shell sets none (`ebiten.SetWindowIcon`).
- **None of this has run on Windows yet**; the list of what is unverified is in
  [the adapters](adapters.md#unverified-on-windows).

## Threads

Ebitengine owns the main thread from `Overlay.Run` on, and runs `Update` and `Draw` off it.
The shell starts two goroutines: the dock poller (`watchDock`) and, when not scripted, `wake`.
Both end when the loop does. Everything that reaches AppKit, or the window on Windows, goes
through `ebiten.RunOnMainThread`: `OverlayWindow.Place`, `TopLeft`, `Raise` and `SetActivation` in the
shell, and `API.CopyEntry` and `API.OpenDataFolder` through `ui.onMain`. Every other API call
runs on the game loop. The model as a whole is in [the architecture](../architecture.md).

## Script and Director

`WithScript(script, settle)` makes the overlay drive itself. The `Script` is called on the
game loop every `settle` ticks (`DefaultSettle`, 12) with a `Director`, and returns false when
it is over, which closes the window. The `Director` does what a user would, from the inside:
`Click` is the press and release of a widget found by its ID, and there are `Type`, `Key`,
`Press` (a hotkey being chosen), `Drag`, `Scroll` and `IDs` (`TestDirector`). Nothing is sent
to the system, and a scripted overlay takes no real mouse or keyboard input (`ui.Idle` runs in
the place of `ui.Step`), so its pictures do not depend on where the cursor is.

`Director.Picture` is the scene painted on an image of its own, by the same painter, without
the window. It exists because a capture of the window shows nothing new while the window
server shows no windows (the display asleep, another application in full screen).

Two things drive the overlay this way: `tools/shot`, and the smoke test
`TestOverlayOpensAndCloses` (`smoke_test.go`), which runs the test binary again with the real
window over the fake API, clicks through the panels and checks that the window was placed,
raised above the game's layer and closed by the script.

## Seeing a change

The tests say whether a change is right; a picture says whether it looks right.

```
GOOS=darwin go run ./tools/shot
```

This runs the real overlay over a scripted fake API and a made-up game, and writes a PNG of
every view under `./frames/shots` (git-ignored). `-offscreen` paints through
`Director.Picture` and needs no Screen Recording permission. The tool is described in
[dev tools](../guides/dev-tools.md). A new state of the overlay needs a scene there and a case
in `layoutCases`.

## See also

- [The engine](engine.md): the board the Snapshot comes from, commands, `adapters/api`.
- [The adapters](adapters.md): the AppKit and Win32 window calls and the Carbon hotkeys.
- [Ports](../reference/ports.md): every method of `ports.API` and `ports.OverlayWindow`.
- [Data model](../reference/data-model.md): `Snapshot`, `Dock`, `Settings` in full.
- [Show a new value](../howto/show-a-new-value.md): from a Snapshot field to the card.
- [Testing](../guides/testing.md): fakes, and the tests that open a window.
