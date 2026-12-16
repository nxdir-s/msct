package domain

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"math/rand"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Where the tests' files are, from this package.
const (
	framesDir string = "../../../testdata/frames/"
	synthDir  string = "../../../testdata/synth/exp/"
	goldenDir string = "../../../testdata/golden/pixel/"
	fontPath  string = "../../../assets/exp_font.json"
)

// expFixtures is the real EXP bar frames of testdata/frames, in name
// order. Every one shows "EXP. 68,601 [71.68%]".
func expFixtures() []string {
	return []string{
		"exp_full-1280x720.png",
		"exp_full-1920x1080.png",
		"exp_win-1024x768.png",
		"exp_win-1280x720.png",
		"exp_win-1920x1080.png",
		"exp_win-1920x1200.png",
	}
}

// testFont parses assets/exp_font.json. The domain may not import the
// assets package, so the test reads the file.
func testFont(t testing.TB) *entity.ExpFont {
	t.Helper()

	data, err := os.ReadFile(fontPath)
	require.NoError(t, err)

	font, err := entity.ParseExpFont(data)
	require.NoError(t, err)

	return font
}

// testReader is the EXP reader as production wires it.
func testReader(t testing.TB) *ExpReader {
	t.Helper()

	return NewExpReader(DefaultRules(), testFont(t))
}

// loadFrame reads a PNG the way cv2.imread does: colours as stored, alpha
// dropped. A grey PNG becomes a frame with three equal channels.
func loadFrame(t testing.TB, path string) *valobj.Frame {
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

	// The layouts a PNG of colours or of greys decodes to are copied
	// straight from their bytes, which is what the colour model would
	// give for each pixel (a PNG without alpha decodes to RGBA with every
	// pixel opaque, so nothing in it is premultiplied): going through the
	// model costs seconds for one capture under the race detector.
	switch src := img.(type) {
	case *image.NRGBA:
		swapRedBlue(f, src.Pix, src.Stride)
	case *image.RGBA:
		swapRedBlue(f, src.Pix, src.Stride)
	case *image.Gray:
		for y := range f.Height {
			row := src.Pix[y*src.Stride : y*src.Stride+f.Width]
			dst := f.Pix[y*f.Stride : y*f.Stride+f.Width*4]

			for x := range row {
				dst[x*4], dst[x*4+1], dst[x*4+2], dst[x*4+3] = row[x], row[x], row[x], 0xff
			}
		}
	default:
		for y := range f.Height {
			for x := range f.Width {
				c := color.NRGBAModel.Convert(img.At(bounds.Min.X+x, bounds.Min.Y+y)).(color.NRGBA)
				at := y*f.Stride + x*4
				f.Pix[at], f.Pix[at+1], f.Pix[at+2], f.Pix[at+3] = c.B, c.G, c.R, 0xff
			}
		}
	}

	return f
}

// swapRedBlue fills f from rows of red, green, blue, alpha bytes: the
// colours as they are, every pixel opaque.
func swapRedBlue(f *valobj.Frame, pix []uint8, stride int) {
	for y := range f.Height {
		row := pix[y*stride : y*stride+f.Width*4]
		dst := f.Pix[y*f.Stride : y*f.Stride+f.Width*4]

		for x := 0; x < len(row); x += 4 {
			dst[x], dst[x+1], dst[x+2], dst[x+3] = row[x+2], row[x+1], row[x], 0xff
		}
	}
}

// whole is the area that covers all of f.
func whole(f *valobj.Frame) valobj.Rect {
	return valobj.Rect{W: f.Width, H: f.Height}
}

// columns is f without the columns from to (inclusive) up to until
// (exclusive): the rest slides left, as numpy's hstack of the two sides.
func columns(f *valobj.Frame, from, until int) *valobj.Frame {
	from = min(max(from, 0), f.Width)
	until = min(max(until, from), f.Width)
	out := pixel.NewFrame(f.Width-(until-from), f.Height)

	for y := range f.Height {
		src := f.Pix[y*f.Stride:]
		dst := out.Pix[y*out.Stride:]

		copy(dst[:from*4], src[:from*4])
		copy(dst[from*4:], src[until*4:f.Width*4])
	}

	return out
}

