---
title: "Dependency rule"
linkTitle: "Dependency rule"
description: "The dependency rule of msct's hexagonal architecture: what each package may import, the five checks that task arch and tools/arch.sh run over go list, and how a violation is reported."
keywords:
  - msct
  - dependencies
  - imports
  - architecture
  - arch
weight: 300
---

# Dependency rule

This page lists what each package of msct may import, and the checks that enforce it.
`task arch` checks the rule in every phase.

## The rule

- `core/entity` and `core/valobj` import only the standard library.
- `internal/pixel` is a pure helper library outside the core.
  It imports only the standard library and `core/valobj` (the image types it operates on), and has no cgo.
- `core/domain` imports only the standard library, `ports`, `entity`, `valobj`, and `internal/pixel`, the one sibling package the core may use.
  There's no cgo anywhere in core.
- Adapters import `ports`, `core/entity`, and `core/valobj`.
  They may also import `internal/pixel` if they need image maths, and the shared plain Go of `internal/hotkeys` and `internal/windowmatch`.
  Nothing imports an adapter except `cmd/` and `tools/`.
- `internal/hotkeys`, `internal/windowmatch`, and `internal/platformrules` are plain Go that both systems share.
  They depend on no adapter, not on the overlay or the engine, not on Ebitengine, and not on cgo.

## The five checks

`task arch` (`tools/arch.sh`) turns the rule into five checks over `go list`.
It runs them once with `GOOS=darwin` and once with `GOOS=windows`.
The first three and the fifth check everything a package depends on (`-deps`), and the fourth checks what each package imports itself.

1. `./internal/core/...` lists no `internal/adapters`, `internal/overlay`, `internal/engine`, `ebiten`, or cgo (`C`, `runtime/cgo`).
   Outside the standard library, it lists only `internal/core/...`, `internal/ports`, and `internal/pixel`.
2. `core/entity` and `core/valobj` each list nothing outside the standard library but themselves.
   So neither lists `internal/ports`, and neither imports the other.
3. `internal/pixel` lists nothing outside the standard library but itself and `core/valobj`, and no cgo.
4. No package under `internal/` imports `internal/adapters/...`.
5. `./internal/hotkeys`, `./internal/windowmatch`, and `./internal/platformrules` each list no `internal/adapters`, `internal/overlay`, `internal/engine`, `ebiten`, or cgo.

The overlay doesn't import `core/domain`.
That's true of its imports: of msct's own packages, it imports only `core/entity`, `core/valobj`, `ports`, and `overlay/kit`.
But that isn't one of the five checks.

## tools/arch.sh

`tools/arch.sh` runs [the five checks](#the-five-checks), for `GOOS=darwin` and again for `GOOS=windows`.

```sh
task arch        # or: sh tools/arch.sh
```

```text
arch: ok (darwin, windows)
```

A violation prints a line starting `arch (darwin):` or `arch (windows):` that names the packages, and the script exits non-zero.
Run it after adding an import to anything under `internal/`.

It's a script and not a task body because Task reads `{{...}}` as its own template, and `go list -f` needs those braces.

## Related documentation

- [Architecture](../../how-msct-works/architecture/index.md): the hexagon and the composition root.
- [Project layout](../project-layout/index.md): where each package is.
- [Task targets](../task-targets/index.md): `task arch` among the other tasks.

## Source files

- `tools/arch.sh`
- `Taskfile.yml`: `task arch`
