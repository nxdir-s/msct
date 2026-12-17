---
title: "Windows resource tool"
menuTitle: "winres"
description: "The modes, flags, and output of tools/winres, msct's own tool that writes the icon, version, and manifest of msct.exe into a .ico or a .syso and checks them in a linked exe."
keywords:
  - msct
  - winres
  - windows
  - resources
weight: 800
---

# Windows resource tool

This page lists the modes and flags of `tools/winres` and what each mode writes or checks.
`tools/winres` is msct's own resource tool for the Windows exe, so that nothing downloaded is run to build it.

## Synopsis

```sh
GOOS=darwin go run ./tools/winres -ico OUT.ico PNG|DIR...
GOOS=darwin go run ./tools/winres -icon ICO|PNG|DIR -manifest FILE -version X.Y.Z -o OUT.syso
GOOS=darwin go run ./tools/winres -check EXE
```

## Flags

| Flag | Type | Default | Meaning |
|---|---|---|---|
| `-ico` | string | empty | Write a `.ico` here from the PNG files and folders given as arguments |
| `-icon` | string | empty | The icon to put in the `.syso`: a `.ico`, one PNG, or a folder of PNGs |
| `-manifest` | string | empty | The application manifest to put in the `.syso` |
| `-version` | string | empty | The version resource's version: one to four numbers of 0 to 65535 joined by dots, a leading `v` dropped (`0.9.0`) |
| `-o` | string | empty | The `.syso` to write; needs `-icon`, `-manifest` and `-version` |
| `-check` | string | empty | Read the icon, the version and the manifest out of a linked exe, print them, and fail when one is missing or malformed |

Exactly one of `-ico`, `-o` and `-check` is given.
Anything else prints the usage and exits with 2.
`task exe` passes `VERSION` (0.9.0 unless given) as `-version`.

## Modes

The tool has three modes:

- **`-ico OUT.ico PNG|DIR...`**: packs square PNGs of at most 256 px (files, or every `*.png` of a folder), one per size, into a `.ico`.
  Each picture stays a PNG, which Windows Vista and later read at every size.
  `task ico` renders the 16, 24 and 32 px pictures from `msct-small.svg` and the 48, 64, 128 and 256 px ones from `msct.svg`, as `task icon` does for the `.icns`.
- **`-icon ICO|PNG|DIR -manifest FILE -version X.Y.Z -o OUT.syso`**: writes a COFF object for amd64 with one `.rsrc` section.
  The section holds the pictures as `RT_ICON` 1 to n, the `RT_GROUP_ICON` 1 that lists them (the icon Explorer shows), an `RT_VERSION` 1, and the manifest as `RT_MANIFEST` 1, all in US English.
  The version resource has the fixed part (the version's one to four numbers) and the strings `FileDescription`, `FileVersion`, `InternalName`, `OriginalFilename`, `ProductName` and `ProductVersion`.
  It has no company and no copyright, because `LICENSE` names no holder.
  Each data entry's address gets an `IMAGE_REL_AMD64_ADDR32NB` relocation against the section's symbol, so the Go linker writes the section's address plus the offset (its `loadpe` and `addpersrc`).
  The manifest must be well-formed XML with an `<assembly>` root, or the tool refuses it: Windows won't start an exe whose manifest is broken.
- **`-check EXE`**: opens a linked exe with `debug/pe`, finds the resource directory, and walks it with code of its own (none of the writer's).
  It checks that the group icon's pictures are there at the sizes it lists, that the version block parses and has every string the `-o` mode writes, and that the manifest parses.
  It prints what it found, or fails.

## Example

`task exe` is what the tool is for.
After it, `-check` reads the resources back out of the exe:

```sh
task exe                                                      # what it is for
GOOS=darwin go run ./tools/winres -check build/msct.exe
```

```text
build/msct.exe: amd64, windows GUI
icon: 7 pictures, 16, 24, 32, 48, 64, 128, 256 px
version: 0.9.0.0
  FileDescription: msct
  FileVersion: 0.9.0
  InternalName: msct
  OriginalFilename: msct.exe
  ProductName: msct
  ProductVersion: 0.9.0
manifest: 1952 bytes, dpiAwareness PerMonitorV2
```

## How task exe uses it

- `task exe` puts the `.syso` at `cmd/msct/rsrc_windows_amd64.syso`, where only a Windows amd64 build of `cmd/msct` takes it.
- It builds with `-trimpath -ldflags -H=windowsgui`.
- It removes the `.syso` whether the build worked or not, and runs `-check`.
- The workflow does the same on the Windows runner.

> [!WARNING]
> A `.syso` left behind by an interrupted run is git-ignored.
> Delete it, or every Windows amd64 build of `cmd/msct` carries the old resources.

## Tests

The tests (`tools/winres/*_test.go`) work out the version block's and the resource tree's offsets by hand, and read the `.syso` back with `debug/pe`.
They also round-trip the `.ico`, and link a tiny Windows exe with the local toolchain to run `-check` on it.
That last test is skipped with `-short` or without a `go` command.

## Related documentation

- [Build the Windows exe](../../../develop/build-windows-exe/index.md): the `task exe` build that runs this tool.
- [Development tools](../_index.md): the other tools.

## Source files

- `tools/winres/*.go`
- `Taskfile.yml`: `task exe` and `task ico`
- `packaging/icon/msct-small.svg`
- `packaging/icon/msct.svg`
- `LICENSE`
