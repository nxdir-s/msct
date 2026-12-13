package domain

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// repeatTestPicture is a w x h picture whose every pixel is another colour,
// as random as a small generator makes them and the same at every run: a
// picture with texture all over, which can be repeated in one way only.
func repeatTestPicture(w, h int, seed uint32) *valobj.Frame {
	f := pixel.NewFrame(w, h)
	state := seed

	for y := range h {
		for x := range w {
			at := y*f.Stride + x*4

			for c := range 3 {
				state = state*1664525 + 1013904223
				f.Pix[at+c] = uint8(state >> 24)
			}

			f.Pix[at+3] = 0xff
		}
	}

	return f
}

// repeatTestCapture is what a display with n pixels per point shows of src:
// a w x h capture in which the pixel (x, y) of src is the n x n block at
// (offX + x*n, offY + y*n). What lies before the first block or after the
// last pixel of src is the colour of a window's border. A w or h of zero is
// the size that holds all of src and nothing after it.
func repeatTestCapture(src *valobj.Frame, n, offX, offY, w, h int) *valobj.Frame {
	if w == 0 {
		w = offX + n*src.Width
	}

	if h == 0 {
		h = offY + n*src.Height
	}

	out := pixel.NewFrame(w, h)
	out.Scale = src.Scale * float64(n)

	for y := range h {
		sy := (y - offY) / n

		for x := range w {
			sx := (x - offX) / n
			at := y*out.Stride + x*4

			if x < offX || y < offY || sx >= src.Width || sy >= src.Height {
				out.Pix[at], out.Pix[at+1], out.Pix[at+2], out.Pix[at+3] = 96, 64, 24, 0xff

				continue
			}

			copy(out.Pix[at:at+4], src.Pix[sy*src.Stride+sx*4:sy*src.Stride+sx*4+4])
		}
	}

	return out
}

// repeatTestFlat is a w x h picture of one colour.
func repeatTestFlat(w, h int) *valobj.Frame {
	f := pixel.NewFrame(w, h)
	fill(f, whole(f), 30, 30, 30)

	return f
}

// repeatTestNudge makes the pixel (x, y) of f a shade off what it was.
func repeatTestNudge(f *valobj.Frame, x, y int) {
	f.Pix[y*f.Stride+x*4] ^= 0x40
}

// repeatTestPixel is the four bytes of the pixel (x, y) of f.
func repeatTestPixel(f *valobj.Frame, x, y int) []uint8 {
	return f.Pix[y*f.Stride+x*4 : y*f.Stride+x*4+4]
}

// repeatTestPacked is the pixels of f row by row with nothing between the
// rows, whatever its stride.
func repeatTestPacked(f *valobj.Frame) []uint8 {
	out := make([]uint8, 0, f.Width*f.Height*4)

	for y := range f.Height {
		out = append(out, f.Pix[y*f.Stride:y*f.Stride+f.Width*4]...)
	}

	return out
}

// A picture with texture says how it is repeated, and from which pixel.
func TestClientAreaRepeatFindsHowAPictureIsRepeated(t *testing.T) {
	tests := []struct {
		name       string
		n          int
		offX, offY int
		// w and h are the capture's size; zero: just what holds the
		// picture.
		w, h int
		want valobj.Repeat
	}{
		{"twice, from the first pixel", 2, 0, 0, 0, 0, valobj.Repeat{N: 2}},
		{"twice, one pixel in", 2, 1, 0, 0, 0, valobj.Repeat{N: 2, X: 1}},
		{"twice, one pixel down", 2, 0, 1, 0, 0, valobj.Repeat{N: 2, Y: 1}},
		{"twice, one pixel in and one down", 2, 1, 1, 0, 0, valobj.Repeat{N: 2, X: 1, Y: 1}},
		// The owner's window: the border in the first column, and so half
		// a block left over in the last.
		{"twice, one pixel in, in a capture of an even width", 2, 1, 0, 240, 200, valobj.Repeat{N: 2, X: 1}},
		{"three times, from the first pixel", 3, 0, 0, 0, 0, valobj.Repeat{N: 3}},
		{"three times, two pixels in and one down", 3, 2, 1, 0, 0, valobj.Repeat{N: 3, X: 2, Y: 1}},
		{"three times, one pixel in and two down, with pixels left over", 3, 1, 2, 364, 304, valobj.Repeat{N: 3, X: 1, Y: 2}},
		{"not repeated", 1, 0, 0, 0, 0, valobj.Repeat{N: 1}},
	}

	area := NewClientArea(DefaultRules())

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			capture := repeatTestCapture(repeatTestPicture(120, 100, uint32(7+i)), tt.n, tt.offX, tt.offY, tt.w, tt.h)

			got, ok := area.Repeat(capture, valobj.Repeat{N: 1})

			assert.True(t, ok, "a picture with texture can say")
			assert.Equal(t, tt.want, got)
			assert.Equal(t, tt.n > 1, got.Repeated())

			// What the look before knew makes no difference to the answer,
			// right or wrong.
			lasts := []valobj.Repeat{{}, tt.want, {N: 2, X: 1, Y: 1}, {N: 3, X: 1}, {N: 2, X: 2}, {N: 2, X: -1}, {N: 2, Y: 7}}

			for j := range lasts {
				got, ok = area.Repeat(capture, lasts[j])

				assert.True(t, ok, "after %+v", lasts[j])
				assert.Equal(t, tt.want, got, "after %+v", lasts[j])
			}
		})
	}
}

// The client area cut out of a window's capture is a view of it: its rows
// are further apart than they are wide. It is asked and thinned all the
// same.
func TestClientAreaRepeatOnAViewOfACapture(t *testing.T) {
	src := repeatTestPicture(120, 100, 3)
	window := repeatTestPicture(300, 280, 4)

	paste(window, repeatTestCapture(src, 2, 1, 0, 241, 200), 20, 56)

	client, ok := pixel.View(window, valobj.Rect{X: 20, Y: 56, W: 241, H: 200})
	require.True(t, ok)
	require.Greater(t, client.Stride, client.Width*4)

	got, said := NewClientArea(DefaultRules()).Repeat(client, valobj.Repeat{N: 1})

	assert.True(t, said)
	assert.Equal(t, valobj.Repeat{N: 2, X: 1}, got)

	small := Thinned(client, got, nil)

	assert.Equal(t, 120, small.Width)
	assert.Equal(t, 100, small.Height)
	assert.Equal(t, src.Pix, repeatTestPacked(small))
}

