---
title: "Pixel image maths"
linkTitle: "Pixel"
description: "How msct's pure image maths package works: what it may import, the image types it reads, why every operation copies OpenCV down to its rounding, how the goldens check that, and work buffers."
keywords:
  - msct
  - pixel
  - opencv
  - parity
  - images
weight: 1000
---

# Pixel image maths

`internal/pixel` is the image maths every reader stands on: colour conversion, connected components, resizing, blurring, and template sums.
This page explains what the package may import, the image types it works on, and why each operation copies OpenCV down to its rounding.
It also covers how that's checked, and how a reader keeps its working memory between looks.

Every operation, with the reader that uses it, is listed in [Pixel operations](../../reference/pixel-operations/index.md).
To add one, refer to [Add a pixel operation](../../develop/extend-msct/add-pixel-operation/index.md).

## What it is and what it may import

`pixel` is a pure helper library outside the core.
It has no I/O and no cgo, and it keeps nothing between calls except in what a caller holds (an `HSVTable`, a `Work`).
It imports only the standard library and `core/valobj`, whose image types it works on.
`core/domain` is its main user, and it's the one sibling package the core may import.
An adapter may use it too.

`task arch` (`tools/arch.sh`) holds that rule with two checks on `GOOS=darwin go list -deps ./internal/pixel`:

- Nothing outside the standard library but the package itself and `core/valobj`.
- No cgo.
  cgo is looked for as `C` and as `runtime/cgo`.
  It's the second that can match, because `go list -deps` never prints the pseudo-package `C`.

It lives outside the core because it isn't a rule of the game: it knows nothing of EXP bars or mesos.
Keeping it pure is what lets every reader be tested on a plain picture, on any system, with no framework behind it.

## Image types

All three are in `internal/core/valobj/image.go`, with rows from the top left.

| Type | Pixels | Where the pixel at (x, y) is |
|---|---|---|
| `valobj.Frame` | 8-bit B, G, R, A in sRGB, with `Scale`, the frame pixels per point | `Pix[y*Stride+x*4]` |
| `valobj.Gray` | 8-bit, one channel: grey levels, masks, HSV planes | `Pix[y*Stride+x]` |
| `valobj.Plane` | `float32`, one channel: brightness, drawings, correlation | `Pix[y*Stride+x]` |

`Stride` is the distance from one row to the next, and it may be larger than the width.
That's what makes `View` free: a part of a frame is a `Frame` that shares the pixels, with the parent's stride.
So an operation reads through `Stride` and never assumes packed rows (`TestBoxBlurReadsARowStrideLargerThanTheWidth` holds that for `BoxBlur`).

Areas are `valobj.Rect`.
An operation that reads an area of a frame clips it to the picture (`Clip`).
Where the area must lie inside and doesn't, the operation answers false instead (`View`, `Thin`, `Repeated`).

## Parity with OpenCV

Every operation follows its OpenCV 4 routine, down to the fixed-point steps where it has any, rather than being merely correct.

### Why parity matters

The reference is a Python program, and its readers call OpenCV and numpy.
Their thresholds were tuned on OpenCV's numbers.
A threshold such as `Rules.Finder.GreenMinSat` (a saturation of 90) means something only if msct's saturation is OpenCV's.
A tie between two blobs breaks the same way only if they're numbered the same way.

### How parity is checked

Dev-only Python scripts under `tools/parity` call `cv2` and `numpy` directly on inputs they make themselves.
They write the inputs and OpenCV's own outputs into `testdata/golden`.
The Go tests read them and state how far from them each operation may be, and why.

The data was made with OpenCV 4.12.0 and numpy 2.5.5 on macOS arm64, and each `manifest.json` records the versions.
The Go tests need no Python, because the golden files are checked in.

