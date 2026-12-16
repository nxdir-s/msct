# Add a command

Use this recipe when a button or a hotkey must make the engine do something new: a write that
is not "store a setting". Every write travels as a `valobj.Command` through the engine's
mailbox, and the compiler and the tests force a fixed list of places. This page is that list,
in order.

Source: commit 28915e6 ("feat: save to log"), which added `CommandSaveLog`, its button and
its hotkey; `internal/core/valobj/command.go`, `internal/ports/primary.go`,
`internal/adapters/api/adapter.go`, `internal/core/domain/watch.go`,
`internal/core/entity/settings.go`, `internal/hotkeys/actions.go` (in
`internal/adapters/carbon/actions.go` until Phase 17),
`internal/overlay` (`layout.go`, `card.go`, `logpanel.go`, `ui.go`, `hotkeys.go`),
`tools/shot/fake.go`.

## Read first

- [The engine](../subsystems/engine.md): the mailbox, when a command runs, and the table of
  every command with what `Watch.HandleCommand` does for it.
- [Ports](../reference/ports.md): the methods of `ports.API`.
- [The overlay](../subsystems/overlay.md): how a click becomes a call.

If the new thing is a stored switch, it needs no command of its own: `CommandApplySettings`
carries every setting. Use [add a setting](add-a-setting.md).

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

## Steps

1. **The kind.** `internal/core/valobj/command.go`: a new `CommandKind` in the `const` block
   (28915e6 put `CommandSaveLog` at its end), with a comment that says what it asks for, and
   its name in `CommandKind.String()` (`"save-log"`). The name is what the logs show. A
   command that carries a value uses a field of `Command` (`On`, `Level`, `Area`, `Match`,
   `EntryID`, `Text`); add a field only when none fits.
2. **The primary port.** `internal/ports/primary.go`: a method on `ports.API`
   (`SaveLog(ctx context.Context) error`). From here the build is red until step 4 is done.
3. **The API adapter.** `internal/adapters/api/adapter.go`: the method is one line,
   `return a.submit(ctx, valobj.Command{Kind: valobj.CommandSaveLog})`. Add it to the list
   of writes in the package's doc comment, and a row to the table of
   `TestWritesBecomeCommands` in `adapter_test.go`.
4. **Every fake of `ports.API`.** There are three, and each must get the method:
   - `fakeAPI` in `internal/overlay/overlay_test.go` (it notes the call:
     `return f.note("save-log")`);
   - `fakeAPI` in `internal/adapters/carbon/fakes_test.go`;
   - `fakeAPI` in `tools/shot/fake.go`, which is not a test file: `task build` fails
     without it.
5. **The domain.** `internal/core/domain/watch.go`: a `case` in `Watch.HandleCommand`. It
   calls methods of the domain objects `Watch` holds and nothing else. When the case returns
   an error early it publishes first (`w.publish(now)`), so the card is never stale; the
   normal path publishes after the `switch`. A kind without a case falls to `default` and is
   `*valobj.ErrBadCommand`.
6. **The domain method, if the command needs a new one.** 28915e6 needed `Journal.Save`. A
   method that `Watch` calls goes on the core port in `internal/ports/core.go`
   (`ports.Journal`), then on the real object (`journal.go`), then on every other thing that
   implements the port: `NoJournal` in `nojournal.go` and `fakeJournal` in `watch_test.go`.
   A result with more than a value and an error is a struct (`valobj.LogSave`).
7. **The domain's test.** One test that runs the command through `HandleCommand` with fakes
   and asserts the calls in order: `TestWatchSaveLog` in `watch_log_test.go`.
8. **The button.** In `internal/overlay`:
   - an id in the `const` block of `layout.go` (`idSaveLog string = "save-log"`);
   - the button in the layout: `drawer` in `card.go` and `logPanel` in `logpanel.go` both
     draw one with that id;
   - a `case` in `ui.act` in `ui.go`:
     `u.call(ctx, "Could not save to the log.", u.api.SaveLog(ctx))`. `u.call` shows the
     notice when the call fails and clears the last notice when it does not;
   - a test that clicks it and reads the fake's calls: `TestUISaveLog` in `logui_test.go`.
9. **The hotkey, if it gets one.** A hotkey is optional; `RenameMap` has none.
   - `internal/core/entity/settings.go`: a `HotkeyAction` constant (`HotkeySave`, stored as
     `"save_log"`), its place in `HotkeyActions()`, which is the order Settings shows them
     in, and its key in `DefaultHotkeys()`. An empty string means no key, as `HotkeyNoReset`
     has.
   - `internal/hotkeys/actions.go`: a `case` in `do`
     (`case entity.HotkeySave: return api.SaveLog(ctx)`). An action without a case is
     `*hotkeys.ErrUnknownAction`. Every system's hotkey adapter shares it.
   - `internal/overlay/hotkeys.go`: its name in `hotkeyName` ("Save to log"). The Settings
     panel builds its rows from `HotkeyActions()`, so the row appears by itself.
   - Tests: `TestWhatAPressDoes` and `TestBindings` in `internal/hotkeys/actions_test.go`,
     the key lists in `internal/hotkeys/gate_test.go`, `overlay/hotkeys_test.go`.