// A picture of one colour is repeated from every pixel alike: nothing can
// be said, and the caller keeps what it knew.
func TestClientAreaRepeatCannotSayOnAFlatPicture(t *testing.T) {
	area := NewClientArea(DefaultRules())

	got, ok := area.Repeat(repeatTestFlat(400, 300), valobj.Repeat{N: 1})

	assert.False(t, ok)
	assert.Equal(t, valobj.Repeat{N: 1}, got)

	got, ok = area.Repeat(repeatTestFlat(400, 300), valobj.Repeat{})

	assert.False(t, ok)
	assert.Equal(t, valobj.Repeat{N: 1}, got)

	// Whatever the look before knew.
	lasts := []valobj.Repeat{{N: 2}, {N: 2, X: 1}, {N: 3, X: 2, Y: 1}}

	for i := range lasts {
		_, ok = area.Repeat(repeatTestFlat(400, 300), lasts[i])
		assert.False(t, ok, "after %+v", lasts[i])
	}

	// A flat picture inside a border drawn at the display's pixels: the
	// outermost blocks are not asked, so it is as flat.
	framed := repeatTestPicture(400, 300, 5)
	fill(framed, valobj.Rect{X: 16, Y: 16, W: 400 - 32, H: 300 - 32}, 30, 30, 30)

	got, ok = area.Repeat(framed, valobj.Repeat{N: 1})

	assert.False(t, ok)
	assert.Equal(t, valobj.Repeat{N: 1}, got)

	// Bands of colour from edge to edge are repeated from every pixel of
	// a row alike: they cannot say where the blocks start either.
	bands := pixel.NewFrame(400, 300)
	rows := repeatTestPicture(1, 150, 6)

	for y := range bands.Height {
		c := repeatTestPixel(rows, 0, y/2)
		fill(bands, valobj.Rect{X: 0, Y: y, W: bands.Width, H: 1}, c[0], c[1], c[2])
	}

	got, ok = area.Repeat(bands, valobj.Repeat{N: 1})

	assert.False(t, ok)
	assert.Equal(t, valobj.Repeat{N: 1}, got)

	// No picture at all is not repeated.
	got, ok = area.Repeat(nil, valobj.Repeat{N: 2})

	assert.True(t, ok)
	assert.Equal(t, valobj.Repeat{N: 1}, got)

	got, ok = area.Repeat(&valobj.Frame{}, valobj.Repeat{N: 2})

	assert.True(t, ok)
	assert.Equal(t, valobj.Repeat{N: 1}, got)
}

// Everything inside the outermost blocks must be repeated, to the pixel: a
// picture repeated in half of its area, or in all but one pixel, is not.
func TestClientAreaRepeatWantsTheWholePictureRepeated(t *testing.T) {
	area := NewClientArea(DefaultRules())
	edge := DefaultRules().Window.RepeatEdge

	doubled := func() *valobj.Frame {
		return repeatTestCapture(repeatTestPicture(120, 100, 11), 2, 0, 0, 0, 0)
	}

	t.Run("half of it", func(t *testing.T) {
		tests := []struct {
			name string
			over valobj.Rect
		}{
			{"the right half", valobj.Rect{X: 120, Y: 0, W: 120, H: 200}},
			{"the left half", valobj.Rect{X: 0, Y: 0, W: 120, H: 200}},
			{"the lower half", valobj.Rect{X: 0, Y: 100, W: 240, H: 100}},
			{"the upper half", valobj.Rect{X: 0, Y: 0, W: 240, H: 100}},
		}

		for i := range tests {
			capture := doubled()
			own, ok := pixel.View(repeatTestPicture(240, 200, 12), tests[i].over)
			require.True(t, ok)

			paste(capture, pixel.Copy(own), tests[i].over.X, tests[i].over.Y)

			got, said := area.Repeat(capture, valobj.Repeat{N: 1})

			assert.True(t, said, tests[i].name)
			assert.Equal(t, valobj.Repeat{N: 1}, got, tests[i].name)

			// Not even when the look before read a repeated picture.
			got, said = area.Repeat(capture, valobj.Repeat{N: 2})

			assert.True(t, said, tests[i].name)
			assert.Equal(t, valobj.Repeat{N: 1}, got, tests[i].name)
		}
	})

	t.Run("one pixel", func(t *testing.T) {
		// Each pixel of a block in turn, in a row of blocks the quick first
		// pass looks at and in one it does not.
		spots := []valobj.Point{{X: 120, Y: 96}, {X: 121, Y: 96}, {X: 120, Y: 97}, {X: 121, Y: 97}, {X: 77, Y: 131}, {X: 16, Y: 16}, {X: 223, Y: 183}}

		for i := range spots {
			capture := doubled()
			repeatTestNudge(capture, spots[i].X, spots[i].Y)

			got, said := area.Repeat(capture, valobj.Repeat{N: 2})

			assert.True(t, said, "%+v", spots[i])
			assert.Equal(t, valobj.Repeat{N: 1}, got, "%+v", spots[i])
		}
	})

	t.Run("but for the outermost blocks", func(t *testing.T) {
		// The window's border, the shadow of its title bar and its round
		// corners are drawn at the display's pixels over the game's.
		require.Equal(t, 8, edge)

		spots := []valobj.Point{{X: 0, Y: 0}, {X: 15, Y: 100}, {X: 100, Y: 15}, {X: 224, Y: 100}, {X: 100, Y: 184}, {X: 239, Y: 199}}

		for i := range spots {
			capture := doubled()
			repeatTestNudge(capture, spots[i].X, spots[i].Y)

			got, said := area.Repeat(capture, valobj.Repeat{N: 1})

			assert.True(t, said, "%+v", spots[i])
			assert.Equal(t, valobj.Repeat{N: 2}, got, "%+v", spots[i])
		}

		// A whole border column, a darkened row under the title bar and a
		// corner cut off, together.
		capture := doubled()
		own := repeatTestPicture(240, 200, 13)

		for y := range capture.Height {
			copy(repeatTestPixel(capture, 0, y), repeatTestPixel(own, 0, y))
		}

		for x := range capture.Width {
			for y := range 3 {
				copy(repeatTestPixel(capture, x, y), repeatTestPixel(own, x, y))
			}
		}

		for y := 188; y < 200; y++ {
			for x := range 12 - (199 - y) {
				copy(repeatTestPixel(capture, x, y), []uint8{0, 0, 0, 0})
			}
		}

		got, said := area.Repeat(capture, valobj.Repeat{N: 1})

		assert.True(t, said)
		assert.Equal(t, valobj.Repeat{N: 2}, got)
	})
}

// Only a picture at least Rules.Window.RepeatMin blocks wide and tall
// inside its outermost blocks is asked; a smaller one is read as it is.
func TestClientAreaRepeatLeavesASmallPictureAlone(t *testing.T) {
	rules := DefaultRules()
	area := NewClientArea(rules)
	least := rules.Window.RepeatMin + 2*rules.Window.RepeatEdge

	require.Equal(t, 80, least)

	tests := []struct {
		w, h int
		want valobj.Repeat
	}{
		{least, least, valobj.Repeat{N: 2}},
		{least + 40, least, valobj.Repeat{N: 2}},
		{least - 1, least + 40, valobj.Repeat{N: 1}},
		{least + 40, least - 1, valobj.Repeat{N: 1}},
		{20, 20, valobj.Repeat{N: 1}},
	}

	for i := range tests {
		capture := repeatTestCapture(repeatTestPicture(tests[i].w, tests[i].h, 21), 2, 0, 0, 0, 0)

		got, ok := area.Repeat(capture, valobj.Repeat{N: 1})

		assert.True(t, ok, "%d x %d", tests[i].w, tests[i].h)
		assert.Equal(t, tests[i].want, got, "%d x %d", tests[i].w, tests[i].h)
	}
}

