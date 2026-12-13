package kit

import (
	"image"
	"image/color"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/text/v2"
	"github.com/hajimehoshi/ebiten/v2/vector"
)

// Canvas draws widgets on an image. Widgets are in points; Scale is how
// many of the image's pixels one point takes (2 on a Retina display), so
// text and curves are drawn at the display's own resolution.
type Canvas struct {
	dst   *ebiten.Image
	scale float64
	fonts *Fonts
	theme Theme

	// faces are the faces already wrapped for drawing, by their size in
	// the image's pixels.
	faces map[faceKey]*text.GoXFace
}

// NewCanvas returns a canvas with nothing to draw on yet; see Target.
func NewCanvas(fonts *Fonts, theme Theme) *Canvas {
	return &Canvas{fonts: fonts, theme: theme, scale: 1, faces: map[faceKey]*text.GoXFace{}}
}

// Target sets the image to draw on and its pixels per point.
func (c *Canvas) Target(dst *ebiten.Image, scale float64) {
	c.dst = dst
	c.scale = scale
}

// Theme is the canvas's colours.
func (c *Canvas) Theme() Theme {
	return c.theme
}

func (c *Canvas) px(v float64) float32 {
	return float32(v * c.scale)
}

// face is the drawing face for fnt at the canvas's scale.
func (c *Canvas) face(fnt Font) *text.GoXFace {
	device := Font{Weight: fnt.Weight, Size: fnt.Size * c.scale}
	key := faceKey{weight: device.Weight, size: max(1, int(math.Round(device.Size*quarter)))}

	if face, ok := c.faces[key]; ok {
		return face
	}

	raw := c.fonts.Face(device)
	if raw == nil {
		return nil
	}

	face := text.NewGoXFace(raw)
	c.faces[key] = face

	return face
}

func paint(clr color.NRGBA) *vector.DrawPathOptions {
	opts := &vector.DrawPathOptions{AntiAlias: true}
	opts.ColorScale.ScaleWithColor(clr)

	return opts
}

// corners says which corners of a shape are rounded.
type corners struct {
	top    bool
	bottom bool
}

// rounded is the outline of r with corners of the given radius, in pixels.
func (c *Canvas) rounded(r Rect, radius float64) *vector.Path {
	return c.outline(r, radius, corners{top: true, bottom: true}, true)
}

// outline is the outline of r, in pixels, with the corners round says
// rounded to radius. Unclosed, it starts at the bottom left corner and ends
// at the bottom right one, leaving the bottom edge out.
func (c *Canvas) outline(r Rect, radius float64, round corners, closed bool) *vector.Path {
	x, y, w, h := c.px(r.X), c.px(r.Y), c.px(r.W), c.px(r.H)
	rad := max(0, min(c.px(radius), w/2, h/2))

	top, bottom := rad, rad
	if !round.top {
		top = 0
	}

	if !round.bottom {
		bottom = 0
	}

	path := &vector.Path{}

	// From the bottom left corner up, over the top, and down the right.
	path.MoveTo(x+bottom, y+h)

	if bottom > 0 {
		path.ArcTo(x, y+h, x, y+h-bottom, bottom)
	} else {
		path.LineTo(x, y+h)
	}

	path.LineTo(x, y+top)

	if top > 0 {
		path.ArcTo(x, y, x+top, y, top)
		path.LineTo(x+w-top, y)
		path.ArcTo(x+w, y, x+w, y+top, top)
	} else {
		path.LineTo(x, y)
		path.LineTo(x+w, y)
	}

	path.LineTo(x+w, y+h-bottom)

	if bottom > 0 {
		path.ArcTo(x+w, y+h, x+w-bottom, y+h, bottom)
	} else {
		path.LineTo(x+w, y+h)
	}

	if closed {
		path.Close()
	}

	return path
}

