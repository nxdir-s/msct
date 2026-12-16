package pixel_test

import (
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// The goldens are OpenCV's and numpy's own outputs, written by
// tools/parity/pixel_goldens.py (testdata/golden/pixel/README.md). Each
// test states how far from them it may be, and why.
const (
	goldenDir string = "../../testdata/golden/pixel"
	repoRoot  string = "../.."
)

// goldenArray names one raw array of a golden case.
type goldenArray struct {
	File  string `json:"file"`
	Type  string `json:"type"`
	Shape []int  `json:"shape"`
}

// goldenCase is one entry of manifest.json; which fields are set depends on
// Op.
type goldenCase struct {
	Name   string  `json:"name"`
	Op     string  `json:"op"`
	Call   string  `json:"call"`
	PNG    string  `json:"png"`
	Scale  float64 `json:"scale"`
	TX     float64 `json:"tx"`
	TY     float64 `json:"ty"`
	Sigma  float64 `json:"sigma"`
	Border string  `json:"border"`
	FX     float64 `json:"fx"`
	FY     float64 `json:"fy"`
	Width  int     `json:"width"`
	Height int     `json:"height"`
	Count  int     `json:"count"`

	BGR    goldenArray `json:"bgr"`
	HSV    goldenArray `json:"hsv"`
	Mask   goldenArray `json:"mask"`
	Labels goldenArray `json:"labels"`
	Stats  goldenArray `json:"stats"`
	Pic    goldenArray `json:"pic"`
	XS     goldenArray `json:"xs"`
	YS     goldenArray `json:"ys"`
	Out    goldenArray `json:"out"`
	Rows   goldenArray `json:"rows"`
	Unit   goldenArray `json:"unit"`
	Dots   goldenArray `json:"dots"`
}

type goldenManifest struct {
	OpenCV string       `json:"opencv"`
	Numpy  string       `json:"numpy"`
	Cases  []goldenCase `json:"cases"`
}

// casesFor returns the golden cases of one operation, failing the test when
// there are none.
func casesFor(t *testing.T, op string) []goldenCase {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(goldenDir, "manifest.json"))
	require.NoError(t, err)

	var manifest goldenManifest
	require.NoError(t, json.Unmarshal(data, &manifest))

	var out []goldenCase

	for i := range manifest.Cases {
		if manifest.Cases[i].Op == op {
			out = append(out, manifest.Cases[i])
		}
	}

	require.NotEmpty(t, out, "no golden cases for %s", op)

	return out
}

func readBytes(t *testing.T, a goldenArray) []uint8 {
	t.Helper()
	require.Equal(t, "u8", a.Type, a.File)

	data, err := os.ReadFile(filepath.Join(goldenDir, a.File))
	require.NoError(t, err)
	require.Len(t, data, size(a.Shape), a.File)

	return data
}

func readInt32s(t *testing.T, a goldenArray) []int32 {
	t.Helper()
	require.Equal(t, "i32", a.Type, a.File)

	data, err := os.ReadFile(filepath.Join(goldenDir, a.File))
	require.NoError(t, err)
	require.Len(t, data, 4*size(a.Shape), a.File)

	out := make([]int32, len(data)/4)

	for i := range out {
		out[i] = int32(binary.LittleEndian.Uint32(data[i*4:]))
	}

	return out
}

func readFloats(t *testing.T, a goldenArray) []float32 {
	t.Helper()
	require.Equal(t, "f32", a.Type, a.File)

	data, err := os.ReadFile(filepath.Join(goldenDir, a.File))
	require.NoError(t, err)
	require.Len(t, data, 4*size(a.Shape), a.File)

	out := make([]float32, len(data)/4)

	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}

	return out
}

func size(shape []int) int {
	n := 1

	for i := range shape {
		n *= shape[i]
	}

	return n
}

