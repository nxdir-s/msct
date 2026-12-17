---
title: "Platform pairs and shims"
menuTitle: "Platform pairs"
description: "How msct keeps its platform code buildable everywhere: the macOS and Windows platform pairs and their build tags, the shim each macOS adapter owns, and why the Linux vet has to pass."
keywords:
  - msct
  - build tags
  - cgo
  - shim
  - adapters
weight: 100
---

# Platform pairs and shims

msct must build where there's no macOS and no cgo.
The owner's Go env file pins `GOOS=linux`, and cross-compiling switches cgo off; that build has to compile all the same.
This page explains the pattern that makes it work, and the shim behind each macOS adapter.

## The macOS pair

Every piece of platform code is a *platform pair*:

- **`x.go`**: with `//go:build darwin && cgo`, the real thing.
- **`x_other.go`**: with `//go:build !darwin || !cgo`, the same unexported functions, each returning `*valobj.ErrUnsupported`.

`adapter.go` has no build tag.
It holds the `Adapter`, its options, and everything that's plain Go, and calls the functions the pair defines.

From `adapters/quartz`, the macOS side in `windows.go`:

```go
//go:build darwin && cgo

func windowBounds(id uint32) (*entity.Window, error) {
	var w C.msct_window

	switch C.msct_window_bounds(C.uint32_t(id), &w) {
	case 1:
	case 0:
		return nil, &valobj.ErrNoWindow{}
	default:
		return nil, &valobj.ErrPlatform{Op: "window bounds"}
	}
	// ... the C struct becomes an entity.Window ...
}
```

The other side, in `windows_other.go`:

```go
//go:build !darwin || !cgo

func windowBounds(uint32) (*entity.Window, error) {
	return nil, &valobj.ErrUnsupported{Feature: "window bounds"}
}
```

Each adapter's pair:

| Adapter | macOS side | Other side |
|---|---|---|
| `quartz` | `windows.go` | `windows_other.go` |
| `screencapturekit` | `capture.go` | `capture_other.go` |
| `vision` | `read.go` | `read_other.go` |
| `appkit` | `window.go`, `desktop.go` | `window_other.go`, `desktop_other.go` |
| `carbon` | `hotkeys_darwin.go` | `hotkeys_other.go` |
| `lockfile` | `lock_unix.go` (`unix`) | `lock_windows.go` (`windows`), `lock_other.go` (`!unix && !windows`) |
| `win32` | none (Windows only: `desktop_windows.go`, `overlay_windows.go`, `windows`) | `desktop_other.go`, `overlay_other.go` (`!windows`) |
| `gdi` | none (Windows only: `shooter_windows.go`, `windows`) | `shooter_other.go` (`!windows`) |
| `winhotkey` | none (Windows only: `hotkeys_windows.go`, `windows`) | `hotkeys_other.go` (`!windows`) |
| `winocr` | none (Windows only: `system_windows.go`, `windows`) | `system_other.go` (`!windows`) |

## The Windows side

From Phase 17, a Windows adapter is pure Go, with no cgo.
Its pair is `x_windows.go` with `//go:build windows`, and `x_other.go` with `//go:build !windows`, returning `*valobj.ErrUnsupported`.
The decisions live in untagged Go behind a small interface, and are tested on the Mac with fakes.

The plain Go that both systems share isn't in an adapter at all:

- **`internal/hotkeys`**: the hotkeys' gate and actions.
- **`internal/windowmatch`**: the game window rule.
- **`internal/platformrules`**: the domain's rules for the system, a pair of its own: `adjust_windows.go` and `adjust_other.go`.

`cmd/msct` builds the system's ports in `platform_mac.go` (`!windows`) and `platform_windows.go` (`windows`, since Phase 23).

## The shim

Each macOS adapter owns its own `shim_darwin.h` and `shim_darwin.m`; none is shared.

- **The header**: the C face.
  It holds plain C types, a status enum, a struct for the answer, and a comment per function that says who frees what.
- **The `.m` file**: the Objective-C that calls the framework.
- **The Go file of the pair**: names the frameworks (`#cgo LDFLAGS: -framework ...`) and switches ARC on (`#cgo CFLAGS: -fobjc-arc`).

A shim returns a status and data, never an error object.
The Go side turns the status into a typed error, which keeps the Objective-C small and puts the decisions where the tests can reach them.

## Why `GOOS=linux go vet ./...` must pass

It's the only check that compiles the other side of every macOS pair.
`GOOS=windows go vet ./...`, also part of `task check`, compiles the Windows side.
A function added to `x.go` and forgotten in `x_other.go` builds on the Mac, and only this check catches it.

The stub sides have tests of their own under the same build tag, which the vet compiles too:

- `TestEveryCallIsUnsupportedHere` in `quartz`, `appkit`, and `win32`.
- `TestWindowIsUnsupportedHere` in `screencapturekit` and `gdi`.
- `TestReadLinesIsUnsupportedHere` in `vision` and `winocr`.
- `TestStartIsUnsupportedHere` in `winhotkey`.

## Related documentation

- [macOS adapters](../macos-adapters/index.md): the adapters behind the macOS pairs.
- [Windows adapters](../windows-adapters/index.md): the adapters behind the Windows pairs.
- [Portable adapters](../portable-adapters/index.md): the lockfile's three sides and the adapters with no pair.

## Source files

- `internal/adapters/quartz/windows.go`: `windowBounds`
- `internal/adapters/quartz/windows_other.go`: `windowBounds`
- `internal/adapters/*/shim_darwin.h`
- `internal/adapters/*/shim_darwin.m`
- `internal/adapters/*/*_other.go`
- `internal/adapters/*/*_windows.go`
- `internal/adapters/carbon/hotkeys_darwin.go`
- `internal/adapters/lockfile/lock_*.go`
- `internal/hotkeys/*.go`
- `internal/windowmatch/*.go`
- `internal/platformrules/adjust_*.go`
- `cmd/msct/platform_mac.go`
- `cmd/msct/platform_windows.go`
