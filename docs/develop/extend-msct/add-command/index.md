---
title: "Add a command"
linkTitle: "Add a command"
description: "How to add a command that a button or a hotkey sends through msct's engine mailbox, from the CommandKind and the API port to the domain's handler, the overlay's button, the hotkey, and the tests."
keywords:
  - msct
  - command
  - mailbox
  - hotkey
  - api
weight: 300
---

# Add a command

Follow this task when a button or a hotkey must make the engine do something new: a write that isn't "store a setting".
Every write travels as a `valobj.Command` through the engine's mailbox, and the compiler and the tests force a fixed list of places.
This page is that list, in order.

## Before you begin

- [Engine and runtime](../../../how-msct-works/engine/index.md): the mailbox, and when a command runs.
- [Commands](../../../reference/commands/index.md): the table of every command, with what `Watch.HandleCommand` does for it.
- [Ports](../../../reference/ports/index.md): the methods of `ports.API`.
- [Overlay](../../../how-msct-works/overlay/index.md): how a click becomes a call.

If the new thing is a stored switch, it needs no command of its own: `CommandApplySettings` carries every setting.
Follow [Add a setting](../add-setting/index.md) instead.

```mermaid
flowchart LR
    BT["a button, ui.act"] --> AP["ports.API.SaveLog"]
    HK["a hotkey, carbon do"] --> AP
    AP --> SB["api.Adapter.submit"]
    SB --> MB["ports.Mailbox, the engine"]
    MB --> WA["adapters/watcher"]
    WA --> HC["Watch.HandleCommand"]
    HC --> DM["the domain method, Journal.Save"]
    HC --> PB["Watch.publish, a new Snapshot"]
    PB --> BT
```

## Add the command

To add a command, follow these steps:

1. **The kind.**
   In `internal/core/valobj/command.go`, add a new `CommandKind` in the `const` block, with a comment that says what it asks for.
   28915e6 put `CommandSaveLog` at its end.
   Add its name in `CommandKind.String()` (`"save-log"`); the name is what the logs show.
   A command that carries a value uses a field of `Command` (`On`, `Level`, `Area`, `Match`, `EntryID`, `Text`); add a field only when none fits.
2. **The primary port.**
   In `internal/ports/primary.go`, add a method on `ports.API` (`SaveLog(ctx context.Context) error`).
   From here the build is red until step 4 is done.
3. **The API adapter.**
   In `internal/adapters/api/adapter.go`, the method is one line: `return a.submit(ctx, valobj.Command{Kind: valobj.CommandSaveLog})`.
   Add it to the list of writes in the package's doc comment, and add a row to the table of `TestWritesBecomeCommands` in `adapter_test.go`.
4. **Every fake of `ports.API`.**
   There are three, and each must get the method:
   - `fakeAPI` in `internal/overlay/overlay_test.go`, which notes the call: `return f.note("save-log")`.
   - `fakeAPI` in `internal/adapters/carbon/fakes_test.go`.
   - `fakeAPI` in `tools/shot/fake.go`, which isn't a test file: `task build` fails without it.
5. **The domain.**
   In `internal/core/domain/watch.go`, add a `case` in `Watch.HandleCommand`.
   It calls methods of the domain objects `Watch` holds and nothing else.
   When the case returns an error early, it publishes first (`w.publish(now)`), so the card is never stale.
   The normal path publishes after the `switch`.
   A kind without a case falls to `default` and is `*valobj.ErrBadCommand`.
6. **The domain method, if the command needs a new one.**
   28915e6 needed `Journal.Save`.
   A method that `Watch` calls goes on the core port in `internal/ports/core.go` (`ports.Journal`), then on the real object (`journal.go`).
   Then it goes on every other thing that implements the port: `NoJournal` in `nojournal.go` and `fakeJournal` in `watch_test.go`.
   A result with more than a value and an error is a struct (`valobj.LogSave`).
7. **The domain's test.**
   Write one test that runs the command through `HandleCommand` with fakes and asserts the calls in order: `TestWatchSaveLog` in `watch_log_test.go`.
8. **The button.**
   In `internal/overlay`, add the following:
   - An id in the `const` block of `layout.go` (`idSaveLog string = "save-log"`).
   - The button in the layout: `drawer` in `card.go` and `logPanel` in `logpanel.go` both draw one with that id.
   - A `case` in `ui.act` in `ui.go`: `u.call(ctx, "Could not save to the log.", u.api.SaveLog(ctx))`.
     `u.call` shows the notice when the call fails, and clears the last notice when it doesn't.
   - A test that clicks it and reads the fake's calls: `TestUISaveLog` in `logui_test.go`.
9. **The hotkey, if it gets one.**
   A hotkey is optional; `RenameMap` has none.
   - In `internal/core/entity/settings.go`, add a `HotkeyAction` constant (`HotkeySave`, stored as `"save_log"`).
     Give it its place in `HotkeyActions()`, which is the order Settings shows them in, and its key in `DefaultHotkeys()`.
     An empty string means no key, as `HotkeyNoReset` has.
   - In `internal/hotkeys/actions.go`, add a `case` in `do` (`case entity.HotkeySave: return api.SaveLog(ctx)`).
     An action without a case is `*hotkeys.ErrUnknownAction`.
     Every system's hotkey adapter shares it.
   - In `internal/overlay/hotkeys.go`, add its name in `hotkeyName` ("Save to log").
     The Settings panel builds its rows from `HotkeyActions()`, so the row appears by itself.
   - Tests: `TestWhatAPressDoes` and `TestBindings` in `internal/hotkeys/actions_test.go`, the key lists in `internal/hotkeys/gate_test.go`, and `overlay/hotkeys_test.go`.
