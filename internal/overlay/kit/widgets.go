package kit

import (
	"image/color"
	"math"
)

// Label is one line of text. Rect is the box of the line as measured: its
// width is the text's and its height the font's line height, or, for a
// Tight label, the height of a digit (a big number, which has nothing above
// a digit or below the baseline worth keeping room for).
type Label struct {
	Rect  Rect
	Text  string
	Font  Font
	Color color.NRGBA
	Tight bool
}

// NewLabel measures text and returns the label with its top left corner at
// (x, y).
func NewLabel(f *Fonts, x, y float64, text string, fnt Font, clr color.NRGBA) Label {
	return Label{Rect: Rect{X: x, Y: y, W: f.Width(fnt, text), H: f.Height(fnt)}, Text: text, Font: fnt, Color: clr}
}

// NewNumber is a Tight label with its top left corner at (x, y).
func NewNumber(f *Fonts, x, y float64, text string, fnt Font, clr color.NRGBA) Label {
	return Label{Rect: Rect{X: x, Y: y, W: f.Width(fnt, text), H: f.CapHeight(fnt)}, Text: text, Font: fnt, Color: clr, Tight: true}
}

// RightAligned is l moved so that its right edge is at x.
func (l Label) RightAligned(x float64) Label {
	l.Rect.X = x - l.Rect.W

	return l
}

// Centered is l moved so that its middle is at y.
func (l Label) Centered(y float64) Label {
	l.Rect.Y = y - l.Rect.H/2

	return l
}

// Based is l moved so that its baseline is at y.
func (l Label) Based(f *Fonts, y float64) Label {
	if l.Tight {
		l.Rect.Y = y - l.Rect.H

		return l
	}

	l.Rect.Y = y - f.Ascent(l.Font)

	return l
}

// Scaled is l at k times the size, measured again, because text below
// MinTextSize does not shrink with the rest.
func (l Label) Scaled(f *Fonts, k float64) Label {
	fnt := l.Font.Scaled(k)
	out := Label{Text: l.Text, Font: fnt, Color: l.Color, Tight: l.Tight}
	out.Rect = Rect{X: l.Rect.X * k, Y: l.Rect.Y * k, W: f.Width(fnt, l.Text), H: f.Height(fnt)}

	if l.Tight {
		out.Rect.H = f.CapHeight(fnt)
	}

	return out
}

// ButtonKind is how much a button stands out.
type ButtonKind uint8

const (
	// ButtonSecondary is a quiet button on a raised ground.
	ButtonSecondary ButtonKind = iota
	// ButtonPrimary is the gold button: what the user most likely wants.
	ButtonPrimary
	// ButtonGhost has no ground until the cursor is on it.
	ButtonGhost
	// ButtonTool is a small button on a raised ground with its icon in
	// the quieter Soft colour: the card's play, reset and settings.
	ButtonTool
	// ButtonLink is gold words with no ground: "Open full log".
	ButtonLink
	// ButtonTab is quiet words with no ground of its own, for a button
	// drawn over a panel that is its shape (the card's log tab).
	ButtonTab
)

// Icon is a small drawing on a button.
type Icon uint8

const (
	IconNone Icon = iota
	IconPlay
	IconPause
	IconReset
	IconGear
	IconShrink
	IconGrow
	IconClose
	IconMinus
	IconPlus
	// IconChevronUp and IconChevronDown open and shut the log's drawer,
	// and IconMore (three dots) opens the settings from a narrow card.
	IconChevronUp
	IconChevronDown
	IconMore
)

// Button is something to click. ID names what it does; the overlay acts on
// it when the button is pressed and released.
type Button struct {
	Rect   Rect
	ID     string
	Text   string
	Icon   Icon
	Kind   ButtonKind
	Font   Font
	Radius float64
	// IconSize is the side of the icon's square, in points; zero leaves
	// it to the button's size.
	IconSize float64
	// Hover and Down say whether the cursor is on it and holds it.
	Hover bool
	Down  bool
}

// Scaled is b at k times the size.
func (b Button) Scaled(k float64) Button {
	b.Rect = b.Rect.Scaled(k)
	b.Font = b.Font.Scaled(k)
	b.Radius *= k
	b.IconSize *= k

	return b
}