// readFrame loads a (rows, cols, 3) BGR array as an opaque Frame.
func readFrame(t *testing.T, a goldenArray) *valobj.Frame {
	t.Helper()
	require.Len(t, a.Shape, 3, a.File)
	require.Equal(t, 3, a.Shape[2], a.File)

	data := readBytes(t, a)
	f := pixel.NewFrame(a.Shape[1], a.Shape[0])

	for i := range a.Shape[0] * a.Shape[1] {
		f.Pix[i*4], f.Pix[i*4+1], f.Pix[i*4+2], f.Pix[i*4+3] = data[i*3], data[i*3+1], data[i*3+2], 0xff
	}

	return f
}

// readPlane loads a (rows, cols) float array as a Plane.
func readPlane(t *testing.T, a goldenArray) valobj.Plane {
	t.Helper()
	require.Len(t, a.Shape, 2, a.File)

	return valobj.Plane{Pix: readFloats(t, a), Stride: a.Shape[1], Width: a.Shape[1], Height: a.Shape[0]}
}

// bgrOf packs the colours of f as OpenCV stores them: B, G, R per pixel.
func bgrOf(f *valobj.Frame) []uint8 {
	out := make([]uint8, 0, f.Width*f.Height*3)

	for y := range f.Height {
		row := f.Pix[y*f.Stride:]

		for x := range f.Width {
			out = append(out, row[x*4], row[x*4+1], row[x*4+2])
		}
	}

	return out
}

// maxByteDiff is the largest difference between two byte pictures.
func maxByteDiff(t *testing.T, want, got []uint8) int {
	t.Helper()
	require.Len(t, got, len(want))

	worst := 0

	for i := range want {
		worst = max(worst, int(want[i])-int(got[i]), int(got[i])-int(want[i]))
	}

	return worst
}

// maxFloatDiff is the largest difference between two float pictures.
func maxFloatDiff(t *testing.T, want, got []float32) float64 {
	t.Helper()
	require.Len(t, got, len(want))

	worst := 0.0

	for i := range want {
		worst = math.Max(worst, math.Abs(float64(want[i])-float64(got[i])))
	}

	return worst
}

// packed is the values of p without any row padding.
func packed(p valobj.Plane) []float32 {
	out := make([]float32, 0, p.Width*p.Height)

	for y := range p.Height {
		out = append(out, p.Pix[y*p.Stride:y*p.Stride+p.Width]...)
	}

	return out
}

// decodePNG reads a PNG the way cv2.imread does: colours as stored, alpha
// dropped.
func decodePNG(t *testing.T, path string) *valobj.Frame {
	t.Helper()

	file, err := os.Open(path)
	require.NoError(t, err)

	defer func() {
		assert.NoError(t, file.Close())
	}()

	img, err := png.Decode(file)
	require.NoError(t, err)

	bounds := img.Bounds()
	f := pixel.NewFrame(bounds.Dx(), bounds.Dy())
	nrgba := image.NewNRGBA(bounds)

	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			nrgba.Set(x, y, img.At(x, y))
		}
	}

	for i := range bounds.Dx() * bounds.Dy() {
		f.Pix[i*4], f.Pix[i*4+1], f.Pix[i*4+2], f.Pix[i*4+3] = nrgba.Pix[i*4+2], nrgba.Pix[i*4+1], nrgba.Pix[i*4], 0xff
	}

	return f
}