10. **The pictures.** `tools/shot/fake.go` got two Snapshots (`savedToLog`, `saveRefused`)
    and `tools/shot/main.go` nine scenes at the end of `scenes()`, numbered 52 to 60.
11. **The documents.** The command's row in the table of
    [the engine](../subsystems/engine.md), the method in [ports](../reference/ports.md), the
    hotkey table in `README.md`.

## Checks

```
task check
GOOS=darwin go run ./tools/shot -offscreen
```

`task check` runs build, vet, test, fmt and arch, the Linux and Windows vets and the amd64
tests. The cross vets matter here: `internal/hotkeys/actions.go` is plain Go that builds on
every system, beside the platform pairs of `adapters/carbon` and `adapters/winhotkey`.

A command that changes what is counted or logged should also be run on a drawn session.
28915e6 gave `tools/replay` the flag `-save-at`, which runs the command at a given second
through `ports.Watcher.ProcessCommand`, as the engine does, and `TestReplaySaveAt` in
`tools/replay/maps_test.go` holds what the log then says:

```
GOOS=darwin go run ./tools/replay testdata/replay/maps-1x -save-at 120
```

Tests that fail by design until updated: every test that lists a scene's widget ids
(`layout_test.go`, `card_test.go`, `logui_test.go` gained `idSaveLog`), and, for a hotkey,
the counts and key lists in `carbon/gate_test.go`.

## What 28915e6 did that is not part of adding a command

The commit is larger than the list above. Do not copy these as if every command needed them.

- **The rule itself.** `Journal.Save`, its reasons (`valobj.LogSaveWhy`), the note it leaves
  (`LogState.Note`, `JournalRules.SaveNoteSeconds`) and `journal_save_test.go` are what Save
  to log does, not how a command is added. See [the farming log](../subsystems/journal.md).
- **Changes to other commands.** `CommandPause` stopped resetting the journal's clock, so a
  paused stretch stays parked; `CommandStart` now calls `Journal.Flush` first; `Watch.reset`
  was pulled out so that Reset and a save that worked share it.
- **Moving the default keys.** Save to log took Shift+2, and every later default moved down
  one. That needed `LegacyDefaultHotkeys()`, `storedHotkeys` and `legacyHotkeys` in
  `internal/core/domain/settings.go`, and the tests
  `TestSettingsHotkeysMoveFromTheOldDefaults` and
  `TestSettingsHotkeysFallBackActionByAction`. A new action with no default key, or with a
  key nobody had, needs none of it.
- **Showing the note.** `Card.LogNote` and the card's message line are a new value on the
  card: [show a new value](show-a-new-value.md).

## Mistakes this code base makes easy

- **Forgetting `String()`.** It compiles. The command is then logged as "none", and
  `*valobj.ErrBadCommand` names it "none" too.
- **Doing the work in the adapter.** `adapters/api` only submits. The overlay's goroutine and
  the hotkey's must never touch a domain object the engine's goroutine owns; the mailbox is
  what keeps one goroutine on them. `task arch` will not catch this. The threading model is
  in [the engine](../subsystems/engine.md).
- **Waiting for the result.** `SaveLog` returns when the command is queued. What it did
  arrives in a later `Snapshot`; that is why the save's outcome is a note on the Snapshot
  and not a return value.
- **Calling `time.Now()` in the handler.** `HandleCommand` gets `now` from the engine's
  clock. A replayed session must give the same log every time (`TestReplayIsDeterministic`).
- **Looking for the hotkey in `valobj`.** `valobj/hotkey.go` holds the key (`Hotkey`,
  `ParseHotkey`); the actions are `entity.HotkeyAction`.
- **A default key that is taken.** Where two stored keys clash, the first action in
  `HotkeyActions()` keeps its key. The default for a new action is given only where no
  other action has it.

## See also

- [The engine](../subsystems/engine.md): the command table and the mailbox.
- [Add a setting](add-a-setting.md): for a stored switch.
- [Show a new value](show-a-new-value.md): for what the command's result looks like.
- [Ports](../reference/ports.md) and [errors](../reference/errors.md).
- [Dev tools](../guides/dev-tools.md): `tools/replay -save-at`, `tools/shot`.