// What the picture before gave is tried first: a picture that can be read
// two ways (each pixel six times is each pixel three times and each pixel
// twice) is read the way the last one was.
func TestClientAreaRepeatTriesTheLastAnswerFirst(t *testing.T) {
	area := NewClientArea(DefaultRules())
	capture := repeatTestCapture(repeatTestPicture(60, 50, 31), 6, 0, 0, 0, 0)

	tests := []struct {
		name string
		last valobj.Repeat
		want valobj.Repeat
	}{
		{"nothing known: the largest first", valobj.Repeat{N: 1}, valobj.Repeat{N: 3}},
		{"three times", valobj.Repeat{N: 3}, valobj.Repeat{N: 3}},
		{"twice", valobj.Repeat{N: 2}, valobj.Repeat{N: 2}},
		{"twice from another pixel, which does not hold", valobj.Repeat{N: 2, X: 1}, valobj.Repeat{N: 3}},
		{"twice from a pixel outside the block", valobj.Repeat{N: 2, X: 2}, valobj.Repeat{N: 3}},
		{"twice from a pixel before the picture", valobj.Repeat{N: 2, Y: -2}, valobj.Repeat{N: 3}},
	}

	for i := range tests {
		got, ok := area.Repeat(capture, tests[i].last)

		assert.True(t, ok, tests[i].name)
		assert.Equal(t, tests[i].want, got, tests[i].name)
	}
}

// RepeatArea is the whole blocks of a picture.
func TestRepeatArea(t *testing.T) {
	tests := []struct {
		w, h int
		p    valobj.Repeat
		want valobj.Rect
	}{
		{240, 200, valobj.Repeat{N: 1}, valobj.Rect{W: 240, H: 200}},
		{240, 200, valobj.Repeat{}, valobj.Rect{W: 240, H: 200}},
		{240, 200, valobj.Repeat{N: 2}, valobj.Rect{W: 240, H: 200}},
		{241, 200, valobj.Repeat{N: 2, X: 1}, valobj.Rect{X: 1, W: 240, H: 200}},
		{240, 200, valobj.Repeat{N: 2, X: 1}, valobj.Rect{X: 1, W: 238, H: 200}},
		{240, 200, valobj.Repeat{N: 2, X: 1, Y: 1}, valobj.Rect{X: 1, Y: 1, W: 238, H: 198}},
		{241, 200, valobj.Repeat{N: 3, X: 2, Y: 1}, valobj.Rect{X: 2, Y: 1, W: 237, H: 198}},
		{1, 1, valobj.Repeat{N: 2, X: 1, Y: 1}, valobj.Rect{X: 1, Y: 1}},
	}

	for i := range tests {
		tt := &tests[i]

		assert.Equal(t, tt.want, RepeatArea(pixel.NewFrame(tt.w, tt.h), tt.p), "%d x %d, %+v", tt.w, tt.h, tt.p)
	}
}

// Thinned gives the game's own picture back, pixel for pixel.
func TestThinnedGivesTheSmallPictureBack(t *testing.T) {
	src := repeatTestPicture(100, 90, 41)
	src.Scale = 1

	tests := []struct {
		name string
		p    valobj.Repeat
		w, h int
		// lost is how many of the picture's last columns are no whole
		// block of the capture.
		lost int
	}{
		{"twice", valobj.Repeat{N: 2}, 0, 0, 0},
		{"twice, one pixel in and one down", valobj.Repeat{N: 2, X: 1, Y: 1}, 0, 0, 0},
		{"twice, one pixel in, with a pixel left over", valobj.Repeat{N: 2, X: 1}, 202, 180, 0},
		{"twice, one pixel in, the last block cut in half", valobj.Repeat{N: 2, X: 1}, 200, 180, 1},
		{"three times, two pixels in", valobj.Repeat{N: 3, X: 2}, 0, 0, 0},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			capture := repeatTestCapture(src, tt.p.N, tt.p.X, tt.p.Y, tt.w, tt.h)
			require.InDelta(t, float64(tt.p.N), capture.Scale, 0)

			before := append([]uint8(nil), capture.Pix...)
			want := columns(src, src.Width-tt.lost, src.Width)

			got := Thinned(capture, tt.p, nil)

			require.NotSame(t, capture, got)
			assert.Equal(t, want.Width, got.Width)
			assert.Equal(t, want.Height, got.Height)
			assert.Equal(t, want.Width*4, got.Stride)
			assert.Equal(t, want.Pix, got.Pix)
			assert.InDelta(t, 1.0, got.Scale, 0, "pixels per point: the capture's, divided")
			assert.Equal(t, before, capture.Pix, "the capture is left as it was")

			// Memory that is large enough is written into, even when it
			// holds another picture; memory that is too small is not.
			room := make([]uint8, 0, want.Width*want.Height*4+64)
			room = append(room, 0xaa, 0xbb)

			into := Thinned(capture, tt.p, room)

			assert.Equal(t, want.Pix, into.Pix)
			assert.Same(t, &room[:1][0], &into.Pix[0])

			tight := make([]uint8, want.Width*want.Height*4-1)

			apart := Thinned(capture, tt.p, tight)

			assert.Equal(t, want.Pix, apart.Pix)
			assert.NotSame(t, &tight[0], &apart.Pix[0])
		})
	}

	// A picture that is not repeated comes back as it is, and so does one
	// with no whole block in it.
	assert.Same(t, src, Thinned(src, valobj.Repeat{N: 1}, nil))
	assert.Same(t, src, Thinned(src, valobj.Repeat{}, nil))

	speck := pixel.NewFrame(1, 1)
	assert.Same(t, speck, Thinned(speck, valobj.Repeat{N: 2}, nil))
	assert.Same(t, speck, Thinned(speck, valobj.Repeat{N: 2, X: 1, Y: 1}, nil))
}

