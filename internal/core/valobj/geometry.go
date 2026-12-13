package valobj

// Rect is an axis-aligned rectangle in frame pixels: its top left corner and
// its size. A Rect with zero W or H is empty and means "none".
type Rect struct {
	X int
	Y int
	W int
	H int
}

// Empty is true for a rectangle that holds no pixel.
func (r Rect) Empty() bool {
	return r.W <= 0 || r.H <= 0
}

// Repeat says how the pixels of a capture are repeated: every pixel of the
// game's own picture N times across and N times down, in blocks counted
// from the pixel (X, Y) of the capture. A display with several pixels per
// point shows a game that draws one pixel per point that way. N of 1 or
// less is a capture whose pixels are not repeated.
//
// A look reads such a capture thinned: one pixel of each block. Thin and
// Grow turn a place of the capture into the place of the thinned picture
// and back.
type Repeat struct {
	N int
	X int
	Y int
}

// Repeated is true when the capture's pixels are repeated.
func (p Repeat) Repeated() bool {
	return p.N > 1
}

// Thin is the part of the thinned picture a rectangle of the capture
// covers: every thinned pixel that r touches.
func (p Repeat) Thin(r Rect) Rect {
	if !p.Repeated() || r.Empty() {
		return r
	}

	x0, y0 := floorDiv(r.X-p.X, p.N), floorDiv(r.Y-p.Y, p.N)
	x1, y1 := floorDiv(r.X+r.W-1-p.X, p.N)+1, floorDiv(r.Y+r.H-1-p.Y, p.N)+1

	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// Grow is the part of the capture a rectangle of the thinned picture
// stands for.
func (p Repeat) Grow(r Rect) Rect {
	if !p.Repeated() {
		return r
	}

	return Rect{X: r.X*p.N + p.X, Y: r.Y*p.N + p.Y, W: r.W * p.N, H: r.H * p.N}
}

// floorDiv is a divided by n, rounded down, for a positive n.
func floorDiv(a, n int) int {
	q := a / n
	if a%n < 0 {
		q--
	}

	return q
}

// Point is a position in frame pixels.
type Point struct {
	X int
	Y int
}

// PointF is a position that can fall between pixels: on the frame, or on the
// game's 1024 x 768 design area.
type PointF struct {
	X float64
	Y float64
}

// Cell is one character position on the EXP line.
type Cell struct {
	// CenterX is the cell's centre, in frame pixels.
	CenterX float64
	// Width is the cell's width, in frame pixels.
	Width float64
	// Wide marks a cell wider than a digit (a comma group or a symbol).
	Wide bool
}

// Layout is where the EXP text "38,849 [61.02%]" sits in a Frame, as an
// ExpReader's Find reports it and its Read consumes it. Every position is in
// frame pixels, whatever part of the frame was searched. It is a rough
// measure taken from blobs of colour; Read fits the exact scale and offset.
type Layout struct {
	// GlyphHeight is the height of one digit, in frame pixels.
	GlyphHeight float64
	// CenterY is the vertical centre of the text line, in frame pixels.
	CenterY float64
	// Exp holds the cells of the EXP number. It is empty on a bar that
	// shows only the percentage.
	Exp []Cell
	// Pct holds the cells between the brackets: the digits, and the wide
	// cell of the percent sign.
	Pct []Cell
	// Box bounds the text: from the first digit of the number to the right
	// edge of the closing bracket, one bracket height above and below the
	// line. On a bar that shows only the percentage it starts where the
	// number would, just right of the label "EXP.".
	Box Rect
	// PercentOnly is true when the bar shows "[61.02%]" with no number.
	PercentOnly bool
}

// UIMode is the game's "UI Size" setting, which decides how the interface is
// scaled to the window.
type UIMode uint8

const (
	// UIModeUnknown: it cannot be told, because both settings draw the
	// interface at the same size.
	UIModeUnknown UIMode = iota
	// UIModeDefault: the interface grows with the window.
	UIModeDefault
	// UIModeIdeal: the interface grows in whole steps.
	UIModeIdeal
)

// UIScale is one size the game may be drawing its interface at: frame pixels
// per design pixel, and the "UI Size" setting that gives it.
type UIScale struct {
	Mode  UIMode
	Scale float64
}
