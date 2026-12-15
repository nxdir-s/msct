# Pixel: the image maths under the readers

`internal/pixel` is the image maths every reader stands on: colour conversion, connected
components, resizing, blurring, template sums. This page lists every operation with the reader
that uses it, explains why each one copies OpenCV down to its rounding, how that is checked,
how a reader keeps its working memory between looks, and how to add an operation.

Source: `internal/pixel/*.go` (`blur.go`, `components.go`, `hsv.go`, `image.go`, `match.go`,
`morph.go`, `resize.go`, `resize_grow.go`, `sample.go`, `unit.go`, `work.go`, `doc.go` and the
tests), `internal/core/valobj/image.go`, `testdata/golden/pixel`, `testdata/golden/shape`,
`testdata/golden/glyph`, `tools/arch.sh`.

## What it is, and what it may import

`pixel` is a pure helper library **outside the core**: no I/O, no cgo, and nothing kept between
calls except in what a caller holds (an `HSVTable`, a `Work`). It imports only the standard
library and `core/valobj`, whose image types it works on. `core/domain` is its main user, and
it is the one sibling package the core may import; an adapter may use it too.

`task arch` (`tools/arch.sh`) holds that rule with two checks on `GOOS=darwin go list -deps
./internal/pixel`: nothing outside the standard library but the package itself and
`core/valobj`, and no cgo. cgo is looked for as `C` and as `runtime/cgo`; it is the second
that can match, because `go list -deps` never prints the pseudo-package `C`.

It lives outside the core because it is not a rule of the game: it knows nothing of EXP bars
or mesos. Keeping it pure is what lets every reader be tested on a plain picture, on any
system, with no framework behind it.

## The image types

All three are in `internal/core/valobj/image.go`, rows from the top left.

| Type | Pixels | Where the pixel at (x, y) is |
|---|---|---|
| `valobj.Frame` | 8-bit B, G, R, A in sRGB, with `Scale`, the frame pixels per point | `Pix[y*Stride+x*4]` |
| `valobj.Gray` | 8-bit, one channel: grey levels, masks, HSV planes | `Pix[y*Stride+x]` |
| `valobj.Plane` | `float32`, one channel: brightness, drawings, correlation | `Pix[y*Stride+x]` |

`Stride` is the distance from one row to the next and may be larger than the width. That is
what makes `View` free: a part of a frame is a `Frame` that shares the pixels, with the parent's
stride. So an operation reads through `Stride` and never assumes packed rows
(`TestBoxBlurReadsARowStrideLargerThanTheWidth` holds that for `BoxBlur`). Areas are
`valobj.Rect`; an operation that reads an area of a frame clips it to the picture (`Clip`), or
answers false when the area must lie inside and does not (`View`, `Thin`, `Repeated`).

## The operations, file by file

"Used by" names the reader in `core/domain` that calls the function. Where a function has an
OpenCV call it reproduces, the call is given.

### image.go: making, cutting and thinning pictures

| Function | What it does | Used by |
|---|---|---|
| `NewGray`, `NewPlane`, `NewFrame` | a black picture, a plane of zeros, a transparent frame | most readers |
| `GrayIn`, `PlaneIn`, `FrameIn` | the same, in memory handed in when it is large enough | `ExpFinder`, `PartyBars`, `MapName`; the `Into` functions |
| `Clip` | the part of a rect inside a picture | most readers |
| `View` | a part of a frame that shares its pixels, nothing copied | `Screen`, `ClientArea`, `MesosBox`, `UseTab` |
| `Copy` | a frame with its own pixels, rows packed | `Screen`, `UseTab` |
| `Repeated` | is every pixel of an area repeated n times across and down | `ClientArea.Repeat`, `MesosBox` |
| `Thin` | every n-th pixel of an area: a repeated picture at its own size | `Thinned`, `MesosBox` |

`Repeated` looks at one row of blocks in sixteen first: a picture that is not repeated is
nearly always told by those, at a sixteenth of the cost.

### hsv.go: colour

