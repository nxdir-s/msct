---
title: "Log messages"
linkTitle: "Log messages"
description: "The messages msct writes to its program log, with their level, the package that writes them, their attributes, and what each tells you, from the engine's look errors to debug lines."
keywords:
  - msct
  - log
  - slog
  - debug
weight: 1000
---

# Log messages

This page lists the messages msct writes to the program's log.
They're the engine's lines for a look or a command that fails, and the lines the log adds at the `debug` level.

## Where the log goes

The level comes from `MSCT_LOG_LEVEL`.
These commands run msct with the overlay, and headless with the log in a file:

```sh
MSCT_LOG_LEVEL=debug task run
MSCT_LOG_LEVEL=debug GOOS=darwin go run ./cmd/msct -headless 2> msct.log
```

The log is `slog` text.
With the overlay it goes to standard output, with `-headless` to standard error, since standard output carries the look lines.
A bundle opened from the Finder has no terminal: start it from one.
The tools don't read `MSCT_LOG_LEVEL` and log at `warn`.

## Engine messages

The engine is where a look's or a command's error is written down (`internal/engine/engine.go`).

| Log line | Level | When | Attributes |
|---|---|---|---|
| "the look failed" | warn | A look returned an error whose text differs from the last look's. The same error at every look is one line, not one per look | `error` |
| "looking works again" | info | The first look without an error after one with | none |
| "the command failed" | warn | A command returned an error | `command` (`CommandKind.String()`), `error` |
| "the look panicked", "the command panicked" | error | A panic that reached the engine. The loop goes on | `panic`, `stack`, and `command` for a command |

A panic inside one reader part doesn't get that far: `Screen` catches it and makes it an `*ErrPartFailed` with the stack in it.

## Messages at the debug level

The domain doesn't log.
Nothing in `core/` holds a logger.
What the domain has to say goes into the snapshot (the status and the detail) or comes back as an error, and the engine and the adapters write the log.
So at `debug` you see the edges of a look, not its inside:

| Message | Level | From | Tells you |
|---|---|---|---|
| `config resolved` | info | `cmd/msct` | The data folder, the tick and the level in force |
| `captured` | debug | `adapters/screencapturekit` | Every capture: the window id, `width` and `height` in pixels, `scale`, and how long finding the window and taking the picture took |
| `capture failed` | debug | `adapters/screencapturekit` | The capture's own error |
| `the look failed` | warn | `internal/engine` | The error `Watch.HandleLook` returned. Logged once while the same error repeats; `looking works again` (info) ends it |
| `the look panicked` | error | `internal/engine` | A panic outside any part, with its stack; the engine tries again after `engine.DefaultRetry` |
| `command submitted`, `command` | debug | `adapters/api`, `adapters/watcher` | A click or a hotkey reached the mailbox, and then the engine, with its `kind` |
| `the command failed` | warn | `internal/engine` | A command that returned an error, named under `command` |
| `text recognition failed` | debug | `adapters/vision` | Vision's error for one picture |
| `hotkeys`, `hotkey pressed` | debug | `adapters/carbon` | Whether the keys are registered and how many; each press with its action |
| `overlay window raised` | debug | `adapters/appkit` | The layer the overlay was raised above |
| `overlay active`, `overlay idle` | debug | `internal/overlay` | The window's loop speeding up and idling |

`captured` is the one to read for a window problem.
Its `width` and `height` divided by `scale` are the window in points, title bar included, and that must be a size the game can have.

## The logs package

`internal/logs` is a thin wrapper: a handler that adds the attributes a context carries (`logs.AddCtxAttr`) to every record logged with that context.
Nothing in the program adds one today.

## Related documentation

- [Configuration](../configuration/index.md): `MSCT_LOG_LEVEL` and its values.
- [Errors](../errors/index.md): the errors behind "the look failed" and "the command failed".
- [Engine and runtime](../../how-msct-works/engine/index.md): what the engine does with a look or a command that fails.
- [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md): how to use the log when a reading is wrong.

## Source files

- `internal/engine/engine.go`
- `internal/logs/handler.go`
- `cmd/msct/main.go`: `config resolved`
- `internal/adapters/screencapturekit`
- `internal/adapters/api`
- `internal/adapters/watcher`
- `internal/adapters/vision`
- `internal/adapters/carbon`
- `internal/adapters/appkit`
- `internal/overlay`
- `internal/core/domain/screen.go`: a part's panic becomes `*ErrPartFailed`
