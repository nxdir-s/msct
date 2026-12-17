---
title: "Run the tests"
menuTitle: "Run the tests"
description: "How to run msct's Go tests: the whole suite with the race detector, one package or one test, a short run, the amd64 run under Rosetta, and the tests that run only on Windows."
keywords:
  - msct
  - testing
  - go test
  - race
  - rosetta
weight: 200
---

# Run the tests

Run the tests to learn whether a change keeps msct's readers, trackers, and adapters right.
You can run the whole suite, a part of it, or the whole suite as amd64, the way the Windows runner sees it.

## Run every test

To run every test, follow these steps:

1. At the repository root, run `task test`:

   ```sh
   task test                                                        # everything, with the race detector
   ```

`task test` is `GOOS=darwin go test -race -count=1 ./...`.
To run the whole done check, tests included, run `task check` instead:

```sh
task check                                                       # the whole done check, tests included
```

## Run part of the suite

To run part of the suite, follow these steps:

1. To run one package, give its path:

   ```sh
   GOOS=darwin go test -race -count=1 ./internal/core/domain        # one package
   ```

2. To run one test, give its name to `-run`, and add `-v`:

   ```sh
   GOOS=darwin go test -count=1 -v -run TestMesosBoxReadsTheRecordedScenes ./internal/core/domain
   ```

   `-v` matters for the reader tests: they log their counts (read right, declined, wrong) with `t.Logf`.

3. To leave out the tests that open a window or link an exe, add `-short`:

   ```sh
   GOOS=darwin go test -short ./...                                 # without the tests that open a window or link an exe
   ```

## Run the tests as amd64

`task test:amd64` (`GOOS=darwin GOARCH=amd64 go test -count=1 ./...`) runs the tests the way the Windows runner's CPU rounds floating point.

To run the tests as amd64, follow these steps:

1. Run `task test:amd64`:

   ```sh
   task test:amd64                                                  # everything as amd64, under Rosetta
   ```

Two tests know the difference:

- The quick-slot edge of `TestHUDEdgesHoldTheQuickSlots` has room for it.
- `TestReplayOfTwoMapsGivesTheHandWorkedLog` holds its text counts (`Text.Missed`, `Text.Added`) only on arm64, where the recorded answers were made.
  That's the `textfile` limit in [Portable adapters](../../../how-msct-works/adapters/portable-adapters/index.md#textfile).
  Its log holds on every CPU.

## Tests that run only on Windows

On Windows, the tests run in `.github/workflows/windows.yml`, by hand only, with cgo off.
Nothing Windows-only can run on the Mac.
A test under `//go:build windows`, such as `internal/platformrules`' `TestAdjustTakesNoTitleBar`, is only compiled there, by `GOOS=windows go vet ./...`.

- The lock tests of `adapters/lockfile` and `cmd/msct` (`unix || windows`) run on the Mac, and meet `LockFileEx` only on the runner.
- So do `cmd/msct`'s console tests (`console_test.go`, over a fake console).
- The runner adds `platform_windows_test.go`: every port of the Windows wiring is built, and the test's own streams are left alone.
- The runner also adds `tools/doctor`'s `smoke_windows_test.go`: a real picture of a test window through `win32` and `gdi` together, skipped without a desktop.

The workflow then builds `msct.exe` as `task exe` does, and runs `tools/winres -check` on it.

## Next steps

- [Test suites](../../../reference/test-suites/index.md): what each kind of test checks, and which tests skip themselves where.
- [Test data](../../../reference/test-data/index.md): the files under `testdata/`.
- [Task targets](../../../reference/task-targets/index.md): every task and the done check.
- [Test strategy](../test-strategy/index.md): parity, the race detector, and private frames.

## Source files

- `Taskfile.yml`: `test`, `test:amd64`, and `check`
- `.github/workflows/windows.yml`
- `internal/core/domain/desktop_dock_test.go`: `TestHUDEdgesHoldTheQuickSlots`
- `tools/replay/maps_test.go`: `TestReplayOfTwoMapsGivesTheHandWorkedLog`
- `internal/platformrules/adjust_windows_test.go`: `TestAdjustTakesNoTitleBar`
- `internal/adapters/lockfile/adapter_test.go`
- `cmd/msct/console_test.go`
- `cmd/msct/platform_windows_test.go`
- `tools/doctor/smoke_windows_test.go`