// Fill fills r, with rounded corners, in clr.
func (c *Canvas) Fill(r Rect, radius float64, clr color.NRGBA) {
	if r.Empty() || clr.A == 0 {
		return
	}

	vector.FillPath(c.dst, c.rounded(r, radius), nil, paint(clr))
}

// Stroke outlines r, with rounded corners, with a line width points wide
// that lies inside r.
func (c *Canvas) Stroke(r Rect, radius, width float64, clr color.NRGBA) {
	if r.Empty() || clr.A == 0 {
		return
	}

	// At least one whole pixel, centred on the pixel row it covers.
	w := max(1, math.Round(width*c.scale)) / c.scale

	vector.StrokePath(c.dst, c.rounded(r.Inset(w/2), max(0, radius-w/2)), &vector.StrokeOptions{Width: c.px(w)}, paint(clr))
}

// Text draws text with the top of its line at (x, y). The signs the
// typeface has no glyph for are drawn by hand, each in the room Fonts.Width
// gives it.
func (c *Canvas) Text(x, y float64, s string, fnt Font, clr color.NRGBA) {
	if len(s) == 0 {
		return
	}

	if !strings.ContainsAny(s, signs) {
		c.plain(x, y, s, fnt, clr)

		return
	}

	from := 0

	for i, r := range s {
		if !isSign(r) {
			continue
		}

		c.plain(x, y, s[from:i], fnt, clr)
		x += c.fonts.Width(fnt, s[from:i])
		c.sign(r, x, y, fnt, clr)
		x += fnt.Size * signEm
		from = i + utf8.RuneLen(r)
	}

	c.plain(x, y, s[from:], fnt, clr)
}

// plain draws text that holds no sign.
func (c *Canvas) plain(x, y float64, s string, fnt Font, clr color.NRGBA) {
	face := c.face(fnt)
	if face == nil || len(s) == 0 {
		return
	}

	op := &text.DrawOptions{}
	// Whole pixels: text between two pixel rows is blurred.
	op.GeoM.Translate(math.Round(x*c.scale), math.Round(y*c.scale))
	op.ColorScale.ScaleWithColor(clr)

	text.Draw(c.dst, s, face, op)
}

// spot is a point in pixels, as a vector path takes it.
type spot struct {
	X, Y float32
}

// moveTo starts a new part of path at s.
func moveTo(path *vector.Path, s spot) {
	path.MoveTo(s.X, s.Y)
}

// lineTo draws path on to s.
func lineTo(path *vector.Path, s spot) {
	path.LineTo(s.X, s.Y)
}

// sign draws one of the marks the typeface lacks, in a line of fnt whose
// top left corner is (x, y): a triangle that points right or down, as high
// as a small letter, a pencil, or an arrow up or down, nearly as high as a
// capital.
func (c *Canvas) sign(r rune, x, y float64, fnt Font, clr color.NRGBA) {
	w := fnt.Size * signEm
	base := y + c.fonts.Ascent(fnt)
	h := c.fonts.CapHeight(fnt)
	mid := Point{X: x + w/2, Y: base - h/2}
	half := h * 0.36

	at := func(u, v float64) spot {
		return spot{X: c.px(mid.X + u*half), Y: c.px(mid.Y + v*half)}
	}

	path := &vector.Path{}

	switch r {
	case SignClosed:
		moveTo(path, at(-0.7, -1))
		lineTo(path, at(0.8, 0))
		lineTo(path, at(-0.7, 1))
		path.Close()
		vector.FillPath(c.dst, path, nil, paint(clr))
	case SignOpen:
		moveTo(path, at(-1, -0.7))
		lineTo(path, at(1, -0.7))
		lineTo(path, at(0, 0.8))
		path.Close()
		vector.FillPath(c.dst, path, nil, paint(clr))
	case SignUp:
		half = h * 0.5
		moveTo(path, at(0, -0.85))
		lineTo(path, at(0.95, 0.8))
		lineTo(path, at(-0.95, 0.8))
		path.Close()
		vector.FillPath(c.dst, path, nil, paint(clr))
	case SignDown:
		half = h * 0.5
		moveTo(path, at(-0.95, -0.8))
		lineTo(path, at(0.95, -0.8))
		lineTo(path, at(0, 0.85))
		path.Close()
		vector.FillPath(c.dst, path, nil, paint(clr))
	case SignNote:
		// The pencil's shaft from the top right to the bottom left, and
		// its point.
		half = h * 0.5
		shaft := &vector.Path{}
		moveTo(shaft, at(0.85, -0.85))
		lineTo(shaft, at(-0.35, 0.35))
		vector.StrokePath(c.dst, shaft, &vector.StrokeOptions{Width: float32(max(1.5, h*0.3) * c.scale), LineCap: vector.LineCapButt}, paint(clr))

		moveTo(path, at(-0.95, 0.95))
		lineTo(path, at(-0.72, 0.28))
		lineTo(path, at(-0.28, 0.72))
		path.Close()
		vector.FillPath(c.dst, path, nil, paint(clr))
	}
}