| Function | What it does | Used by |
|---|---|---|
| `NewHSVTable` | the two division tables of OpenCV's 8-bit BGR to HSV; build once and keep | every reader that tells a colour |
| `HSVTable.Of` | one colour as hue 0..179, saturation and value 0..255 | `ExpFinder`, `MapName`, `MesosBox` and its money windows, the icon prints |
| `HSVTable.HSV` | an area as three planes, `cv2.cvtColor(bgr, COLOR_BGR2HSV)` | `LevelBadge`, the text lines of `MapName` and `JobName` |
| `Value` | the brightest of blue, green and red: HSV's value plane alone | `ExpShape` |

### components.go and work.go: connected components

| Function | What it does | Used by |
|---|---|---|
| `Label8` | 8-connected components with box and area, `cv2.connectedComponentsWithStats(mask, connectivity=8)` | `ExpShape`, `LevelBadge`, `MapName`, `JobName` |
| `Work.Label8`, `Work.Close` | the same answers in memory the caller keeps | `ExpFinder`, `MapName`, `PartyBars`, `MesosBox.Window` |

The blobs come in OpenCV's order: its labelling scans the picture in 2 x 2 blocks and numbers
a component at the first block that holds one of its pixels. The readers break ties by that
order, so it is part of the contract, and the golden test compares it.

### morph.go: local contrast, closing, the badge's drawing

| Function | What it does | Used by |
|---|---|---|
| `BoxBlur` | the mean of k x k pixels, edge repeated, `cv2.blur` | `Contrast` |
| `Contrast` | a picture less its `BoxBlur`, never below zero | `ExpShape` |
| `ShareLevel` | the lowest level at which a share of a column range's pixels lie at or below it (`cv2.calcHist`, cumulated) | `ExpShape` |
| `Close` | closes gaps with a k x k square, `cv2.morphologyEx(mask, MORPH_CLOSE)`; set pixels become 1 | `LevelBadge` |
| `Percentile` | `np.percentile` | `LevelBadge`, `MesosBox` |
| `DrawScaled`, `DrawScaledPart` | a picture drawn larger at a place that is not whole, `cv2.warpAffine` with `INTER_LINEAR`; the second draws only an area of it | `LevelBadge` (`DrawScaledPart`) |

`Close` keeps one of OpenCV's quirks: the square is anchored at k/2, so with an even k both
steps reach one pixel further up and left than down and right. The level badge's boxes are
measured on the result, so the quirk is part of the answer.

### blur.go and match.go: blurring, dilation, template sums

| Function | What it does | Used by |
|---|---|---|
| `GaussianBlur` | `cv2.GaussianBlur(float32, (0, 0), sigma)` with `BorderReplicate` or `BorderReflect101` | `ExpDigits`, `LevelBadge` |
| `GaussianBlurOpen` | the same with zeros beyond the edge (`BORDER_CONSTANT`): "no ink" outside a drawn character | `GlyphRun` |
| `GaussianBlurFrame` | the 8-bit colour blur, in OpenCV's fixed point | the tests' picture variants only |
| `DilateEllipse` | the largest value within an ellipse, `cv2.dilate` with `MORPH_ELLIPSE` | `MesosBox` |
| `ShrinkPlane`, `ShrinkPlaneInto` | a float picture shrunk by a factor, `INTER_AREA` | `MesosBox`, `JobName` |
| `CrossCorr` | the sum of picture times template at every place, `cv2.matchTemplate(TM_CCORR)` | `GlyphRun` |
| `SquareDiff` | the same with squared differences, `TM_SQDIFF` | `MesosBox` |

### resize.go and resize_grow.go: resizing and grey