10. **The pictures.**
    `tools/shot/fake.go` got two Snapshots (`savedToLog`, `saveRefused`).
    `tools/shot/main.go` got nine scenes at the end of `scenes()`, numbered 52 to 60.
11. **The documents.**
    Add the command's row in [Commands](../../../reference/commands/index.md), the method in [Ports](../../../reference/ports/index.md), and the key in the hotkey table of [Hotkeys and click-through](../../../use/hotkeys-and-click-through/index.md).

## Verify the change

Run the checks and the screenshot tool:

```sh
task check
GOOS=darwin go run ./tools/shot -offscreen
```

`task check` runs build, vet, test, fmt, and arch, the Linux and Windows vets, and the amd64 tests.
The cross vets matter here.
`internal/hotkeys/actions.go` is plain Go that builds on every system, beside the platform pairs of `adapters/carbon` and `adapters/winhotkey`.

Also run a command that changes what's counted or logged on a drawn session.
28915e6 gave `tools/replay` the flag `-save-at`, which runs the command at a given second through `ports.Watcher.ProcessCommand`, as the engine does.
`TestReplaySaveAt` in `tools/replay/maps_test.go` holds what the log then says:

```sh
GOOS=darwin go run ./tools/replay testdata/replay/maps-1x -save-at 120
```

These tests fail by design until updated:

- Every test that lists a scene's widget ids: `layout_test.go`, `card_test.go`, and `logui_test.go` gained `idSaveLog`.
- For a hotkey, the counts and key lists in `carbon/gate_test.go`.

## What 28915e6 did that isn't part of adding a command

The commit is larger than the list of steps.
Don't copy these as if every command needed them.

- **The rule itself**: `Journal.Save`, its reasons (`valobj.LogSaveWhy`), the note it leaves (`LogState.Note`, `JournalRules.SaveNoteSeconds`), and `journal_save_test.go` are what Save to log does.
  They aren't how a command is added.
  Refer to [Farming log](../../../how-msct-works/farming-log/index.md).
- **Changes to other commands**: `CommandPause` stopped resetting the journal's clock, so a paused stretch stays parked.
  `CommandStart` now calls `Journal.Flush` first.
  `Watch.reset` was pulled out so that Reset and a save that worked share it.
- **Moving the default keys**: Save to log took Shift+2, and every later default moved down one.
  That needed `LegacyDefaultHotkeys()`, `storedHotkeys`, and `legacyHotkeys` in `internal/core/domain/settings.go`.
  It also needed the tests `TestSettingsHotkeysMoveFromTheOldDefaults` and `TestSettingsHotkeysFallBackActionByAction`.
  A new action with no default key, or with a key nobody had, needs none of it.
- **Showing the note**: `Card.LogNote` and the card's message line are a new value on the card: [Show a new value](../show-new-value/index.md).

## Common mistakes

- **Forgetting `String()`**: it compiles.
  The command is then logged as "none", and `*valobj.ErrBadCommand` names it "none" too.
- **Doing the work in the adapter**: `adapters/api` only submits.
  The overlay's goroutine and the hotkey's must never touch a domain object the engine's goroutine owns.
  The mailbox is what keeps one goroutine on them.
  `task arch` won't catch this.
  The threading model is in [Engine and runtime](../../../how-msct-works/engine/index.md).
- **Waiting for the result**: `SaveLog` returns when the command is queued.
  What it did arrives in a later `Snapshot`.
  That's why the save's outcome is a note on the Snapshot and not a return value.
- **Calling `time.Now()` in the handler**: `HandleCommand` gets `now` from the engine's clock.
  A replayed session must give the same log every time (`TestReplayIsDeterministic`).
- **Looking for the hotkey in `valobj`**: `valobj/hotkey.go` holds the key (`Hotkey`, `ParseHotkey`); the actions are `entity.HotkeyAction`.
- **A default key that's taken**: where two stored keys clash, the first action in `HotkeyActions()` keeps its key.
  The default for a new action is given only where no other action has it.

## Next steps

- [Commands](../../../reference/commands/index.md): the command table.
- [Engine and runtime](../../../how-msct-works/engine/index.md): the mailbox.
- [Add a setting](../add-setting/index.md): for a stored switch.
- [Show a new value](../show-new-value/index.md): for what the command's result looks like.
- [Ports](../../../reference/ports/index.md) and [Errors](../../../reference/errors/index.md).
- [Session replay tool](../../../reference/tools/replay-tool/index.md): `tools/replay -save-at`.
- [Overlay screenshot tool](../../../reference/tools/shot-tool/index.md): `tools/shot`.

## Source files

- `internal/core/valobj/command.go`: commit 28915e6 ("feat: save to log"), which added `CommandSaveLog`, its button, and its hotkey
- `internal/ports/primary.go`
- `internal/adapters/api/adapter.go`
- `internal/core/domain/watch.go`
- `internal/core/entity/settings.go`
- `internal/hotkeys/actions.go`: in `internal/adapters/carbon/actions.go` until Phase 17
- `internal/overlay/layout.go`
- `internal/overlay/card.go`
- `internal/overlay/logpanel.go`
- `internal/overlay/ui.go`
- `internal/overlay/hotkeys.go`
- `tools/shot/fake.go`
