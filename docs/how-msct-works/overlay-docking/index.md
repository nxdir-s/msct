---
title: "Overlay docking"
menuTitle: "Docking"
description: "How msct docks its overlay on the game's window: what the engine and the window server give it, the fields of valobj.Dock, the poller and the docking machine, the corner, and hiding."
keywords:
  - msct
  - overlay
  - docking
  - dock
  - window
weight: 1300
---

# Overlay docking

The overlay docks on the game's window.
It stands in the free strip right of the game's interface, along the bottom of its picture, or above that interface when the strip is too narrow.
Nothing in docking reads a setting but the Size.

This page explains what docking is given and what it makes of each field of the dock.
It also covers how the docking machine decides when to hide and place the window, and where the window's corner stands.
The rest of the overlay is in [Overlay](../overlay/index.md).

## What docking is given

- **What the engine knows of the picture**: `valobj.GameGeometry`, published in every Snapshot as `Snapshot.Game` (`Watch.publish` asks `Screen.Geometry`).
  It holds the window `GameWindow` last found, kept while it gives no picture, as when minimised, and cleared only when no window is the game.
  It also holds the black bands cut off a full-screen game's picture, in points, and the readers' pixels per point (the capture's scale over its repeat).
  Last, it holds the last UI scale the readers matched (`checkScale`: the scale, the client height in points it was measured at, and its "UI Size" mode).
  A look that can't say keeps what the last one knew.
- **Where the window is now**: `Windows.Bounds(id)` asks the window server for that one window (`CGWindowListCreateDescriptionFromArray`, no owner or title).
  It's cheap enough to ask ten times a second.
  So the dock follows a window that moves between two looks, which come every 1.5 seconds (`engine.DefaultTick`).

`Desktop.Dock(game)` puts the two together.
`Desktop` holds no state, so `API.Dock` (`Desktop.Dock` over the board's last `Snapshot.Game`, with no settings read) may be called from the overlay's poller goroutine.

## Dock's fields

`valobj.Dock` is in global points, from the main display's top left.
The full type is in [Data model](../../reference/data-model/index.md).
The following table shows what docking does with each field.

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

`Scale` depends on what's known of the client:

- While the client is as tall as it was measured at (within `Rules.Layout.MeasuredSlack`, 1.5 points), it's the measured scale over the pixels per point.
- After a resize, it's the measured mode's rule on the new height.
- While no mode is known, it's Default's rule.

The interface's edges are two tunables in design pixels from the client's bottom centre:

- `HUDRight`: 400 to the right, past both layouts of the quick slots.
- `HUDTop`: 172.6 up.

So `Strip = Client.W/2 − HUDRight × Scale` and `Lift.Y = Anchor.Y − HUDTop × Scale`.
`StripMin` is 80 points.

A 1366 point wide client at scale 1 leaves 683 − 400 = 283 points, a regular card.
A 1024 wide one leaves 112, a narrow card.
An 800 wide one leaves none, and the card is lifted.
The values are in [Tunables](../../reference/tunables/index.md).
`TestDesktopDockTable`, `TestDesktopDockCases`, and `TestHUDEdgesHoldTheQuickSlots` (`core/domain`) hold them.

## Poller and docking machine

`shell.watchDock` is a goroutine that asks `API.Dock` every `dockEvery`, 100 ms.
It keeps the answer in an atomic pointer, and wakes the loop when it changed.
It also wakes the loop at every ask while the machine waits for the window to keep still, so that an idle overlay docks on time.
An ask that fails keeps the last answer.
The dock is asked for on the clock, not by counting frames.

`docker.Step(now, dock)` (`dock.go`) is a pure machine over that answer and the time.
It returns a `dockStep`: `Hide`, `Place`, `Show`, and `Pill`.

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

- **A window that moves or resizes hides the overlay**, which docks again once the window has kept still for `settleFor`, 300 ms.
  "Moved" is a change of `Window`, of `Found`, or `OnScreen` coming back.
  Hiding rather than following is the owner's design (`TestDockerMoving`; `TestDockerSettlesWithinATick`: never more than one poll late).
- **A change of where to dock alone** places the overlay again without hiding it (`TestDockerGeometryOnly`).
  That's `Anchor`, `Lift`, `Strip`, `Lifted`, `Client`, or `Scale` with the same `Window`: a UI scale measured anew, or a band found.
- **A minimised game**, or one on another Space, hides it at once.
  Back on screen, it settles first (`TestDockerOffScreen`).
- **No game** (a nil dock, or `Found` false) is the pill, in every state of the machine.
  It waits for the same settle, so a game that's only a moment away doesn't flash the pill (`TestDockerMissingAndPill`).
  The choice between card and pill comes from the dock alone, not from `Snapshot.GameMissing`.

## Where the corner stands

The overlay is placed by its bottom-right corner.

- **The card** (`dockCard`): `dockSide`, 10 points, in from `Anchor.X`, and `dockBottom`, 6 points, up from `Anchor.Y`, both times the Size it's laid out at.
- **A lifted card**: 10 points (times the Size) in from `Lift.X`, and `liftGap`, 2 global points, above `Lift.Y`.
  The gap isn't scaled: the quick slots' outline stands about 1.4 pixels above the line the dock measures.
- **Every panel** (`panelCorner`): on that same lifted corner, whatever the strip.
- **The window's top left** (`topLeft`): the corner less the scene's size, kept inside `Client`.
  A panel too tall for the room above the interface slides down over it rather than leave the game's top.
  One too wide is kept off the left edge (`TestTopLeft`, `TestPanelsLiftedOnEveryGame`).

## Placing, raising, and hiding the window

`shell.dock` steps the machine in every `Update`, and `shell.settle` acts on it.

- **`OverlayWindow.Place`** puts the window's top-left corner at a point in the same global points as the dock, and `TopLeft` reads it back.
  AppKit's y is flipped against the first screen, and on Windows the points are Ebitengine's per display.
  That's the adapter's business (refer to [Adapters](../adapters/_index.md)).
  Ebitengine resizes a window from its top left, so after every `fit` the window is placed again, and keeps its bottom-right corner.
- **Shown only once placed**: the window starts hidden, and is shown only after it has been placed at a size it kept for one `Update`.
  So it never appears somewhere it's about to leave.
- **`OverlayWindow.Raise(layer)`** puts it above the game's `Layer`: as it shows, and when the layer changes.
  `ebiten.SetWindowFloating` resets the level, so `shell.raise` is the one place that calls either.
  The window is always floating.
  Windows has no levels: there `Raise` is `HWND_TOPMOST`, and the layer isn't used.
- **Hiding is `ebiten.SetWindowVisible(false)`**, with clicks let through meanwhile.
  A spike settled it before the dock was built: `TestOverlayVisibilitySpike` (`adapters/appkit`) opens a real window.
  It shows that a hidden window keeps `Update` running, idle or not, keeps the level `Raise` gave it, and is shown again without taking the focus.
  A port method of msct's own for hiding was therefore never needed.

## Related documentation

- [Overlay](../overlay/index.md): the card, the panels, and the pill that docking places.
- [Data model](../../reference/data-model/index.md): `GameGeometry` and `Dock` in full.
- [Tunables](../../reference/tunables/index.md): `HUDRight`, `HUDTop`, `StripMin`, and `MeasuredSlack`.
- [Adapters](../adapters/_index.md): the AppKit and Win32 window calls behind `ports.OverlayWindow` and `Windows.Bounds`.

## Source files

- `internal/overlay/dock.go`: `docker`, `dockCard`, `panelCorner`, and `topLeft`
- `internal/overlay/shell.go`: `watchDock`, `dock`, `settle`, and `raise`
- `internal/core/domain/desktop.go`: `Desktop.Dock`
- `internal/core/valobj/dock.go`: `Dock` and `GameGeometry`
- `internal/ports/primary.go`: `API.Dock`
- `internal/ports/secondary.go`: `Windows.Bounds` and `OverlayWindow`
- `internal/adapters/appkit/*.go`: the window parts
- `internal/adapters/win32/*.go`: the window parts