// Toggle is an on/off switch.
type Toggle struct {
	Rect Rect
	ID   string
	On   bool
}

// Scaled is t at k times the size.
func (t Toggle) Scaled(k float64) Toggle {
	t.Rect = t.Rect.Scaled(k)

	return t
}

// Progress is a bar filled from the left by Fraction, 0 to 1. Color is the
// filled part's colour; zero is the theme's Fill.
type Progress struct {
	Rect     Rect
	Fraction float64
	Color    color.NRGBA
}

// Filled is the part of the bar that is filled. A bar with anything in it
// shows at least a dot, as wide as it is high.
func (p Progress) Filled() Rect {
	fraction := min(1, max(0, p.Fraction))
	if math.IsNaN(fraction) || fraction == 0 {
		return Rect{X: p.Rect.X, Y: p.Rect.Y, H: p.Rect.H}
	}

	return Rect{X: p.Rect.X, Y: p.Rect.Y, W: max(min(p.Rect.H, p.Rect.W), p.Rect.W*fraction), H: p.Rect.H}
}

// Scaled is p at k times the size.
func (p Progress) Scaled(k float64) Progress {
	p.Rect = p.Rect.Scaled(k)

	return p
}

// Panel is a rounded ground other widgets sit on. SquareTop and
// SquareBottom square off the corners of one side, for panels that stand on
// each other (the log's drawer on the card), and OpenBottom leaves the
// border off the bottom edge, where the panel under it draws its own.
type Panel struct {
	Rect         Rect
	Radius       float64
	Fill         color.NRGBA
	Border       color.NRGBA
	SquareTop    bool
	SquareBottom bool
	OpenBottom   bool
}

// Scaled is p at k times the size.
func (p Panel) Scaled(k float64) Panel {
	p.Rect = p.Rect.Scaled(k)
	p.Radius *= k

	return p
}

// Mark is the small sign in front of a pill's text.
type Mark uint8

const (
	MarkNone Mark = iota
	// MarkDot is a round dot, MarkUp and MarkDown a triangle.
	MarkDot
	MarkUp
	MarkDown
)

// Pill is a rounded tag: a mark and a few words. The status pill and the
// "vs 5 min" chip are pills.
type Pill struct {
	Rect Rect
	Text string
	Font Font
	Mark Mark
	// MarkColor colours the mark and Color the text. Glow draws a halo
	// around a dot.
	MarkColor color.NRGBA
	Color     color.NRGBA
	Fill      color.NRGBA
	Border    color.NRGBA
	Glow      bool
}

const (
	// pillPad is the room left and right of a pill's content, pillMark the
	// width of its mark and pillGap the room between mark and text, as
	// parts of the pill's height.
	pillPad  float64 = 0.46
	pillMark float64 = 0.27
	pillGap  float64 = 0.27
)

// NewPill measures text and returns a pill of height h with its top left
// corner at (x, y). It is no wider than maxWidth: the text is cut to fit.
func NewPill(f *Fonts, x, y, h, maxWidth float64, text string, fnt Font, mark Mark) Pill {
	lead := h * pillPad
	if mark != MarkNone {
		lead += h * (pillMark + pillGap)
	}

	text = f.Elide(fnt, text, maxWidth-lead-h*pillPad)

	return Pill{Rect: Rect{X: x, Y: y, W: lead + f.Width(fnt, text) + h*pillPad, H: h}, Text: text, Font: fnt, Mark: mark}
}

// TextX is where the pill's text starts.
func (p Pill) TextX() float64 {
	if p.Mark == MarkNone {
		return p.Rect.X + p.Rect.H*pillPad
	}

	return p.Rect.X + p.Rect.H*(pillPad+pillMark+pillGap)
}

// MarkCenter is the middle of the pill's mark.
func (p Pill) MarkCenter() Point {
	return Point{X: p.Rect.X + p.Rect.H*(pillPad+pillMark/2), Y: p.Rect.Y + p.Rect.H/2}
}

// Scaled is p at k times the size, measured again.
func (p Pill) Scaled(f *Fonts, k float64) Pill {
	out := p
	out.Font = p.Font.Scaled(k)
	out.Rect = p.Rect.Scaled(k)
	out.Text = f.Elide(out.Font, p.Text, out.Rect.W-(out.TextX()-out.Rect.X)-out.Rect.H*pillPad+0.5)

	return out
}