// TextIn draws text in the middle of r.
func (c *Canvas) TextIn(r Rect, s string, fnt Font, clr color.NRGBA) {
	w := c.fonts.Width(fnt, s)
	// A capital letter in the middle, not the line box: the descent is
	// empty for most labels and would lift them.
	top := r.Y + (r.H-c.fonts.CapHeight(fnt))/2 - (c.fonts.Ascent(fnt) - c.fonts.CapHeight(fnt))

	c.Text(r.X+(r.W-w)/2, top, s, fnt, clr)
}

// Panel draws a panel.
func (c *Canvas) Panel(p Panel) {
	if p.Rect.Empty() {
		return
	}

	round := corners{top: !p.SquareTop, bottom: !p.SquareBottom}

	if p.Fill.A != 0 {
		vector.FillPath(c.dst, c.outline(p.Rect, p.Radius, round, true), nil, paint(p.Fill))
	}

	if p.Border.A == 0 {
		return
	}

	// As Stroke: a line at least a pixel wide, inside the panel.
	w := max(1, math.Round(c.scale)) / c.scale
	inner := p.Rect.Inset(w / 2)

	if p.OpenBottom {
		// The edge runs on to the panel's bottom, where the one under it
		// takes over.
		inner.H += w / 2
	}

	vector.StrokePath(c.dst, c.outline(inner, max(0, p.Radius-w/2), round, !p.OpenBottom), &vector.StrokeOptions{Width: c.px(w)}, paint(p.Border))
}

// Label draws a label.
func (c *Canvas) Label(l Label) {
	if l.Tight {
		c.Text(l.Rect.X, l.Rect.Bottom()-c.fonts.Ascent(l.Font), l.Text, l.Font, l.Color)

		return
	}

	c.Text(l.Rect.X, l.Rect.Y, l.Text, l.Font, l.Color)
}

// Line draws a hairline.
func (c *Canvas) Line(l Line) {
	vector.StrokeLine(c.dst, c.px(l.From.X), c.px(l.From.Y), c.px(l.To.X), c.px(l.To.Y),
		float32(max(1, math.Round(l.Width*c.scale))), l.Color, false)
}

// Dot draws a dot.
func (c *Canvas) Dot(d Dot) {
	if d.Glow {
		vector.FillCircle(c.dst, c.px(d.Center.X), c.px(d.Center.Y), c.px(d.Radius*1.9), Alpha(d.Color, 0.22), true)
	}

	vector.FillCircle(c.dst, c.px(d.Center.X), c.px(d.Center.Y), c.px(d.Radius), d.Color, true)
}

// Progress draws a progress bar.
func (c *Canvas) Progress(p Progress) {
	c.Fill(p.Rect, p.Rect.H/2, c.theme.Track)
	fill := p.Color
	if fill.A == 0 {
		fill = c.theme.Fill
	}

	c.Fill(p.Filled(), p.Rect.H/2, fill)
}