| Golden folder | Cases | Written by | Read by |
|---|---|---|---|
| `testdata/golden/pixel` | 75 | `pixel_goldens.py` | `golden_test.go` |
| `testdata/golden/shape` | 46 | `shape_goldens.py` | `morph_test.go` |
| `testdata/golden/glyph` | 25 | `glyph_goldens.py` | `match_test.go` |

An array is a raw little-endian file (`.u8`, `.i32`, `.f32`), rows first.
`manifest.json` gives each case's operation, parameters, and arrays.

| Test | Operation | Tolerance |
|---|---|---|
| `TestHSVMatchesOpenCV` | `HSVTable.HSV` | hue and value exact; saturation within 1, for under 1% of the pixels |
| `TestLabel8MatchesOpenCV` | `Label8` | exact, the order of the labels included |
| `TestSampleGridMatchesOpenCV` | `SampleGrid` | 1e-6 |
| `TestGaussianBlurMatchesOpenCV` | `GaussianBlur` | 2e-6 |
| `TestGaussianBlurFrameMatchesOpenCV` | `GaussianBlurFrame` | exact |
| `TestResizeAreaMatchesOpenCV` | `ResizeArea` | within 1 of 255, for under 0.5% of the values; exact for 1/2 and 1/4 |
| `TestResizeAreaPlaneMatchesOpenCV` | `ResizeAreaPlane` | 1e-6 |
| `TestResizeLinearMatchesOpenCV` | `ResizeLinear` | exact |
| `TestResizeCubicPlaneMatchesOpenCV` | `ResizeCubicPlane` | 2e-6 |
| `TestUnitAndDotMatchNumpy` | `Unit`, `Dot` | 1e-6 |
| `TestBoxBlurAndContrastMatchOpenCV` | `BoxBlur`, `Contrast` | exact |
| `TestShareLevelMatchesOpenCVsHistogram` | `ShareLevel` | exact |
| `TestCloseMatchesOpenCV` | `Close` | exact |
| `TestPercentileMatchesNumpy` | `Percentile` | 1e-4 |
| `TestDrawScaledMatchesOpenCVsWarpAffine` | `DrawScaled` | 1e-6 |
| `TestResizeAreaAnyMatchesOpenCV` | `ResizeAreaAny` | 1e-6 |
| `TestGrayOfAndResizeAreaGrayMatchOpenCV` | `GrayOf`, `ResizeAreaGray` | grey exact; the resize within 1 |
| `TestDilateEllipseMatchesOpenCV` | `DilateEllipse` | exact |
| `TestShrinkPlaneMatchesOpenCV` | `ShrinkPlane` | 1e-3 |
| `TestTemplateSumsMatchOpenCV` | `CrossCorr`, `SquareDiff` | 1e-3 |
| `TestGaussianBlurOpenMatchesOpenCV` | `GaussianBlurOpen` | 1e-3 |

`ResizeAreaFrame` is held by `TestResizeAreaFrameIsOpenCVs` against values OpenCV gave for a 3 x 2 picture, written out in the test itself.

`testdata/golden/pixel/README.md` has the exact OpenCV call of every case.
For how the tests are laid out as a whole, refer to [Test msct](../../develop/test-msct/_index.md).
For how the scripts are run, refer to [`tools/parity/README.md`](../../../tools/parity/README.md).

### Where the tolerances come from

The float tolerances are `float32` rounding in a weighted sum: the additions come in another order.
What works in whole numbers in OpenCV is exact here.

`CrossCorr` and `SquareDiff` are the plain sums where OpenCV goes through a Fourier transform, so they agree to rounding only.
The readers pick the best place from them and then fit it exactly.

Two differences aren't rounding.
Both come from the build of OpenCV the goldens were made with, not from the routine:

- **Saturation**: `pixel` is OpenCV's portable 8-bit routine (two division tables in 12-bit fixed point).
  The arm64 build hands the conversion to another routine that takes 1/value in `float32`.
  Its saturation is one lower for a few pixels in a thousand.
  Hue and value agree everywhere.
  A pixel whose saturation sits right on one of the EXP finder's thresholds (`GreenMinSat`, 90, and `WhiteMaxSat`, 70) can therefore fall on the other side here than under that build.
