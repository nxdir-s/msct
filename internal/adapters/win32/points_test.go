package win32

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// twoMonitors is a 4K display at 200% with a 1080p one at 100% to its right,
// their tops level.
func twoMonitors() []monitor {
	return []monitor{
		{bounds: rect{Left: 0, Top: 0, Right: 3840, Bottom: 2160}, work: rect{Left: 0, Top: 0, Right: 3840, Bottom: 2100}, scale: 2},
		{bounds: rect{Left: 3840, Top: 0, Right: 5760, Bottom: 1080}, work: rect{Left: 3840, Top: 0, Right: 5760, Bottom: 1080}, scale: 1},
	}
}

func TestPointsAtEachScale(t *testing.T) {
	for _, scale := range []float64{1, 1.5, 2} {
		monitors := []monitor{{bounds: rect{Right: 3840, Bottom: 2160}, scale: scale}}

		p := toPoints(monitors, 300, 600)
		assert.InDelta(t, 300/scale, p.X, 1e-9, "scale %g", scale)
		assert.InDelta(t, 600/scale, p.Y, 1e-9, "scale %g", scale)

		assert.Equal(t, point{X: 300, Y: 600}, toPixels(monitors, p), "scale %g", scale)
	}
}

func TestPixelsRoundAsEbitengineDoes(t *testing.T) {
	monitors := []monitor{{bounds: rect{Right: 2560, Bottom: 1440}, scale: 1.5}}

	assert.Equal(t, point{X: 2, Y: 3}, toPixels(monitors, valobj.PointF{X: 1, Y: 2}), "1.5 and 3 round half away from zero")
	assert.Equal(t, point{X: 150, Y: 0}, toPixels(monitors, valobj.PointF{X: 100, Y: 0.2}))
}

func TestTwoMonitorsOfDifferentScale(t *testing.T) {
	monitors := twoMonitors()

	assert.Equal(t, valobj.PointF{X: 1500, Y: 500}, toPoints(monitors, 3000, 1000), "on the 200% display")
	assert.Equal(t, valobj.PointF{X: 4000, Y: 100}, toPoints(monitors, 4000, 100), "on the 100% display")

	assert.Equal(t, point{X: 3000, Y: 1000}, toPixels(monitors, valobj.PointF{X: 1500, Y: 500}))
	assert.Equal(t, point{X: 4000, Y: 100}, toPixels(monitors, valobj.PointF{X: 4000, Y: 100}))

	// The first pixel of the second display is its own.
	assert.Equal(t, valobj.PointF{X: 3840, Y: 0}, toPoints(monitors, 3840, 0))
	assert.Equal(t, point{X: 3840, Y: 0}, toPixels(monitors, valobj.PointF{X: 3840, Y: 0}))
}

func TestANegativeOrigin(t *testing.T) {
	// A 1440p display at 125% to the left of the main one, a little
	// higher.
	monitors := []monitor{
		{bounds: rect{Left: 0, Top: 0, Right: 1920, Bottom: 1080}, scale: 1},
		{bounds: rect{Left: -2560, Top: -360, Right: 0, Bottom: 1080}, scale: 1.25},
	}

	p := toPoints(monitors, -2560+500, -360+250)
	assert.InDelta(t, -2560+400, p.X, 1e-9)
	assert.InDelta(t, -360+200, p.Y, 1e-9)

	assert.Equal(t, point{X: -2060, Y: -110}, toPixels(monitors, p))
	assert.Equal(t, point{X: -2560, Y: -360}, toPixels(monitors, valobj.PointF{X: -2560, Y: -360}))
}

func TestPixelsComeBackFromTheirPoints(t *testing.T) {
	sets := [][]monitor{
		twoMonitors(),
		{
			{bounds: rect{Left: 0, Top: 0, Right: 2560, Bottom: 1440}, scale: 1.5},
			{bounds: rect{Left: -1920, Top: 200, Right: 0, Bottom: 1400}, scale: 1.75},
			{bounds: rect{Left: 2560, Top: -1080, Right: 4480, Bottom: 0}, scale: 1.25},
		},
	}

	for s := range sets {
		monitors := sets[s]

		for i := range monitors {
			b := &monitors[i].bounds

			for x := b.Left; x < b.Right; x += 7 {
				for y := b.Top; y < b.Bottom; y += 11 {
					p := toPoints(monitors, x, y)
					require.Equal(t, point{X: x, Y: y}, toPixels(monitors, p), "set %d, pixel (%d,%d) by %v", s, x, y, p)
				}
			}
		}
	}
}

