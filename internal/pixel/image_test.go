package pixel_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

func TestClip(t *testing.T) {
	cases := []struct {
		name string
		in   valobj.Rect
		want valobj.Rect
	}{
		{"inside", valobj.Rect{X: 2, Y: 3, W: 4, H: 5}, valobj.Rect{X: 2, Y: 3, W: 4, H: 5}},
		{"all of it", valobj.Rect{W: 10, H: 8}, valobj.Rect{W: 10, H: 8}},
		{"over the right and bottom", valobj.Rect{X: 7, Y: 6, W: 9, H: 9}, valobj.Rect{X: 7, Y: 6, W: 3, H: 2}},
		{"over the left and top", valobj.Rect{X: -3, Y: -2, W: 5, H: 5}, valobj.Rect{W: 2, H: 3}},
		{"around it", valobj.Rect{X: -5, Y: -5, W: 50, H: 50}, valobj.Rect{W: 10, H: 8}},
		{"left of it", valobj.Rect{X: -9, Y: 0, W: 9, H: 3}, valobj.Rect{}},
		{"below it", valobj.Rect{X: 0, Y: 8, W: 3, H: 3}, valobj.Rect{}},
		{"no width", valobj.Rect{X: 1, Y: 1, W: 0, H: 3}, valobj.Rect{}},
		{"a negative size", valobj.Rect{X: 5, Y: 5, W: -2, H: -2}, valobj.Rect{}},
		{"as large as numbers go", valobj.Rect{X: 1, Y: 1, W: math.MaxInt, H: math.MaxInt}, valobj.Rect{X: 1, Y: 1, W: 9, H: 7}},
		{"as far left as numbers go", valobj.Rect{X: math.MinInt, Y: math.MinInt, W: math.MaxInt, H: math.MaxInt}, valobj.Rect{}},
		{"as far right as numbers go", valobj.Rect{X: math.MaxInt, Y: math.MaxInt, W: math.MaxInt, H: math.MaxInt}, valobj.Rect{}},
	}

	for i := range cases {
		assert.Equal(t, cases[i].want, pixel.Clip(cases[i].in, 10, 8), cases[i].name)
	}

	assert.Equal(t, valobj.Rect{}, pixel.Clip(valobj.Rect{W: 5, H: 5}, 0, 0), "nothing lies inside an empty picture")
}

func TestViewSharesPixelsAndCopyDoesNot(t *testing.T) {
	frame := pixel.NewFrame(6, 4)
	frame.Scale = 2

	for i := range frame.Pix {
		frame.Pix[i] = uint8(i)
	}

	view, ok := pixel.View(frame, valobj.Rect{X: 2, Y: 1, W: 3, H: 2})
	require.True(t, ok)
	assert.Equal(t, 3, view.Width)
	assert.Equal(t, 2, view.Height)
	assert.Equal(t, frame.Stride, view.Stride)
	assert.InDelta(t, 2.0, view.Scale, 0)

	// Pixel (0, 0) of the view is pixel (2, 1) of the frame, and (2, 1) of
	// the view, its last, is (4, 2).
	assert.Equal(t, frame.Pix[1*frame.Stride+2*4], view.Pix[0])
	assert.Equal(t, frame.Pix[2*frame.Stride+4*4+3], view.Pix[1*view.Stride+2*4+3])
	assert.Len(t, view.Pix, view.Stride+3*4, "the view ends with its last pixel")

	view.Pix[0] = 200
	assert.Equal(t, uint8(200), frame.Pix[1*frame.Stride+2*4], "a view writes through")

	// A copy has its own, packed rows.
	own := pixel.Copy(view)
	assert.Equal(t, 12, own.Stride)
	assert.Len(t, own.Pix, 24)
	assert.InDelta(t, 2.0, own.Scale, 0)
	assert.Equal(t, view.Pix[:12], own.Pix[:12])
	assert.Equal(t, view.Pix[view.Stride:view.Stride+12], own.Pix[12:])

	own.Pix[0] = 7
	assert.Equal(t, uint8(200), view.Pix[0])

	// A view that reaches past the frame is clipped; one outside is none.
	edge, ok := pixel.View(frame, valobj.Rect{X: 4, Y: 3, W: 10, H: 10})
	require.True(t, ok)
	assert.Equal(t, 2, edge.Width)
	assert.Equal(t, 1, edge.Height)

	_, ok = pixel.View(frame, valobj.Rect{X: 6, Y: 0, W: 2, H: 2})
	assert.False(t, ok)

	_, ok = pixel.View(frame, valobj.Rect{})
	assert.False(t, ok)
}

