package pixel_test

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// shapeDir holds OpenCV's and numpy's outputs for the operations Phase 5
// added, written by tools/parity/shape_goldens.py.
const shapeDir string = "../../testdata/golden/shape"

// shapeCase is one entry of testdata/golden/shape/manifest.json; which
// fields are set depends on Op.
type shapeCase struct {
	Name   string    `json:"name"`
	Op     string    `json:"op"`
	K      int       `json:"k"`
	Share  float64   `json:"share"`
	Tile   int       `json:"tile"`
	Whole  int       `json:"whole"`
	Tiled  int       `json:"tiled"`
	Q      []float64 `json:"q"`
	Want   []float64 `json:"want"`
	Scale  float64   `json:"scale"`
	TX     float64   `json:"tx"`
	TY     float64   `json:"ty"`
	Width  int       `json:"width"`
	Height int       `json:"height"`

	Pic    goldenArray `json:"pic"`
	Out    goldenArray `json:"out"`
	Diff   goldenArray `json:"diff"`
	Mask   goldenArray `json:"mask"`
	Values goldenArray `json:"values"`
}

type shapeManifest struct {
	Cases []shapeCase `json:"cases"`
}

func shapeCases(t *testing.T, op string) []shapeCase {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(shapeDir, "manifest.json"))
	require.NoError(t, err)

	var manifest shapeManifest
	require.NoError(t, json.Unmarshal(data, &manifest))

	var out []shapeCase

	for i := range manifest.Cases {
		if manifest.Cases[i].Op == op {
			out = append(out, manifest.Cases[i])
		}
	}

	require.NotEmpty(t, out, "no golden cases for %s", op)

	return out
}

// shapeGray loads a (rows, cols) uint8 array.
func shapeGray(t *testing.T, a goldenArray) valobj.Gray {
	t.Helper()
	require.Equal(t, "u8", a.Type, a.File)
	require.Len(t, a.Shape, 2, a.File)

	data, err := os.ReadFile(filepath.Join(shapeDir, a.File))
	require.NoError(t, err)
	require.Len(t, data, a.Shape[0]*a.Shape[1], a.File)

	return valobj.Gray{Pix: data, Stride: a.Shape[1], Width: a.Shape[1], Height: a.Shape[0]}
}