func TestAPointOnNoMonitorUsesTheNearest(t *testing.T) {
	monitors := twoMonitors()

	// Between the 200% display's points (0..1920) and the 100% one's
	// (3840..): nearer the first, so mapped by it.
	assert.Equal(t, point{X: 4000, Y: 200}, toPixels(monitors, valobj.PointF{X: 2000, Y: 100}))
	// Nearer the second.
	assert.Equal(t, point{X: 3700, Y: 100}, toPixels(monitors, valobj.PointF{X: 3700, Y: 100}))
	// Above the second.
	assert.Equal(t, point{X: 4000, Y: -50}, toPixels(monitors, valobj.PointF{X: 4000, Y: -50}))
	// Left of everything.
	assert.Equal(t, point{X: -1000, Y: 200}, toPixels(monitors, valobj.PointF{X: -500, Y: 100}))

	// A pixel on no display, right of the second one.
	assert.Equal(t, valobj.PointF{X: 6000, Y: 500}, toPoints(monitors, 6000, 500))
	// One below the second, nearer the first's bottom edge.
	assert.Equal(t, valobj.PointF{X: 2000, Y: 750}, toPoints(monitors, 4000, 1500))
}

func TestNoMonitorIsTheIdentity(t *testing.T) {
	assert.Equal(t, valobj.PointF{X: 10, Y: -20}, toPoints(nil, 10, -20))
	assert.Equal(t, point{X: 10, Y: -20}, toPixels(nil, valobj.PointF{X: 10.4, Y: -19.6}))
	assert.Equal(t, valobj.RectF{X: 1, Y: 2, W: 3, H: 4}, frameOf(nil, rect{Left: 1, Top: 2, Right: 4, Bottom: 6}))
}

func TestFrameIsByTheMonitorTheWindowIsMostlyOn(t *testing.T) {
	monitors := twoMonitors()

	// Mostly on the 100% display.
	frame := frameOf(monitors, rect{Left: 3800, Top: 100, Right: 4800, Bottom: 700})
	assert.Equal(t, valobj.RectF{X: 3800, Y: 100, W: 1000, H: 600}, frame)

	// Mostly on the 200% display.
	frame = frameOf(monitors, rect{Left: 3000, Top: 100, Right: 4000, Bottom: 700})
	assert.Equal(t, valobj.RectF{X: 1500, Y: 50, W: 500, H: 300}, frame)

	// On none: below the 100% display, nearer it.
	i, ok := monitorFor(monitors, rect{Left: 4000, Top: 1200, Right: 4500, Bottom: 1500})
	require.True(t, ok)
	assert.Equal(t, 1, i)

	_, ok = monitorFor(nil, rect{Right: 10, Bottom: 10})
	assert.False(t, ok)
}

func TestMonitorForPoints(t *testing.T) {
	monitors := twoMonitors()

	i, ok := monitorForPoints(monitors, valobj.RectF{X: 100, Y: 100, W: 1366, H: 768})
	require.True(t, ok)
	assert.Equal(t, 0, i)

	i, ok = monitorForPoints(monitors, valobj.RectF{X: 3900, Y: 100, W: 800, H: 600})
	require.True(t, ok)
	assert.Equal(t, 1, i)

	_, ok = monitorForPoints(monitors, valobj.RectF{X: 2000, Y: 100, W: 800, H: 600})
	assert.False(t, ok, "in the gap between the two displays' points")
}

func TestScaleOfADPI(t *testing.T) {
	assert.InDelta(t, 1.0, scaleOf(96), 1e-9)
	assert.InDelta(t, 1.5, scaleOf(144), 1e-9)
	assert.InDelta(t, 2.0, scaleOf(192), 1e-9)
	assert.InDelta(t, 1.0, scaleOf(0), 1e-9, "a DPI that is not known")
}
