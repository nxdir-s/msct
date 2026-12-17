---
title: "Troubleshoot hotkeys and docking"
linkTitle: "Hotkeys and docking"
description: "Symptoms, causes, and fixes for msct's hotkeys that do nothing and for an overlay that docks wrongly: the pill, a missing card, a lifted card, an offset card, or one under the game."
keywords:
  - msct
  - hotkeys
  - dock
  - overlay
weight: 300
---

# Troubleshoot hotkeys and docking

This page pairs each hotkey and dock symptom with its cause and its fix.

The overlay asks `API.Dock` every 100 ms (`dockEvery`), and a pure machine, `docker.Step` in `overlay/dock.go`, decides what to do.
What it does tells you what it was given.
The machine itself is covered by `internal/overlay/dock_test.go`.

## A hotkey does nothing

A hotkey that does nothing is rarely a bug in the action.

To find the cause, check the following, in this order:

1. Is the game or msct in front?
   The keys are registered only then.
   The adapter looks every 250 ms (`carbon.DefaultEvery`).
   It finds the game by the same rule the engine uses, so a game the engine doesn't find has no hotkeys either.
1. Are hotkeys on, and has the action a key?
   Check **Settings** > **Hotkeys**.
   An action whose key is off registers nothing.
1. Is the key "taken"?
   Another application registered it first.
   **Settings** > **Hotkeys** > **Keys** marks it, and the log says `some hotkeys are taken by another application` at info.
1. Are they held?
   While one of msct's fields has the keyboard, or a new key is being chosen, the overlay holds them off (`API.HoldHotkeys`).
1. Did the press arrive?
   At debug, `hotkeys registered=true keys=N` appears when the state changes, and `hotkey pressed action=...` at each press.
   Then come `command submitted` and `command` with the kind.
   A press that's logged and changes nothing is a matter for the command, not for the hotkey.

`-headless` has no hotkeys at all.

## The log says `no hotkeys` at start

The cause is that the hotkey adapter couldn't start.
`no hotkeys` is logged at warn, and the error is on the same line.

## The card no longer takes clicks

Click-through can be switched off only by its hotkey, so everything in [A hotkey does nothing](#a-hotkey-does-nothing) applies to a card that no longer takes clicks.
The Dock icon's **Quit** always works, unless msct was started with `-accessory`.

## The pill shows instead of the card

No window is the game (`Dock.Found` is false).
It's a window problem, not the overlay's.
Follow [Check the window](../debug-wrong-reading/index.md#check-the-window).

## Nothing shows at all

The game is minimised, hidden, or on another Space (`Found` and not `OnScreen`), or its window is moving.
After a move, the overlay comes back once the window has kept still for 300 ms (`settleFor`).

## The card stands on top of the status bar

The strip right of the interface is narrower than `LayoutRules.StripMin`, so the card is lifted.
That's by design on a narrow window.

## The card is a little off

The dock is the window's live bounds put together with what the engine last knew of the picture (`Snapshot.Game`: the bands, the pixels per point, the UI scale the readers matched).
Until a scale has been matched, the dock uses the "Default" rule.
So a game on UI Size "Ideal" whose EXP line isn't read yet may be docked by another scale than the one it draws at.

Fix the reading and the dock follows.
Refer to [Debug a wrong or missing reading](../debug-wrong-reading/index.md).

## The card is under the game

The overlay is raised above the game's layer when it shows and when the layer changes.
`tools/doctor` prints the game's layer, and the log at debug has `overlay window raised above_layer=...`.

## The log warns that a dock call failed

The warnings name a call that failed: `could not ask where to dock`, `could not place the overlay`, `could not raise the overlay`.

To see every state of the dock without the game, run `tools/shot`, as [Overlay screenshot tool](../../reference/tools/shot-tool/index.md) describes.

## Related documentation

- [Hotkeys and click-through](../../use/hotkeys-and-click-through/index.md): the hotkeys, for the user.
- [Overlay docking](../../how-msct-works/overlay-docking/index.md): how the dock machine works.
- [Window and capture doctor](../../reference/tools/doctor-tool/index.md): the game's layer and window.

## Source files

- `internal/adapters/carbon/adapter.go`: the hotkey adapter
- `internal/overlay/dock.go`: `docker.Step`, `dockEvery`, and `settleFor`
- `internal/overlay/dock_test.go`
- `tools/doctor/main.go`
- `tools/shot/main.go`