// Hue and value: tolerance 0. Saturation: within 1, and different for under
// 1% of the pixels.
//
// HSVTable.HSV is OpenCV's portable 8-bit routine (RGB2HSV_b in
// color_hsv.simd.hpp: two division tables in 12-bit fixed point). Which
// routine an x86 build of OpenCV runs was not checked: no x86 machine was at
// hand. The goldens come from the arm64 wheel, where OpenCV hands the
// conversion to its Carotene HAL. Carotene
// takes the reciprocal 1/value in float32 instead of from the table, so its
// saturation is one lower for a few pixels in a thousand, and it rounds
// differently again in the last pixels of a row, which it does not
// vectorise: on that build the same colour gets two saturations depending
// on where it sits. That is not something to port. Hue and value agree
// everywhere.
func TestHSVMatchesOpenCV(t *testing.T) {
	table := pixel.NewHSVTable()
	cases := casesFor(t, "hsv")

	for i := range cases {
		c := cases[i]

		t.Run(c.Name, func(t *testing.T) {
			f := readFrame(t, c.BGR)
			want := readBytes(t, c.HSV)
			whole := valobj.Rect{W: f.Width, H: f.Height}
			got := table.HSV(f, whole)

			require.Equal(t, f.Width, got.H.Width)
			require.Equal(t, f.Height, got.H.Height)

			off := 0

			for p := range f.Width * f.Height {
				if want[p*3] != got.H.Pix[p] || want[p*3+2] != got.V.Pix[p] {
					t.Fatalf("pixel %d (b g r = %v): OpenCV h s v = %v, got %d %d %d", p, f.Pix[p*4:p*4+3],
						want[p*3:p*3+3], got.H.Pix[p], got.S.Pix[p], got.V.Pix[p])
				}

				ds := int(want[p*3+1]) - int(got.S.Pix[p])
				if ds < -1 || ds > 1 {
					t.Fatalf("pixel %d (b g r = %v): OpenCV saturation %d, got %d", p, f.Pix[p*4:p*4+3], want[p*3+1], got.S.Pix[p])
				}

				if ds != 0 {
					off++
				}
			}

			assert.Less(t, off*100, f.Width*f.Height, "saturation one off for %d of %d pixels", off, f.Width*f.Height)
			t.Logf("saturation one off Carotene's for %d of %d pixels", off, f.Width*f.Height)

			assert.Equal(t, got.V.Pix, pixel.Value(f, whole).Pix, "Value is HSV's value plane")

			if len(c.PNG) != 0 {
				assert.Equal(t, f.Pix, decodePNG(t, filepath.Join(repoRoot, c.PNG)).Pix, "Go decodes the PNG to the pixels cv2.imread gives")
			}
		})
	}
}

// The portable routine itself, on colours worked out by hand from its two
// tables: sdiv[v] = round(255 * 4096 / v), hdiv[d] = round(180 * 4096 /
// (6 d)), s = (d * sdiv[v] + 2048) >> 12, h = (n * hdiv[d] + 2048) >> 12.
func TestHSVIsOpenCVsPortableFormula(t *testing.T) {
	table := pixel.NewHSVTable()
	f := pixel.NewFrame(5, 1)
	copy(f.Pix, []uint8{
		51, 203, 153, 255, // the EXP bracket green: d 152, sdiv[203] 5145, n = b-r+2d = 202, hdiv[152] 808
		255, 255, 255, 255, // white
		0, 0, 255, 255, // red
		255, 0, 0, 255, // blue: n = r-g+4d = 1020, hdiv[255] 482
		134, 209, 175, 255, // d 75, sdiv[209] 4998: (374850 + 2048) >> 12 = 92 (Carotene's vector code says 91)
	})

	got := table.HSV(f, valobj.Rect{W: 5, H: 1})

	assert.Equal(t, []uint8{40, 0, 0, 120, 44}, got.H.Pix)
	assert.Equal(t, []uint8{191, 0, 255, 255, 92}, got.S.Pix)
	assert.Equal(t, []uint8{203, 255, 255, 255, 209}, got.V.Pix)
}

func TestHSVOfAnAreaIsTheSameAsOfTheWholeCutDown(t *testing.T) {
	table := pixel.NewHSVTable()
	c := casesFor(t, "hsv")[0]
	f := readFrame(t, c.BGR)
	whole := table.HSV(f, valobj.Rect{W: f.Width, H: f.Height})
	area := valobj.Rect{X: 7, Y: 5, W: 20, H: 11}
	part := table.HSV(f, area)

	require.Equal(t, area.W, part.S.Width)
	require.Equal(t, area.H, part.S.Height)

	for y := range area.H {
		for x := range area.W {
			at := (area.Y+y)*f.Width + area.X + x
			assert.Equal(t, whole.H.Pix[at], part.H.Pix[y*area.W+x])
			assert.Equal(t, whole.S.Pix[at], part.S.Pix[y*area.W+x])
			assert.Equal(t, whole.V.Pix[at], part.V.Pix[y*area.W+x])
		}
	}

	outside := table.HSV(f, valobj.Rect{X: f.Width + 3, Y: 0, W: 5, H: 5})
	assert.Zero(t, outside.H.Width)
	assert.Empty(t, outside.H.Pix)
}

