---
title: "Configuration"
menuTitle: "Configuration"
description: "The environment variables msct reads at start, with their defaults, valid values, and errors, plus the variables only tests read and what in msct is not configuration at all."
keywords:
  - msct
  - configuration
  - environment
  - variables
weight: 1200
---

# Configuration

This page lists what can be set from outside the code through the environment: three variables that msct reads, and the variables that only tests read.
The flags of `msct` are in [msct command-line options](../tools/msct-command/index.md), and the flags of each tool are in [Development tools](../tools/_index.md).
The lines a headless run and a replay print are in [Headless output](../headless-output/index.md).
What the user chooses in the overlay isn't configuration but a stored setting; [What is not configuration](#what-is-not-configuration) says where those are.

## Environment variables

Only `cmd/msct` reads them, once, at start, through `config.New(config.WithDataDir(), config.WithTick(), config.WithLogLevel())`.
A variable that's unset or empty takes its default.
`config.New` stops at the first bad value; msct logs the error and exits with code 1 before it opens anything.
The tools read none of them.

| Variable | Meaning | Default | A valid value | Error |
|---|---|---|---|---|
| `MSCT_DATA_DIR` | The folder that holds `overlay.db`, `backups/` and `msct.lock`: the database, its backups and the lock | `os.UserConfigDir()/msct`: on macOS `~/Library/Application Support/msct`, on Windows `%AppData%\msct` | Any path; a relative one is made absolute. The folder is created, mode 0700, when it is not there | `*config.ErrInvalidEnv` when the path cannot be made absolute. `*config.ErrNoConfigDir` when the variable is unset and the system names no config directory |
| `MSCT_TICK` | The time from one look to the next, as a Go duration | `1500ms` (`config.DefaultTick`) | A Go duration above zero: `1500ms`, `2s`, `750ms` | `*config.ErrInvalidEnv` when it does not parse, `*config.ErrNonPositiveEnv` when it is zero or below |
| `MSCT_LOG_LEVEL` | The lowest level the program's log writes | `info` | `debug`, `info`, `warn` or `error` in any case, with an offset if wanted (`info+2`): what `slog.Level.UnmarshalText` reads | `*config.ErrInvalidEnv` |

- The tick is the time from the start of one look to the start of the next, so a look that takes long shortens the wait.
  The engine still waits at least `engine.MinPause` (100 ms) between two looks.
  Most parts of a look run on their own slower pace, in seconds, which the tick doesn't change: refer to [Reader part pacing](../reader-part-pacing/index.md).
- After it has read them msct logs one line, "config resolved", with the three values.
- The data folder holds no log file and no pictures.
  The program's log goes to standard output or standard error, and `frames/` is the tools' default output folder under the working directory.
- A data folder of your own is how to try msct without touching the owner's log: `MSCT_DATA_DIR=/some/folder task run`.

### Variables that only tests read

These aren't configuration.
They're listed so that nobody sets one by accident.

> [!WARNING]
> `MSCT_WRITE_GOLDEN` and `MSCT_WRITE_STARS` write tracked files, and `MSCT_WRITE_STARS` writes an asset that's embedded in the program.
> Neither is ever set by `task test`.

| Variable | Read by | What setting it does |
|---|---|---|
| `MSCT_WRITE_GOLDEN=1` | `TestPotionIconsAreUnchanged` (`potionicon_golden_test.go`) | Overwrites `testdata/golden/potion_icons.json`, from the icon matcher as the code now is. The test then returns without comparing anything |
| `MSCT_WRITE_STARS=1` | `TestStarTableMatchesTheFixtures` (`usetab_test.go`) | Overwrites `assets/star_table.json`, an asset embedded in the program: every throwing star with its reference prints, then every print the Use tab fixtures show. The reference prints are made from `assets/throwingstars/` when it is there, and carried over from the table as shipped when it is not |
| `MSCT_TEST_CLIPBOARD=1` | `adapters/appkit` and `adapters/win32` tests | Lets a test overwrite the clipboard |
| `MSCT_TEST_OPEN=1` | `adapters/appkit` and `adapters/win32` tests | Lets a test open a Finder or an Explorer window |
| `MSCT_TEST_ALERT=1` | `adapters/win32` tests | Lets a test show a message box, which closes by itself |
| `MSCT_OVERLAY_SMOKE`, `MSCT_LOCKFILE_HELPER_DIR` | The overlay, `adapters/appkit` and `adapters/lockfile` tests | Set by a test for the child process it starts. Never set by hand |

The two variables that make a test write turn a check into a write.
Setting either makes the test pass by definition: the file now says what the code does.
Use them only when you mean to record a new truth.
Read the `git diff` of the written file before anything else, and run the test again without the variable.
Writing the star table is its own procedure: [Update the star table](../../develop/test-msct/update-star-table/index.md).

No other test writes into the repository.
The tests that need files use `t.TempDir()`.

## What is not configuration

| Thing | Where it lives | Page |
|---|---|---|
| What the user chooses in the overlay: opacity, size, hotkeys, the pause after no EXP, the picked window, the selected area, item prices | `entity.Settings`, stored in `overlay.db` through `domain.Settings` | [Data model](../data-model/index.md), [Database](../database/index.md) |
| The thresholds the readers and trackers decide by | `domain.Rules`, in the code | [Tunables](../tunables/index.md) |
| The fonts, shapes and item tables | `assets/`, embedded in the binary | [Data model](../data-model/index.md) |
| The build: `GOOS=darwin`, cgo, the tasks | `Taskfile.yml` | [Set up your development environment](../../develop/set-up-development-environment/index.md), [Task targets](../task-targets/index.md) |

msct has no configuration file, and it makes no network calls, so there's nothing of that kind to configure.

## Related documentation

- [msct command-line options](../tools/msct-command/index.md): the flags of `msct` and where its output goes.
- [Development tools](../tools/_index.md): what each tool is for, with its flags and examples.
- [Headless output](../headless-output/index.md): the headless line, the summary line and the replay's extra lines.
- [Log messages](../log-messages/index.md): what the log writes at each level.
- [Debug a wrong or missing reading](../../troubleshoot/debug-wrong-reading/index.md): using the log level and the headless line.
- [Database](../database/index.md): the data folder and the stored keys.

## Source files

- `internal/config/config.go`
- `cmd/msct/main.go`
- `internal/engine/engine.go`: `engine.MinPause`
- `internal/core/domain/potionicon_golden_test.go`: `MSCT_WRITE_GOLDEN`
- `internal/core/domain/usetab_test.go`: `MSCT_WRITE_STARS`
- `testdata/golden/potion_icons.json`
- `assets/star_table.json`