// shapeFloats loads a float32 array of any shape, flat.
func shapeFloats(t *testing.T, a goldenArray) []float32 {
	t.Helper()
	require.Equal(t, "f32", a.Type, a.File)

	data, err := os.ReadFile(filepath.Join(shapeDir, a.File))
	require.NoError(t, err)
	require.Len(t, data, 4*size(a.Shape), a.File)

	out := make([]float32, len(data)/4)

	for i := range out {
		out[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}

	return out
}

func TestBoxBlurAndContrastMatchOpenCV(t *testing.T) {
	cases := shapeCases(t, "box")

	for i := range cases {
		c := cases[i]
		pic := shapeGray(t, c.Pic)

		// 8-bit sums and one rounding: every pixel must be OpenCV's.
		assert.Equal(t, shapeGray(t, c.Out).Pix, pixel.BoxBlur(pic, c.K).Pix, c.Name)
		assert.Equal(t, shapeGray(t, c.Diff).Pix, pixel.Contrast(pic, c.K).Pix, c.Name)
	}
}

func TestBoxBlurReadsARowStrideLargerThanTheWidth(t *testing.T) {
	wide := valobj.Gray{Pix: []uint8{10, 20, 30, 99, 40, 50, 60, 99}, Stride: 4, Width: 3, Height: 2}
	packed := valobj.Gray{Pix: []uint8{10, 20, 30, 40, 50, 60}, Stride: 3, Width: 3, Height: 2}

	assert.Equal(t, pixel.BoxBlur(packed, 3).Pix, pixel.BoxBlur(wide, 3).Pix)
	assert.Empty(t, pixel.BoxBlur(valobj.Gray{}, 5).Pix)
}

func TestShareLevelMatchesOpenCVsHistogram(t *testing.T) {
	cases := shapeCases(t, "top")

	for i := range cases {
		c := cases[i]
		pic := shapeGray(t, c.Pic)

		assert.Equal(t, c.Whole, pixel.ShareLevel(pic, 0, pic.Width, c.Share), c.Name)

		top := 0
		for x := 0; x < pic.Width; x += c.Tile {
			top = max(top, pixel.ShareLevel(pic, x, x+c.Tile, c.Share))
		}

		assert.Equal(t, c.Tiled, top, c.Name)
	}

	assert.Equal(t, 0, pixel.ShareLevel(valobj.Gray{}, 0, 10, 0.997))
}

func TestCloseMatchesOpenCV(t *testing.T) {
	cases := shapeCases(t, "close")

	for i := range cases {
		c := cases[i]

		assert.Equal(t, shapeGray(t, c.Out).Pix, pixel.Close(shapeGray(t, c.Mask), c.K).Pix, c.Name)
	}
}

func TestCloseWithASquareOfOneOnlyMakesTheMaskOnes(t *testing.T) {
	mask := valobj.Gray{Pix: []uint8{0, 7, 255, 0}, Stride: 2, Width: 2, Height: 2}

	assert.Equal(t, []uint8{0, 1, 1, 0}, pixel.Close(mask, 1).Pix)
}

func TestPercentileMatchesNumpy(t *testing.T) {
	cases := shapeCases(t, "percentile")

	for i := range cases {
		c := cases[i]
		values := shapeFloats(t, c.Values)
		before := append([]float32{}, values...)

		for j := range c.Q {
			// numpy works the line out in single precision; the values are
			// whole numbers up to 255, so that is within 1e-4 of this.
			assert.InDelta(t, c.Want[j], pixel.Percentile(values, c.Q[j]), 1e-4, "%s q=%v", c.Name, c.Q[j])
		}

		assert.Equal(t, before, values, "the values are left as they were")
	}

	assert.Zero(t, pixel.Percentile(nil, 50))
}

func TestDrawScaledMatchesOpenCVsWarpAffine(t *testing.T) {
	cases := shapeCases(t, "warp")
	worst := 0.0

	for i := range cases {
		c := cases[i]
		src := valobj.Plane{Pix: shapeFloats(t, c.Pic), Stride: c.Pic.Shape[1], Width: c.Pic.Shape[1], Height: c.Pic.Shape[0]}
		want := shapeFloats(t, c.Out)
		got := pixel.DrawScaled(src, c.Scale, c.TX, c.TY, c.Width, c.Height)

		require.Len(t, got.Pix, len(want), c.Name)

		for j := range want {
			worst = math.Max(worst, math.Abs(float64(want[j])-float64(got.Pix[j])))
		}
	}

	t.Logf("%d drawings, largest difference from OpenCV %.3g", len(cases), worst)

	// The same positions in 1/32 pixels and the same table of weights: only
	// the order of four float additions can differ.
	assert.LessOrEqual(t, worst, 1e-6)
}

func TestResizeAreaAnyMatchesOpenCV(t *testing.T) {
	cases := shapeCases(t, "area_any")
	worst := 0.0

	for i := range cases {
		c := cases[i]
		src := valobj.Plane{Pix: shapeFloats(t, c.Pic), Stride: c.Pic.Shape[1], Width: c.Pic.Shape[1], Height: c.Pic.Shape[0]}
		want := shapeFloats(t, c.Out)

		got, ok := pixel.ResizeAreaAny(src, c.Width, c.Height)
		require.True(t, ok, c.Name)
		require.Len(t, got.Pix, len(want), c.Name)

		for j := range want {
			worst = math.Max(worst, math.Abs(float64(want[j])-float64(got.Pix[j])))
		}
	}

	t.Logf("%d pictures, largest difference from OpenCV %.3g", len(cases), worst)

	// Shares in single precision, added in OpenCV's order: a few units in
	// the last place of values no larger than one.
	assert.LessOrEqual(t, worst, 1e-6)

	_, ok := pixel.ResizeAreaAny(valobj.Plane{}, 7, 7)
	assert.False(t, ok)
}

func TestGrayOfAndResizeAreaGrayMatchOpenCV(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(shapeDir, "manifest.json"))
	require.NoError(t, err)

	var manifest struct {
		Cases []struct {
			Name   string      `json:"name"`
			Op     string      `json:"op"`
			Width  int         `json:"width"`
			Height int         `json:"height"`
			BGR    goldenArray `json:"bgr"`
			Grey   goldenArray `json:"grey"`
			Out    goldenArray `json:"out"`
		} `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(data, &manifest))

	seen := 0

	for i := range manifest.Cases {
		c := manifest.Cases[i]
		if c.Op != "grey" {
			continue
		}

		seen++

		raw, err := os.ReadFile(filepath.Join(shapeDir, c.BGR.File))
		require.NoError(t, err)

		f := pixel.NewFrame(c.BGR.Shape[1], c.BGR.Shape[0])
		for p := range f.Width * f.Height {
			f.Pix[p*4], f.Pix[p*4+1], f.Pix[p*4+2], f.Pix[p*4+3] = raw[p*3], raw[p*3+1], raw[p*3+2], 0xff
		}

		grey := pixel.GrayOf(f, valobj.Rect{W: f.Width, H: f.Height})
		assert.Equal(t, shapeGray(t, c.Grey).Pix, grey.Pix, c.Name)

		small, ok := pixel.ResizeAreaGray(grey, c.Width, c.Height)
		require.True(t, ok, c.Name)

		// Float sums rounded to 8 bits: a sum that lands on a half can go
		// either way.
		assert.LessOrEqual(t, maxByteDiff(t, shapeGray(t, c.Out).Pix, small.Pix), 1, c.Name)
	}

	assert.Equal(t, 3, seen)

	_, ok := pixel.ResizeAreaGray(valobj.Gray{Pix: make([]uint8, 4), Stride: 2, Width: 2, Height: 2}, 3, 1)
	assert.False(t, ok)
}