// Tolerance 0: labels, their order, boxes and areas are integers. The order
// matters: the finder breaks ties by it.
func TestLabel8MatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "components")

	for i := range cases {
		c := cases[i]

		t.Run(c.Name, func(t *testing.T) {
			require.Len(t, c.Mask.Shape, 2)

			mask := valobj.Gray{Pix: readBytes(t, c.Mask), Stride: c.Mask.Shape[1], Width: c.Mask.Shape[1], Height: c.Mask.Shape[0]}
			wantLabels := readInt32s(t, c.Labels)
			wantStats := readInt32s(t, c.Stats)
			got := pixel.Label8(mask)

			require.Len(t, got.Blobs, c.Count-1, "OpenCV counts the background as a component")
			assert.Equal(t, wantLabels, got.Labels)

			for b := range got.Blobs {
				blob := got.Blobs[b]
				row := wantStats[(b+1)*5 : (b+2)*5]

				assert.Equal(t, int32(b+1), blob.Label)
				assert.Equal(t, []int32{row[0], row[1], row[2], row[3], row[4]},
					[]int32{int32(blob.X), int32(blob.Y), int32(blob.W), int32(blob.H), int32(blob.Area)}, "blob %d", b+1)
			}
		})
	}
}

// Tolerance 1e-6 on values in 0..1: the same 1/32-pixel positions and the
// same float32 weights as OpenCV's remap, so only the order of four float
// additions can differ.
func TestSampleGridMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "sample")
	worst := 0.0

	for i := range cases {
		c := cases[i]
		src := readPlane(t, c.Pic)
		got := pixel.SampleGrid(src, readFloats(t, c.XS), readFloats(t, c.YS))
		diff := maxFloatDiff(t, readFloats(t, c.Out), packed(got))
		worst = math.Max(worst, diff)

		assert.LessOrEqual(t, diff, 1e-6, c.Name)
	}

	t.Logf("largest difference from cv2.remap over %d cases: %.3g", len(cases), worst)
}

// Tolerance 2e-6 on values in 0..1: the same kernel in float32; OpenCV adds
// the taps in another order (and may fuse multiply and add).
func TestGaussianBlurMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "blur")
	worst := 0.0

	for i := range cases {
		c := cases[i]
		border := pixel.BorderReplicate

		if c.Border == "reflect101" {
			border = pixel.BorderReflect101
		}

		got := pixel.GaussianBlur(readPlane(t, c.Pic), c.Sigma, border)
		diff := maxFloatDiff(t, readFloats(t, c.Out), packed(got))
		worst = math.Max(worst, diff)

		assert.LessOrEqual(t, diff, 2e-6, c.Name)
	}

	t.Logf("largest difference from cv2.GaussianBlur over %d cases: %.3g", len(cases), worst)
}

// Tolerance 0: OpenCV blurs 8-bit pictures in fixed point (a kernel in
// 1/256ths, one rounding at the end), and this is the same arithmetic.
func TestGaussianBlurFrameMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "blur8")

	for i := range cases {
		c := cases[i]
		got := pixel.GaussianBlurFrame(readFrame(t, c.BGR), c.Sigma)

		assert.Zero(t, maxByteDiff(t, readBytes(t, c.Out), bgrOf(got)), c.Name)
	}
}