// percentOnly is the same bar the way the game draws it past a million EXP:
// the number cut out, "EXP. [71.68%]": the columns from the number's first
// pixel to the middle-right of its last digit are taken out and the rest
// slides left.
func percentOnly(t testing.TB, finder *ExpFinder, f *valobj.Frame) *valobj.Frame {
	t.Helper()

	lay, ok := finder.Find(f, valobj.Rect{})
	require.True(t, ok, "the bar must be found before its number can be cut out")
	require.NotEmpty(t, lay.Exp)

	last := lay.Exp[len(lay.Exp)-1]

	return columns(f, lay.Box.X, int(last.CenterX+last.Width/2)+1)
}

// fill paints r of f (clipped) in one colour.
func fill(f *valobj.Frame, r valobj.Rect, b, g, red uint8) {
	r = pixel.Clip(r, f.Width, f.Height)

	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			at := y*f.Stride + x*4
			f.Pix[at], f.Pix[at+1], f.Pix[at+2], f.Pix[at+3] = b, g, red, 0xff
		}
	}
}

// paste copies src into dst with its top left corner at (x0, y0), clipped.
func paste(dst, src *valobj.Frame, x0, y0 int) {
	for y := range src.Height {
		for x := range src.Width {
			dx, dy := x0+x, y0+y
			if dx < 0 || dy < 0 || dx >= dst.Width || dy >= dst.Height {
				continue
			}

			copy(dst.Pix[dy*dst.Stride+dx*4:dy*dst.Stride+dx*4+4], src.Pix[y*src.Stride+x*4:y*src.Stride+x*4+4])
		}
	}
}

// grain adds normal noise of standard deviation sigma to every colour of a
// copy of f, drawn from math/rand with the given seed.
func grain(f *valobj.Frame, sigma float64, seed int64) *valobj.Frame {
	out := pixel.Copy(f)
	rng := rand.New(rand.NewSource(seed))

	for y := range out.Height {
		row := out.Pix[y*out.Stride:]

		for x := range out.Width {
			for c := range 3 {
				v := float64(row[x*4+c]) + rng.NormFloat64()*sigma
				row[x*4+c] = uint8(math.Min(math.Max(v, 0), 255))
			}
		}
	}

	return out
}

// mirrored is f flipped left to right.
func mirrored(f *valobj.Frame) *valobj.Frame {
	out := pixel.NewFrame(f.Width, f.Height)

	for y := range f.Height {
		for x := range f.Width {
			copy(out.Pix[y*out.Stride+x*4:y*out.Stride+x*4+4], f.Pix[y*f.Stride+(f.Width-1-x)*4:y*f.Stride+(f.Width-1-x)*4+4])
		}
	}

	return out
}

// stacked is a above b (numpy's vstack); both are as wide as a.
func stacked(a, b *valobj.Frame) *valobj.Frame {
	out := pixel.NewFrame(a.Width, a.Height+b.Height)

	paste(out, a, 0, 0)
	paste(out, b, 0, a.Height)

	return out
}

// answer is what a look gave, for comparing with the truth: nothing, or a
// number and a percentage, or a percentage alone.
type answer struct {
	ok          bool
	exp         int64
	pct         float64
	percentOnly bool
}

// lookAt finds and reads the line in the whole of f.
func lookAt(r *ExpReader, f *valobj.Frame) answer {
	lay, ok := r.Find(f, valobj.Rect{})
	if !ok {
		return answer{}
	}

	got, ok := r.Read(f, lay)
	if !ok {
		return answer{}
	}

	return answer{ok: true, exp: got.Exp, pct: got.Percent, percentOnly: got.PercentOnly}
}

// tally counts how a batch of looks went against the one true answer.
type tally struct {
	read     int
	declined int
	wrong    []string
}

// add counts one look: right, declined (no answer), or wrong.
func (c *tally) add(name string, got, truth answer) {
	switch {
	case !got.ok:
		c.declined++
	case got == truth:
		c.read++
	default:
		c.wrong = append(c.wrong, name)
	}
}
