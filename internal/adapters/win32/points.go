package win32

import (
	"math"

	"github.com/nxdir-s/msct/internal/core/valobj"
)

// Points and pixels.
//
// msct's global points (valobj.Dock's, entity.Window's) are Ebitengine's on
// Windows: on each display, the display's top-left corner in pixels plus the
// offset from it divided by the display's scale. A display at (0,0) of
// 3840x2160 pixels at 200% spans 0..1920 x 0..1080 points; one to its right
// at (3840,0), at 100%, starts at 3840 points. Points are only ever turned
// back into pixels on the display they came from, so the gap between the
// two in points is harmless. Ebitengine places its window the same way (the
// monitor's origin in pixels plus round(DIP x scale)), which is why the
// overlay lands where the dock says.

// monitor is one display: its rectangle and work area in pixels, and its
// scale (its DPI over 96).
type monitor struct {
	bounds rect
	work   rect
	scale  float64
}

// pointBounds is the display's rectangle in points: its origin stays where
// it is in pixels, and its size is divided by its scale.
func (m *monitor) pointBounds() valobj.RectF {
	return valobj.RectF{
		X: float64(m.bounds.Left),
		Y: float64(m.bounds.Top),
		W: float64(m.bounds.width()) / m.scale,
		H: float64(m.bounds.height()) / m.scale,
	}
}

// scaleOf is a display's scale from its DPI: 1 for a DPI that is not known
// (0).
func scaleOf(dpi uint32) float64 {
	if dpi == 0 {
		return 1
	}

	return float64(dpi) / baseDPI
}

// toPoints is pixel (x, y) in global points, by the display it is on, or the
// nearest display when it is on none. Without any display it is the pixel
// itself.
func toPoints(monitors []monitor, x, y int32) valobj.PointF {
	i, ok := monitorAtPixel(monitors, x, y)
	if !ok {
		return valobj.PointF{X: float64(x), Y: float64(y)}
	}

	m := &monitors[i]

	return valobj.PointF{
		X: float64(m.bounds.Left) + float64(x-m.bounds.Left)/m.scale,
		Y: float64(m.bounds.Top) + float64(y-m.bounds.Top)/m.scale,
	}
}

// toPixels is p, in global points, in pixels, by the display whose points
// hold it, or the nearest display when none does. The offset is rounded as
// Ebitengine rounds it. Without any display it is p rounded.
func toPixels(monitors []monitor, p valobj.PointF) point {
	i, ok := monitorAtPoint(monitors, p)
	if !ok {
		return point{X: int32(math.Round(p.X)), Y: int32(math.Round(p.Y))}
	}

	m := &monitors[i]
	left, top := float64(m.bounds.Left), float64(m.bounds.Top)

	return point{
		X: m.bounds.Left + int32(math.Round((p.X-left)*m.scale)),
		Y: m.bounds.Top + int32(math.Round((p.Y-top)*m.scale)),
	}
}

// frameOf is r, a rectangle in pixels, in global points: its top-left corner
// by the display it is mostly on (monitorFor), its size divided by that
// display's scale.
func frameOf(monitors []monitor, r rect) valobj.RectF {
	i, ok := monitorFor(monitors, r)
	if !ok {
		return valobj.RectF{X: float64(r.Left), Y: float64(r.Top), W: float64(r.width()), H: float64(r.height())}
	}

	m := &monitors[i]

	return valobj.RectF{
		X: float64(m.bounds.Left) + float64(r.Left-m.bounds.Left)/m.scale,
		Y: float64(m.bounds.Top) + float64(r.Top-m.bounds.Top)/m.scale,
		W: float64(r.width()) / m.scale,
		H: float64(r.height()) / m.scale,
	}
}

// monitorAtPixel is the display holding pixel (x, y), else the nearest one.
// It is false without any display.
func monitorAtPixel(monitors []monitor, x, y int32) (int, bool) {
	bounds := make([]valobj.RectF, len(monitors))

	for i := range monitors {
		b := &monitors[i].bounds
		bounds[i] = valobj.RectF{X: float64(b.Left), Y: float64(b.Top), W: float64(b.width()), H: float64(b.height())}
	}

	return nearest(bounds, float64(x), float64(y))
}

// monitorAtPoint is the display whose points hold p, else the nearest one.
// It is false without any display.
func monitorAtPoint(monitors []monitor, p valobj.PointF) (int, bool) {
	bounds := make([]valobj.RectF, len(monitors))

	for i := range monitors {
		bounds[i] = monitors[i].pointBounds()
	}

	return nearest(bounds, p.X, p.Y)
}

// nearest is the first of bounds that holds (x, y) (right and bottom edges
// excluded), else the one closest to it. It is false when bounds is empty.
func nearest(bounds []valobj.RectF, x, y float64) (int, bool) {
	for i := range bounds {
		b := &bounds[i]
		if x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H {
			return i, true
		}
	}

	best, found := 0, false
	bestDist := math.Inf(1)

	for i := range bounds {
		b := &bounds[i]
		dx := spanGap(x, x, b.X, b.X+b.W)
		dy := spanGap(y, y, b.Y, b.Y+b.H)

		if d := dx*dx + dy*dy; d < bestDist {
			best, bestDist, found = i, d, true
		}
	}

	return best, found
}

// monitorFor is the display r is mostly on: the one it shares the most
// pixels with, else (on none) the nearest one, as MonitorFromRect with
// MONITOR_DEFAULTTONEAREST. Of two equal displays the earlier wins. It is
// false without any display.
func monitorFor(monitors []monitor, r rect) (int, bool) {
	best, found := 0, false
	bestArea := int64(0)

	for i := range monitors {
		area := overlap(&monitors[i].bounds, &r)
		if area > bestArea {
			best, bestArea, found = i, area, true
		}
	}

	if found {
		return best, true
	}

	bestDist := math.Inf(1)

	for i := range monitors {
		b := &monitors[i].bounds
		dx := spanGap(float64(r.Left), float64(r.Right), float64(b.Left), float64(b.Right))
		dy := spanGap(float64(r.Top), float64(r.Bottom), float64(b.Top), float64(b.Bottom))

		if d := dx*dx + dy*dy; d < bestDist {
			best, bestDist, found = i, d, true
		}
	}

	return best, found
}

// monitorForPoints is the display a rectangle in global points is mostly
// on: the one whose points it shares the most of. It is false when it is on
// none.
func monitorForPoints(monitors []monitor, r valobj.RectF) (int, bool) {
	best, found := 0, false
	bestArea := 0.0

	for i := range monitors {
		b := monitors[i].pointBounds()
		w := math.Min(r.X+r.W, b.X+b.W) - math.Max(r.X, b.X)
		h := math.Min(r.Y+r.H, b.Y+b.H) - math.Max(r.Y, b.Y)

		if w > 0 && h > 0 && w*h > bestArea {
			best, bestArea, found = i, w*h, true
		}
	}

	return best, found
}

// overlap is how many pixels a and b share.
func overlap(a, b *rect) int64 {
	w := int64(min(a.Right, b.Right)) - int64(max(a.Left, b.Left))
	h := int64(min(a.Bottom, b.Bottom)) - int64(max(a.Top, b.Top))

	if w <= 0 || h <= 0 {
		return 0
	}

	return w * h
}

// spanGap is how far apart the spans a0..a1 and b0..b1 are: 0 when they
// touch or overlap. A span may be a single value (a0 == a1).
func spanGap(a0, a1, b0, b1 float64) float64 {
	switch {
	case a1 <= b0:
		return b0 - a1
	case b1 <= a0:
		return a0 - b1
	default:
		return 0
	}
}