// Pill draws a pill.
func (c *Canvas) Pill(p Pill) {
	c.Fill(p.Rect, p.Rect.H/2, p.Fill)
	c.Stroke(p.Rect, p.Rect.H/2, 1, p.Border)

	center := p.MarkCenter()
	r := p.Rect.H * pillMark / 2

	switch p.Mark {
	case MarkDot:
		if p.Glow {
			vector.FillCircle(c.dst, c.px(center.X), c.px(center.Y), c.px(r*1.9), Alpha(p.MarkColor, 0.22), true)
		}

		vector.FillCircle(c.dst, c.px(center.X), c.px(center.Y), c.px(r), p.MarkColor, true)
	case MarkUp:
		c.triangle(center, r*1.15, -1, p.MarkColor)
	case MarkDown:
		c.triangle(center, r*1.15, 1, p.MarkColor)
	}

	c.TextIn(Rect{X: p.TextX(), Y: p.Rect.Y, W: c.fonts.Width(p.Font, p.Text), H: p.Rect.H}, p.Text, p.Font, p.Color)
}

// triangle fills a triangle around center that points up (dir -1) or down
// (dir 1).
func (c *Canvas) triangle(center Point, r, dir float64, clr color.NRGBA) {
	path := &vector.Path{}
	path.MoveTo(c.px(center.X), c.px(center.Y+dir*r*0.8))
	path.LineTo(c.px(center.X-r), c.px(center.Y-dir*r*0.8))
	path.LineTo(c.px(center.X+r), c.px(center.Y-dir*r*0.8))
	path.Close()

	vector.FillPath(c.dst, path, nil, paint(clr))
}

// buttonColors is a button's ground and what is drawn on it.
type buttonColors struct {
	fill color.NRGBA
	ink  color.NRGBA
}

func (c *Canvas) buttonColors(b *Button) buttonColors {
	switch b.Kind {
	case ButtonPrimary:
		fill := c.theme.Accent
		if b.Down {
			fill = rgb(0xe0b020)
		} else if b.Hover {
			fill = rgb(0xffd95c)
		}

		return buttonColors{fill: fill, ink: c.theme.OnAccent}
	case ButtonTool:
		fill := c.theme.Raised
		if b.Down {
			fill = rgb(0x1c2029)
		} else if b.Hover {
			fill = rgb(0x2c313e)
		}

		ink := c.theme.Soft
		if b.Hover {
			ink = c.theme.Text
		}

		return buttonColors{fill: fill, ink: ink}
	case ButtonLink:
		fill := color.NRGBA{}
		if b.Down {
			fill = c.theme.Raised
		} else if b.Hover {
			fill = c.theme.Surface
		}

		return buttonColors{fill: fill, ink: c.theme.Accent}
	case ButtonTab:
		ink := c.theme.Dim
		if b.Hover || b.Down {
			ink = c.theme.Text
		}

		return buttonColors{ink: ink}
	case ButtonGhost:
		fill := color.NRGBA{}
		if b.Down {
			fill = c.theme.Raised
		} else if b.Hover {
			fill = c.theme.Surface
		}

		ink := c.theme.Dim
		if b.Hover {
			ink = c.theme.Text
		}

		return buttonColors{fill: fill, ink: ink}
	default:
		fill := c.theme.Raised
		if b.Down {
			fill = rgb(0x1c2029)
		} else if b.Hover {
			fill = rgb(0x2c313e)
		}

		return buttonColors{fill: fill, ink: c.theme.Text}
	}
}

