package valobj

// RectF is a rectangle whose corners can fall between pixels or points: its
// top left corner and its size. The dock's rectangles are in global points,
// from the main display's top left.
type RectF struct {
	X float64
	Y float64
	W float64
	H float64
}

// Bands is the height of the black bands a full-screen game stands between
// on a display of another shape, above and below its picture, in points of
// the game's window. Both are zero for a game without bands.
type Bands struct {
	Top    float64
	Bottom float64
}

// UIMeasure is the UI scale the readers matched at a look: the scale the EXP
// digits were read at, held against the scales the frame's height allows
// (domain.Screen's checkScale). Scale is in the readers' pixels (the thinned
// frame's) per design pixel, Height the client area's height in points when
// it was measured, and Mode the "UI Size" setting the matched scale belongs
// to. The zero UIMeasure is "nothing measured yet".
type UIMeasure struct {
	Scale  float64
	Height float64
	Mode   UIMode
}

// Measured is true once a scale was measured.
func (m UIMeasure) Measured() bool {
	return m.Scale > 0
}

// GameGeometry is what the engine knows of the game's picture, for the
// overlay to dock on it: which window is the game, the bands cut off its
// picture, how many of the readers' pixels a point is, and the UI scale the
// readers matched. The engine publishes it in every Snapshot; the parts a
// look without a picture cannot know are kept from the last look that had
// one.
type GameGeometry struct {
	// WindowID is the window last found for the game, zero while none is.
	// It stays while the window gives no picture (minimised, on another
	// Space) and is cleared only when no window is the game.
	WindowID uint32
	// Bands is what was cut off the last picture above and below as black
	// bands (a full-screen game on a display of another shape).
	Bands Bands
	// PixelScale is the readers' pixels per point of the window: the
	// capture's scale over its repeat (a picture whose pixels are repeated
	// is read thinned). Zero before the first picture.
	PixelScale float64
	// Measured is the last UI scale the readers matched.
	Measured UIMeasure
}

// Dock is where the overlay docks on the game's window, in global points
// from the main display's top left, as measured from the window's live
// bounds. Only Found is meaningful when Found is false.
type Dock struct {
	// Found is true while a window is the game. OnScreen is false while
	// that window is minimised, hidden or on another Space; Layer is its
	// window level, the one the overlay must sit above.
	Found    bool
	OnScreen bool
	Layer    int
	// Window is the window's live frame, title bar included. It is only
	// compared with the last one, to tell that the window moves or
	// resizes.
	Window RectF
	// Client is the part of the window the game draws in: without the
	// title bar, and between the bands of a full-screen game. A panel too
	// tall for the room above the game's interface is clamped to it.
	Client RectF
	// Scale is the points one design pixel of the game's interface takes.
	Scale float64
	// Anchor is the client area's bottom-right corner.
	Anchor PointF
	// Strip is the width, in points, of the free strip between the right
	// edge of the game's interface (status bar and quick slots) and the
	// client area's right edge. It is never negative.
	Strip float64
	// Lift is the client area's right edge on the top line of the game's
	// interface: where the bottom-right corner of what does not fit in the
	// strip goes, above the interface.
	Lift PointF
	// Lifted is true when Strip is too narrow to hold the card (narrower
	// than domain.LayoutRules.StripMin): the card docks at Lift instead of
	// Anchor.
	Lifted bool
}
