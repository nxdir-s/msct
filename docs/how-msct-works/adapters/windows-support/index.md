---
title: "Windows support"
linkTitle: "Windows support"
description: "How msct runs on Windows: which adapter serves each port there and on macOS, how the per-system wiring and data folder work, and how task exe builds msct.exe with its icon and manifest."
keywords:
  - msct
  - windows
  - adapters
  - exe
  - manifest
weight: 500
---

# Windows support

The core, the engine, the overlay, and the API adapter are plain Go.
So msct on Windows is new adapters and their wiring, and nothing else changed in the core but one rule.
That rule is `Window.MaxTitleBar`, which is 0 through `internal/platformrules`, because the Windows frame is the client area.
Phases 17 to 24 of [the build plan](../../../plan.md) built it, and [the history](../../../history.md) says which phase built what.

## Adapters for each port

| Port | What it does | macOS | Windows |
|---|---|---|---|
| `ports.Windows` | list the windows, find the game's, one window's live bounds, say which application is in front, check the capture permission | [`quartz`](../macos-adapters/index.md#quartz) | [`win32`](../windows-adapters/index.md#win32): client areas in Ebitengine's points; `ScreenAccess` is always true |
| `ports.Capture` | a picture of one window alone, at the game's own pixels | [`screencapturekit`](../macos-adapters/index.md#screencapturekit) | [`gdi`](../windows-adapters/index.md#gdi): `PrintWindow` of the client area |
| `ports.TextRecognizer` | read the map name and the class from small pictures | [`vision`](../macos-adapters/index.md#vision) | [`winocr`](../windows-adapters/index.md#winocr): Windows.Media.Ocr over hand-bound WinRT |
| `ports.OverlayWindow` | keep msct's window above the game's, place it in global points, the activation policy | [`appkit`](../macos-adapters/index.md#appkit) | [`win32`](../windows-adapters/index.md#win32): the process's `GLFW30` window, `HWND_TOPMOST`, `WS_EX_TOOLWINDOW` |
| `ports.Clipboard` | copy a log line | [`appkit`](../macos-adapters/index.md#appkit) | [`win32`](../windows-adapters/index.md#win32): `CF_UNICODETEXT` |
| `ports.Opener` | show the data folder | [`appkit`](../macos-adapters/index.md#appkit) | [`win32`](../windows-adapters/index.md#win32): Explorer |
| the hotkeys | drive `ports.API` from global hotkeys while the game or msct is in front | [`carbon`](../macos-adapters/index.md#carbon) | [`winhotkey`](../windows-adapters/index.md#winhotkey): `RegisterHotKey` on a thread of its own |
| the single-instance lock | one copy per data folder | [`lockfile`](../portable-adapters/index.md#lockfile): `flock` | [`lockfile`](../portable-adapters/index.md#lockfile): `LockFileEx` |

## Wiring and the data folder

`ports.Database` (`adapters/sqlite`, pure Go), `adapters/replay`, and `adapters/textfile` run as they are.
The wiring is one file per system, `cmd/msct/platform_mac.go` and `platform_windows.go`.
Refer to [Per system](../../engine/index.md#per-system).

`tools/doctor` and `tools/capture` have a Windows side of their own.
Refer to [On Windows](../../../reference/tools/doctor-tool/index.md#on-windows).

On Windows, the data folder is `%AppData%\msct` (`os.UserConfigDir()`).

## The exe

`task exe` builds `build/msct.exe` on the Mac, for Windows on amd64.
It's a GUI program (`-H=windowsgui`), so it opens no console window.
[Console on Windows](../../engine/index.md#console-on-windows) says how a terminal still gets its output.

The icon, a version resource, and `packaging/windows/msct.exe.manifest` are linked in from a `.syso` that msct's own `tools/winres` writes.
`task exe` checks what's in the exe afterwards.
Refer to [Windows resource tool](../../../reference/tools/winres-tool/index.md).

The manifest does four things:

- It asks for per-monitor DPI awareness v2 (with `true/pm` before Windows 10 1607).
- It names Windows 10 and 11.
- It runs as the user who starts it (`asInvoker`).
- It uses Common Controls 6.

The same build runs in `.github/workflows/windows.yml`, which is started by hand.

## Related documentation

- [Windows adapters](../windows-adapters/index.md): how win32, gdi, winocr, and winhotkey work.
- [Unverified Windows assumptions](../unverified-windows-assumptions/index.md): what hasn't been checked on a Windows machine yet.
- [Build the Windows exe](../../../develop/build-windows-exe/index.md): the steps to build `msct.exe`.

## Source files

- `cmd/msct/platform_mac.go`
- `cmd/msct/platform_windows.go`
- `internal/platformrules/*.go`: `Window.MaxTitleBar`
- `internal/adapters/win32/*`
- `internal/adapters/gdi/*`
- `internal/adapters/winocr/*`
- `internal/adapters/winhotkey/*`
- `internal/adapters/lockfile/*`
- `packaging/windows/msct.exe.manifest`
- `tools/winres/*.go`
- `.github/workflows/windows.yml`