// Button draws a button: its ground, then its icon and its text side by
// side in the middle.
func (c *Canvas) Button(b Button) {
	colors := c.buttonColors(&b)
	c.Fill(b.Rect, b.Radius, colors.fill)

	side := min(b.Rect.H, b.Rect.W) * 0.42
	if b.IconSize > 0 {
		side = b.IconSize
	}

	gap := side * 0.5
	textW := c.fonts.Width(b.Font, b.Text)

	switch {
	case b.Icon == IconNone:
		c.TextIn(b.Rect, b.Text, b.Font, colors.ink)
	case len(b.Text) == 0:
		c.Icon(b.Icon, Rect{X: b.Rect.X + (b.Rect.W-side)/2, Y: b.Rect.Y + (b.Rect.H-side)/2, W: side, H: side}, colors.ink)
	default:
		x := b.Rect.X + (b.Rect.W-side-gap-textW)/2
		c.Icon(b.Icon, Rect{X: x, Y: b.Rect.Y + (b.Rect.H-side)/2, W: side, H: side}, colors.ink)
		c.TextIn(Rect{X: x + side + gap, Y: b.Rect.Y, W: textW, H: b.Rect.H}, b.Text, b.Font, colors.ink)
	}
}

// Icon draws an icon inside r, which is square.
func (c *Canvas) Icon(icon Icon, r Rect, clr color.NRGBA) {
	// at is a point of the icon's unit square, in pixels.
	at := func(u, v float64) spot {
		return spot{X: c.px(r.X + u*r.W), Y: c.px(r.Y + v*r.H)}
	}
	line := float32(max(1.5, r.W*0.11) * c.scale)
	stroke := func(path *vector.Path) {
		vector.StrokePath(c.dst, path, &vector.StrokeOptions{Width: line, LineCap: vector.LineCapRound, LineJoin: vector.LineJoinRound}, paint(clr))
	}
	segment := func(u0, v0, u1, v1 float64) {
		path := &vector.Path{}
		moveTo(path, at(u0, v0))
		lineTo(path, at(u1, v1))
		stroke(path)
	}
	bend := func(u0, v0, u1, v1, u2, v2 float64) {
		path := &vector.Path{}
		moveTo(path, at(u0, v0))
		lineTo(path, at(u1, v1))
		lineTo(path, at(u2, v2))
		stroke(path)
	}

	switch icon {
	case IconPlay:
		path := &vector.Path{}
		moveTo(path, at(0.22, 0.08))
		lineTo(path, at(0.9, 0.5))
		lineTo(path, at(0.22, 0.92))
		path.Close()
		vector.FillPath(c.dst, path, nil, paint(clr))
	case IconPause:
		c.Fill(Rect{X: r.X + r.W*0.16, Y: r.Y + r.H*0.1, W: r.W * 0.24, H: r.H * 0.8}, r.W*0.06, clr)
		c.Fill(Rect{X: r.X + r.W*0.6, Y: r.Y + r.H*0.1, W: r.W * 0.24, H: r.H * 0.8}, r.W*0.06, clr)
	case IconReset:
		// Three quarters of a circle, and an arrow head where it ends.
		center := at(0.5, 0.5)
		path := &vector.Path{}
		path.Arc(center.X, center.Y, c.px(r.W*0.4), float32(-math.Pi*0.35), float32(math.Pi*1.2), vector.Clockwise)
		stroke(path)
		bend(0.74, 0.02, 0.72, 0.22, 0.92, 0.22)
	case IconGear:
		// Three sliders: what a settings button looks like at this size.
		segment(0.08, 0.2, 0.92, 0.2)
		segment(0.08, 0.5, 0.92, 0.5)
		segment(0.08, 0.8, 0.92, 0.8)

		knobs := [3][2]float64{{0.66, 0.2}, {0.3, 0.5}, {0.6, 0.8}}
		for i := range knobs {
			knob := at(knobs[i][0], knobs[i][1])
			vector.FillCircle(c.dst, knob.X, knob.Y, c.px(r.W*0.13), clr, true)
		}
	case IconShrink:
		// Two arrows that meet in the middle.
		segment(0.95, 0.05, 0.62, 0.38)
		bend(0.62, 0.12, 0.62, 0.38, 0.88, 0.38)
		segment(0.05, 0.95, 0.38, 0.62)
		bend(0.38, 0.88, 0.38, 0.62, 0.12, 0.62)
	case IconGrow:
		// Two arrows that leave the middle.
		segment(0.58, 0.42, 0.93, 0.07)
		bend(0.66, 0.07, 0.93, 0.07, 0.93, 0.34)
		segment(0.42, 0.58, 0.07, 0.93)
		bend(0.34, 0.93, 0.07, 0.93, 0.07, 0.66)
	case IconClose:
		segment(0.14, 0.14, 0.86, 0.86)
		segment(0.86, 0.14, 0.14, 0.86)
	case IconMinus:
		segment(0.14, 0.5, 0.86, 0.5)
	case IconPlus:
		segment(0.14, 0.5, 0.86, 0.5)
		segment(0.5, 0.14, 0.5, 0.86)
	case IconChevronUp:
		bend(0.22, 0.64, 0.5, 0.36, 0.78, 0.64)
	case IconChevronDown:
		bend(0.22, 0.36, 0.5, 0.64, 0.78, 0.36)
	case IconMore:
		dots := [3]float64{0.2, 0.5, 0.8}
		for i := range dots {
			dot := at(dots[i], 0.5)
			vector.FillCircle(c.dst, dot.X, dot.Y, c.px(r.W*0.09), clr, true)
		}
	}
}

