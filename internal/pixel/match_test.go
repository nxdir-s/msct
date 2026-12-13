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

// glyphDir holds OpenCV's outputs for the operations Phase 6 added, written
// by tools/parity/glyph_goldens.py.
const glyphDir string = "../../testdata/golden/glyph"

// glyphCase is one entry of testdata/golden/glyph/manifest.json; which
// fields are set depends on Op.
type glyphCase struct {
	Name  string  `json:"name"`
	Op    string  `json:"op"`
	R     int     `json:"r"`
	Scale float64 `json:"scale"`
	Sigma float64 `json:"sigma"`

	Pic    goldenArray `json:"pic"`
	Out    goldenArray `json:"out"`
	Tpl    goldenArray `json:"tpl"`
	CCorr  goldenArray `json:"ccorr"`
	SqDiff goldenArray `json:"sqdiff"`
}

func glyphCases(t *testing.T, op string) []glyphCase {
	t.Helper()

	data, err := os.ReadFile(filepath.Join(glyphDir, "manifest.json"))
	require.NoError(t, err)

	var manifest struct {
		Cases []glyphCase `json:"cases"`
	}
	require.NoError(t, json.Unmarshal(data, &manifest))

	var out []glyphCase

	for i := range manifest.Cases {
		if manifest.Cases[i].Op == op {
			out = append(out, manifest.Cases[i])
		}
	}

	require.NotEmpty(t, out, "no golden cases for %s", op)

	return out
}

// glyphPlane loads a (rows, cols) float32 array.
func glyphPlane(t *testing.T, a goldenArray) valobj.Plane {
	t.Helper()
	require.Equal(t, "f32", a.Type, a.File)
	require.Len(t, a.Shape, 2, a.File)

	data, err := os.ReadFile(filepath.Join(glyphDir, a.File))
	require.NoError(t, err)
	require.Len(t, data, 4*a.Shape[0]*a.Shape[1], a.File)

	out := pixel.NewPlane(a.Shape[1], a.Shape[0])

	for i := range out.Pix {
		out.Pix[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}

	return out
}

func TestDilateEllipseMatchesOpenCV(t *testing.T) {
	cases := glyphCases(t, "dilate")

	for i := range cases {
		c := cases[i]
		want := glyphPlane(t, c.Out)
		got := pixel.DilateEllipse(glyphPlane(t, c.Pic), c.R)

		// A maximum has no arithmetic: every value must be OpenCV's.
		require.Equal(t, want.Width, got.Width, c.Name)
		assert.Equal(t, want.Pix, got.Pix, c.Name)
	}

	one := valobj.Plane{Pix: []float32{3, 9, 4, 1}, Stride: 2, Width: 2, Height: 2}
	assert.Equal(t, one.Pix, pixel.DilateEllipse(one, 0).Pix)
	assert.Equal(t, []float32{9, 9, 9, 9}, pixel.DilateEllipse(one, 3).Pix)
	assert.Empty(t, pixel.DilateEllipse(valobj.Plane{}, 2).Pix)
}

func TestShrinkPlaneMatchesOpenCV(t *testing.T) {
	cases := glyphCases(t, "shrink")

	for i := range cases {
		c := cases[i]
		want := glyphPlane(t, c.Out)

		got, ok := pixel.ShrinkPlane(glyphPlane(t, c.Pic), 1/c.Scale, 1/c.Scale)
		require.True(t, ok, c.Name)
		require.Equal(t, want.Width, got.Width, c.Name)
		require.Equal(t, want.Height, got.Height, c.Name)
		assert.InDeltaSlice(t, want.Pix, got.Pix, 1e-3, c.Name)
	}

	_, ok := pixel.ShrinkPlane(pixel.NewPlane(4, 4), 1.5, 1)
	assert.False(t, ok, "it does not enlarge")

	_, ok = pixel.ShrinkPlane(pixel.NewPlane(4, 4), 0.1, 0.1)
	assert.False(t, ok, "nothing is left")
}

func TestTemplateSumsMatchOpenCV(t *testing.T) {
	cases := glyphCases(t, "match")

	for i := range cases {
		c := cases[i]
		pic, tpl := glyphPlane(t, c.Pic), glyphPlane(t, c.Tpl)

		got, ok := pixel.CrossCorr(pic, tpl)
		require.True(t, ok, c.Name)
		assert.InDeltaSlice(t, glyphPlane(t, c.CCorr).Pix, got.Pix, 1e-3, c.Name)

		got, ok = pixel.SquareDiff(pic, tpl)
		require.True(t, ok, c.Name)
		assert.InDeltaSlice(t, glyphPlane(t, c.SqDiff).Pix, got.Pix, 1e-3, c.Name)
	}

	_, ok := pixel.CrossCorr(pixel.NewPlane(3, 3), pixel.NewPlane(4, 2))
	assert.False(t, ok, "a template wider than the picture fits nowhere")

	_, ok = pixel.SquareDiff(pixel.NewPlane(3, 3), valobj.Plane{})
	assert.False(t, ok)
}

func TestGaussianBlurOpenMatchesOpenCV(t *testing.T) {
	cases := glyphCases(t, "blur")

	for i := range cases {
		c := cases[i]
		want := glyphPlane(t, c.Out)
		got := pixel.GaussianBlurOpen(glyphPlane(t, c.Pic), c.Sigma)

		require.Equal(t, want.Width, got.Width, c.Name)
		assert.InDeltaSlice(t, want.Pix, got.Pix, 1e-3, c.Name)
	}

	one := valobj.Plane{Pix: []float32{3, 9}, Stride: 2, Width: 2, Height: 1}
	assert.Equal(t, one.Pix, pixel.GaussianBlurOpen(one, 0).Pix)
}
