---
title: "Change a tunable"
linkTitle: "Change a tunable"
description: "How to change a threshold that an msct reader or tracker decides by: the rules every tunable in domain.Rules follows, and how to compare a drawn replay before and after the change."
keywords:
  - msct
  - tunables
  - rules
  - replay
weight: 800
---

# Change a tunable

Follow this task when you change or add a threshold that a reader or a tracker decides by.
Every such threshold is a field of `domain.Rules`.

## Before you begin

- [Tunables](../../../reference/tunables/index.md): where each group of `domain.Rules` lives, and its values.

## The rules of the game

Every tunable follows these rules:

1. **A tunable lives only in `Rules`.**
   A threshold written as a number inside a reader is a bug.
   A new one becomes a field of the right group, with a comment that says what it is and in which unit.
   It gets a value in that group's default function.
2. **Production wires `DefaultRules()`**, once, in `cmd/msct/main.go`.
   So do `tools/replay`, `tools/readframe`, and `tools/doctor`; the replay changes one field, `Window.InsetTop`.
3. **Every domain constructor takes its `Rules` first.**
   Nothing reads a default globally.
4. **Tests build their own.**
   A test that needs another value copies `DefaultRules()` and changes the field (`rules.Glyph.BankCells = 300`), and gives that copy to the constructor.
5. **No threshold is loosened to make a picture read.**
   A reader that isn't sure declines, and a declined picture costs one look.
   A wrong reading costs the session's numbers.

The fifth rule is held by numbers.
[Reader accuracy](../../../reference/reader-accuracy/index.md) has them, with the tests that produce them.

## Change the value

To change a tunable, follow these steps:

1. Pick the session that exercises the group:
   - `mesos-1x` for `Mesos` and `Meso`.
   - `percent-1x` for `Badge` and the percent-only fields of `Tracker`.
   - `maps-1x` for the text groups and `Journal`.
   - `party-potions-1x` for `Party`, `Potion`, and `Potions`.
   - `window-2x` for `Window`.
2. Run a drawn replay before and after the change, and compare the two outputs.
   The clock is the frames', so any difference is the change:

   ```sh
   GOOS=darwin go run ./tools/replay testdata/replay/session-1x > before.txt
   # change the value
   GOOS=darwin go run ./tools/replay testdata/replay/session-1x > after.txt
   diff before.txt after.txt
   ```

3. Run `task test`.
   The tests of `tools/replay` hold each session to its `expected.json`, and `TestReplayIsDeterministic` holds that two runs are the same.

A value that only changes how often something runs (the `...Seconds` of `Screen`) is safe for the readings and not for the cost.
`BenchmarkScreenLook` measures one look.

## Next steps

- [Tunables](../../../reference/tunables/index.md): every group and its defaults.
- [Reader accuracy](../../../reference/reader-accuracy/index.md): the counts that must still hold after a change.
- [Session replay tool](../../../reference/tools/replay-tool/index.md): `tools/replay` and the drawn sessions.

## Source files

- `internal/core/domain/rules.go`: `DefaultRules()`
- `internal/core/domain/rules_readers.go`
- `internal/core/domain/rules_mesos.go`
- `internal/core/domain/rules_text.go`
- `internal/core/domain/rules_party.go`
- `internal/core/domain/rules_stars.go`
- `cmd/msct/main.go`
