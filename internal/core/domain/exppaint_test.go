package domain

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// sampleGolden is one cv2.remap case of testdata/golden/pixel: a design
// picture, the scale and corner it was drawn at, and OpenCV's output.
type sampleGolden struct {
	Name  string  `json:"name"`
	Op    string  `json:"op"`
	Scale float64 `json:"scale"`
	TX    float64 `json:"tx"`
	TY    float64 `json:"ty"`
	Pic   struct {
		File  string `json:"file"`
		Shape []int  `json:"shape"`
	} `json:"pic"`
	Out struct {
		File  string `json:"file"`
		Shape []int  `json:"shape"`
	} `json:"out"`
}

// goldenPlane reads a raw little-endian float32 picture of the goldens.
func goldenPlane(t *testing.T, file string, shape []int) valobj.Plane {
	t.Helper()
	require.Len(t, shape, 2, file)

	data, err := os.ReadFile(goldenDir + file)
	require.NoError(t, err)
	require.Len(t, data, 4*shape[0]*shape[1], file)

	p := valobj.Plane{Pix: make([]float32, shape[0]*shape[1]), Stride: shape[1], Width: shape[1], Height: shape[0]}

	for i := range p.Pix {
		p.Pix[i] = math.Float32frombits(binary.LittleEndian.Uint32(data[i*4:]))
	}

	return p
}

func TestSampleDesignMatchesOpenCVsRemap(t *testing.T) {
	data, err := os.ReadFile(goldenDir + "manifest.json")
	require.NoError(t, err)

	var manifest struct {
		Cases []sampleGolden `json:"cases"`
	}

	require.NoError(t, json.Unmarshal(data, &manifest))

	// The golden sample computes the coordinates in double precision,
	// hands them to cv2.remap as float32, and remap rounds them to 1/32 of
	// a pixel. sampleDesign does the same, so only float32 rounding in the
	// weighted sum is left: under 1e-6 for values in 0..1.
	const tolerance = 1e-6

	seen := 0
	worst := 0.0

	for i := range manifest.Cases {
		c := manifest.Cases[i]
		if c.Op != "sample" {
			continue
		}

		seen++

		pic := goldenPlane(t, c.Pic.File, c.Pic.Shape)
		want := goldenPlane(t, c.Out.File, c.Out.Shape)
		got := sampleDesign(pic, c.Scale, c.TX, c.TY, want.Width, want.Height)

		require.Equal(t, want.Width, got.Width, c.Name)
		require.Equal(t, want.Height, got.Height, c.Name)

		for j := range want.Pix {
			worst = math.Max(worst, math.Abs(float64(got.Pix[j])-float64(want.Pix[j])))
		}
	}

	require.Equal(t, 14, seen, "the sample goldens")
	assert.LessOrEqual(t, worst, tolerance)
	t.Logf("sampleDesign against cv2.remap over %d cases: largest difference %.3g", seen, worst)
}

func TestSampleDesignAtDesignSizeIsThePictureItself(t *testing.T) {
	painter := expPainter{font: testFont(t)}
	pic := painter.canvas("68,601 [71.68%]")

	// Scale 1 with the corner on a pixel: every frame pixel is a design
	// pixel. One more row and column fall outside and are empty.
	got := sampleDesign(pic, 1, 0, 0, pic.Width+1, pic.Height+1)

	for y := range pic.Height {
		for x := range pic.Width {
			require.InDelta(t, pic.Pix[y*pic.Stride+x], got.Pix[y*got.Stride+x], 0, "at %d,%d", x, y)
		}
	}

	for y := range got.Height {
		assert.Zero(t, got.Pix[y*got.Stride+pic.Width])
	}

	// Nothing asked for, nothing given; neither panics.
	assert.Zero(t, sampleDesign(pic, 1, 0, 0, 0, 0).Width)
	assert.Zero(t, sampleDesign(pic, 1, 0, 0, -3, 5).Width)
}

func TestPainterLaysTheLineOutAsTheFontSays(t *testing.T) {
	painter := expPainter{font: testFont(t)}

	// "68,601 [71.68%]": a digit's cell is 6 wide, a comma's 5, the dot's
	// 4, the opening bracket's 6 (with the gap before it; the space itself
	// is skipped), the percent sign's 9.
	items := painter.positions("68,601 [71.68%]")
	require.Len(t, items, 14)

	chars := make([]rune, len(items))
	pens := make([]int, len(items))

	for i := range items {
		chars[i], pens[i] = items[i].char, items[i].pen
	}

	assert.Equal(t, []rune("68,601[71.68%]"), chars)
	assert.Equal(t, []int{0, 6, 12, 17, 23, 29, 35, 41, 47, 53, 57, 63, 69, 78}, pens)

	// The '1' is two pixels wide and sits one pixel into its cell, the
	// bracket two.
	assert.Equal(t, 30, items[5].ink)
	assert.Equal(t, 37, items[6].ink)

	// A character the font does not have is skipped.
	assert.Len(t, painter.positions("6x8 ?"), 2)

	canvas := painter.canvas("68,601 [71.68%]")
	last := items[len(items)-1]
	assert.Equal(t, 7, canvas.Height)
	assert.Equal(t, last.ink+last.glyph.W, canvas.Width)

	// Coverage is 0..1, and the ink is there.
	lit := 0

	for i := range canvas.Pix {
		require.GreaterOrEqual(t, canvas.Pix[i], float32(0))
		require.LessOrEqual(t, canvas.Pix[i], float32(1))

		if canvas.Pix[i] > 0.5 {
			lit++
		}
	}

	assert.Greater(t, lit, 100)

	// No glyph at all: an empty picture.
	assert.Zero(t, painter.canvas("  ").Width)
}

func TestPainterDigitCellsAndLabel(t *testing.T) {
	font := testFont(t)
	painter := expPainter{font: font}

	for _, digit := range expDigits {
		cell := painter.digitCell(digit)
		require.Equal(t, digitCellWidth, cell.Width)
		require.Equal(t, 7, cell.Height)

		// The glyph sits at its own offset in the cell, and the cell's
		// last column is the gap to the next digit.
		g := font.Glyphs[digit]

		for y := range g.Rows {
			for x := range g.Rows[y] {
				require.InDelta(t, float32(g.Rows[y][x])/255, cell.Pix[y*cell.Stride+g.X0+x], 0)
			}

			require.Zero(t, cell.Pix[y*cell.Stride+digitCellWidth-1])
		}
	}

	label := painter.label()
	assert.Equal(t, font.Label.W, label.Width)
	assert.Equal(t, font.Label.H, label.Height)
	assert.InDelta(t, float32(font.Label.Rows[3][4])/255, label.Pix[3*label.Stride+4], 0)
}
