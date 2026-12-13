package domain

import (
	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
)

// ExpReader finds and reads the EXP line of a frame: a finder says where the
// text is, and the digit reader (ExpDigits) reads it there by drawing the
// game's font. It implements ports.ExpReader.
//
// It has two finders. Find is the colour finder: green brackets, white
// digits. FindShape is the shape finder: brightness only, so it also finds a
// bar on a greyscale or tinted screen, or one the game's filter has
// sharpened. Which is asked where, and whose answer stands, is the caller's
// decision (Screen). Either layout is read by reader v2.
//
// ExpReader keeps the digits it has drawn, so it belongs to one goroutine.
type ExpReader struct {
	finder *ExpFinder
	shape  *ExpShape
	digits *ExpDigits
	layout *UILayout
	font   *entity.ExpFont
}

// NewExpReader builds the reader from rules and the injected font.
func NewExpReader(rules Rules, font *entity.ExpFont) *ExpReader {
	return &ExpReader{
		finder: NewExpFinder(rules),
		shape:  NewExpShape(rules, font),
		digits: NewExpDigits(rules, font),
		layout: NewUILayout(rules),
		font:   font,
	}
}

// Find looks for the EXP line inside area of the frame by its colours; an
// empty area means the whole frame.
func (r *ExpReader) Find(frame *valobj.Frame, area valobj.Rect) (valobj.Layout, bool) {
	return r.finder.Find(frame, area)
}

// FindShape looks for the EXP line inside area of the frame by shape and
// brightness; an empty area means the whole frame. filtered says the game's
// "Default Ratio (Filter Applied)" is known to be on.
func (r *ExpReader) FindShape(frame *valobj.Frame, area valobj.Rect, filtered bool) (valobj.Layout, bool) {
	return r.shape.Find(frame, area, filtered)
}

// Spots is where the EXP line should be in a frame of this size, one box
// for each UI scale the game might be drawing at, the most likely first.
func (r *ExpReader) Spots(width, height int) []valobj.Rect {
	return r.shape.Spots(r.layout, r.font, width, height)
}

// Read reads the line at lay. It returns false rather than a number it is
// not sure of; the reading then carries the scores of its last try.
func (r *ExpReader) Read(frame *valobj.Frame, lay valobj.Layout) (valobj.ExpReading, bool) {
	return r.digits.Read(frame, lay)
}