func TestNewPicturesOfNoSize(t *testing.T) {
	assert.Empty(t, pixel.NewGray(-1, 5).Pix)
	assert.Empty(t, pixel.NewPlane(5, -1).Pix)

	frame := pixel.NewFrame(-2, -2)
	assert.Zero(t, frame.Width)
	assert.Zero(t, frame.Height)
	assert.InDelta(t, 1.0, frame.Scale, 0)
}

func TestResizeRefusesWhatOpenCVWould(t *testing.T) {
	frame := pixel.NewFrame(8, 6)
	plane := pixel.NewPlane(8, 6)

	// INTER_AREA is used only to shrink; a factor above 1 is another
	// method in OpenCV, so it is refused here.
	_, ok := pixel.ResizeArea(frame, 1.5, 1.5)
	assert.False(t, ok)

	_, ok = pixel.ResizeArea(frame, 0, 0.5)
	assert.False(t, ok)

	_, ok = pixel.ResizeArea(frame, math.NaN(), 0.5)
	assert.False(t, ok)

	_, ok = pixel.ResizeArea(frame, 0.01, 0.01)
	assert.False(t, ok, "nothing is left of the picture")

	_, ok = pixel.ResizeAreaPlane(plane, 9, 6)
	assert.False(t, ok)

	_, ok = pixel.ResizeAreaPlane(plane, 0, 3)
	assert.False(t, ok)

	_, ok = pixel.ResizeLinear(frame, -1, 1)
	assert.False(t, ok)

	_, ok = pixel.ResizeLinear(pixel.NewFrame(0, 0), 2, 2)
	assert.False(t, ok)

	_, ok = pixel.ResizeLinear(frame, 0.01, 0.01)
	assert.False(t, ok)

	_, ok = pixel.ResizeCubicPlane(plane, 0, 2)
	assert.False(t, ok)

	_, ok = pixel.ResizeCubicPlane(pixel.NewPlane(0, 0), 2, 2)
	assert.False(t, ok)

	// The same size is a copy.
	same, ok := pixel.ResizeArea(frame, 1, 1)
	require.True(t, ok)
	assert.Equal(t, 8, same.Width)
	assert.Equal(t, 6, same.Height)
}

func TestRepeatedTellsAPictureWhosePixelsAreRepeated(t *testing.T) {
	small := pixel.NewFrame(5, 4)
	for i := range small.Pix {
		small.Pix[i] = uint8(i*37 + i/7)
	}

	for n := 2; n <= 3; n++ {
		big := pixel.NewFrame(small.Width*n+3, small.Height*n+2)
		at := valobj.Rect{X: 3, Y: 2, W: small.Width * n, H: small.Height * n}

		for y := range at.H {
			for x := range at.W {
				copy(big.Pix[(at.Y+y)*big.Stride+(at.X+x)*4:(at.Y+y)*big.Stride+(at.X+x)*4+4], small.Pix[(y/n)*small.Stride+(x/n)*4:(y/n)*small.Stride+(x/n)*4+4])
			}
		}

		assert.True(t, pixel.Repeated(big, at, n), "n=%d", n)
		assert.False(t, pixel.Repeated(big, valobj.Rect{X: at.X + 1, Y: at.Y, W: at.W - n, H: at.H}, n), "n=%d: off by one across", n)
		assert.False(t, pixel.Repeated(big, valobj.Rect{X: at.X, Y: at.Y + 1, W: at.W, H: at.H - n}, n), "n=%d: off by one down", n)
		assert.False(t, pixel.Repeated(big, valobj.Rect{X: at.X, Y: at.Y, W: at.W - 1, H: at.H}, n), "n=%d: not whole blocks", n)
		assert.False(t, pixel.Repeated(big, valobj.Rect{X: at.X, Y: at.Y, W: at.W + n, H: at.H}, n), "n=%d: outside the picture", n)
		assert.False(t, pixel.Repeated(big, at, 1))

		// Thinned, it is the small picture again.
		thin := pixel.NewFrame(small.Width, small.Height)
		require.True(t, pixel.Thin(thin, big, at, n))
		assert.Equal(t, small.Pix, thin.Pix, "n=%d", n)
		assert.False(t, pixel.Thin(pixel.NewFrame(small.Width+1, small.Height), big, at, n))

		// One pixel changed anywhere and it is not repeated any more: the
		// last pixel of a block across, and of a block down.
		spots := [][2]int{{at.X + n - 1, at.Y}, {at.X, at.Y + n - 1}, {at.X + at.W - 1, at.Y + at.H - 1}}

		for i := range spots {
			changed := pixel.Copy(big)
			changed.Pix[spots[i][1]*changed.Stride+spots[i][0]*4+1] ^= 1
			assert.False(t, pixel.Repeated(changed, at, n), "n=%d spot %d", n, i)
		}
	}
}
