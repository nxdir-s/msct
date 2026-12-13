// Package kit holds the overlay's widgets: label, button, toggle, progress
// bar, panel, pill, scroll list and text field, drawn with the embedded
// Manrope typeface.
//
// A widget is a plain struct: where it is (a Rect, in points from the top
// left of the window) and what it shows. Laying widgets out and drawing them
// are separate, so a layout can be built and tested without a window: only
// canvas.go touches Ebitengine, and Fonts measures text in pure Go.
//
// The look is set by the Theme's colours and the widgets' radii and font
// sizes; gradients are drawn flat.
package kit

// Point is a position in points.
type Point struct {
	X float64
	Y float64
}

// Rect is an axis-aligned rectangle in points: its top left corner and its
// size.
type Rect struct {
	X float64
	Y float64
	W float64
	H float64
}

// Right is the x of the right edge.
func (r Rect) Right() float64 {
	return r.X + r.W
}

// Bottom is the y of the bottom edge.
func (r Rect) Bottom() float64 {
	return r.Y + r.H
}

// Empty is true for a rectangle that holds nothing.
func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// Contains is true when p is inside r.
func (r Rect) Contains(p Point) bool {
	return p.X >= r.X && p.Y >= r.Y && p.X < r.Right() && p.Y < r.Bottom()
}

// Overlaps is true when r and o share more than an edge.
func (r Rect) Overlaps(o Rect) bool {
	const slack = 0.01

	if r.Empty() || o.Empty() {
		return false
	}

	return r.X < o.Right()-slack && o.X < r.Right()-slack && r.Y < o.Bottom()-slack && o.Y < r.Bottom()-slack
}

// Within is true when r lies wholly inside o.
func (r Rect) Within(o Rect) bool {
	const slack = 0.01

	return r.X >= o.X-slack && r.Y >= o.Y-slack && r.Right() <= o.Right()+slack && r.Bottom() <= o.Bottom()+slack
}

// Scaled is r with every number multiplied by k.
func (r Rect) Scaled(k float64) Rect {
	return Rect{X: r.X * k, Y: r.Y * k, W: r.W * k, H: r.H * k}
}

// Moved is r shifted by (dx, dy).
func (r Rect) Moved(dx, dy float64) Rect {
	return Rect{X: r.X + dx, Y: r.Y + dy, W: r.W, H: r.H}
}

// Inset is r made smaller by d on every side.
func (r Rect) Inset(d float64) Rect {
	return Rect{X: r.X + d, Y: r.Y + d, W: r.W - 2*d, H: r.H - 2*d}
}

// Spanning is the rectangle with a and b as opposite corners.
func Spanning(a, b Point) Rect {
	return Rect{X: min(a.X, b.X), Y: min(a.Y, b.Y), W: max(a.X, b.X) - min(a.X, b.X), H: max(a.Y, b.Y) - min(a.Y, b.Y)}
}

// Clamped is r cut down to the part inside o.
func (r Rect) Clamped(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	x1, y1 := min(r.Right(), o.Right()), min(r.Bottom(), o.Bottom())

	return Rect{X: x0, Y: y0, W: max(0, x1-x0), H: max(0, y1-y0)}
}
