# testdata/golden/pixel

Inputs and OpenCV's own outputs for every operation of `internal/pixel`. Written by
`tools/parity/pixel_goldens.py` (see `tools/parity/README.md` for how to run it); read by
`internal/pixel/golden_test.go`. Nothing downloaded was run to make them: the script is
msct's own and calls `cv2` and `numpy` directly, with the calls and parameters msct's
readers need.

Made with OpenCV 4.12.0 (`opencv-python-headless` 4.12.0.88), numpy 2.5.5, Python 3.14.6,
`cv2.setNumThreads(1)`, on macOS arm64.

`manifest.json` lists the 75 cases: the operation, the exact OpenCV call and the arrays.
An array is a raw little-endian file (`.u8` uint8, `.i32` int32, `.f32` float32), rows
first, channels last; the manifest gives its type and shape. An array that several cases
share is stored once.

| Operation | OpenCV call | `internal/pixel` | Tolerance in the Go test |
|---|---|---|---|
| `hsv` | `cv2.cvtColor(bgr, cv2.COLOR_BGR2HSV)` | `HSVTable.HSV`, `Value` | hue and value exact; saturation within 1, for under 1% of pixels |
| `components` | `cv2.connectedComponentsWithStats(mask, connectivity=8)` | `Label8` | exact, the order of the labels included |
| `sample` | `cv2.remap(pic, mx, my, cv2.INTER_LINEAR, borderMode=cv2.BORDER_CONSTANT, borderValue=0)` | `SampleGrid` | 1e-6 |
| `blur` | `cv2.GaussianBlur(float32, (0, 0), sigma, borderType=...)` | `GaussianBlur` | 2e-6 |
| `blur8` | `cv2.GaussianBlur(uint8 BGR, (0, 0), sigma)` | `GaussianBlurFrame` | exact |
| `area` | `cv2.resize(uint8 BGR, None, fx=f, fy=f, interpolation=cv2.INTER_AREA)` | `ResizeArea` | within 1, for under 0.5% of values; exact for 1/2 and 1/4 |
| `area_plane` | `cv2.resize(float32, (w, h), interpolation=cv2.INTER_AREA)` | `ResizeAreaPlane` | 1e-6 |
| `linear` | `cv2.resize(uint8 BGR, None, fx=f, fy=f, interpolation=cv2.INTER_LINEAR)` | `ResizeLinear` | exact |
| `cubic` | `cv2.resize(float32, None, fx=s, fy=s, interpolation=cv2.INTER_CUBIC)` | `ResizeCubicPlane` | 2e-6 |
| `unit` | numpy: `(a - mean) / norm` per row, and row dot products | `Unit`, `Dot` | 1e-6 |

The float tolerances are float32 rounding in a weighted sum of values in 0..1 (the order of
the additions differs). The two that are not rounding:

- **Saturation.** `internal/pixel` is OpenCV's portable 8-bit routine (two division tables in
  12-bit fixed point). The arm64 wheel these goldens come from hands the conversion to its
  Carotene HAL instead, which takes 1/value in float32: its saturation is one lower for a few
  pixels in a thousand (0 to 5 pixels per case here), and it rounds differently again in the
  last pixels of a row, so on that build one colour can get two saturations. Hue and value
  agree everywhere. A pixel whose saturation sits right at one of the EXP finder's
  thresholds (90 and 70) can therefore fall on the other side here than under that build.
- **Area resize.** For factors that are not whole, OpenCV sums float32 shares. The arm64
  wheel fuses the multiply and the add into one rounding; `internal/pixel` rounds twice. The
  sums differ in the last bit, which now and then lands on the other side of a half.

What `cv2.remap` does that matters most to the digit reader: it rounds every coordinate to
1/32 of a pixel before it interpolates. `SampleGrid` does the same.
