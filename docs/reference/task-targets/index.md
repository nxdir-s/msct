---
title: "Task targets"
linkTitle: "Task targets"
description: "Every Task target in msct's Taskfile.yml, the command each one runs and what it builds or checks, together with the done check that every change to msct must pass before it's finished."
keywords:
  - msct
  - task
  - taskfile
  - build
  - checks
weight: 1400
---

# Task targets

This page lists the targets of msct's `Taskfile.yml` and the done check that a change must pass.
The build tool is [Task](https://taskfile.dev), and `task` alone lists the tasks.

Building needs Go 1.27 (with the Xcode command line tools, for cgo), macOS 14 or later, and [Task](https://taskfile.dev).
Every `go` command runs with `GOOS=darwin`, which `Taskfile.yml` does for you.
[Set up your development environment](../../develop/set-up-development-environment/index.md) says why.

## Tasks

| Task | What it runs | What it's for |
|---|---|---|
| `task build` | `GOOS=darwin go build ./...` | Compile everything |
| `task test` | `GOOS=darwin go test -race -count=1 ./...` | Tests, with the race detector |
| `task vet` | `GOOS=darwin go vet ./...` | go vet |
| `task fmt` | `gofmt -l .`, and fails when it lists a file | Fails if a file isn't gofmt-formatted |
| `task arch` | `sh tools/arch.sh` | The dependency rule, for macOS and Windows; refer to [Dependency rule](../dependency-rule/index.md) |
| `task vet:linux` | `GOOS=linux go vet ./...` | The stub side of every macOS platform pair |
| `task build:windows` | `GOOS=windows GOARCH=amd64 go build ./...` | The Windows side, built |
| `task vet:windows` | `GOOS=windows go vet ./...`, for amd64 and arm64 | The Windows side, vetted |
| `task test:amd64` | `GOOS=darwin GOARCH=amd64 go test -count=1 ./...`, under Rosetta | The tests as amd64 |
| `task check` | All of the tasks in this table but `run`, `app`, `icon`, `exe`, `ico`, `docs` and `docs:build` | The done check: also the Linux and Windows cross vets and the amd64 tests |
| `task run` | `GOOS=darwin go run ./cmd/msct` | Start msct |
| `task app` | Builds `build/msct.app`, signed ad hoc (`task app VERSION=1.2.3` sets the version) | The app bundle |
| `task icon` | Renders `packaging/icon/AppIcon.icns` from the SVGs beside it | The app icon; needs `rsvg-convert` |
| `task exe` | Builds `build/msct.exe` for Windows on amd64, with no console window, the icon, the version (`task exe VERSION=1.2.3`) and the manifest, and checks them in the exe | Its resources are written by `tools/winres` |
| `task ico` | Renders `packaging/icon/msct.ico`, the Windows icon, from the same SVGs | Needs `rsvg-convert` |
| `task docs` | `hugo server --source site`, with live reload | Preview the documentation site at `http://localhost:1313/msct/`; needs Hugo 0.172.3 or later, refer to [Preview the documentation site](../../develop/preview-documentation-site/index.md) |
| `task docs:build` | `hugo --source site --minify`, into `site/public/` (git-ignored) | Build the documentation site; fails on a broken link between pages; needs Hugo 0.172.3 or later |

## Done check

A change is done when `task check` passes.
It runs, in order:

```sh
task build && task vet && task test && task fmt && task arch
GOOS=linux go vet ./...
GOOS=windows GOARCH=amd64 go build ./... && GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=arm64 go vet ./...
GOOS=darwin GOARCH=amd64 go test -count=1 ./...
```

- The Linux vet compiles the other side of every macOS platform pair (the files under `//go:build !darwin || !cgo`), which none of the first five ever builds.
- The Windows build and vets compile the Windows side (`//go:build windows`).
- The amd64 run rounds floating point as the Windows runner does.

A function added to `x.go` without its twin in `x_other.go` fails here and nowhere else.
Refer to [Code conventions](../../develop/conventions/index.md).

`task test` opens two small windows for a few seconds when it runs in a login session.
It takes a picture of a window (saving nothing) when the terminal has the Screen Recording permission.
What's skipped where, and why, is in [Test suites](../test-suites/index.md).

## Related documentation

- [msct documentation](../../_index.md): the index of the developer documentation.
- [Set up your development environment](../../develop/set-up-development-environment/index.md): from a fresh clone to a first run.
- [Make your first verified change](../../develop/make-first-change/index.md): a first change that has passed every check.
- [Development tools](../tools/_index.md): `msct -headless` and the tools that look at the game, read a picture, replay a session, and take pictures of the overlay.

## Source files

- `Taskfile.yml`
- `tools/arch.sh`
- `site/hugo.toml`: the site that `task docs` and `task docs:build` build
- `go.mod`