// Thin and Grow turn a place of the capture into the place of the thinned
// picture and back.
func TestRepeatThinAndGrow(t *testing.T) {
	// Not repeated: a place is itself.
	r := valobj.Rect{X: 5, Y: 7, W: 11, H: 13}

	assert.Equal(t, r, valobj.Repeat{N: 1}.Thin(r))
	assert.Equal(t, r, valobj.Repeat{N: 1}.Grow(r))
	assert.Equal(t, r, valobj.Repeat{}.Thin(r))
	assert.Equal(t, r, valobj.Repeat{}.Grow(r))
	assert.False(t, valobj.Repeat{}.Repeated())
	assert.False(t, valobj.Repeat{N: 1}.Repeated())
	assert.True(t, valobj.Repeat{N: 2}.Repeated())

	// By hand.
	twice, shifted, thrice := valobj.Repeat{N: 2}, valobj.Repeat{N: 2, X: 1}, valobj.Repeat{N: 3, X: 2, Y: 1}

	assert.Equal(t, valobj.Rect{X: 10, Y: 14, W: 22, H: 26}, twice.Grow(r))
	assert.Equal(t, valobj.Rect{X: 11, Y: 14, W: 22, H: 26}, shifted.Grow(r))
	assert.Equal(t, valobj.Rect{X: 17, Y: 22, W: 33, H: 39}, thrice.Grow(r))

	assert.Equal(t, valobj.Rect{X: 500, Y: 350, W: 200, H: 34}, twice.Thin(valobj.Rect{X: 1000, Y: 700, W: 400, H: 68}))
	// One pixel of the capture is the one thinned pixel it lies in.
	assert.Equal(t, valobj.Rect{X: 3, Y: 4, W: 1, H: 1}, twice.Thin(valobj.Rect{X: 7, Y: 9, W: 1, H: 1}))
	assert.Equal(t, valobj.Rect{X: 3, Y: 4, W: 1, H: 1}, shifted.Thin(valobj.Rect{X: 7, Y: 9, W: 1, H: 1}))
	assert.Equal(t, valobj.Rect{X: 3, Y: 4, W: 1, H: 1}, shifted.Thin(valobj.Rect{X: 8, Y: 9, W: 1, H: 1}))
	// Two pixels across a block's edge touch two thinned pixels.
	assert.Equal(t, valobj.Rect{X: 3, Y: 4, W: 2, H: 1}, twice.Thin(valobj.Rect{X: 7, Y: 9, W: 2, H: 1}))
	assert.Equal(t, valobj.Rect{X: 3, Y: 4, W: 1, H: 1}, shifted.Thin(valobj.Rect{X: 7, Y: 9, W: 2, H: 1}))
	// The border column before the first block is no pixel of the thinned
	// picture: it comes out as column -1, which a clip cuts off.
	assert.Equal(t, valobj.Rect{X: -1, Y: 0, W: 2, H: 5}, shifted.Thin(valobj.Rect{X: 0, Y: 0, W: 2, H: 10}))
	assert.Equal(t, valobj.Rect{X: 0, Y: 0, W: 1, H: 5}, pixel.Clip(shifted.Thin(valobj.Rect{X: 0, Y: 0, W: 2, H: 10}), 100, 100))
	assert.Equal(t, valobj.Rect{X: -1, Y: -1, W: 2, H: 2}, thrice.Thin(valobj.Rect{X: 0, Y: 0, W: 3, H: 2}))

	// No place stays no place.
	assert.True(t, twice.Thin(valobj.Rect{}).Empty())
	assert.True(t, shifted.Thin(valobj.Rect{X: 9, Y: 9}).Empty())
	assert.True(t, shifted.Grow(valobj.Rect{}).Empty())
	assert.Equal(t, valobj.Rect{}, valobj.Repeat{N: 2, X: 1, Y: 1}.Thin(valobj.Rect{}), "not the pixel before the first block")
	assert.Equal(t, valobj.Rect{}, thrice.Thin(valobj.Rect{}))

	// Round trips, for every way of repeating and places all over,
	// before the first block too.
	repeats := []valobj.Repeat{{N: 2}, {N: 2, X: 1}, {N: 2, Y: 1}, {N: 2, X: 1, Y: 1}, {N: 3}, {N: 3, X: 2, Y: 1}, {N: 3, X: 1, Y: 2}}

	for i := range repeats {
		p := repeats[i]

		for x := -3; x <= 7; x++ {
			for y := -2; y <= 5; y += 7 {
				for w := 1; w <= 7; w++ {
					small := valobj.Rect{X: x, Y: y, W: w, H: w + 2}

					// A place of the thinned picture, grown and thinned,
					// is itself.
					assert.Equal(t, small, p.Thin(p.Grow(small)), "%+v %+v", p, small)

					// A place of the capture, thinned and grown, is the
					// whole blocks it touches: it lies inside them, and
					// they reach no further than a block past it.
					place := valobj.Rect{X: x, Y: y, W: w, H: w + 2}
					blocks := p.Grow(p.Thin(place))

					assert.LessOrEqual(t, blocks.X, place.X, "%+v %+v", p, place)
					assert.LessOrEqual(t, blocks.Y, place.Y, "%+v %+v", p, place)
					assert.GreaterOrEqual(t, blocks.X+blocks.W, place.X+place.W, "%+v %+v", p, place)
					assert.GreaterOrEqual(t, blocks.Y+blocks.H, place.Y+place.H, "%+v %+v", p, place)
					assert.Greater(t, blocks.X+p.N, place.X, "%+v %+v", p, place)
					assert.Greater(t, blocks.Y+p.N, place.Y, "%+v %+v", p, place)
					assert.Less(t, blocks.X+blocks.W-p.N, place.X+place.W, "%+v %+v", p, place)
					assert.Less(t, blocks.Y+blocks.H-p.N, place.Y+place.H, "%+v %+v", p, place)
					assert.Zero(t, (blocks.X-p.X)%p.N, "%+v %+v", p, place)
					assert.Zero(t, blocks.W%p.N, "%+v %+v", p, place)
				}
			}
		}
	}
}

// repeatTestGame is the 1x game the Screen's own tests read, w pixels wide:
// "68,601 [71.68%]" at the bottom of a 768 row client area.
func repeatTestGame(t testing.TB, w int) *valobj.Frame {
	t.Helper()

	return gameFrame(t, w, 768, bar1x, 538, 730)
}

// repeatTestSameBlock asserts that the pixel (x, y) of a view's picture is
// the colour of the whole block of the capture the view says it stands for.
func repeatTestSameBlock(t testing.TB, capture *valobj.Frame, view *valobj.CaptureView, x, y int) {
	t.Helper()

	block := view.FrameRect(valobj.Rect{X: x, Y: y, W: 1, H: 1})
	want := repeatTestPixel(view.Image, x, y)

	for j := range block.H {
		for i := range block.W {
			require.Equal(t, want, repeatTestPixel(capture, block.X+i, block.Y+j), "the view's pixel (%d, %d) at the capture's (%d, %d)", x, y, block.X+i, block.Y+j)
		}
	}
}