| Function | What it does | Used by |
|---|---|---|
| `ResizeArea`, `ResizeAreaInto` | a frame shrunk by factors, `cv2.resize(..., INTER_AREA)` | `MesosBox.Window` (`Into`); the tests' variants |
| `ResizeAreaPlane` | a float picture shrunk to a size, `INTER_AREA` | `ResizeAreaAny` |
| `ResizeAreaAny` | a float picture to any size with `INTER_AREA`, growing included | `ExpShape`, `LevelBadge`, `MapName` |
| `ResizeAreaGray` | an 8-bit picture shrunk to a size, `INTER_AREA` | `GlyphRun`, `FilterWatch` |
| `ResizeAreaFrame` | an area of a frame to any size with `INTER_AREA`, in OpenCV's 8-bit fixed point | the icon prints of `PotionBar` and `UseTab` |
| `ResizeLinear` | a frame resized bilinearly, in OpenCV's 11-bit fixed point | the tests' variants only |
| `ResizeCubicPlane` | bicubic, `INTER_CUBIC`; values can overshoot | the enlarged pictures `MapName` and `JobName` hand the text recognizer |
| `GrayOf`, `GrayOfInto` | `cv2.cvtColor(bgr, COLOR_BGR2GRAY)` | `PotionBar`, `FilterWatch`, `MesosBox` |

When a side grows, `INTER_AREA` has no area to average and OpenCV mixes the two nearest
source values instead. `ResizeAreaAny` and `ResizeAreaFrame` do exactly that; it is what a
reader gets when it squeezes a small blob to a glyph's size, and what the potion fingerprints
were made with.

### sample.go and unit.go: the digit reader's tools

| Function | What it does | Used by |
|---|---|---|
| `SampleGrid` | bilinear samples at a grid of source positions, `cv2.remap(..., INTER_LINEAR)`, zeros outside | the font drawing of `ExpDigits` |
| `Unit` | a row with its mean taken off, scaled to length one, in place | `ExpDigits` |
| `Dot` | the dot product of two rows: of two `Unit` rows, their correlation | `ExpDigits` |

`SampleGrid` rounds every coordinate to 1/32 of a pixel before it weighs the four neighbours,
as `cv2.remap` does. That one detail matters more to the digit reader than any other here.

## Parity with OpenCV

**Why.** The reference is a Python program, and its readers call OpenCV and numpy. Their
thresholds were tuned on OpenCV's numbers. A threshold such as `Rules.Finder.GreenMinSat` (a
saturation of 90) means something only if msct's saturation is OpenCV's, and a tie between two
blobs breaks the same way only if they are numbered the same way. So every operation follows
its OpenCV 4 routine, down to the fixed-point steps where it has any, rather than being merely
correct.

**How it is checked.** Dev-only Python scripts under `tools/parity` call `cv2` and `numpy`
directly on inputs they make themselves, and write the inputs and OpenCV's own outputs into
`testdata/golden`. The Go tests read them and state how far from them each operation may be,
and why. The data was made with OpenCV 4.12.0 and numpy 2.5.5 (each `manifest.json` records
the versions), on macOS arm64. The Go tests need no Python: the golden files are checked in.

| Golden folder | Cases | Written by | Read by |
|---|---|---|---|
| `testdata/golden/pixel` | 75 | `pixel_goldens.py` | `golden_test.go` |
| `testdata/golden/shape` | 46 | `shape_goldens.py` | `morph_test.go` |
| `testdata/golden/glyph` | 25 | `glyph_goldens.py` | `match_test.go` |

An array is a raw little-endian file (`.u8`, `.i32`, `.f32`), rows first; `manifest.json`
gives each case's operation, parameters and arrays.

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

`ResizeAreaFrame` is held by `TestResizeAreaFrameIsOpenCVs` against values OpenCV gave for a
3 x 2 picture, written out in the test itself.

The float tolerances are `float32` rounding in a weighted sum: the additions come in another
order. What works in whole numbers in OpenCV is exact here. `CrossCorr` and `SquareDiff` are
the plain sums where OpenCV goes through a Fourier transform, so they agree to rounding only;
the readers pick the best place from them and then fit it exactly. Two differences are not
rounding, and both come from the build of OpenCV the goldens were made with, not from the
routine:

- **Saturation.** `pixel` is OpenCV's portable 8-bit routine (two division tables in 12-bit
  fixed point). The arm64 build hands the conversion to another routine that takes 1/value in
  `float32`: its saturation is one lower for a few pixels in a thousand. Hue and value agree
  everywhere. A pixel whose saturation sits right on one of the EXP finder's thresholds
  (`GreenMinSat`, 90, and `WhiteMaxSat`, 70) can therefore fall on the other side here than
  under that build.
