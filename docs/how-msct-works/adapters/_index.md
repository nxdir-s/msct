---
title: "Adapters"
menuTitle: "Adapters"
description: "How msct's adapters connect the domain to macOS, Windows, and plain Go: every package under internal/adapters, platform pairs and shims, the owner's Mac measurements, and msct on Windows."
keywords:
  - msct
  - adapters
  - ports
  - macos
  - windows
weight: 1400
---

# Adapters

These pages cover every package under `internal/adapters`: the port it implements, the system call or library behind it, its files, which goroutine may call it, its errors, and how it's tested.
After them come the platform pair pattern and the shim, and what was measured on the owner's Mac.
The last pages cover msct on Windows: which adapter serves which port there, how the exe is built, and what hasn't been verified on a Windows machine yet.

| Page | What you get from it |
|---|---|
| [Platform pairs and shims](platform-pairs/index.md) | The macOS and Windows platform pairs and their build tags, the shim each macOS adapter owns, and the Linux vet |
| [macOS adapters](macos-adapters/index.md) | `quartz`, `screencapturekit`, `vision`, `appkit`, and `carbon`: the system calls behind them, threading, errors, and tests |
| [Windows adapters](windows-adapters/index.md) | `win32`, `gdi`, `winocr`, and `winhotkey` in pure Go: the system calls behind them, threading, errors, and tests |
| [Portable adapters](portable-adapters/index.md) | `lockfile`, `sqlite`, `replay`, `textfile`, `api`, and `watcher`, which run on every system |
| [Windows support](windows-support/index.md) | Which adapter serves each port on Windows and on macOS, the per-system wiring and data folder, and `task exe` |
| [Measurements on the owner's Mac](mac-measurements/index.md) | The figures the macOS adapters were built on, measured once with `tools/doctor` |
| [Unverified Windows assumptions](unverified-windows-assumptions/index.md) | What the Windows code assumes that nobody has checked on a Windows machine yet, and what will check it |

## Adapters and their ports

An adapter is `Adapter` and `NewAdapter` in `adapter.go`, with functional options.
Only `cmd/` and `tools/` import one, and `task arch` fails when anything under `internal/` does.
The method lists of the ports are in [Ports](../../reference/ports/index.md).
The shared typed errors (`*valobj.ErrNoWindow`, `*valobj.ErrTimeout`, `*valobj.ErrPlatform`, and the rest) are in [Errors](../../reference/errors/index.md).

```mermaid
flowchart LR
    OV["internal/overlay"] --> PAPI["ports.API"]
    CARBON["adapters/carbon"] --> PAPI
    WINHOTKEY["adapters/winhotkey"] --> PAPI
    PAPI -.-> AAPI["adapters/api"]
    AAPI --> PMB["ports.Mailbox"]
    PMB -.-> ENG["internal/engine"]
    ENG --> PWAT["ports.Watcher"]
    PWAT -.-> AWAT["adapters/watcher"]
    AWAT --> DOM["core/domain"]
    AAPI --> DOM
    ENG --> PCLK["ports.Clock"]
    OV --> POW["ports.OverlayWindow"]
    CARBON --> PWIN["ports.Windows"]
    WINHOTKEY --> PWIN
    DOM --> PWIN
    DOM --> PCAP["ports.Capture"]
    DOM --> PTXT["ports.TextRecognizer"]
    DOM --> PDB["ports.Database"]
    DOM --> PDESK["ports.Clipboard and ports.Opener"]
    PWIN -.-> QUARTZ["adapters/quartz"]
    PWIN -.-> WIN32["adapters/win32"]
    PWIN -.-> REPLAY["adapters/replay"]
    PCAP -.-> SCK["adapters/screencapturekit"]
    PCAP -.-> GDI["adapters/gdi"]
    GDI --> PWIN
    PCAP -.-> REPLAY
    PCLK -.-> REPLAY
    PCLK -.-> SYSCLK["engine.SystemClock"]
    PTXT -.-> VISION["adapters/vision"]
    PTXT -.-> WINOCR["adapters/winocr"]
    PTXT -.-> TEXTFILE["adapters/textfile"]
    PDB -.-> SQLITE["adapters/sqlite"]
    PDESK -.-> APPKIT["adapters/appkit"]
    POW -.-> APPKIT
    PDESK -.-> WIN32
    POW -.-> WIN32
```

A solid arrow is a call, and a dotted one means "is implemented by".
`adapters/lockfile` isn't in the picture, because it stands behind no port and only `cmd/msct` uses it.

## Related documentation

- [Engine and runtime](../engine/index.md): start-up order, the mailbox, the API adapter, and shutdown.
- [One look](../one-look/index.md): which window is the game, and what the domain does with a frame.
- [Overlay](../overlay/index.md): the caller of `ports.OverlayWindow`, and its side of the hotkeys.
- [Ports](../../reference/ports/index.md), [Errors](../../reference/errors/index.md), and [Database](../../reference/database/index.md).
- [Add a port and an adapter](../../develop/extend-msct/add-port-and-adapter/index.md).
- [Development tools](../../reference/tools/_index.md): `tools/doctor`, `tools/capture`, and `tools/replay`, which use these adapters directly.
- [Dependency rule](../../reference/dependency-rule/index.md) and [Threading model](../threading-model/index.md).
