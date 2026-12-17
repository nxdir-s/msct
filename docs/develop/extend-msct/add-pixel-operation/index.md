---
title: "Add a pixel operation"
menuTitle: "Add a pixel operation"
description: "How to add an image operation to msct's internal/pixel package: copy the exact OpenCV or numpy call, write golden cases with tools/parity, test against them, and keep the dependency rule."
keywords:
  - msct
  - pixel
  - opencv
  - parity
weight: 700
---

# Add a pixel operation

Follow this task when a reader needs an image operation that `internal/pixel` doesn't have yet.
Each operation copies OpenCV down to its rounding, so the steps start from the call it copies.

## Before you begin

- [Pixel image maths](../../../how-msct-works/pixel/index.md): why each operation copies OpenCV, and how that's checked.
- [Pixel operations](../../../reference/pixel-operations/index.md): every operation there is, with the reader that uses it.

## Add the operation

To add a pixel operation, follow these steps:

1. **Find the exact OpenCV or numpy call** the reader needs, with its flags and border mode.
   The parameters matter: `INTER_AREA` and `INTER_LINEAR` are different routines.
2. **Write it in the file it belongs to**, as a pure function over `valobj.Gray`, `Plane`, or `Frame`, reading through `Stride`.
   Follow OpenCV's own arithmetic where it's fixed point.
   The doc comment names the call it reproduces and the reader that needs it.
3. **Add cases to a script under `tools/parity`** and run it to write the golden files.
   The script calls OpenCV on inputs it makes itself.
   `tools/parity/README.md` says how to run it.
   Also refer to [Add test data](../../test-msct/add-test-data/index.md).
4. **Write the Go test** that reads the cases and states its tolerance, with the reason in a comment.
   It's exact for whole-number arithmetic, and a few `float32` roundings for sums.
5. **Offer an `Into` form** only when a reader calls it on large pictures at every look.
6. **Run `task arch`.**
   A new import outside the standard library and `core/valobj` fails it.

## Next steps

- [Pixel image maths](../../../how-msct-works/pixel/index.md): how a reader keeps its working memory between looks.
- [Pixel operations](../../../reference/pixel-operations/index.md): every operation, with the reader that uses it.
- [Add test data](../../test-msct/add-test-data/index.md): the golden files and `tools/parity`.

## Source files

- `internal/pixel/*.go`
- `internal/core/valobj/image.go`: `Gray`, `Plane`, `Frame`
- `testdata/golden/pixel`
- `tools/arch.sh`