// Toggle draws a switch: a track and a knob at the side that says on or
// off.
func (c *Canvas) Toggle(t Toggle) {
	track, knob := c.theme.Raised, c.theme.Dim
	x := t.Rect.X + t.Rect.H/2

	if t.On {
		track, knob = c.theme.Accent, c.theme.OnAccent
		x = t.Rect.Right() - t.Rect.H/2
	}

	c.Fill(t.Rect, t.Rect.H/2, track)
	vector.FillCircle(c.dst, c.px(x), c.px(t.Rect.Y+t.Rect.H/2), c.px(t.Rect.H/2-3), knob, true)
}

// TextField draws a text field, with its caret while it has the keyboard.
// Text longer than the field is cut at the field's edges: while it is being
// typed it is moved so that the caret stays in sight, and otherwise it ends
// with an ellipsis.
func (c *Canvas) TextField(t *TextField) {
	border := c.theme.Line
	if t.Focused() {
		border = c.theme.Accent
	}

	c.Fill(t.Rect, t.Rect.H*0.28, c.theme.Ink)
	c.Stroke(t.Rect, t.Rect.H*0.28, 1, border)

	shown, shift := t.Text(), t.Shift(c.fonts)
	if !t.Focused() {
		shown = c.fonts.Elide(t.Font, shown, t.Room())
	}

	if room := (Rect{X: t.TextX(), Y: t.Rect.Y, W: t.Room(), H: t.Rect.H}); !room.Empty() {
		clip := c.dst
		c.dst = clip.SubImage(c.pixels(room)).(*ebiten.Image)
		c.TextIn(Rect{X: t.TextX() - shift, Y: t.Rect.Y, W: c.fonts.Width(t.Font, shown), H: t.Rect.H}, shown, t.Font, c.theme.Text)
		c.dst = clip
	}

	if t.Focused() {
		x := c.px(t.CaretX(c.fonts)) + 1
		vector.StrokeLine(c.dst, x, c.px(t.Rect.Y+t.Rect.H*0.22), x, c.px(t.Rect.Bottom()-t.Rect.H*0.22),
			float32(max(1, math.Round(c.scale))), c.theme.Accent, false)
	}
}

