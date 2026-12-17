---
title: "Commands"
menuTitle: "Commands"
description: "Every valobj.Command kind in msct, with its log name, its payload fields, who sends it, and what Watch.HandleCommand does with it, plus the valobj.WindowMatch rule a command can carry."
keywords:
  - msct
  - commands
  - valobj
  - engine
weight: 600
---

# Commands

This page lists every `valobj.Command` kind: its name in the log, the payload it uses, who sends it, and what `Watch.HandleCommand` does with it.
It also lists the fields of `valobj.WindowMatch`, which a command can carry.

How a command travels from a click to the engine is in [Engine and runtime](../../how-msct-works/engine/index.md).

## The command value

Every write from the overlay or a hotkey is a `valobj.Command`: a `Kind` and the few fields that kind uses.
`Kind` says which of the other fields are used, and the rest are zero.
`Kind.String()` is the name in the log.

`Watch.HandleCommand` runs a command and then publishes the session as it stands, also when the command failed.
Two cases publish nothing:

- A `CommandApplySettings` whose settings couldn't be loaded.
- An unknown kind, and `CommandNone`, which is `*valobj.ErrBadCommand`.

## Command kinds

The first column names the payload fields a kind uses, in brackets.
A kind with no brackets uses none.

| `valobj.CommandKind` | `String()` | Sent by | What `Watch.HandleCommand` does |
|---|---|---|---|
| `CommandNone` | `none` | | It is not run: `*valobj.ErrBadCommand` |
| `CommandStart` | `start` | `API.Start`: the overlay, the start hotkey while the session is not started; `cmd/msct -headless` and `tools/replay` once at start | `Journal.Flush` writes the stretch a Pause parked, then `Session.Start`, `Screen.RequestMap`, `Journal.ResetClock` |
| `CommandPause` | `pause` | `API.Pause`: the overlay, the start hotkey while the session is started | `Session.Pause`; the journal's stretch stays parked |
| `CommandReset` | `reset` | `API.Reset`: the overlay, the reset hotkey | `Session.Reset`, `Journal.ResetClock`, `Screen.Forget`, `Screen.ForgetLevel` |
| `CommandSaveLog` | `save-log` | `API.SaveLog`: the overlay, the save hotkey; `tools/replay -save-at` hands it, and the `CommandStart` after a save that stopped the session, straight to the Watcher | `Journal.Save`; when it saved, the same as `CommandReset` |
| `CommandSetNoReset` (`On`) | `set-no-reset` | `API.SetNoReset`: the overlay, the No Reset hotkey | `Session.SetNoReset` |
| `CommandSetLogRun` (`On`) | `set-log-run` | `API.SetLogRun`: the overlay, the "Log this run" hotkey | `Session.SetLogRun`, `Journal.ResetClock` |
| `CommandSetLevel` (`Level`) | `set-level` | `API.SetLevel`: the overlay's Level field | `Session.SetLevel`; a level that is not needed or not in the table is `*valobj.ErrBadLevel` |
| `CommandSelectArea` (`Area`) | `select-area` | `API.SelectArea`: the overlay | `Screen.SelectArea`; an empty area goes back to searching |
| `CommandPickWindow` (`Match`) | `pick-window` | `API.PickWindow`, after its `CommandApplySettings` | a bare window number gets the rule in force (`GameRule`), then `Screen.PickWindow` |
| `CommandRenameMap` (`EntryID`, `Text`) | `rename-map` | `API.RenameMap`: the overlay's log | `Journal.Rename`, then `Session.RenameMaps` so the renamed map is not taken for a new one |
| `CommandSetNote` (`EntryID`, `Text`) | `set-note` | `API.SetNote`: the overlay's log | `Journal.SetNote` |
| `CommandDeleteEntry` (`EntryID`) | `delete-entry` | `API.DeleteEntry`: the overlay's log | `Journal.Delete` |
| `CommandApplySettings` | `apply-settings` | `API.SaveSettings` and `API.PickWindow` (so also the log and click-through hotkeys, which store a setting); `cmd/msct` once at start | the engine reads the stored settings again: it loads them and applies what the engine side owns, as [Settings and the engine](../../how-msct-works/engine/index.md#settings-and-the-engine) describes |

What the journal does with a stretch on each of these is in [Farming log](../../how-msct-works/farming-log/index.md).

## Payload fields

Two payload fields carry more than their name:

- **`Area`**: a `Rect`, in frame pixels; an empty one goes back to searching.
- **`Match`**: a `WindowMatch`; the API sends only its `ID`.

## Window match

`valobj.WindowMatch` is the rule that says which window is the game.
Its fields are `ID` (one window outright), `Contains`, `Deny`, `OwnerMaxLayer`, `TitleMaxLayer`, `MinWidth`, and `MinHeight`.

`DefaultWindowMatch()` is the rule msct starts with, and `domain.GameRule` makes the rule for a picked application.
The rule is explained in [One look](../../how-msct-works/one-look/index.md).

## Related documentation

- [Engine and runtime](../../how-msct-works/engine/index.md): the mailbox, and how a command travels from a click to the `Snapshot`.
- [Farming log](../../how-msct-works/farming-log/index.md): what Start, Pause, Reset, and Save do to a stretch.
- [Add a command](../../develop/extend-msct/add-command/index.md): the steps to add a kind to this list.

## Source files

- `internal/core/valobj/command.go`: `Command`, `CommandKind`, and `String`
- `internal/core/valobj/window.go`: `WindowMatch` and `DefaultWindowMatch`
- `internal/core/domain/watch.go`: `HandleCommand`
- `internal/core/domain/gamewindow.go`: `GameRule`
- `internal/adapters/api/adapter.go`: the write methods that send each command