// A capture whose pixels are repeated is read as the game drew it: the look
// gives what it gives on the game's own picture, in that picture's pixels,
// and says how the capture was repeated. Only the capture view is in the
// capture's pixels.
func TestScreenThinReadsARepeatedCaptureAsTheGameDrewIt(t *testing.T) {
	tests := []struct {
		name string
		// width is how wide the game's own picture is.
		width      int
		offX, offY int
		w, h       int
	}{
		{"from the first pixel", 1024, 0, 0, 0, 0},
		// The owner's window: 2 x 1024 columns, the first the window's
		// border, so 1023 whole blocks and a pixel left over.
		{"one pixel in, as the owner's window is", 1023, 1, 0, 2048, 1536},
		{"one pixel in and one down", 1024, 1, 1, 0, 0},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			small := repeatTestGame(t, tt.width)
			plain := newScreenUnderTest(t, small)
			want := plain.look(t, 0)

			require.Equal(t, valobj.LookOK, want.ExpStatus)
			require.Equal(t, valobj.Repeat{N: 1}, want.Repeat)
			require.NotNil(t, want.View)

			capture := repeatTestCapture(small, 2, tt.offX, tt.offY, tt.w, tt.h)
			s := newScreenUnderTest(t, capture)
			got := s.look(t, 0)

			// How it was repeated, and the size of what was read.
			assert.Equal(t, valobj.Repeat{N: 2, X: tt.offX, Y: tt.offY}, got.Repeat)
			assert.Equal(t, tt.width, got.Width)
			assert.Equal(t, 768, got.Height)

			// The same reading as on the game's own picture, to the last
			// field: the number, the scale fitted (1x, not the 2x the
			// capture shows it at), where the line is.
			require.Equal(t, valobj.LookOK, got.ExpStatus)
			assert.NoError(t, got.ExpErr)
			assert.Equal(t, int64(68601), got.Exp.Exp)
			assert.InDelta(t, 71.68, got.Exp.Percent, 1e-9)
			assert.InDelta(t, 1.0, got.Exp.Scale, 0.0075)
			assert.False(t, got.Exp.Block, "the digits are not read as blocks of capture pixels")
			assert.Equal(t, want.Exp, got.Exp)
			assert.Equal(t, want.Layout, got.Layout)
			assert.Equal(t, want.Finder, got.Finder)
			assert.Equal(t, want.UI, got.UI)
			assert.NoError(t, got.FrameErr)
			assert.Empty(t, got.PartErrs)

			// The reader was asked about the thinned picture, and the spot
			// remembered is a place in it.
			assert.Equal(t, []valobj.Rect{stripOf(tt.width, 768)}, s.reader.finds)
			assert.Equal(t, plain.screen.box, s.screen.box)

			// The view shows the same place: the same picture and boxes,
			// and its origin in the capture's pixels, two of them for each
			// of its own.
			view := got.View

			require.NotNil(t, view)
			require.NotNil(t, view.Image)
			assert.False(t, view.Whole)
			assert.Equal(t, 1, want.View.Shrink)
			assert.Equal(t, 2, view.Shrink)
			assert.Equal(t, valobj.Rect{
				X: 2*want.View.Origin.X + tt.offX, Y: 2*want.View.Origin.Y + tt.offY,
				W: 2 * want.View.Origin.W, H: 2 * want.View.Origin.H,
			}, view.Origin)
			assert.Equal(t, want.View.Image.Width, view.Image.Width)
			assert.Equal(t, want.View.Image.Height, view.Image.Height)
			assert.Equal(t, want.View.Image.Pix, view.Image.Pix)
			assert.Equal(t, want.View.Boxes, view.Boxes)
			assert.Equal(t,
				valobj.Rect{X: view.Origin.X + 6, Y: view.Origin.Y + 8, W: 40, H: 12},
				view.FrameRect(valobj.Rect{X: 3, Y: 4, W: 20, H: 6}),
			)

			for y := range view.Image.Height {
				for x := range view.Image.Width {
					repeatTestSameBlock(t, capture, view, x, y)
				}
			}

			// The next look goes straight to the spot, in the thinned
			// picture's pixels, and reads the same.
			shown := append([]uint8(nil), view.Image.Pix...)

			require.GreaterOrEqual(t, len(s.screen.thin), tt.width*768*4)
			kept := &s.screen.thin[0]

			again := s.look(t, 1.5)

			// The capture is thinned once per look, into the memory the
			// look before thinned into.
			assert.Same(t, kept, &s.screen.thin[0])

			assert.Equal(t, got.Repeat, again.Repeat)
			assert.Equal(t, tt.width, again.Width)
			assert.Equal(t, valobj.LookOK, again.ExpStatus)
			assert.Equal(t, want.Exp, again.Exp)
			assert.Equal(t, []valobj.Rect{s.screen.box}, s.reader.finds)
			assert.Equal(t, view.Origin, again.View.Origin)
			assert.Equal(t, 2, again.View.Shrink)

			// Another number at the same spot. The view of the look before
			// is a picture of its own: it did not change with the memory
			// the thinned picture is kept in.
			s.window.frame = repeatTestCapture(gameFrame(t, tt.width, 768, bar1xOther, 538, 730), 2, tt.offX, tt.offY, tt.w, tt.h)

			other := s.look(t, 1.5)

			assert.Equal(t, got.Repeat, other.Repeat)
			assert.Equal(t, valobj.LookOK, other.ExpStatus)
			assert.Equal(t, int64(38849), other.Exp.Exp)
			assert.InDelta(t, 1.0, other.Exp.Scale, 0.0075)
			assert.Equal(t, shown, view.Image.Pix)
			assert.Equal(t, shown, again.View.Image.Pix)
			assert.NotEqual(t, shown, other.View.Image.Pix)
		})
	}
}

// With no line in sight the look shows the whole picture, shrunk: of a
// repeated capture that is the thinned picture, and a rectangle dragged on
// it is a rectangle of the capture.
func TestScreenThinShowsTheWholeOfARepeatedCapture(t *testing.T) {
	small := gameFrame(t, 700, 300, "", 0, 0)

	paste(small, repeatTestGreys(60, 40, 51), 300, 100)

	want := newScreenUnderTest(t, small).look(t, 0)

	require.Equal(t, valobj.LookNotFound, want.ExpStatus)
	require.Equal(t, valobj.Repeat{N: 1}, want.Repeat)
	require.NotNil(t, want.View)
	require.Equal(t, 2, want.View.Shrink, "700 pixels fit into 640 two to one")
	require.Equal(t, valobj.Rect{W: 700, H: 300}, want.View.Origin)

	capture := repeatTestCapture(small, 2, 1, 1, 0, 0)
	got := newScreenUnderTest(t, capture).look(t, 0)

	assert.Equal(t, valobj.Repeat{N: 2, X: 1, Y: 1}, got.Repeat)
	assert.Equal(t, 700, got.Width)
	assert.Equal(t, 300, got.Height)
	assert.Equal(t, valobj.LookNotFound, got.ExpStatus)

	view := got.View

	require.NotNil(t, view)
	assert.True(t, view.Whole)
	assert.Equal(t, 4, view.Shrink, "two thinned pixels, four of the capture's")
	assert.Equal(t, valobj.Rect{X: 1, Y: 1, W: 1400, H: 600}, view.Origin)
	assert.Equal(t, 350, view.Image.Width)
	assert.Equal(t, 150, view.Image.Height)
	assert.Equal(t, want.View.Image.Pix, view.Image.Pix)
	assert.Equal(t, valobj.Rect{X: 401, Y: 201, W: 240, H: 80}, view.FrameRect(valobj.Rect{X: 100, Y: 50, W: 60, H: 20}))

	// The patch is where the view says it is: the rectangle of the capture
	// its pixels stand for holds all of it and nothing else.
	place := view.FrameRect(valobj.Rect{X: 150, Y: 50, W: 30, H: 20})

	assert.Equal(t, valobj.Rect{X: 601, Y: 201, W: 120, H: 80}, place)
	assert.NotEqual(t, []uint8{30, 30, 30, 255}, repeatTestPixel(capture, place.X, place.Y))
	assert.NotEqual(t, []uint8{30, 30, 30, 255}, repeatTestPixel(capture, place.X+place.W-1, place.Y+place.H-1))
	assert.Equal(t, []uint8{30, 30, 30, 255}, repeatTestPixel(capture, place.X-1, place.Y))
	assert.Equal(t, []uint8{30, 30, 30, 255}, repeatTestPixel(capture, place.X, place.Y-1))
	assert.Equal(t, []uint8{30, 30, 30, 255}, repeatTestPixel(capture, place.X+place.W, place.Y))
	assert.Equal(t, []uint8{30, 30, 30, 255}, repeatTestPixel(capture, place.X, place.Y+place.H))
}

