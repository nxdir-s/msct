---
title: "Overlay"
linkTitle: "Overlay"
description: "How msct's overlay window works: its boundary at two ports, the layers from a Snapshot to the card, the widget kit, layout, the card, panels, pill, settings, hotkeys, idling, and threads."
keywords:
  - msct
  - overlay
  - ebitengine
  - card
  - layout
weight: 1200
---

# Overlay

This page explains the window msct shows on the game: how a Snapshot becomes the card, how a panel is laid out, and what a click does.
Read it before you change the card or a panel.
How the window docks on the game's window is in [Overlay docking](../overlay-docking/index.md).
What the user sees is in [Card and panels](../../use/card-and-panels/index.md), and how msct counts is in [Counting rules](../../use/counting-rules/index.md).

## Boundary

`internal/overlay` talks to two ports and to nothing else:

- `ports.API`: every number it shows and every write it makes.
- `ports.OverlayWindow`: the window's level, place, and activation policy, which Ebitengine doesn't offer.

It never touches a domain object or an adapter.

- `task arch` holds the adapter half: its fourth check fails when any package under `internal/` imports `internal/adapters/...` (`tools/arch.sh`).
- The imports hold the rest.
  `GOOS=darwin go list -f '{{join .Imports "\n"}}' ./internal/overlay` lists, of msct's own packages, only `core/entity`, `core/valobj`, `ports`, and `overlay/kit`.
  `kit` imports none of them, and `core/domain` isn't there.

The cost of the boundary is that a rule the overlay needs is written twice rather than imported.
`netTotalText` in `logmodel.go` keeps the rule of `domain.EntryNetTotal`, and says so.
The gain is that the whole overlay runs against a hand-written `fakeAPI` (`overlay_test.go`), with no engine, no database, and no game.

## Layers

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