- **Area resize.** For factors that are not whole OpenCV sums `float32` shares, and the arm64
  build fuses the multiply and the add into one rounding where `pixel` rounds twice. The sums
  differ in the last bit, which now and then lands on the other side of a half.

`testdata/golden/pixel/README.md` has the exact OpenCV call of every case. How the tests are
laid out as a whole is in [testing](../guides/testing.md); how the scripts are run is in
`tools/parity/README.md`.

## Work buffers and allocation

A reader that goes over a whole window every few seconds makes masks as large as the picture
it searches. Making them anew at every look would be work for the garbage collector and
nothing else, so the package offers each such result in memory the caller keeps:

- **`GrayIn`, `PlaneIn`, `FrameIn`** make a zeroed picture in the slice handed in when it is
  large enough, and in new memory otherwise. The functions ending in `Into` (`GrayOfInto`,
  `ShrinkPlaneInto`, `ResizeAreaInto`) write their result that way.
- **`pixel.Work`** (`work.go`) is the working memory of `Label8` and `Close`: the labels, the
  stack and the blobs of one, the three masks of the other. Once it is large enough, a call
  allocates nothing.

A caller keeps the result's `Pix` and hands it back next time, as `ExpFinder` does:

```go
green, white := pixel.GrayIn(f.green, area.W, area.H), pixel.GrayIn(f.white, area.W, area.H)
f.green, f.white = green.Pix, white.Pix
// ... the two masks are filled ...
greens := f.greenWork.Label8(green)
wblobs := f.whiteWork.Label8(white).Blobs
```

Two rules come with it:

- **A result lives until the next call of the same method.** The `Components` of
  `Work.Label8` are overwritten by the next `Label8` on that `Work`, the picture of
  `Work.Close` by the next `Close`. That is why `ExpFinder` holds two: it needs the green and
  the white blobs at the same time.
- **A `Work` belongs to one goroutine**, and so does the reader that holds it. In msct that is
  the engine goroutine.

The answers do not change with the memory: the package functions `Label8` and `Close` are the
`Work` methods on fresh memory, and `TestWorkIsThePlainLabellingAndClosing` compares the two
to the bit on 600 random masks with one `Work` reused across all of them. The closing visits
only the set pixels, so a mask of a few specks over a large picture costs its specks.

## Adding an operation

1. **Find the exact OpenCV or numpy call** the reader needs, with its flags and border mode.
   The parameters matter: `INTER_AREA` and `INTER_LINEAR` are different routines.
2. **Write it in the file it belongs to**, as a pure function over `valobj.Gray`, `Plane` or
   `Frame`, reading through `Stride`. Follow OpenCV's own arithmetic where it is fixed point;
   the doc comment names the call it reproduces and the reader that needs it.
3. **Add cases to a script under `tools/parity`** and run it to write the golden files; the
   script calls OpenCV on inputs it makes itself. `tools/parity/README.md` says how to run it;
   see also [add test data](../howto/add-test-data.md).
4. **Write the Go test** that reads the cases and states its tolerance, with the reason in a
   comment: exact for whole-number arithmetic, a few `float32` roundings for sums.
5. **Offer an `Into` form** only when a reader calls it on large pictures at every look.
6. **Run `task arch`.** A new import outside the standard library and `core/valobj` fails it.

## See also

- [One look](one-look.md): how the readers that use these operations fit together.
- [EXP](exp.md), [mesos](mesos.md), [map and class](map-and-class.md),
  [party and items](party-and-items.md): the readers themselves.
- [Testing](../guides/testing.md) and [add test data](../howto/add-test-data.md).
- [Conventions](../guides/conventions.md): the rules every package follows.
- [The architecture overview](../architecture.md): the dependency rule in full.
- `tools/parity/README.md` and `testdata/golden/pixel/README.md` in the repository.