// The area the user selected is a part of the capture, in the capture's
// pixels: on a repeated capture the line is looked for in the part of the
// thinned picture the area covers.
func TestScreenThinHonoursAnAreaSelectedOnTheCapture(t *testing.T) {
	// The owner's window: the blocks start one pixel in.
	capture := repeatTestCapture(repeatTestGame(t, 1023), 2, 1, 0, 2048, 1536)
	s := newScreenUnderTest(t, capture)
	repeat := valobj.Repeat{N: 2, X: 1}

	first := s.look(t, 0)

	require.Equal(t, valobj.LookOK, first.ExpStatus)
	require.Equal(t, repeat, first.Repeat)

	// Round the line, as dragged on the view of the capture. It lies
	// right of the thinned picture's last column, 1022: an area held
	// against the thinned picture's size would be thrown away.
	inThin := valobj.Rect{X: 530, Y: 700, W: 300, H: 68}
	area := valobj.Rect{X: 1061, Y: 1400, W: 600, H: 136}

	require.Equal(t, area, repeat.Grow(inThin))
	require.Greater(t, area.X, first.Width)
	require.Greater(t, area.Y, first.Height)

	s.screen.SelectArea(area)

	for range 3 {
		reading := s.look(t, 1.5)

		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.Equal(t, int64(68601), reading.Exp.Exp)
		assert.Equal(t, repeat, reading.Repeat)
		assert.Equal(t, first.Layout, reading.Layout)
		assert.Equal(t, []valobj.Rect{inThin}, s.reader.finds, "the area, in the thinned picture's pixels")
		assert.Equal(t, first.View.Origin, reading.View.Origin)
		assert.Equal(t, 2, reading.View.Shrink)
	}

	// An area dragged a pixel off the blocks' edges covers every thinned
	// pixel it touches.
	s.screen.SelectArea(valobj.Rect{X: 1060, Y: 1401, W: 600, H: 134})

	reading := s.look(t, 1.5)

	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{{X: 529, Y: 700, W: 301, H: 68}}, s.reader.finds)

	// The same numbers as the line's place in the thinned picture are
	// another place of the capture, a quarter of the way up and left, with
	// no line in it: not found, and it says it only looked there.
	s.screen.SelectArea(inThin)

	reading = s.look(t, 1.5)

	var missing *valobj.ErrBarNotFound

	assert.Equal(t, valobj.LookNotFound, reading.ExpStatus)
	require.ErrorAs(t, reading.ExpErr, &missing)
	assert.True(t, missing.InArea)
	assert.Equal(t, []valobj.Rect{{X: 264, Y: 350, W: 151, H: 34}}, s.reader.finds)
	assert.Equal(t, repeat, reading.Repeat)

	// An area that sticks out of the capture is cut to the picture.
	s.screen.SelectArea(valobj.Rect{X: 1061, Y: 1400, W: 9000, H: 9000})

	reading = s.look(t, 1.5)

	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{{X: 530, Y: 700, W: 493, H: 68}}, s.reader.finds)

	// The border column alone holds no pixel of the game: an area with
	// nothing left of it holds no line, and the frame is not searched
	// instead.
	s.screen.SelectArea(valobj.Rect{X: 0, Y: 1400, W: 1, H: 136})

	reading = s.look(t, 1.5)

	require.ErrorAs(t, reading.ExpErr, &missing)
	assert.True(t, missing.InArea)
	assert.Empty(t, s.reader.finds)

	// An area outside the capture altogether means nothing: the look goes
	// back to searching. Inside the capture but past the thinned picture's
	// size, it is still an area.
	s.screen.SelectArea(valobj.Rect{X: 2048, Y: 100, W: 50, H: 50})

	reading = s.look(t, 1.5)

	assert.Equal(t, valobj.LookOK, reading.ExpStatus)
	assert.Equal(t, []valobj.Rect{stripOf(1023, 768)}, s.reader.finds)

	s.screen.SelectArea(valobj.Rect{X: 1900, Y: 1000, W: 100, H: 100})

	reading = s.look(t, 1.5)

	require.ErrorAs(t, reading.ExpErr, &missing)
	assert.True(t, missing.InArea)
	assert.Equal(t, []valobj.Rect{{X: 949, Y: 500, W: 51, H: 50}}, s.reader.finds)
}

// The other parts read the thinned picture too: the scales come from its
// height, the places they are handed are in its pixels, and the view of
// the mesos box maps back to the capture.
func TestScreenThinHandsEveryPartTheGamesOwnPixels(t *testing.T) {
	small := repeatTestGame(t, 1024)
	capture := repeatTestCapture(small, 2, 1, 0, 0, 0)

	window := &fakeGameWindow{frame: capture}
	reader := &spyReader{inner: testReader(t)}
	mesos := &fakeMesos{look: seen(1234)}
	maps := &fakeMapName{box: valobj.Rect{X: 12, Y: 40, W: 150, H: 30}, print: screenMapTestPrint(1), text: "Henesys"}
	jobs := &fakeJobName{text: "Cleric"}

	s := &screenUnderTest{
		screen: NewScreen(DefaultRules(), window, reader, testLevels(), WithMesos(mesos), WithMapName(maps), WithJobName(jobs)),
		window: window,
		reader: reader,
		now:    testTime(),
	}

	reading := s.look(t, 0)

	require.Equal(t, valobj.LookOK, reading.ExpStatus)
	require.Equal(t, valobj.Repeat{N: 2, X: 1}, reading.Repeat)
	require.Equal(t, 1024, reading.Width)
	assert.Empty(t, reading.PartErrs)

	// The mesos: searched at 1x, as a frame 768 rows tall says, and where
	// the box is, in the thinned picture's pixels.
	require.Len(t, mesos.reads, 1)
	require.NotEmpty(t, mesos.reads[0].scales)
	assert.InDelta(t, 1.0, mesos.reads[0].scales[0], 1e-9)
	assert.Equal(t, seen(1234).Spot, reading.Mesos.Spot)

	view := reading.MesosView

	require.NotNil(t, view)
	assert.Equal(t, valobj.Rect{X: 1 + 2*672, Y: 2 * 386, W: 2 * 199, H: 2 * 42}, view.Origin)
	assert.Equal(t, 2, view.Shrink)
	assert.Equal(t, 199, view.Image.Width)
	assert.Equal(t, 42, view.Image.Height)
	assert.Equal(t, []valobj.ViewBox{{Rect: valobj.Rect{X: 28, Y: 14, W: 143, H: 14}, Kind: "mesos"}}, view.Boxes)
	assert.Equal(t, valobj.Rect{X: 1 + 2*700, Y: 2 * 400, W: 2 * 143, H: 2 * 14}, view.FrameRect(view.Boxes[0].Rect))

	// The map name and the class.
	lay := reading.Layout

	require.Len(t, maps.sizes, 1)
	assert.Equal(t, valobj.Point{X: 1024, Y: 768}, maps.sizes[0])
	assert.Equal(t, []valobj.Rect{{W: 409, H: 230}}, maps.areas, "the top left 40% by 30% of the thinned picture")
	assert.InDelta(t, lay.GlyphHeight, maps.glyphs[0], 0)
	assert.Equal(t, "Henesys", reading.Map)

	require.Len(t, jobs.starts, 1)
	assert.Equal(t, valobj.PointF{X: float64(lay.Box.X), Y: lay.CenterY}, jobs.starts[0])
	assert.Equal(t, valobj.Point{X: 1024, Y: 768}, jobs.sizes[0])
	assert.Equal(t, "Cleric", reading.Job)
}