- **Area resize**: for factors that aren't whole, OpenCV sums `float32` shares, and the arm64 build fuses the multiply and the add into one rounding where `pixel` rounds twice.
  The sums differ in the last bit, which now and then lands on the other side of a half.

## Work buffers and allocation

A reader that goes over a whole window every few seconds makes masks as large as the picture it searches.
Making them anew at every look would be work for the garbage collector and nothing else.
So the package offers each such result in memory the caller keeps:

- **`GrayIn`, `PlaneIn`, `FrameIn`**: make a zeroed picture in the slice handed in when it's large enough, and in new memory otherwise.
  The functions ending in `Into` (`GrayOfInto`, `ShrinkPlaneInto`, `ResizeAreaInto`) write their result that way.
- **`pixel.Work`** (`work.go`): the working memory of `Label8` and `Close`.
  It holds the labels, the stack, and the blobs of one, and the three masks of the other.
  Once it's large enough, a call allocates nothing.

A caller keeps the result's `Pix` and hands it back next time, as `ExpFinder` does:

```go
green, white := pixel.GrayIn(f.green, area.W, area.H), pixel.GrayIn(f.white, area.W, area.H)
f.green, f.white = green.Pix, white.Pix
// ... the two masks are filled ...
greens := f.greenWork.Label8(green)
wblobs := f.whiteWork.Label8(white).Blobs
```

Two rules come with it:

- **A result lives until the next call of the same method**: the `Components` of `Work.Label8` are overwritten by the next `Label8` on that `Work`, and the picture of `Work.Close` by the next `Close`.
  That's why `ExpFinder` holds two: it needs the green and the white blobs at the same time.
- **A `Work` belongs to one goroutine**, and so does the reader that holds it.
  In msct, that's the engine goroutine.

The answers don't change with the memory: the package functions `Label8` and `Close` are the `Work` methods on fresh memory.
`TestWorkIsThePlainLabellingAndClosing` compares the two to the bit on 600 random masks, with one `Work` reused across all of them.
The closing visits only the set pixels, so a mask of a few specks over a large picture costs its specks.

## Related documentation

- [Pixel operations](../../reference/pixel-operations/index.md): every operation, file by file, with the reader that uses it.
- [Add a pixel operation](../../develop/extend-msct/add-pixel-operation/index.md): the steps from the OpenCV call to the golden test.
- [One look](../one-look/index.md): how the readers that use these operations fit together.
- [EXP line](../exp-line/index.md), [Mesos](../mesos/index.md), [Map name and class](../map-name-and-class/index.md), and [Party and items](../party-and-items/index.md): the readers themselves.
- [Test msct](../../develop/test-msct/_index.md) and [Add test data](../../develop/test-msct/add-test-data/index.md).
- [Code conventions](../../develop/conventions/index.md): the rules every package follows.
- [Dependency rule](../../reference/dependency-rule/index.md): the dependency rule in full.
- [`tools/parity/README.md`](../../../tools/parity/README.md) and [`testdata/golden/pixel/README.md`](../../../testdata/golden/pixel/README.md) in the repository.

## Source files

- `internal/pixel/*.go`: `GrayIn`, `PlaneIn`, `FrameIn`, `View`, and the tests
- `internal/pixel/doc.go`: the package comment
- `internal/pixel/work.go`: `Work`
- `internal/pixel/golden_test.go`, `internal/pixel/morph_test.go`, and `internal/pixel/match_test.go`: the parity tests
- `internal/core/valobj/image.go`: `Frame`, `Gray`, `Plane`, and `Rect`
- `testdata/golden/pixel`
- `testdata/golden/shape`
- `testdata/golden/glyph`
- `tools/arch.sh`
