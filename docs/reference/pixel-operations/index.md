---
title: "Pixel operations"
menuTitle: "Pixel operations"
description: "Every image operation in msct's internal/pixel package, file by file, with what it does, the OpenCV or numpy call it reproduces, and the reader in core/domain that calls it."
keywords:
  - msct
  - pixel
  - opencv
  - operations
weight: 1600
---

# Pixel operations

This page lists every operation in `internal/pixel`, file by file.
"Used by" names the reader in `core/domain` that calls the function.
Where a function has an OpenCV call it reproduces, the call is given.

Why each operation copies OpenCV, and how that's checked, is in [Pixel image maths](../../how-msct-works/pixel/index.md).

## image.go: making, cutting, and thinning pictures

| Function | What it does | Used by |
|---|---|---|
| `NewGray`, `NewPlane`, `NewFrame` | a black picture, a plane of zeros, a transparent frame | most readers |
| `GrayIn`, `PlaneIn`, `FrameIn` | the same, in memory handed in when it is large enough | `ExpFinder`, `PartyBars`, `MapName`; the `Into` functions |
| `Clip` | the part of a rect inside a picture | most readers |
| `View` | a part of a frame that shares its pixels, nothing copied | `Screen`, `ClientArea`, `MesosBox`, `UseTab` |
| `Copy` | a frame with its own pixels, rows packed | `Screen`, `UseTab` |
| `Repeated` | is every pixel of an area repeated n times across and down | `ClientArea.Repeat`, `MesosBox` |
| `Thin` | every n-th pixel of an area: a repeated picture at its own size | `Thinned`, `MesosBox` |

`Repeated` looks at one row of blocks in sixteen first.
A picture that isn't repeated is nearly always told by those, at a sixteenth of the cost.

## hsv.go: colour

| Function | What it does | Used by |
|---|---|---|
| `NewHSVTable` | the two division tables of OpenCV's 8-bit BGR to HSV; build once and keep | every reader that tells a colour |
| `HSVTable.Of` | one colour as hue 0..179, saturation and value 0..255 | `ExpFinder`, `MapName`, `MesosBox` and its money windows, the icon prints |
| `HSVTable.HSV` | an area as three planes, `cv2.cvtColor(bgr, COLOR_BGR2HSV)` | `LevelBadge`, the text lines of `MapName` and `JobName` |
| `Value` | the brightest of blue, green and red: HSV's value plane alone | `ExpShape` |

## components.go and work.go: connected components

| Function | What it does | Used by |
|---|---|---|
| `Label8` | 8-connected components with box and area, `cv2.connectedComponentsWithStats(mask, connectivity=8)` | `ExpShape`, `LevelBadge`, `MapName`, `JobName` |
| `Work.Label8`, `Work.Close` | the same answers in memory the caller keeps | `ExpFinder`, `MapName`, `PartyBars`, `MesosBox.Window` |

The blobs come in OpenCV's order.
Its labelling scans the picture in 2 x 2 blocks, and numbers a component at the first block that holds one of its pixels.
The readers break ties by that order, so it's part of the contract, and the golden test compares it.

## morph.go: local contrast, closing, and the badge's drawing

| Function | What it does | Used by |
|---|---|---|
| `BoxBlur` | the mean of k x k pixels, edge repeated, `cv2.blur` | `Contrast` |
| `Contrast` | a picture less its `BoxBlur`, never below zero | `ExpShape` |
| `ShareLevel` | the lowest level at which a share of a column range's pixels lie at or below it (`cv2.calcHist`, cumulated) | `ExpShape` |
| `Close` | closes gaps with a k x k square, `cv2.morphologyEx(mask, MORPH_CLOSE)`; set pixels become 1 | `LevelBadge` |
| `Percentile` | `np.percentile` | `LevelBadge`, `MesosBox` |
| `DrawScaled`, `DrawScaledPart` | a picture drawn larger at a place that is not whole, `cv2.warpAffine` with `INTER_LINEAR`; the second draws only an area of it | `LevelBadge` (`DrawScaledPart`) |

`Close` keeps one of OpenCV's quirks: the square is anchored at k/2.
So with an even k, both steps reach one pixel further up and left than down and right.
The level badge's boxes are measured on the result, so the quirk is part of the answer.

## blur.go and match.go: blurring, dilation, and template sums

| Function | What it does | Used by |
|---|---|---|
| `GaussianBlur` | `cv2.GaussianBlur(float32, (0, 0), sigma)` with `BorderReplicate` or `BorderReflect101` | `ExpDigits`, `LevelBadge` |
| `GaussianBlurOpen` | the same with zeros beyond the edge (`BORDER_CONSTANT`): "no ink" outside a drawn character | `GlyphRun` |
| `GaussianBlurFrame` | the 8-bit colour blur, in OpenCV's fixed point | the tests' picture variants only |
| `DilateEllipse` | the largest value within an ellipse, `cv2.dilate` with `MORPH_ELLIPSE` | `MesosBox` |
| `ShrinkPlane`, `ShrinkPlaneInto` | a float picture shrunk by a factor, `INTER_AREA` | `MesosBox`, `JobName` |
| `CrossCorr` | the sum of picture times template at every place, `cv2.matchTemplate(TM_CCORR)` | `GlyphRun` |
| `SquareDiff` | the same with squared differences, `TM_SQDIFF` | `MesosBox` |

## resize.go and resize_grow.go: resizing and grey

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

When a side grows, `INTER_AREA` has no area to average, and OpenCV mixes the two nearest source values instead.
`ResizeAreaAny` and `ResizeAreaFrame` do exactly that.
It's what a reader gets when it squeezes a small blob to a glyph's size, and what the potion fingerprints were made with.

## sample.go and unit.go: the digit reader's tools

| Function | What it does | Used by |
|---|---|---|
| `SampleGrid` | bilinear samples at a grid of source positions, `cv2.remap(..., INTER_LINEAR)`, zeros outside | the font drawing of `ExpDigits` |
| `Unit` | a row with its mean taken off, scaled to length one, in place | `ExpDigits` |
| `Dot` | the dot product of two rows: of two `Unit` rows, their correlation | `ExpDigits` |

`SampleGrid` rounds every coordinate to 1/32 of a pixel before it weighs the four neighbours, as `cv2.remap` does.
That one detail matters more to the digit reader than any other here.

## Related documentation

- [Pixel image maths](../../how-msct-works/pixel/index.md): the image types, parity with OpenCV, and work buffers.
- [Add a pixel operation](../../develop/extend-msct/add-pixel-operation/index.md): the steps to add an operation to these tables.

## Source files

- `internal/pixel/image.go`
- `internal/pixel/hsv.go`
- `internal/pixel/components.go`
- `internal/pixel/work.go`
- `internal/pixel/morph.go`
- `internal/pixel/blur.go`
- `internal/pixel/match.go`
- `internal/pixel/resize.go`
- `internal/pixel/resize_grow.go`
- `internal/pixel/sample.go`
- `internal/pixel/unit.go`
