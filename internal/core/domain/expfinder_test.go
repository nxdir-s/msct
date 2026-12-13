package domain

import (
	"math"
	"math/rand"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

func TestExpFinderFindsTheLineOnEveryRealBar(t *testing.T) {
	finder := NewExpFinder(DefaultRules())

	// The digit height each bar draws at: 7 at design size, 11 at the two
	// 1.4x and 1.56x windows, 28 on the 4x enlargements.
	heights := []float64{28, 28, 7, 7, 11, 11}
	names := expFixtures()

	for i := range names {
		frame := loadFrame(t, framesDir+names[i])

		lay, ok := finder.Find(frame, valobj.Rect{})
		require.True(t, ok, names[i])

		// "68,601 [71.68%]": five digits of number, four of percentage and
		// the wide percent sign.
		assert.Len(t, lay.Exp, 5, names[i])
		require.Len(t, lay.Pct, 5, names[i])
		assert.False(t, lay.PercentOnly, names[i])
		assert.InDelta(t, heights[i], lay.GlyphHeight, 0, names[i])

		for c := range lay.Exp {
			assert.False(t, lay.Exp[c].Wide, names[i])
		}

		for c := range lay.Pct {
			assert.Equal(t, c == 4, lay.Pct[c].Wide, "%s: only the percent sign is wide", names[i])
		}

		// Cells run left to right, the number before the percentage, all
		// inside the box, and the box inside the picture's width.
		prev := float64(lay.Box.X)
		cells := append(append([]valobj.Cell{}, lay.Exp...), lay.Pct...)

		for c := range cells {
			assert.Greater(t, cells[c].CenterX, prev, names[i])
			prev = cells[c].CenterX
		}

		assert.Less(t, prev, float64(lay.Box.X+lay.Box.W), names[i])
		assert.GreaterOrEqual(t, lay.Box.X, 0, names[i])
		assert.LessOrEqual(t, lay.Box.X+lay.Box.W, frame.Width, names[i])
		assert.InDelta(t, float64(lay.Box.Y)+float64(lay.Box.H)/2, lay.CenterY, 1, names[i])
	}
}

func TestExpFinderSeesABarWithoutItsNumber(t *testing.T) {
	finder := NewExpFinder(DefaultRules())
	names := expFixtures()

	for i := range names {
		cut := percentOnly(t, finder, loadFrame(t, framesDir+names[i]))

		lay, ok := finder.Find(cut, valobj.Rect{})
		require.True(t, ok, names[i])
		assert.True(t, lay.PercentOnly, names[i])
		assert.Empty(t, lay.Exp, names[i])
		assert.Len(t, lay.Pct, 5, names[i])
	}
}

func TestExpFinderSearchesOnlyTheAreaAndAnswersInFramePixels(t *testing.T) {
	finder := NewExpFinder(DefaultRules())
	bar := loadFrame(t, framesDir+"exp_win-1920x1080.png")

	alone, ok := finder.Find(bar, valobj.Rect{})
	require.True(t, ok)

	// The bar at the bottom of a dark 1920 x 1080 window.
	const x0, y0 = 1037, 1030

	window := pixel.NewFrame(1920, 1080)
	fill(window, whole(window), 30, 30, 30)
	paste(window, bar, x0, y0)

	strip := NewUILayout(DefaultRules()).SearchStrip(window.Width, window.Height)

	got, ok := finder.Find(window, strip)
	require.True(t, ok)
	assert.Equal(t, shiftLayout(alone, x0, y0), got, "the same layout, moved to where the bar is")

	// The whole window gives the same answer as its bottom strip.
	everywhere, ok := finder.Find(window, valobj.Rect{})
	require.True(t, ok)
	assert.Equal(t, got, everywhere)

	// An area the bar is not in finds nothing; neither does one that cuts
	// it in half.
	_, ok = finder.Find(window, valobj.Rect{X: 0, Y: 0, W: 1920, H: 1000})
	assert.False(t, ok)

	_, ok = finder.Find(window, valobj.Rect{X: 0, Y: 0, W: x0 + 100, H: 1080})
	assert.False(t, ok)

	// An area that reaches past the frame is clipped to it.
	clipped, ok := finder.Find(window, valobj.Rect{X: 900, Y: 900, W: 5000, H: 5000})
	require.True(t, ok)
	assert.Equal(t, got, clipped)
}

func TestExpFinderHonoursTheFramesStride(t *testing.T) {
	finder := NewExpFinder(DefaultRules())
	bar := loadFrame(t, framesDir+"exp_win-1024x768.png")

	want, ok := finder.Find(bar, valobj.Rect{})
	require.True(t, ok)

	// The same picture as a view into a wider one: rows are further apart
	// than they are wide.
	big := pixel.NewFrame(bar.Width+50, bar.Height+10)
	fill(big, whole(big), 255, 255, 255)
	paste(big, bar, 20, 5)

	view, ok := pixel.View(big, valobj.Rect{X: 20, Y: 5, W: bar.Width, H: bar.Height})
	require.True(t, ok)
	require.Greater(t, view.Stride, view.Width*4)

	got, ok := finder.Find(view, valobj.Rect{})
	require.True(t, ok)
	assert.Equal(t, want, got)
}

func TestExpFinderTakesTheLowestLine(t *testing.T) {
	finder := NewExpFinder(DefaultRules())
	bar := loadFrame(t, framesDir+"exp_win-1024x768.png")

	alone, ok := finder.Find(bar, valobj.Rect{})
	require.True(t, ok)

	// Two bars, one above the other: the status bar is the lower one.
	got, ok := finder.Find(stacked(bar, bar), valobj.Rect{})
	require.True(t, ok)
	assert.Equal(t, shiftLayout(alone, 0, bar.Height), got)
}

func TestExpFinderFindsNothingWhereThereIsNoLine(t *testing.T) {
	finder := NewExpFinder(DefaultRules())
	rng := rand.New(rand.NewSource(5))

	noise := pixel.NewFrame(600, 120)
	for i := range noise.Pix {
		noise.Pix[i] = uint8(rng.Intn(256))
	}

	white := pixel.NewFrame(400, 60)
	fill(white, whole(white), 255, 255, 255)

	green := pixel.NewFrame(400, 60)
	fill(green, whole(green), 51, 203, 153)

	// Green brackets with nothing between them.
	brackets := pixel.NewFrame(200, 40)
	fill(brackets, whole(brackets), 30, 30, 30)
	fill(brackets, valobj.Rect{X: 60, Y: 10, W: 2, H: 9}, 51, 203, 153)
	fill(brackets, valobj.Rect{X: 110, Y: 10, W: 2, H: 9}, 51, 203, 153)

	cases := []struct {
		name  string
		frame *valobj.Frame
	}{
		{"no frame", nil},
		{"an empty frame", &valobj.Frame{}},
		{"one pixel", pixel.NewFrame(1, 1)},
		{"black", pixel.NewFrame(300, 40)},
		{"all white", white},
		{"all bracket green", green},
		{"noise", noise},
		{"brackets around nothing", brackets},
		{"the bar mirrored", mirrored(loadFrame(t, framesDir+"exp_win-1024x768.png"))},
	}

	for i := range cases {
		_, ok := finder.Find(cases[i].frame, valobj.Rect{})
		assert.False(t, ok, cases[i].name)
	}
}

func TestExpFinderTakesAnyArea(t *testing.T) {
	finder := NewExpFinder(DefaultRules())
	bar := loadFrame(t, framesDir+"exp_win-1280x720.png")

	want, ok := finder.Find(bar, valobj.Rect{})
	require.True(t, ok)

	// Hostile hints, as areas: whatever is asked, the answer is the line
	// or nothing, and nothing panics.
	areas := []valobj.Rect{
		{X: -100, Y: -100, W: 105, H: 105},
		{X: 1_000_000_000, Y: 1_000_000_000, W: 50, H: 50},
		{X: 50, Y: 50, W: -40, H: -40},
		{X: math.MinInt32, Y: math.MinInt32, W: math.MaxInt32, H: math.MaxInt32},
		{X: 0, Y: 0, W: math.MaxInt32, H: math.MaxInt32},
		{X: 3, Y: 2, W: bar.Width - 4, H: bar.Height - 2},
		{X: 0, Y: 0, W: 1, H: 1},
		{X: bar.Width - 1, Y: bar.Height - 1, W: 1, H: 1},
		{X: 0, Y: 0, W: bar.Width, H: 0},
	}

	for i := range areas {
		got, ok := finder.Find(bar, areas[i])
		if ok {
			assert.Equal(t, want, got, "area %d", i)
		}
	}
}