// List draws a list: the rows that are in view, cut at the list's edges,
// and a scroll thumb when there is more than fits.
func (c *Canvas) List(l *List) {
	c.Fill(l.Rect, 10, c.theme.Surface)

	clip := c.dst
	c.dst = clip.SubImage(c.pixels(l.Rect)).(*ebiten.Image)

	pad := l.RowHeight * 0.36

	for i := range l.Rows {
		row := l.RowRect(i)
		if !row.Overlaps(l.Rect) {
			continue
		}

		if i == l.Hover || l.Rows[i].Selected {
			c.Fill(row.Inset(2), 8, c.theme.Raised)
		}

		if len(l.Columns) != 0 {
			c.cells(l, i)

			continue
		}

		note := l.Font
		note.Size *= 0.88
		noteW := c.fonts.Width(note, l.Rows[i].Note)

		title := c.fonts.Elide(l.Font, l.Rows[i].Title, row.W-2*pad-noteW-pad)
		c.TextIn(Rect{X: row.X + pad, Y: row.Y, W: c.fonts.Width(l.Font, title), H: row.H}, title, l.Font, c.theme.Text)
		c.TextIn(Rect{X: row.Right() - pad - noteW, Y: row.Y, W: noteW, H: row.H}, l.Rows[i].Note, note, c.theme.Faint)
	}

	c.dst = clip

	if most := l.MaxOffset(); most > 0 {
		whole := float64(len(l.Rows)) * l.RowHeight
		thumb := Rect{X: l.Rect.Right() - 5, W: 3, H: max(16, l.Rect.H*l.Rect.H/whole)}
		thumb.Y = l.Rect.Y + (l.Rect.H-thumb.H)*l.Offset/most
		c.Fill(thumb, 1.5, c.theme.Faint)
	}

	c.Stroke(l.Rect, 10, 1, c.theme.Line)
}

// cells draws row i of a list with columns: each cell in its column's
// room, cut with an ellipsis when it is wider. The selected row is gold and
// a quiet one dim.
func (c *Canvas) cells(l *List, i int) {
	row := &l.Rows[i]

	ink := c.theme.Text

	switch {
	case row.Selected:
		ink = c.theme.Accent
	case row.Quiet:
		ink = c.theme.Dim
	}

	for j := range l.Columns {
		if j >= len(row.Cells) || len(row.Cells[j]) == 0 {
			continue
		}

		box := l.CellRect(i, j)
		cell := c.fonts.Elide(l.Font, row.Cells[j], box.W)
		w := c.fonts.Width(l.Font, cell)

		x := box.X

		switch l.Columns[j].Align {
		case AlignCenter:
			x += (box.W - w) / 2
		case AlignRight:
			x += box.W - w
		}

		c.TextIn(Rect{X: x, Y: box.Y, W: w, H: box.H}, cell, l.Font, ink)
	}
}

// Image draws img scaled to fill r, with no smoothing: a capture shows the
// game's own pixels.
func (c *Canvas) Image(img *ebiten.Image, r Rect) {
	size := img.Bounds().Size()
	if size.X == 0 || size.Y == 0 || r.Empty() {
		return
	}

	op := &ebiten.DrawImageOptions{}
	op.GeoM.Scale(float64(c.px(r.W))/float64(size.X), float64(c.px(r.H))/float64(size.Y))
	op.GeoM.Translate(float64(c.px(r.X)), float64(c.px(r.Y)))

	c.dst.DrawImage(img, op)
}

// Box outlines r with square corners, for a mark on a capture.
func (c *Canvas) Box(r Rect, width float64, clr color.NRGBA) {
	if r.Empty() {
		return
	}

	vector.StrokeRect(c.dst, c.px(r.X), c.px(r.Y), c.px(r.W), c.px(r.H), float32(max(1, math.Round(width*c.scale))), clr, false)
}

// pixels is r in the image's pixels, for a sub-image.
func (c *Canvas) pixels(r Rect) image.Rectangle {
	return image.Rect(int(math.Floor(r.X*c.scale)), int(math.Floor(r.Y*c.scale)),
		int(math.Ceil(r.Right()*c.scale)), int(math.Ceil(r.Bottom()*c.scale)))
}