- **Snapshot to Card**: `NewCard` writes a `valobj.Snapshot` out, every number as the text the card shows ("1.24M", "≈", "LV 58", a dash for what isn't known).
  `Card` holds only values that compare with `==`.
  `ui.poll` lays the scene out again only when the new `Card` differs from the last, so a Snapshot that reads the same draws nothing (`TestCardsCompare`, `TestUIRedrawsOnlyWhenSomethingChanged`).
- **State to Scene**: `Layout(fonts, theme, st)` is a pure function from the `state` struct (`layout.go`) to a `Scene`: the window's size and every widget with its `Rect`.
- **Input to state**: `ui.Step` takes one `Input` (cursor, button, wheel, typed characters, keys), changes the state, and calls the API.
  A click is a press and a release on the same widget (`TestUIAClickNeedsBothEnds`).
  `ui.act` maps the widget's ID to what it does.

Three files import Ebitengine: `draw.go`, `shell.go`, and `kit/canvas.go`.
Everything else is pure Go, and is tested with no window.

Only `shell.go` is a platform file, built where msct has a window adapter (`(darwin && cgo) || windows`).
Its pair `shell_other.go` (`(!darwin || !cgo) && !windows`) answers `*valobj.ErrUnsupported`.
`shell_test.go` and `stub_test.go` follow the same split, so the shell's tests build on Windows and the stub's on Linux.

Every file of the package, with what it holds, is listed in [Project layout](../../reference/project-layout/index.md).

## Kit

`overlay/kit` holds the widgets as plain structs: where each is (a `Rect`, in points from the window's top left) and what it shows.
A widget has no behaviour beyond geometry: a `Button` is an ID, a text, an icon, and whether the cursor is on it.
Laying out and drawing are apart, so that a layout can be built and checked without a window.

- **`Fonts`**: measures text in pure Go from the four Manrope files, which `cmd/msct` reads from the embedded assets and hands in as a `kit.Typeface`.
  Faces are made on first use, unhinted, at quarter-point steps.
  The kerning is asked of the font at the face's own size (`kerned`), because the stock face answers it in font units.
  Text measured in points was otherwise narrower than the same text drawn on a Retina display (`TestKerningGrowsWithTheSize`).
- **`Canvas`**: the only file that draws.
  It works in points and is told the image's pixels per point (`Target`), so text and curves come out at the display's own resolution.
  The marks "▸ ▾ ✎ ▲ ▼" aren't in the typeface.
  The canvas draws them, and `Fonts.Width` counts each as `signEm` of the text's size (`TestSignsAreMeasured`).
- **`Theme`**: the colours (`DefaultTheme`, one dark theme).
- **`geometry.go`**: `Rect` and `Point`.
- **`TextField`**: one line of text, with typing, the caret, Home and End, Enter to commit (`FieldCommitted`), and Escape to take the change back (`FieldCancelled`).
  It has an optional `Max` length and `Digits` only.

A new widget is a struct in `widgets.go` with a `Scaled` method, a draw method on `Canvas`, a slice on `Scene`, and a line in `Scene.scaled`, `Scene.Parts`, and `painter.paint`.

## Layout

`Layout` picks a view (`state.view`, a `View`: `ViewCard`, `ViewSettings`, `ViewCapture`, `ViewPick`, `ViewLog`, `ViewPrices`, `ViewHotkeys`) and builds its scene.

- **Points at one Size, then scaled**: a `builder` writes every position in points as at Size 100%, and `Scene.scaled` multiplies the scene by `k` at the end.
  `k` is the Size setting, `entity.Settings.UIScale` over 100, or the card's own smaller K.
- **Text is measured at its real size**: `Font.Scaled` never goes below `kit.MinTextSize`, 8 points, so small text stops shrinking while the rest goes on.
  `builder.width` therefore measures `fnt.Scaled(k)` and divides by `k`, and `Label.Scaled` measures again.
  A label's `Rect` is always as wide as its text will be drawn.
- **No ground of its own**: the window is see-through (`ScreenTransparent`), and only what the scene's panels cover shows.
  `builder.ground` puts one rounded panel under a panel view.
  The card, the tab, the drawer, and the pill bring their own, so the game shows round the card's corners and beside its tab.
- **Opacity isn't the layout's**: `shell.Draw` paints the scene on a buffer, and draws that with `Settings.Opacity` as alpha, so the whole window fades at once.

The layout tests hold every scene to the same promises, in `checkScene` (`layout_test.go`):

- Every widget is inside the window, and no two overlap.
- A button's words fit on it.
- A label is as wide as its text, and never under 8 points.
- A list's columns are in order.
- No two widgets have one ID.

Two sets of tests run those checks:

- `TestEveryLayoutKeepsItsWidgetsApartAndInside` runs it over every view in every state (`layoutCases`), with every kind of Snapshot, at every Size of `entity.UIScales()`: over a thousand scenes.
  The Snapshots (`scenarios`) run from nothing read to numbers and sentences longer than the game gives.
  The card is there at four strips (112, 283, 372, and 560 points) on games 768, 720, and 600 points high.
- `TestCardAtEveryWidthAndSize` checks the card's width, class, and corner at those strips.
  `TestPanelsLiftedOnEveryGame` checks where every panel stands, and `TestDrawerKeepsToTheGame` that the drawer never reaches over the game's top.

## Card

The card (`card.go`) is msct's own design, the TrackerE board.
`builder.cardBody` stacks its rows:

1. `topRow`: the status dot, the map ("Paused · Map" while paused, the status's words while the map isn't known), and three small buttons: start or pause, reset, settings.
2. `rateRow`: the EXP an hour, big, with "EXP/h", and the time to the next level with its caption.
   The time stands at the right of the same line, or under the rate where there's no room.
3. `recentRow`: "LAST 5 MIN", that rate, and how it compares with the session ("▲ 11%", "▼ 18%", "steady").
4. The level bar (`kit.Progress`).
5. `bottomLine`: "LV 58 · 20.29%", the mesos an hour, and "net" with the net mesos.
   While `Card.MesosAsk` is true (the count was never read, or not since Start while the clock ran), it shows "open inventory" in the mesos' place.
6. `message`, only when there's something to say (`needsSaying`): the overlay's own notice, what a "Save to log" just said, or the Snapshot's sentence, cut after three lines.
7. `levelRow`, only while `Card.LevelNeeded`: a field and "Use", which calls `API.SetLevel`.

A row that's too wide drops parts from its end rather than overlap (`TestRecentRowCutFromTheEnd`).

### Widths

`dockCard` gives the card the strip less `dockSide` (10 points) a side, at the Size setting, and `classOf` names what a card of that width shows.
The widths are in points at the Size the card is laid out at, so a bigger Size makes the same strip's card narrower in those points.

| Class | Width | What changes |
|---|---|---|
| `classNarrow` | under `narrowBelow`, 170 | one "more" button that opens the settings; no last-five-minutes row, no bottom line, no tab, no drawer |
| `classRegular` | from 170 | the card as described in [Card](#card) |
| `classWide` | from `wideFrom`, 400 | the drawer has a mesos column |

A card is never laid out under `narrowMin`, 92 points.
Where the strip is too narrow for that at the Size setting, the card is laid out at a smaller Size K rather than narrower.
K is the strip over 112, and never under `minK`, 0.5.
With no dock, and when lifted, it's `cardRegular` wide, 263 points (`TestWidthClasses`, `TestNarrowCard`, `TestDockCardLifted`).

### Tab and drawer

A tab on the card's top edge says "Log · 4 maps", and opens the map log's drawer.
The drawer shows today's maps, newest first, with the current one lit.
Each has its time, EXP an hour, and (wide) mesos an hour, and the drawer has a "Save" button (`API.SaveLog`) and a link to the full log.
It lists at most `drawerMost` rows, 12, and only as many as fit between the card and the top of the game's picture (`cardDock.MaxH`).

Open or shut is a stored setting, `Settings.LogOpen`, so it's the same at the next launch, and a hotkey can switch it (`TestUIDrawer`).
The rows come from `drawerRows` over the log lines.
`ui.poll` reads those again through `API.Entries` only when `Snapshot.Journal.Version` moved (`TestUILogIsReadWhenItChanged`).

### Click-through's look

While clicks pass through, the card has no buttons, no tab, no drawer, and no level field: nothing on it could be clicked.
In the buttons' place, it shows the key that ends click-through (`throughKey`), so the way back is always in sight (`TestCardClickingThrough`).

## Panels

A panel takes the card's place in the same window.
Settings, Pick window, the prices, and the hotkeys are `panelW` wide (360 points), View capture `captureW` (640), and the log `logW` (680).
Each has a heading and a button that leaves it (`builder.heading`), and Escape does the same.
The prices and the hotkeys were opened from the settings, and go back there.
The hotkeys panel has a section of its own, [Hotkeys and click-through](#hotkeys-and-click-through).

- **Settings** (`settingsPanel`): Transparency and Size steppers, and the "Pause after no EXP for" field.
  The session's No Reset and Log this run switches show what the Snapshot says, and go through `API.SetNoReset` and `API.SetLogRun`, not through the stored settings.
  Then come the click-through row, the quick slot items' switch and the door to their prices, the throwing stars' switch, and the hotkeys' switch and the door to their keys.
  Last come buttons for the EXP log, View capture, Pick window, the data folder, and Quit.
  There's no "always on top" switch: the overlay is always above the game.
- **The EXP log** (`logpanel.go`, `logmodel.go`, `logui.go`): a table of ten columns (Date, Map, Lv, Class, Party, Time, EXP/hr, Mesos/hr, Net, Note), eight rows before it scrolls.
  `partyGroups` folds the party sizes (2 and up) of one map on one day, at one level and class, into one row ("4–5ppl ▸").
  The row's numbers are over all their time (`merged`).
  A click opens it into a row for each size.
  A click selects a row, and the selection is kept by `logKey` when the log is read again (`TestUILogSelectionOverAReload`).
  Under the table stands the selected row's note with its buttons, its items and throwing stars used, or the rename field, or the question before a delete.
  These are buttons under the table, not a right-click menu.
  The note is saved through `API.SetNote` on every line the row stands for.
  That happens at Enter, with its button, and when the field, the row, or the panel is left (`flushNote`).
  Copy is `API.CopyEntry`, on the main thread; a party row copies its smallest party's line, and says so.
  Rename is `API.RenameMap` with the first line's ID, since the journal renames every line of a map.
  Delete asks first, then calls `API.DeleteEntry` for each line of the row.
- **Item prices** (`prices.go`): one row for each counted item of `API.PotionItems`, ten at a time, with the default price and a field for the user's own.
  A price is a whole number of up to ten digits, commas allowed (`parsePrice`), and an empty field takes the user's price away.
  Prices are stored in `Settings.PotionPrices` through `ui.save`.
- **View capture** (`capturePanel`): the last `valobj.CaptureView` from `API.LastCapture`, blown up at most `captureZoom` times, with a box round each digit of the EXP number and the percentage.
  Under it is the picture round the mesos box, with that box drawn in.
  It's asked for only while this panel is open.
  **Select area** turns the picture into something to drag on.
  The dragged box, turned into frame pixels by `CaptureView.FrameRect`, goes to `API.SelectArea` unless it's under 10 by 5 pixels (`minAreaW`, `minAreaH`).
  "Follow game" sends the empty area.
  When no EXP line was found, the picture is the whole frame, and Select area is the gold button (`TestCapturePanelLayout`, `TestUICaptureAndSelectArea`).
- **Pick window** (`pickPanel`): the windows of `API.Windows`.
  A click on one calls `API.PickWindow`, "Find automatically" calls it with the zero window, and Refresh reads the list again (`TestUIPickWindow`).

## Pill

While there's no game to dock on, the overlay is the pill (`builder.pillView`): a dot, the status's few words (or the overlay's own notice), **Pick window**, and **Quit**.
**Pick window** opens the window list, which hangs from the pill's top-right corner (`shell.target`).

The pill is the only thing that's dragged.
A press on its background sets `ui.grab`.
`shell.follow` then moves the window with the cursor (`drag.step`, `TestDragStep`), and asks the window where it is only during a press, so an idle pill costs no main-thread call.

Its place is `Settings.X`, `Y`, and `Placed`, in global points.
It's stored when the pill is let go (`ui.moved`), and at close while the pill shows (`shell.close`, which asks `OverlayWindow.TopLeft`).
At the next launch, it goes back there if that's still on the main display (`ui.place`, `TestUIPlace`).
Otherwise, it goes to the display's top right corner, `pillInset` (40 points) in.
Where the card docks is never stored (the smoke test checks that `Placed` stays false).

## Settings

The overlay keeps a copy of `entity.Settings` in its state, and stores every change read-modify-write (`ui.save`).
It reads the stored settings through `API.Settings`, applies the one change to them, and writes them with `API.SaveSettings`.
It mustn't write its own copy whole, because it isn't the only writer:

- The API adapter stores three settings itself: the application of the picked window (`PickWindow`), the selected area (`SelectArea`), and No Reset (`SetNoReset`).
- A hotkey stores settings too (the drawer, click-through).

`TestUIDrawer` holds this: a picked window and an area stored behind the overlay's back survive the overlay's next save.

**Settings stored by someone else**: `API.SettingsVersion` counts every store made through the API.
`ui.pollSettings` compares it at every step, and reads the settings again when it moved, keeping the text of a field being typed into (`TestUIReadsSettingsStoredElsewhere`).
That's how the log hotkey opens the drawer in a window that never saw the key.
A new setting is walked through in [Add a setting](../../develop/extend-msct/add-setting/index.md).

## Hotkeys and click-through

The overlay never registers a key.
The hotkey adapter does (refer to [Adapters](../adapters/_index.md)), and the two share state only through the API:

- **The keys** are stored like any setting (`Settings.HotkeysOn`, `Settings.Hotkeys`), through `API.SaveSettings`.
  In the hotkeys panel, a click on an action's button waits for a press (`ui.chosen`).
  Keys that make a valid hotkey become its key, and are taken from any other action that had them.
  Backspace takes the key away, and Escape keeps the old one.
- **`API.Hotkeys`** is what the adapter last reported (`valobj.HotkeyStatus`).
  An action in `Failed` is shown as "taken": another application has that key.
  Where `Supported` is false, the panel says hotkeys aren't available.
- **`API.HoldHotkeys`** holds the hotkeys off while a text field has the keyboard or a key is being chosen (`ui.hold`).
  That way "!" can be typed, and the chosen keys reach the overlay (`TestUIHoldsTheHotkeysWhileTyping`).
- **The Option key's name**: a key is stored with the Mac's names (`Ctrl+Option+R`, `valobj.Hotkey`) on every system.
  What the overlay shows calls the modifier by the name `WithOptionKeyName` gives it (`DefaultOptionKey`, "Option", unless told otherwise; "Alt" on Windows from Phase 23).
  That covers the key buttons, the summary row, the click-through row, the key on a card that lets clicks through, and the words for keys that make no hotkey (`shownHotkey`, `TestOptionKeyName`).
  On Windows, Alt is the key that sets `Option`.

**Click-through** is `ebiten.SetWindowMousePassthrough`.
Its hotkey is the only way back.
So `canClickThrough` allows it only while the hotkeys are on, the click-through action has a valid key, hotkeys are supported, and that key wasn't refused.

Everything that could break the rule switches click-through off: a start without the key, the hotkeys switched off, the key taken away, or the key reported as taken (`TestUIClickThrough`, `TestUIClickThroughAtTheStart`).
The pill always takes clicks (`state.clickingThrough`): with no game in front, the hotkey can't be pressed.
When click-through comes on, the overlay goes back to the card.

**The legacy "compact" key**: the log hotkey, `entity.HotkeyLog`, is stored under the name `"compact"`.
It took the place of the compact shape's hotkey when the overlay was docked, and keeping the name keeps the key a user chose.
A press flips `Settings.LogOpen`.
A narrow card has no drawer, so there `pollSettings` takes each flip as "open the full log" or "back to the card".

## Idling

`Update` runs 30 times a second (`ticksPerSecond`) while someone is at the window.
`Draw` draws only after the scene changed (`firstDraws` frames, then nothing: the screen isn't cleared every frame).

`shell.pace` goes further.
It switches Ebitengine to `FPSModeVsyncOffMinimum`, with one `Update` a frame, when all of these have held for `idleAfter`, one second:

- The cursor hasn't moved on the window.
- No button or key is down.
- No field has the keyboard.
- No key is being chosen.
- The pill isn't dragged.

The loop then runs only when woken:

- By an event.
- By `wake`, a goroutine that asks for a frame every `idleFrame`, 250 ms, so a new Snapshot shows within a quarter of a second.
- By the dock poller, when the dock changed, and at every ask while it settles.

A cursor that only rests on the window doesn't count: the card sits on the game, where the cursor often is.
As soon as the user does something, the loop is back at `FPSModeVsyncOn`.
A scripted overlay never idles, so its pictures don't wait.

## On Windows

The same shell runs on Windows, over `adapters/win32`'s `ports.OverlayWindow`, with these differences:

- **No taskbar button**: with `WithAccessory`, `RunGameOptions.SkipTaskbar` takes the button away when the window is made (Ebitengine ignores it on macOS).
  `SetActivation(true)` gives the window `WS_EX_TOOLWINDOW`, which keeps it away across a hide and a show.
  The shell sets it while the window is still hidden, in `start`.
- **The names**: the Option modifier is shown as Alt (refer to [Hotkeys and click-through](#hotkeys-and-click-through)), and the note title says "kept on this computer only" on both systems.
- **OpenGL 3.2**: a transparent window can't use Ebitengine's DirectX driver, so on Windows the overlay runs on OpenGL 3.2.
  A machine without it (no GPU driver, as on a CI runner) can't open the window.
  The smoke test then skips: its child process prints a line of its own (`smokeNoGraphics`), and the parent calls `t.Skip`.
  Whether a desktop is there at all is asked per system (`guiSession`: launchd on macOS, a `internal/wintest` window on Windows).
- **Points** are Ebitengine's on each display (refer to [`win32`](../adapters/windows-adapters/index.md#win32)).
  The first monitor Ebitengine lists is the main one, as on macOS, so the pill's first spot (`pillSpot`) is worked out the same way.
- **DPI awareness** is per monitor (v2) from the first instruction in `msct.exe`, whose manifest asks for it (`packaging/windows/msct.exe.manifest`, linked in by `task exe`).
  In a build without the manifest (`go run`), `win32.NewAdapter` and GLFW ask for the same at start.
- **The icon**: Explorer shows the exe's icon (`packaging/icon/msct.ico`).
  The window's own icon (its taskbar button, when there is one, and Alt+Tab) is Windows' default application icon.
  Ebitengine registers its window class with `IDI_APPLICATION` and doesn't look for an icon resource, and the shell sets none (`ebiten.SetWindowIcon`).
- **None of this has run on Windows yet**: the list of what's unverified is in [Unverified Windows assumptions](../adapters/unverified-windows-assumptions/index.md).

## Threads

Ebitengine owns the main thread from `Overlay.Run` on, and runs `Update` and `Draw` off it.
The shell starts two goroutines: the dock poller (`watchDock`) and, when not scripted, `wake`.
Both end when the loop does.

Everything that reaches AppKit, or the window on Windows, goes through `ebiten.RunOnMainThread`.
That's `OverlayWindow.Place`, `TopLeft`, `Raise`, and `SetActivation` in the shell, and `API.CopyEntry` and `API.OpenDataFolder` through `ui.onMain`.
Every other API call runs on the game loop.
The model as a whole is in [Threading model](../threading-model/index.md).

## Script and Director

`WithScript(script, settle)` makes the overlay drive itself.
The `Script` is called on the game loop every `settle` ticks (`DefaultSettle`, 12) with a `Director`, and returns false when it's over, which closes the window.

The `Director` does what a user would, from the inside.
`Click` is the press and release of a widget found by its ID, and there are `Type`, `Key`, `Press` (a hotkey being chosen), `Drag`, `Scroll`, and `IDs` (`TestDirector`).
Nothing is sent to the system.
A scripted overlay takes no real mouse or keyboard input (`ui.Idle` runs in the place of `ui.Step`), so its pictures don't depend on where the cursor is.

`Director.Picture` is the scene painted on an image of its own, by the same painter, without the window.
It exists because a capture of the window shows nothing new while the window server shows no windows (the display asleep, another application in full screen).

Two things drive the overlay this way:

- `tools/shot`.
- The smoke test `TestOverlayOpensAndCloses` (`smoke_test.go`).
  It runs the test binary again with the real window over the fake API, and clicks through the panels.
  It checks that the window was placed, raised above the game's layer, and closed by the script.

## Pictures of a change

The tests say whether a change is right; a picture says whether it looks right.
To take the pictures, run:

```sh
GOOS=darwin go run ./tools/shot
```

This runs the real overlay over a scripted fake API and a made-up game, and writes a PNG of every view under `./frames/shots` (git-ignored).
`-offscreen` paints through `Director.Picture`, and needs no Screen Recording permission.
The tool is described in [Overlay screenshot tool](../../reference/tools/shot-tool/index.md).
A new state of the overlay needs a scene there and a case in `layoutCases`.

## Related documentation

- [Overlay docking](../overlay-docking/index.md): how the window docks on the game's window.
- [Engine and runtime](../engine/index.md): the board the Snapshot comes from, and `adapters/api`.
- [Commands](../../reference/commands/index.md): what each write of the overlay becomes.
- [Adapters](../adapters/_index.md): the AppKit and Win32 window calls, and the Carbon hotkeys.
- [Ports](../../reference/ports/index.md): every method of `ports.API` and `ports.OverlayWindow`.
- [Data model](../../reference/data-model/index.md): `Snapshot`, `Dock`, and `Settings` in full.
- [Show a new value](../../develop/extend-msct/show-new-value/index.md): from a Snapshot field to the card.
- [Test msct](../../develop/test-msct/_index.md): fakes, and the tests that open a window.

## Source files

- `internal/overlay/*.go`
- `internal/overlay/kit/*.go`
- `internal/core/entity/settings.go`: `Settings`
- `internal/ports/primary.go`: `API`
- `internal/ports/secondary.go`: `OverlayWindow`
- `tools/shot`
- `tools/arch.sh`
- `packaging/windows/msct.exe.manifest`