// The scale the digits were read at is held against the height of the
// thinned picture: a repeated capture of a frame that is the game's exact
// area is one, and one that is not is still told.
func TestScreenThinScaleCrossCheck(t *testing.T) {
	tests := []struct {
		name          string
		width, height int
		x, y          int
		mode          valobj.UIMode
		geometry      bool
	}{
		{"1.25x in a 960 row frame: Default", 640, 960, 300, 915, valobj.UIModeDefault, false},
		{"1.25x in a 768 row frame", 640, 768, 300, 725, valobj.UIModeUnknown, true},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			capture := repeatTestCapture(gameFrame(t, tt.width, tt.height, bar125, tt.x, tt.y), 2, 1, 0, 0, 0)

			window := &fakeGameWindow{frame: capture}
			reader := &spyReader{inner: testReader(t)}
			mesos := &fakeMesos{look: seen(1234)}
			maps := &fakeMapName{box: valobj.Rect{X: 12, Y: 40, W: 150, H: 30}, print: screenMapTestPrint(1), text: "Henesys"}
			jobs := &fakeJobName{text: "Cleric"}

			s := &screenUnderTest{
				screen: NewScreen(DefaultRules(), window, reader, testLevels(), WithMesos(mesos), WithMapName(maps), WithJobName(jobs)),
				window: window,
				reader: reader,
				now:    testTime(),
			}

			for range 2 {
				reading := s.look(t, 1.5)

				assert.Equal(t, valobj.Repeat{N: 2, X: 1}, reading.Repeat)
				assert.Equal(t, tt.width, reading.Width)
				assert.Equal(t, tt.height, reading.Height)

				// The line is read either way, at the game's own scale.
				require.Equal(t, valobj.LookOK, reading.ExpStatus)
				assert.Equal(t, int64(68601), reading.Exp.Exp)
				assert.InDelta(t, 1.25, reading.Exp.Scale, 1.25*0.0075)
				assert.Equal(t, tt.mode, reading.UI)
				assert.Empty(t, reading.PartErrs)

				if !tt.geometry {
					assert.NoError(t, reading.FrameErr)
					assert.Equal(t, valobj.LookOK, reading.Mesos.Status)
					assert.Equal(t, "Cleric", reading.Job)

					// The mesos are searched at the scale the thinned
					// picture's height gives, 960 / 768, first.
					require.NotEmpty(t, mesos.reads)
					assert.InDelta(t, 1.25, mesos.reads[0].scales[0], 1e-9)

					continue
				}

				// The frame the error names is the one that was read.
				var geometry *valobj.ErrFrameGeometry

				require.ErrorAs(t, reading.FrameErr, &geometry)
				assert.Equal(t, tt.width, geometry.Width)
				assert.Equal(t, tt.height, geometry.Height)
				assert.InDelta(t, 1.25, geometry.Scale, 1.25*0.0075)
				assert.InDelta(t, 1.0, geometry.Nearest, 0)

				// And the parts that take their scale from the frame's
				// height are not run on it.
				assert.Equal(t, valobj.LookNone, reading.Mesos.Status)
				assert.Nil(t, reading.MesosView)
				assert.Empty(t, reading.Map)
				assert.Empty(t, reading.Job)

				// The view still maps to the capture.
				require.NotNil(t, reading.View)
				assert.Equal(t, 2, reading.View.Shrink)
				repeatTestSameBlock(t, capture, reading.View, 0, 0)
				repeatTestSameBlock(t, capture, reading.View, reading.View.Image.Width-1, reading.View.Image.Height-1)
			}

			if tt.geometry {
				assert.Empty(t, mesos.reads)
				assert.Empty(t, maps.findAt)
				assert.Empty(t, jobs.readAt)
			} else {
				assert.Len(t, maps.findAt, 1)
				assert.Len(t, jobs.readAt, 1)
			}
		})
	}
}

// Every Reading says how its capture was repeated, also the one of the look
// that gives the remembered spot up after Rules.Screen.MissesToSearch looks
// that did not read the line there, which starts over with an empty Reading.
func TestScreenThinSaysHowTheCaptureWasRepeatedAtEveryLook(t *testing.T) {
	tests := []struct {
		name string
		n    int
		off  int
	}{
		{"read as it is", 1, 0},
		{"repeated twice, one pixel in", 2, 1},
		{"repeated three times, two pixels in", 3, 2},
	}

	for i := range tests {
		tt := &tests[i]

		t.Run(tt.name, func(t *testing.T) {
			want := valobj.Repeat{N: tt.n, X: tt.off}

			with := repeatTestCapture(gameFrame(t, 420, 300, bar1x, 200, 262), tt.n, tt.off, 0, 0, 0)

			// A window over the bar: the picture keeps its texture, so it
			// still says how it is repeated, but shows no line.
			covered := gameFrame(t, 420, 300, bar1x, 200, 262)
			fill(covered, valobj.Rect{X: 230, Y: 262, W: 190, H: 30}, 30, 30, 30)
			without := repeatTestCapture(covered, tt.n, tt.off, 0, 0, 0)

			s := newScreenUnderTest(t, with)

			reading := s.look(t, 0)

			require.Equal(t, valobj.LookOK, reading.ExpStatus)
			require.Equal(t, want, reading.Repeat)

			s.window.frame = without

			for look := 1; look <= 6; look++ {
				reading = s.look(t, 1.5)

				require.NotEqual(t, valobj.LookOK, reading.ExpStatus, "look %d", look)
				assert.Equal(t, want, reading.Repeat, "look %d", look)
				assert.Equal(t, 420, reading.Width, "look %d", look)
				assert.Equal(t, 300, reading.Height, "look %d", look)

				// The whole picture is shown, and maps back to the capture.
				require.NotNil(t, reading.View, "look %d", look)
				assert.Equal(t, valobj.Rect{X: tt.off, W: 420 * tt.n, H: 300 * tt.n}, reading.View.Origin, "look %d", look)
				assert.Equal(t, tt.n, reading.View.Shrink, "look %d", look)
			}

			assert.True(t, s.screen.box.Empty(), "the spot was given up on the way")

			// A reader that breaks takes the EXP reading with it, not
			// what the look knows of the capture.
			s.window.frame = with
			s.reader.panicWith = "the reader broke"

			reading = s.look(t, 1.5)

			require.Equal(t, valobj.LookNone, reading.ExpStatus)
			require.Len(t, reading.PartErrs, 1)
			assert.Equal(t, want, reading.Repeat)
			assert.Equal(t, 420, reading.Width)
			assert.Equal(t, 300, reading.Height)
		})
	}
}

// repeatTestGreys is a w x h picture of dark greys, every pixel another:
// texture that no finder takes for a line.
func repeatTestGreys(w, h int, seed uint32) *valobj.Frame {
	f := repeatTestPicture(w, h, seed)

	for i := 0; i < len(f.Pix); i += 4 {
		grey := 40 + f.Pix[i]%32
		f.Pix[i], f.Pix[i+1], f.Pix[i+2] = grey, grey, grey
	}

	return f
}

// A capture that can be read two ways is read the way the one before it
// was: the look hands what it knew to ClientArea.Repeat, so the size of the
// picture read does not jump, and nothing is forgotten, for a picture that
// happens to be repeated more coarsely for a moment.
func TestScreenThinKeepsTheWayTheLastCaptureWasRepeated(t *testing.T) {
	twice := repeatTestCapture(repeatTestGreys(240, 180, 61), 2, 0, 0, 0, 0)
	// Each pixel six times: three times each, and twice each.
	coarse := repeatTestCapture(repeatTestGreys(80, 60, 62), 6, 0, 0, 0, 0)

	require.Equal(t, twice.Width, coarse.Width)
	require.Equal(t, twice.Height, coarse.Height)

	s := newScreenUnderTest(t, twice)

	reading := s.look(t, 0)

	require.Equal(t, valobj.Repeat{N: 2}, reading.Repeat)
	require.Equal(t, 240, reading.Width)

	s.window.frame = coarse

	for range 3 {
		reading = s.look(t, 1.5)

		assert.Equal(t, valobj.Repeat{N: 2}, reading.Repeat)
		assert.Equal(t, 240, reading.Width)
		assert.Equal(t, 180, reading.Height)
	}

	// A screen that knew nothing takes the largest that holds.
	fresh := newScreenUnderTest(t, coarse)

	reading = fresh.look(t, 0)

	assert.Equal(t, valobj.Repeat{N: 3}, reading.Repeat)
	assert.Equal(t, 160, reading.Width)
	assert.Equal(t, 120, reading.Height)
}

// repeatTestWorld is an 800 x 400 capture with the interface drawn at 2x
// by the game itself, over a game world of its own pixels when own is true
// and over a world gone black when not: the second is, to the pixel, a
// capture whose pixels are repeated.
func repeatTestWorld(t testing.TB, own bool) *valobj.Frame {
	t.Helper()

	f := gameFrame(t, 800, 400, bar2x, 240, 330)
	if own {
		ownPixels(f)
	}

	return f
}