// Tolerance 1 of 255, for under 0.5% of the values; 0 for whole factors
// (1/2, 1/4), which OpenCV does in integers.
//
// For other factors OpenCV sums float32 shares, "buf[dx] += S[sx] * alpha".
// The arm64 wheel the goldens come from is built by clang, which fuses that
// multiply and add into one rounding; this code rounds twice.
// The two sums differ in the last bit, which now and then falls on the other
// side of a half. (Fusing the same step here brings the differences down to
// one value of 2496, measured while writing this.)
func TestResizeAreaMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "area")

	for i := range cases {
		c := cases[i]
		got, ok := pixel.ResizeArea(readFrame(t, c.BGR), c.FX, c.FY)

		require.True(t, ok, c.Name)
		require.Equal(t, []int{got.Height, got.Width, 3}, c.Out.Shape, c.Name)

		want, have := readBytes(t, c.Out), bgrOf(got)
		off := 0

		for j := range want {
			if want[j] != have[j] {
				off++
			}
		}

		assert.LessOrEqual(t, maxByteDiff(t, want, have), 1, c.Name)
		assert.Less(t, off*200, len(want), "%s: %d of %d values differ", c.Name, off, len(want))

		if c.FX == 0.5 || c.FX == 0.25 {
			assert.Zero(t, off, "%s: a whole factor is integer arithmetic", c.Name)
		}
	}
}

// Tolerance 1e-6 on values in 0..1: float32 sums in OpenCV's order.
func TestResizeAreaPlaneMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "area_plane")

	for i := range cases {
		c := cases[i]
		got, ok := pixel.ResizeAreaPlane(readPlane(t, c.Pic), c.Width, c.Height)

		require.True(t, ok, c.Name)

		diff := maxFloatDiff(t, readFloats(t, c.Out), packed(got))

		assert.LessOrEqual(t, diff, 1e-6, c.Name)
		t.Logf("%s: largest difference %.3g", c.Name, diff)
	}
}

// Tolerance 0: OpenCV's 8-bit linear resize is 11-bit fixed point, and this
// is the same arithmetic.
func TestResizeLinearMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "linear")

	for i := range cases {
		c := cases[i]
		got, ok := pixel.ResizeLinear(readFrame(t, c.BGR), c.FX, c.FY)

		require.True(t, ok, c.Name)
		require.Equal(t, []int{got.Height, got.Width, 3}, c.Out.Shape, c.Name)
		assert.Zero(t, maxByteDiff(t, readBytes(t, c.Out), bgrOf(got)), c.Name)
	}
}

// Tolerance 2e-6 on values in 0..1 (the result overshoots a little): the
// same float32 weights; OpenCV adds the four taps in another order.
func TestResizeCubicPlaneMatchesOpenCV(t *testing.T) {
	cases := casesFor(t, "cubic")
	worst := 0.0

	for i := range cases {
		c := cases[i]
		got, ok := pixel.ResizeCubicPlane(readPlane(t, c.Pic), c.FX, c.FY)

		require.True(t, ok, c.Name)
		require.Equal(t, []int{got.Height, got.Width}, c.Out.Shape, c.Name)

		diff := maxFloatDiff(t, readFloats(t, c.Out), packed(got))
		worst = math.Max(worst, diff)

		assert.LessOrEqual(t, diff, 2e-6, c.Name)
	}

	t.Logf("largest difference from cv2.resize INTER_CUBIC over %d cases: %.3g", len(cases), worst)
}

// Tolerance 1e-6 for the unit rows and their dot products: numpy works in
// float32, this sums in float64 and stores float32.
func TestUnitAndDotMatchNumpy(t *testing.T) {
	c := casesFor(t, "unit")[0]
	n, width := c.Rows.Shape[0], c.Rows.Shape[1]
	rows := readFloats(t, c.Rows)
	want := readFloats(t, c.Unit)
	dots := readFloats(t, c.Dots)

	for r := range n {
		pixel.Unit(rows[r*width : (r+1)*width])
	}

	assert.LessOrEqual(t, maxFloatDiff(t, want, rows), 1e-6)

	for a := range n {
		for b := range n {
			got := pixel.Dot(rows[a*width:(a+1)*width], rows[b*width:(b+1)*width])

			assert.InDelta(t, dots[a*n+b], got, 1e-6, "rows %d and %d", a, b)
		}
	}

	flat := []float32{3, 3, 3, 3}
	pixel.Unit(flat)
	assert.Equal(t, []float32{0, 0, 0, 0}, flat, "a flat row has no shape to correlate")
}