// Dot is a round dot, with a halo when it glows: the status light of the
// shape that has no room for the status pill.
type Dot struct {
	Center Point
	Radius float64
	Color  color.NRGBA
	Glow   bool
}

// Rect is the square around the dot, without its halo.
func (d Dot) Rect() Rect {
	return Rect{X: d.Center.X - d.Radius, Y: d.Center.Y - d.Radius, W: 2 * d.Radius, H: 2 * d.Radius}
}

// Scaled is d at k times the size.
func (d Dot) Scaled(k float64) Dot {
	d.Center = Point{X: d.Center.X * k, Y: d.Center.Y * k}
	d.Radius *= k

	return d
}

// Line is a hairline.
type Line struct {
	From  Point
	To    Point
	Width float64
	Color color.NRGBA
}

// Scaled is l at k times the size.
func (l Line) Scaled(k float64) Line {
	l.From = Point{X: l.From.X * k, Y: l.From.Y * k}
	l.To = Point{X: l.To.X * k, Y: l.To.Y * k}
	l.Width = max(1, l.Width*k)

	return l
}

// Row is one line of a List: a title and a quieter note at its right, or,
// in a list with columns, one cell for each column.
type Row struct {
	Title string
	Note  string
	// Cells are the row's texts, one for each of the list's Columns.
	Cells []string
	// Selected marks the row the user picked, and Quiet a row that
	// belongs to the one above it and is drawn dimmer.
	Selected bool
	Quiet    bool
}

// Align is where a text stands in its box.
type Align uint8

const (
	AlignLeft Align = iota
	AlignCenter
	AlignRight
)

// Column is one column of a List: where its cells are, from the list's
// left edge, how wide they may be, and where a cell's text stands in that
// room. A text wider than the column is cut with an ellipsis.
type Column struct {
	X     float64
	W     float64
	Align Align
}

// List is a list of rows that scrolls when it has more rows than room.
// With Columns it is a table: each row shows its Cells, one to a column.
type List struct {
	Rect      Rect
	ID        string
	Rows      []Row
	Columns   []Column
	RowHeight float64
	// Offset is how far the rows are scrolled up, in points.
	Offset float64
	Font   Font
	// Hover is the row under the cursor, -1 for none.
	Hover int
}

// MaxOffset is how far the list can be scrolled.
func (l *List) MaxOffset() float64 {
	return max(0, float64(len(l.Rows))*l.RowHeight-l.Rect.H)
}

// Scroll moves the rows by dy points (positive: further down the list) and
// keeps them in range.
func (l *List) Scroll(dy float64) {
	l.Offset = min(l.MaxOffset(), max(0, l.Offset+dy))
}

// RowRect is where row i is, which may be outside the list's Rect.
func (l *List) RowRect(i int) Rect {
	return Rect{X: l.Rect.X, Y: l.Rect.Y + float64(i)*l.RowHeight - l.Offset, W: l.Rect.W, H: l.RowHeight}
}

// RowAt is the row at p. It is false when p is not on a row.
func (l *List) RowAt(p Point) (int, bool) {
	if !l.Rect.Contains(p) || l.RowHeight <= 0 {
		return 0, false
	}

	i := int((p.Y - l.Rect.Y + l.Offset) / l.RowHeight)
	if i < 0 || i >= len(l.Rows) {
		return 0, false
	}

	return i, true
}

// CellRect is where the cell of row i in column j is, which may be outside
// the list's Rect.
func (l *List) CellRect(i, j int) Rect {
	row := l.RowRect(i)

	return Rect{X: row.X + l.Columns[j].X, Y: row.Y, W: l.Columns[j].W, H: row.H}
}

// Scaled is l at k times the size.
func (l List) Scaled(k float64) List {
	l.Rect = l.Rect.Scaled(k)
	l.RowHeight *= k
	l.Offset *= k
	l.Font = l.Font.Scaled(k)

	if len(l.Columns) != 0 {
		columns := make([]Column, len(l.Columns))

		for i := range l.Columns {
			columns[i] = Column{X: l.Columns[i].X * k, W: l.Columns[i].W * k, Align: l.Columns[i].Align}
		}

		l.Columns = columns
	}

	return l
}
