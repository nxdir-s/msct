---
title: "Unverified Windows assumptions"
menuTitle: "Unverified on Windows"
description: "The assumptions msct's Windows code makes that nobody has checked on a Windows machine yet, from PrintWindow and hotkeys to OCR, the console, the lock, and the exe, and what will check each one."
keywords:
  - msct
  - windows
  - verification
  - assumptions
weight: 700
---

# Unverified Windows assumptions

Nobody has run msct on Windows yet.
Everything Windows-specific was cross-compiled and vetted from the Mac, and the Windows-only tests run only in the workflow, which is started by hand.
This page lists each assumption the code makes; each is an assumption until the workflow or the owner's run on Windows (with `tools/doctor` first) says otherwise.
They sit beside [Measurements on the owner's Mac](../mac-measurements/index.md), which has no Windows counterpart yet.

## Assumptions

| What | What the code assumes | What checks it |
|---|---|---|
| `PrintWindow` on the game | `PW_CLIENTONLY\|PW_RENDERFULLCONTENT` gives a live picture of the game's client area, also while another window is in front. A DirectX game may give a black or a stale picture instead; then Phase 25 ([the build plan](../../../plan.md)) brings Windows.Graphics.Capture | `tools/doctor` on Windows with the game open: its two PNGs |
| The game's window and owner | the owner is the game's `FileDescription` (else its file name, else, when the process cannot be opened, the window's class), and the client area is one of the `Window.Resolutions` | `tools/doctor`'s window list and candidates |
| Hotkeys against the game | `RegisterHotKey` presses arrive while the game is in front. A game reading the keyboard through DirectInput or raw input (`RIDEV_NOHOTKEYS`) may keep them from msct. A game run as administrator is untried too: whether the hotkeys arrive while it is in front, and whether a msct that is not elevated can open its process (the owner) and picture its window | the owner, pressing a hotkey with the game in front |
| No taskbar button | `RunGameOptions.SkipTaskbar` at start and `WS_EX_TOOLWINDOW` (with `WS_EX_APPWINDOW` cleared) keep the button away across a hide and a show | the owner, with `-accessory`, docking and undocking |
| OpenGL 3.2 | a transparent Ebitengine window opens on OpenGL 3.2. The CI runner has no GPU driver (the overlay's smoke test skips there), and Windows on arm64 has OpenGL only through a compatibility layer | the owner's machine; arm64 is vetted, never built into an exe |
| The text | an en-US OCR language is installed (on the runner and on the player's Windows; the reading tests skip without one), and Windows.Media.Ocr reads the domain's 36 to 60 px lines as well as Vision does on the Mac | the workflow's `winocr` tests, then `tools/doctor` and a session on Windows |
| `winocr`'s bindings | the IIDs and vtable slots marked `UNVERIFIED` in `internal/adapters/winocr/com.go` (four IIDs, the method order of six interfaces) match the Windows SDK headers ([winocr](../windows-adapters/index.md#winocr)) | `TestTheFactoriesAreThere` and `TestTheSlotsAnswerWhatTheyShould` in the workflow; the reading tests for the rest |
| Placement across displays | points are each display's origin in pixels plus pixels over its scale; a window moved onto a display of another scale lands where `Place` put it, after one retry | the owner, with displays of mixed DPI |
| The console | `AttachConsole(ATTACH_PARENT_PROCESS)` and `CONOUT$` give a GUI `msct.exe` started from a terminal its output, with edge cases untried: one stream redirected and the other not, `> NUL`, a terminal closed meanwhile, Windows Terminal against the old console host | the owner, from cmd.exe and PowerShell |
| The lock | `LockFileEx` on one byte at offset 2^62 works on the file system that holds `%AppData%`, and a second copy can still read the process id | `lockfile`'s tests in the workflow (NTFS); other file systems untried |
| The exe itself | Windows starts `msct.exe` with its manifest (a mistake in it is a side-by-side error before `main`), Explorer shows the icon, and Properties shows the version. `tools/winres -check` reads all three back on the Mac, but no Windows loader has read them | the workflow's exe step builds it; only a start on Windows proves it |

## Related documentation

- [Windows support](../windows-support/index.md): which adapter serves which port on Windows, and how the exe is built.
- [Windows adapters](../windows-adapters/index.md): the code each assumption belongs to.

## Source files

- `internal/adapters/gdi/shooter_windows.go`: `PrintWindow`
- `internal/adapters/win32/*.go`: the owner, the taskbar style, and `Place`
- `internal/adapters/winhotkey/*.go`: `RegisterHotKey`
- `internal/adapters/winocr/com.go`: the `UNVERIFIED` IIDs and slots
- `internal/adapters/lockfile/lock_windows.go`: `LockFileEx`
- `cmd/msct/console_windows.go`: `AttachConsole`
- `tools/doctor/*.go`
- `tools/winres/*.go`: `-check`
- `.github/workflows/windows.yml`