// repeatTestLooks is a Screen fed captures of the 800 x 400 game.
type repeatTestLooks struct {
	*screenUnderTest
}

// asItIs takes a look at f and asserts that it was read as it is: every
// pixel one of the game's, the interface at 2x.
func (r *repeatTestLooks) asItIs(t testing.TB, f *valobj.Frame, why string) {
	t.Helper()

	r.window.frame = f
	reading := r.look(t, 1.5)

	assert.Equal(t, valobj.Repeat{N: 1}, reading.Repeat, why)
	assert.Equal(t, 800, reading.Width, why)
	assert.Equal(t, 400, reading.Height, why)
	require.Equal(t, valobj.LookOK, reading.ExpStatus, why)
	assert.Equal(t, int64(68601), reading.Exp.Exp, why)
	assert.InDelta(t, 2.0, reading.Exp.Scale, 2*0.0075, why)
	assert.NoError(t, reading.FrameErr, why)
	assert.Equal(t, 1, reading.View.Shrink, why)
}

// thinned takes a look at f and asserts that it was read thinned: one
// pixel of every block, the interface at 1x.
func (r *repeatTestLooks) thinned(t testing.TB, f *valobj.Frame, why string) {
	t.Helper()

	r.window.frame = f
	reading := r.look(t, 1.5)

	assert.Equal(t, valobj.Repeat{N: 2}, reading.Repeat, why)
	assert.Equal(t, 400, reading.Width, why)
	assert.Equal(t, 200, reading.Height, why)
	require.Equal(t, valobj.LookOK, reading.ExpStatus, why)
	assert.Equal(t, int64(68601), reading.Exp.Exp, why)
	assert.InDelta(t, 1.0, reading.Exp.Scale, 0.0075, why)
	assert.NoError(t, reading.FrameErr, why)
	assert.Equal(t, 2, reading.View.Shrink, why)
}

// flat takes a look at a capture of one colour and asserts that it was
// read as the capture before it was: repeated n times.
func (r *repeatTestLooks) flat(t testing.TB, n int, why string) {
	t.Helper()

	r.window.frame = repeatTestFlat(800, 400)
	reading := r.look(t, 1.5)

	assert.Equal(t, valobj.Repeat{N: n}, reading.Repeat, why)
	assert.Equal(t, 800/n, reading.Width, why)
	assert.Equal(t, 400/n, reading.Height, why)
	assert.Equal(t, valobj.LookNotFound, reading.ExpStatus, why)
	require.NotNil(t, reading.View, why)
	assert.True(t, reading.View.Whole, why)
	assert.Equal(t, valobj.Rect{W: 800, H: 400}, reading.View.Origin, why)
}

// A capture of a size that was seen not to be repeated is taken for a
// repeated one only after Rules.Window.RepeatLooks looks in a row that look
// it: the game's own 2x interface over a world gone black between two maps
// is such a picture for a moment. A capture that cannot say keeps what was
// known, either way.
func TestScreenThinWaitsBeforeItTakesAKnownSizeForRepeated(t *testing.T) {
	looks := DefaultRules().Window.RepeatLooks

	require.Equal(t, 8, looks)

	start := func(t *testing.T) *repeatTestLooks {
		t.Helper()

		r := &repeatTestLooks{screenUnderTest: newScreenUnderTest(t, nil)}
		r.asItIs(t, repeatTestWorld(t, true), "the world shows its own pixels")

		return r
	}

	t.Run("after eight looks in a row", func(t *testing.T) {
		r := start(t)

		for i := 1; i < looks; i++ {
			r.asItIs(t, repeatTestWorld(t, false), "the world went black")
		}

		r.thinned(t, repeatTestWorld(t, false), "the eighth look in a row")
		r.thinned(t, repeatTestWorld(t, false), "and from then on")

		// Thinned, the spot is a place in the thinned picture.
		assert.LessOrEqual(t, r.screen.box.X+r.screen.box.W, 400)
		assert.LessOrEqual(t, r.screen.box.Y+r.screen.box.H, 200)
	})

	t.Run("a look that shows its own pixels starts the count again", func(t *testing.T) {
		r := start(t)

		for i := 1; i < looks; i++ {
			r.asItIs(t, repeatTestWorld(t, false), "the world went black")
		}

		r.asItIs(t, repeatTestWorld(t, true), "the next map")

		for i := 1; i < looks; i++ {
			r.asItIs(t, repeatTestWorld(t, false), "black again")
		}

		r.thinned(t, repeatTestWorld(t, false), "eight in a row at last")
	})

	t.Run("a flat capture in between keeps what was known", func(t *testing.T) {
		r := start(t)

		for range 4 {
			r.asItIs(t, repeatTestWorld(t, false), "the world went black")
		}

		// It neither flips the answer nor counts as a look that looked
		// repeated, however many there are of it.
		for range looks + 2 {
			r.flat(t, 1, "nothing but black")
		}

		for range looks - 5 {
			r.asItIs(t, repeatTestWorld(t, false), "the interface is back")
		}

		r.thinned(t, repeatTestWorld(t, false), "the eighth that looked repeated")

		// Known to be repeated, a flat capture is read thinned, and the
		// next repeated one at once.
		for range 3 {
			r.flat(t, 2, "nothing but black")
		}

		r.thinned(t, repeatTestWorld(t, false), "after the black")
	})

	t.Run("the other way round there is nothing to wait for", func(t *testing.T) {
		r := start(t)

		for i := 1; i < looks; i++ {
			r.asItIs(t, repeatTestWorld(t, false), "the world went black")
		}

		r.thinned(t, repeatTestWorld(t, false), "the eighth look in a row")

		// A capture that is not repeated cannot be thinned: at once.
		r.asItIs(t, repeatTestWorld(t, true), "the world shows its own pixels again")

		// And the size is known not to be repeated again.
		for i := 1; i < looks; i++ {
			r.asItIs(t, repeatTestWorld(t, false), "the world went black")
		}

		r.thinned(t, repeatTestWorld(t, false), "the eighth look in a row")
	})

	t.Run("a size never seen unrepeated is thinned at once", func(t *testing.T) {
		r := start(t)

		// Another size than the one seen with its own pixels.
		wider := gameFrame(t, 804, 400, bar2x, 240, 330)

		r.window.frame = wider
		reading := r.look(t, 1.5)

		assert.Equal(t, valobj.Repeat{N: 2}, reading.Repeat)
		assert.Equal(t, 402, reading.Width)
		assert.Equal(t, 200, reading.Height)
		assert.Equal(t, valobj.LookOK, reading.ExpStatus)
		assert.InDelta(t, 1.0, reading.Exp.Scale, 0.0075)

		// A screen that never saw anything else thins its first capture.
		fresh := &repeatTestLooks{screenUnderTest: newScreenUnderTest(t, nil)}
		fresh.thinned(t, repeatTestWorld(t, false), "the first capture")
		fresh.flat(t, 2, "nothing but black")
		fresh.thinned(t, repeatTestWorld(t, false), "after the black")

		// So does one whose first capture could not say.
		black := &repeatTestLooks{screenUnderTest: newScreenUnderTest(t, nil)}
		black.flat(t, 1, "nothing but black, and nothing known")
		black.thinned(t, repeatTestWorld(t, false), "the first capture that can say")
	})
}
