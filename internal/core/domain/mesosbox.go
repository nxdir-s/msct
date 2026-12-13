package domain

import (
	"math"
	"sort"
	"strconv"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

const (
	// mesosDigits is the characters a mesos count is made of, besides the
	// comma between groups.
	mesosDigits string = "0123456789"
	// mesosPitch is how far apart the digits of a count are, in design
	// pixels, and mesosGroup how many digits stand between two commas.
	// How much room a comma takes on top of the pitch is a rule
	// (Rules.Mesos.CommaRooms). mesosCommaLead is where the comma's own
	// cell starts, right of the cell of the digit on its left.
	mesosPitch     float64 = 6
	mesosCommaLead float64 = 4
	mesosGroup     int     = 3
)

// mesosFrame is one mesos box found by its frame lines.
type mesosFrame struct {
	// rect is the box inside its frame lines, in the picture's pixels.
	rect valobj.Rect
	// scale is the UI scale it was found at, and lineWidth the frame's
	// width from line to line in design pixels.
	scale     float64
	lineWidth int
}

// mesosHint is where the last digit's cell of a box was read before, with
// which drawing, and how much room a comma took (zero: not known).
type mesosHint struct {
	x     float64
	y     float64
	block bool
	comma float64
}

// mesosWhy says why a box gave no number.
type mesosWhy uint8

const (
	// mesosEmpty: nothing that could be a number is in the box.
	mesosEmpty mesosWhy = iota
	// mesosUnsure: something is there, but it does not read.
	mesosUnsure
)

// mesosNumber is what reading one box gave.
type mesosNumber struct {
	value int64
	ok    bool
	why   mesosWhy
	// at is where the last digit's cell was read, in the picture's pixels.
	at mesosHint
	// fit is the worst digit's error and lead the smallest distance to a
	// runner-up.
	fit  float64
	lead float64
}

// mesosFit is how well one character explains one cell.
type mesosFit struct {
	err float64
	ch  rune
	x   float64
	y   float64
}

// mesosPeak is one place where four dark lines make a frame at design
// size: the row and column of its top left corner, how strong its weakest
// line is, and the line width it fits best.
type mesosPeak struct {
	row   int
	col   int
	score float32
	width int
	gone  bool
}

// MesosBox finds and reads the mesos box: the inventory's, or the shorter
// one a shop window shows.
//
// The box is a rectangle with a dark one-pixel frame on the game's 1024 x
// 768 design area, 143 x 14 pixels inside (91 x 14 for the shop's), with a
// gold coin left of it. The number in it is right aligned and drawn in a
// small black font (assets/fonts_v2/mesos.json). So:
//
//  1. A box is found by its frame: with the picture shrunk to design size,
//     four dark lines at the right distances, and the coin beside them.
//     Nothing about where the inventory sits is assumed.
//  2. The number is read from a picture of "how much darker than its
//     surroundings", so the same digits read on the solid white box and on
//     the see-through inventory over a busy scene. Drawn digits are held
//     against it cell by cell, from the last digit leftwards.
//
// A number is only accepted when every digit is the single clear best fit,
// the commas are where they belong and nothing else is dark in the rest of
// the box, so a window or the cursor over the number's start cannot leave a
// shorter number. Anything doubtful is no answer, never a guess. Which box
// is the player's is never guessed either: more than one box in the picture
// is no answer.
//
// At a whole UI scale the digits are tried drawn block for block first, as
// the game copies its interface there, and smoothed second.
//
// Two things are msct's own, both measured on the owner's game and neither
// a threshold:
//
// A picture whose every pixel is repeated two or three times across and
// down (a display with several pixels per point shows the game that way)
// is read at its own size: every second or third pixel, at half or a third
// of the scale. On a full-screen game the interface is smoothed to its UI
// scale first and repeated afterwards, which is neither of the two
// drawings above; taken back to its own size it is the smoothed drawing
// again.
//
// The comma between groups takes four design pixels in the font and in the
// recorded scenes. In the owner's game it takes three (measured: the digits
// either side of a comma start 8.94 design pixels apart, not 10). Both are
// tried, four first (Rules.Mesos.CommaRooms).
//
// It also tells whether a shop, storage or trade window is open, by its
// buttons: mesos move there without being earned.
//
// A MesosBox keeps the characters it has drawn and its working pictures, so
// one belongs to one goroutine.
type MesosBox struct {
	rules MesosRules
	money MoneyRules
	// whole is how close a scale must be to a whole number to count as
	// one, and same how close two scales must be to count as the same.
	whole float64
	same  float64

	font *entity.GlyphFont
	pen  *glyphPen
	hsv  *pixel.HSVTable

	// Working memory, kept between looks so a look allocates little.
	across []glyphTap
	down   []glyphTap
	drawn  []float32
	grey   []float32
	thin   []uint8
	lines  []float32
	sums   []mesosRowSums
	peaks  [][]mesosPeak
	masks  [3][]uint8
	marked [3][]bool
	// The grey picture read, the design-size picture a search shrinks it
	// to, the running sums of its upright lines, the money-window picture
	// shrunk to LookWidth, the columns of a band that hold a button
	// colour, and the closing and labelling of a band's pieces.
	gray   []uint8
	shrunk []float32
	ups    []float64
	look   []uint8
	filled []bool
	work   pixel.Work
}

// mesosRowSums is the running sums along one row of the design-size
// picture of how much darker each pixel is than the pixels above and below
// it: sums[i] is the sum over the row's first i pixels.
type mesosRowSums struct {
	row  int
	sums []float64
}

// NewMesosBox builds the reader from rules and the mesos digits
// (entity.ParseGlyphFont of assets/fonts_v2/mesos.json).
func NewMesosBox(rules Rules, font *entity.GlyphFont) *MesosBox {
	return &MesosBox{
		rules: rules.Mesos,
		money: rules.Money,
		whole: rules.Glyph.WholeScale,
		same:  rules.Layout.SameScale,
		font:  font,
		pen:   newGlyphPen(font),
		hsv:   pixel.NewHSVTable(),
	}
}

// Read is the player's mesos in the part of frame inside area; an empty
// area means the whole frame. scales are the UI scales worth trying, the
// most likely first; last is where an earlier look read the box, tried
// first, or nil.
//
// The look's Status is LookOK when exactly one box is there and it reads,
// LookNotFound when the picture holds no box, and LookUnclear for a box that
// does not read or for more than one box. Rects and the spot are in frame
// pixels whatever the area.
//
// filtered says the game's "Default Ratio (Filter Applied)" is known to be
// on. No rule depends on it: the mesos are read the same way with the filter
// on and off.
func (m *MesosBox) Read(frame *valobj.Frame, area valobj.Rect, scales []float64, last *valobj.MesosSpot, _ bool) valobj.MesosLook {
	none := valobj.MesosLook{Status: valobj.LookNotFound}

	if frame == nil || frame.Width <= 0 || frame.Height <= 0 {
		return none
	}

	if area.Empty() {
		area = valobj.Rect{W: frame.Width, H: frame.Height}
	}

	area = pixel.Clip(area, frame.Width, frame.Height)
	if area.Empty() {
		return none
	}

	if rep := m.repeat(frame, area); rep.n > 1 {
		return m.readThin(frame, rep, scales, last)
	}

	if last != nil && last.Repeat > 1 {
		// Read on a picture that was repeated, which this one is not.
		last = nil
	}

	return m.read(frame, area, scales, last)
}

// mesosRepeat is how a picture's pixels are repeated: n times across and
// down, in blocks of which whole is a whole number. n is 1 for a picture
// whose pixels are not repeated.
type mesosRepeat struct {
	n     int
	whole valobj.Rect
}

// repeat is how many times every pixel of the frame inside area is
// repeated across and down: the largest of Rules.Mesos.Repeats that holds,
// or 1. A display with several pixels per point shows a game that draws
// one pixel per point that way. The blocks may start on any pixel: the
// owner's game in a window starts one pixel right of the capture's edge,
// after the window's border.
//
// The outermost Rules.Mesos.RepeatEdge blocks of the area are not asked:
// the window server draws a window's border, the shadow of its title bar
// and its rounded corners at the display's own pixels over the game's
// repeated ones. Everything inside them must be repeated, to the pixel.
func (m *MesosBox) repeat(frame *valobj.Frame, area valobj.Rect) mesosRepeat {
	for i := range m.rules.Repeats {
		n := m.rules.Repeats[i]
		if n < 2 {
			continue
		}

		edge := n * m.rules.RepeatEdge

		for at := range n * n {
			whole := repeatArea(frame, area, n, at%n, at/n)
			inside := valobj.Rect{X: whole.X + edge, Y: whole.Y + edge, W: whole.W - 2*edge, H: whole.H - 2*edge}

			if inside.W >= n*m.rules.RepeatMin && inside.H >= n*m.rules.RepeatMin && pixel.Repeated(frame, inside, n) {
				return mesosRepeat{n: n, whole: whole}
			}
		}
	}

	return mesosRepeat{n: 1}
}

// repeatArea is area widened to whole blocks of n x n pixels, the blocks
// counted from pixel (ox, oy) of the frame, as far as the frame holds
// whole blocks.
func repeatArea(frame *valobj.Frame, area valobj.Rect, n, ox, oy int) valobj.Rect {
	x0, x1 := repeatFrom(area.X, n, ox), repeatUntil(area.X+area.W, frame.Width, n, ox)
	y0, y1 := repeatFrom(area.Y, n, oy), repeatUntil(area.Y+area.H, frame.Height, n, oy)

	return valobj.Rect{X: x0, Y: y0, W: max(x1-x0, 0), H: max(y1-y0, 0)}
}

// repeatFrom is where the block of n pixels that holds pixel start begins,
// the blocks counted from pixel off: never before off.
func repeatFrom(start, n, off int) int {
	if start <= off {
		return off
	}

	return off + (start-off)/n*n
}

// repeatUntil is where the block that holds the pixel before end stops,
// the blocks counted from pixel off, as far as a side of limit pixels
// holds whole blocks.
func repeatUntil(end, limit, n, off int) int {
	return off + min((end-off+n-1)/n, (limit-off)/n)*n
}

// thinned is the part of the frame inside whole, whose pixels are repeated
// n times, at its own size: one pixel of every n x n. It lives in the
// reader's working memory until the next call.
func (m *MesosBox) thinned(frame *valobj.Frame, whole valobj.Rect, n int) *valobj.Frame {
	small := &valobj.Frame{Width: whole.W / n, Height: whole.H / n, Stride: whole.W / n * 4, Scale: frame.Scale / float64(n)}
	if cap(m.thin) < small.Stride*small.Height {
		m.thin = make([]uint8, small.Stride*small.Height)
	}

	small.Pix = m.thin[:small.Stride*small.Height]
	pixel.Thin(small, frame, whole, n)

	return small
}

// readThin reads a picture whose pixels are repeated n times at its own
// size: one pixel of every n x n, at an n-th of each scale. What it finds
// is given back in the frame's pixels.
func (m *MesosBox) readThin(frame *valobj.Frame, rep mesosRepeat, scales []float64, last *valobj.MesosSpot) valobj.MesosLook {
	n, whole := rep.n, rep.whole
	k := float64(n)

	small := m.thinned(frame, whole, n)

	// A scale below the design size on the thinned picture is no UI scale.
	own := make([]float64, 0, len(scales))

	for i := range scales {
		if s := scales[i] / k; s > 1-m.whole {
			own = append(own, s)
		}
	}

	var before *valobj.MesosSpot

	if last != nil && last.Repeat == n {
		spot := *last
		spot.Rect = valobj.Rect{X: (last.Rect.X - whole.X) / n, Y: (last.Rect.Y - whole.Y) / n, W: last.Rect.W / n, H: last.Rect.H / n}
		spot.Scale = last.Scale / k
		spot.Corner = valobj.PointF{X: (last.Corner.X - float64(whole.X)) / k, Y: (last.Corner.Y - float64(whole.Y)) / k}
		spot.Repeat = 0
		before = &spot
	}

	look := m.read(small, valobj.Rect{W: small.Width, H: small.Height}, own, before)

	grown := func(r valobj.Rect) valobj.Rect {
		return valobj.Rect{X: r.X*n + whole.X, Y: r.Y*n + whole.Y, W: r.W * n, H: r.H * n}
	}

	for i := range look.Boxes {
		look.Boxes[i].Rect = grown(look.Boxes[i].Rect)
	}

	if look.Status == valobj.LookOK {
		look.Spot.Rect = grown(look.Spot.Rect)
		look.Spot.Scale *= k
		look.Spot.Corner = valobj.PointF{X: look.Spot.Corner.X*k + float64(whole.X), Y: look.Spot.Corner.Y*k + float64(whole.Y)}
		look.Spot.Repeat = n
	}

	return look
}

// read is Read on a picture taken as it is. area is inside the frame.
func (m *MesosBox) read(frame *valobj.Frame, area valobj.Rect, scales []float64, last *valobj.MesosSpot) valobj.MesosLook {
	none := valobj.MesosLook{Status: valobj.LookNotFound}

	view, ok := pixel.View(frame, area)
	if !ok {
		return none
	}

	gray := pixel.GrayOfInto(view, valobj.Rect{W: view.Width, H: view.Height}, m.gray)
	m.gray = gray.Pix

	// The box read before, in the view's own pixels.
	var (
		before mesosFrame
		hint   *mesosHint
	)

	if last != nil {
		before = mesosFrame{rect: last.Rect, scale: last.Scale, lineWidth: last.LineWidth}
		before.rect.X -= area.X
		before.rect.Y -= area.Y
		hint = &mesosHint{x: last.Corner.X - float64(area.X), y: last.Corner.Y - float64(area.Y), block: last.Block, comma: last.Comma}

		if m.among(scales, last.Scale) && m.stillThere(view, gray, before) {
			if got := m.readBox(gray, before, hint); got.ok {
				return m.one(before, got, area)
			}
		}
	}

	order := make([]float64, 0, len(scales)+1)
	if last != nil {
		order = append(order, last.Scale)
	}

	for i := range scales {
		if last == nil || math.Abs(scales[i]-last.Scale) > m.same*scales[i] {
			order = append(order, scales[i])
		}
	}

	var plane valobj.Plane

	look := none

	for i := range order {
		scale := order[i]
		if !(scale > 0) {
			continue
		}

		if plane.Width == 0 {
			plane = m.wholePlane(gray)
		}

		frames := m.find(view, plane, scale)
		if len(frames) == 0 {
			continue
		}

		var (
			reads = make([]mesosNumber, len(frames))
			any   bool
		)

		for j := range frames {
			var from *mesosHint
			if last != nil && last.Scale == scale {
				from = hint
			}

			reads[j] = m.readBox(gray, frames[j], from)
			any = any || reads[j].ok
		}

		if any && len(frames) == 1 {
			return m.one(frames[0], reads[0], area)
		}

		look = valobj.MesosLook{Status: valobj.LookUnclear, Boxes: make([]valobj.MesosBox, len(frames))}

		for j := range frames {
			rect := frames[j].rect
			rect.X += area.X
			rect.Y += area.Y
			look.Boxes[j] = valobj.MesosBox{Rect: rect}

			// (Numbers are only told when one of the boxes read: then
			// there are several, and whose is whose cannot be told.)
			if any && reads[j].ok {
				look.Boxes[j].Value, look.Boxes[j].Read = reads[j].value, true
			}
		}

		if any {
			return look
		}
	}

	return look
}

// one is the look of a single box that read, in frame pixels.
func (m *MesosBox) one(box mesosFrame, got mesosNumber, area valobj.Rect) valobj.MesosLook {
	rect := box.rect
	rect.X += area.X
	rect.Y += area.Y

	return valobj.MesosLook{
		Boxes:  []valobj.MesosBox{{Rect: rect, Value: got.value, Read: true}},
		Value:  got.value,
		Status: valobj.LookOK,
		Spot: valobj.MesosSpot{
			Rect:      rect,
			Scale:     box.scale,
			LineWidth: box.lineWidth,
			Corner:    valobj.PointF{X: got.at.x + float64(area.X), Y: got.at.y + float64(area.Y)},
			Block:     got.at.block,
			Comma:     got.at.comma,
		},
		Fit:  got.fit,
		Lead: got.lead,
	}
}

// among is true when scale is one of scales, exactly.
func (m *MesosBox) among(scales []float64, scale float64) bool {
	for i := range scales {
		if scales[i] == scale {
			return true
		}
	}

	return false
}

// wholePlane is gray as a float picture, in memory kept between looks: a
// whole window is looked over every few seconds.
func (m *MesosBox) wholePlane(gray valobj.Gray) valobj.Plane {
	n := gray.Width * gray.Height
	if cap(m.grey) < n {
		m.grey = make([]float32, n)
	}

	out := valobj.Plane{Pix: m.grey[:n], Stride: gray.Width, Width: gray.Width, Height: gray.Height}

	for y := range gray.Height {
		src := gray.Pix[y*gray.Stride : y*gray.Stride+gray.Width]
		dst := out.Pix[y*out.Stride : y*out.Stride+gray.Width]

		for x := range src {
			dst[x] = float32(src[x])
		}
	}

	return out
}

// floats is the part of gray inside area as a float picture.
func (m *MesosBox) floats(gray valobj.Gray, area valobj.Rect) valobj.Plane {
	out := pixel.NewPlane(area.W, area.H)

	for y := range area.H {
		src := gray.Pix[(area.Y+y)*gray.Stride+area.X : (area.Y+y)*gray.Stride+area.X+area.W]
		dst := out.Pix[y*out.Stride : y*out.Stride+area.W]

		for x := range src {
			dst[x] = float32(src[x])
		}
	}

	return out
}

// ---- finding the frame

// find is every mesos box frame in the picture at this UI scale. gray is the
// picture's grey levels. With the picture shrunk to design size a frame is a
// rectangle of dark one-pixel lines, top and bottom InnerHeight + 1 apart
// and left and right a line width apart; how much darker each line is than
// what lies beside it, averaged along the line, is its strength, and the
// weakest of the four decides.
//
// Working the strength out for every place of the picture is slow. Here the
// two upright lines are worked out everywhere and the two level ones only
// where both upright ones are strong enough: a place needs all four, so the
// places found are the same, and a look over a whole Retina frame stays a
// few milliseconds.
func (m *MesosBox) find(view *valobj.Frame, gray valobj.Plane, scale float64) []mesosFrame {
	if float64(min(gray.Width, gray.Height)) < scale {
		return nil
	}

	small := gray

	if math.Abs(scale-1.0) >= m.whole {
		shrunk, ok := pixel.ShrinkPlaneInto(gray, 1.0/scale, 1.0/scale, m.shrunk)
		if !ok {
			return nil
		}

		small, m.shrunk = shrunk, shrunk.Pix
	}

	rows, cols := small.Height, small.Width
	gap := m.rules.InnerHeight + 1

	if rows <= gap+2 {
		return nil
	}

	upright := m.upright(small, gap)
	thr := float32(m.rules.FrameMin)

	// The level lines' sums are kept for the rows in reach of the row
	// being looked at: its own and the one gap below.
	if len(m.sums) != gap+1 {
		m.sums = make([]mesosRowSums, gap+1)
	}

	for i := range m.sums {
		m.sums[i].row = -1
	}

	// The places for every line width, from one pass over the rows: each
	// width's in the order a pass of its own would give them (row by row,
	// left to right), and every row's level sums made once for both.
	widths := m.rules.LineWidths

	if len(m.peaks) < len(widths) {
		m.peaks = make([][]mesosPeak, len(widths))
	}

	for i := range widths {
		m.peaks[i] = m.peaks[i][:0]
	}

	for r := range rows - gap {
		line := upright[r*cols : (r+1)*cols]

		for x := range line {
			if line[x] < thr {
				continue
			}

			for i := range widths {
				width := widths[i]
				if cols <= width-1+2 || x >= cols-(width-1) {
					continue
				}

				best := mesosPeak{row: r, col: x, score: float32(math.Inf(-1))}

				for w := width - 1; w <= width+1; w++ {
					if cols <= w+2 || x >= cols-w || line[x+w] < thr {
						continue
					}

					top := m.level(small, r, x, w)
					if top < thr {
						continue
					}

					if score := min(top, m.level(small, r+gap, x, w), line[x], line[x+w]); score > best.score {
						best.score, best.width = score, w
					}
				}

				if best.score >= thr {
					m.peaks[i] = append(m.peaks[i], best)
				}
			}
		}
	}

	var found []mesosPeak

	for i := range widths {
		if cols <= widths[i]-1+2 {
			continue
		}

		peaks := m.peaks[i]

		// The best place, then the ones away from it.
		for range m.rules.PeakTries {
			at := -1

			for j := range peaks {
				if !peaks[j].gone && (at < 0 || peaks[j].score > peaks[at].score) {
					at = j
				}
			}

			if at < 0 || len(found) >= m.rules.MaxBoxes {
				break
			}

			peak := peaks[at]

			for j := range peaks {
				p := &peaks[j]
				if p.row >= peak.row-gap && p.row <= peak.row+gap && p.col >= peak.col-m.rules.PeakPad && p.col <= peak.col+peak.width+m.rules.PeakPad {
					p.gone = true
				}
			}

			if m.coin(view, int(math.RoundToEven(float64(peak.col+1)*scale)), int(math.RoundToEven(float64(peak.row+1)*scale)), scale) {
				found = append(found, peak)
			}
		}
	}

	// What was found is sorted by strength, but the strength is read after
	// the place has been blanked, so every frame has the same one and the
	// order is by column, row and width, largest first. It matters: which of
	// two overlapping frames stays depends on it.
	sort.SliceStable(found, func(i, j int) bool {
		a, b := found[i], found[j]

		switch {
		case a.col != b.col:
			return a.col > b.col
		case a.row != b.row:
			return a.row > b.row
		default:
			return a.width > b.width
		}
	})

	var (
		out   []mesosFrame
		taken []mesosPeak
	)

	for i := range found {
		p := found[i]
		over := false

		// (A stroke of the digits inside a frame looks like a shorter
		// frame.)
		for j := range taken {
			t := taken[j]
			if p.col < t.col+t.width && t.col < p.col+p.width && p.row < t.row+gap && t.row < p.row+gap {
				over = true

				break
			}
		}

		if over {
			continue
		}

		taken = append(taken, p)

		// Frame lines at design column col and col + width, rows row and
		// row + gap: the inside starts one pixel in.
		out = append(out, mesosFrame{
			rect: valobj.Rect{
				X: int(math.RoundToEven(float64(p.col+1) * scale)),
				Y: int(math.RoundToEven(float64(p.row+1) * scale)),
				W: int(math.RoundToEven(float64(p.width-1) * scale)),
				H: int(math.RoundToEven(float64(m.rules.InnerHeight) * scale)),
			},
			scale:     scale,
			lineWidth: p.width,
		})
	}

	return out
}

// upright is, for every pixel of the design-size picture, how strong an
// upright frame line starting there and gap + 1 pixels long is: how much
// darker each of its pixels is than the mean of its left and right
// neighbours, averaged along it. Rows from which a line would leave the
// picture are zero. The result holds small.Height rows of small.Width
// values.
func (m *MesosBox) upright(small valobj.Plane, gap int) []float32 {
	rows, cols := small.Height, small.Width

	if cap(m.lines) < rows*cols {
		m.lines = make([]float32, rows*cols)
	}

	out := m.lines[:rows*cols]
	clear(out)

	if cap(m.ups) < cols {
		m.ups = make([]float64, cols)
	}

	sums := m.ups[:cols]
	clear(sums)

	scale := 1.0 / float64(gap+1)

	// across is one pixel's darkness against its left and right neighbours.
	across := func(row []float32, x int) float64 {
		return float64(float32(0.5)*(row[x-1]+row[x+1]) - row[x])
	}

	for r := 0; r <= gap; r++ {
		row := small.Pix[r*small.Stride : r*small.Stride+cols]

		for x := 1; x < cols-1; x++ {
			sums[x] += across(row, x)
		}
	}

	for r := range rows - gap {
		dst := out[r*cols : (r+1)*cols]

		for x := 1; x < cols-1; x++ {
			dst[x] = float32(sums[x] * scale)
		}

		if r+gap+1 >= rows {
			break
		}

		leave := small.Pix[r*small.Stride : r*small.Stride+cols]
		enter := small.Pix[(r+gap+1)*small.Stride : (r+gap+1)*small.Stride+cols]

		for x := 1; x < cols-1; x++ {
			sums[x] += across(enter, x) - across(leave, x)
		}
	}

	return out
}

// level is how strong a level frame line is that starts at (x, r) of the
// design-size picture and is w + 1 pixels long: how much darker each of its
// pixels is than the mean of the pixels above and below it, averaged along
// it. The picture's first and last row have nothing above or below and count
// as no line.
func (m *MesosBox) level(small valobj.Plane, r, x, w int) float32 {
	if r <= 0 || r >= small.Height-1 {
		return 0
	}

	slot := &m.sums[r%len(m.sums)]

	if slot.row != r {
		cols := small.Width
		if cap(slot.sums) < cols+1 {
			slot.sums = make([]float64, cols+1)
		}

		slot.row, slot.sums = r, slot.sums[:cols+1]

		above := small.Pix[(r-1)*small.Stride : (r-1)*small.Stride+cols]
		row := small.Pix[r*small.Stride : r*small.Stride+cols]
		below := small.Pix[(r+1)*small.Stride : (r+1)*small.Stride+cols]
		sum := float64(0)

		for i := range row {
			slot.sums[i] = sum
			sum += float64(float32(0.5)*(above[i]+below[i]) - row[i])
		}

		slot.sums[cols] = sum
	}

	return float32((slot.sums[x+w+1] - slot.sums[x]) * (1.0 / float64(w+1)))
}

// coin is true when the box's gold coin is where it sits, left of a frame
// whose inside starts at (x, y) of the picture. Slots of the potion bar and
// other frames of the same size are not told apart by their frame alone.
func (m *MesosBox) coin(view *valobj.Frame, x, y int, scale float64) bool {
	r := m.rules
	x0 := int(math.RoundToEven(float64(x) + r.CoinLeft*scale))
	x1 := int(math.RoundToEven(float64(x) + r.CoinRight*scale))
	y0 := int(math.RoundToEven(float64(y) + r.CoinTop*scale))
	y1 := int(math.RoundToEven(float64(y) + r.CoinBottom*scale))
	margin := int(math.RoundToEven(r.CoinMargin * scale))

	if margin <= 0 || x0-margin < 0 || y0-margin < 0 || y1+margin > view.Height || x1 > view.Width || x1 <= x0 || y1 <= y0 {
		return false
	}

	// The margin right of the spot may be cut off by the picture's edge;
	// what is there is taken.
	right := min(x1+margin, view.Width)
	wide, tall := right-(x0-margin), y1+margin-(y0-margin)

	if wide <= 2*margin {
		return false
	}

	var inner, around int

	for py := range tall {
		row := view.Pix[(y0-margin+py)*view.Stride+(x0-margin)*4:]
		middle := py >= margin && py < tall-margin

		for px := range wide {
			c := m.hsv.Of(row[px*4], row[px*4+1], row[px*4+2])
			if c.H < r.CoinMinHue || c.H > r.CoinMaxHue || c.S < r.CoinMinSat || c.V < r.CoinMinVal {
				continue
			}

			if middle && px >= margin && px < wide-margin {
				inner++
			} else {
				around++
			}
		}
	}

	innerSize := (wide - 2*margin) * (tall - 2*margin)
	aroundSize := max(wide*tall-innerSize, 1)

	return float64(inner)/float64(innerSize) >= r.CoinShare && float64(around)/float64(aroundSize) <= r.CoinAround
}

// stillThere is true when the box found before is still there, as it was:
// its coin, and its four frame lines where they were. That is much cheaper
// than finding it again, and a window drawn over part of the box takes them
// away.
func (m *MesosBox) stillThere(view *valobj.Frame, gray valobj.Gray, box mesosFrame) bool {
	x, y, w, h := box.rect.X, box.rect.Y, box.rect.W, box.rect.H

	// (Two pixels round the box are read; a box that close to the picture's
	// edge is found afresh instead.)
	if x < 2 || y < 2 || w < 3 || h < 3 || y+h+3 > view.Height || x+w+3 > view.Width {
		return false
	}

	if !m.coin(view, x, y, box.scale) {
		return false
	}

	// The box with two pixels round it: a line is a pixel or two thick,
	// somewhere in there.
	part := valobj.Rect{X: x - 2, Y: y - 2, W: w + 5, H: h + 5}
	at := func(px, py int) float32 {
		return float32(gray.Pix[(part.Y+py)*gray.Stride+part.X+px])
	}

	inner := make([]float32, 0, (part.W-6)*(part.H-6))

	for py := 3; py < part.H-3; py++ {
		for px := 3; px < part.W-3; px++ {
			inner = append(inner, at(px, py))
		}
	}

	if len(inner) == 0 {
		return false
	}

	limit := m.median(inner) - m.rules.FrameMin*m.rules.StillShare
	line := make([]float32, 0, max(part.W, part.H))

	// Top and bottom: the darker of two rows, column by column.
	for i := range 2 {
		first := 1
		if i == 1 {
			first = part.H - 3
		}

		line = line[:0]

		for px := range part.W {
			line = append(line, min(at(px, first), at(px, first+1)))
		}

		if dark := m.median(line); !(dark < limit || dark < m.rules.StillDark) {
			return false
		}
	}

	// Left and right: the darker of two columns, row by row.
	for i := range 2 {
		first := 1
		if i == 1 {
			first = part.W - 3
		}

		line = line[:0]

		for py := 3; py < part.H-3; py++ {
			line = append(line, min(at(first, py), at(first+1, py)))
		}

		if dark := m.median(line); !(dark < limit || dark < m.rules.StillDark) {
			return false
		}
	}

	return true
}

// median is the middle value of values, the mean of the middle two when
// their number is even (np.median). It sorts values.
func (m *MesosBox) median(values []float32) float64 {
	if len(values) == 0 {
		return 0
	}

	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })

	mid := len(values) / 2
	if len(values)%2 == 1 {
		return float64(values[mid])
	}

	return float64(float32(0.5) * (values[mid-1] + values[mid]))
}

// ---- reading the number

// readBox is the number in one box found by find. gray is the picture's grey
// levels; hint is where an earlier look read the same box, tried first.
func (m *MesosBox) readBox(gray valobj.Gray, box mesosFrame, hint *mesosHint) mesosNumber {
	r := m.rules
	x, y, w, h := box.rect.X, box.rect.Y, box.rect.W, box.rect.H
	s := box.scale
	pad := int(math.Ceil(r.Pad * s))
	x0, y0 := max(x-pad, 0), max(y-pad, 0)
	x1, y1 := min(x+w+pad, gray.Width), min(y+h+pad, gray.Height)
	out := mesosNumber{why: mesosEmpty}

	if x1 <= x0 || y1 <= y0 {
		return out
	}

	ink := m.ink(m.floats(gray, valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}), s)
	// The number never reaches the coin on the left.
	left := float64(x-x0) + r.TextLeft*s
	ink = m.clean(ink, left, float64(x-x0)+float64(w)-1.0*s, float64(y-y0)+0.3*s, float64(y-y0)+3.0*s, s)

	rooms := r.CommaRooms

	if hint != nil {
		for i := range rooms {
			if hint.comma != 0 && hint.comma != rooms[i] {
				continue
			}

			if got := m.decode(ink, s, hint.block, hint.x-float64(x0), hint.y-float64(y0), left, rooms[i]); got.ok {
				got.at = *hint
				got.at.comma = rooms[i]

				return got
			}
		}
	}

	// The last digit's cell, nominally.
	spots := m.spots(ink, s, float64(x-x0)+float64(w)-r.LastRight*s, float64(y-y0)+r.LastTop*s)
	drawings := glyphDrawings(s, m.whole)

	for i := range drawings {
		var tried []valobj.PointF

		for j := range spots {
			for _, ch := range mesosDigits {
				got, ok := m.refine(ch, ink, spots[j].x, spots[j].y, s, drawings[i], r.Steps)
				if !ok || got.err > r.FitOK || m.near(tried, got, r.SameSpot*s) {
					continue
				}

				tried = append(tried, valobj.PointF{X: got.x, Y: got.y})

				// The comma's room as the font has it first, then as
				// measured on the owner's game. A number without a comma
				// reads the same either way.
				for k := range rooms {
					number := m.decode(ink, s, drawings[i], got.x, got.y, left, rooms[k])
					if number.ok {
						number.at = mesosHint{x: got.x + float64(x0), y: got.y + float64(y0), block: drawings[i], comma: rooms[k]}

						return number
					}

					if number.why == mesosUnsure {
						out.why = mesosUnsure
					}
				}
			}
		}
	}

	return out
}

// near is true when fit lies within reach of a place already tried, both
// across and down.
func (m *MesosBox) near(tried []valobj.PointF, fit mesosFit, reach float64) bool {
	for i := range tried {
		if math.Abs(fit.x-tried[i].X) < reach && math.Abs(fit.y-tried[i].Y) < reach {
			return true
		}
	}

	return false
}

// ink is how much of each pixel is ink, about 0 to 1: how much darker it is
// than the lightest of its surroundings, as a share of that. The ink is
// black; on the see-through box it is less than fully there. The same digits
// then read on a white box and on the see-through inventory over a scene,
// and a smoothed stroke shows how much of each pixel it covers.
func (m *MesosBox) ink(gray valobj.Plane, scale float64) valobj.Plane {
	behind := pixel.DilateEllipse(gray, int(math.Ceil(m.rules.BehindReach*scale)))
	floor, top := float32(m.rules.BehindFloor), float32(m.rules.InkCap)

	for i := range behind.Pix {
		behind.Pix[i] = min(max((behind.Pix[i]-gray.Pix[i])/max(behind.Pix[i], floor), 0), top)
	}

	return behind
}

// clean is the ink picture with the scenery's own texture taken out. The
// strip of the box above the text holds only what lies behind it (white on
// the solid box, the scene on the see-through one), so how much "ink" it
// shows is the noise level: everything under it is dropped and the rest
// stretched so the text's own strokes reach 1. from and to bound the box's
// text part across; top is where the empty strip starts and text where the
// text rows start.
func (m *MesosBox) clean(ink valobj.Plane, from, to, top, text, scale float64) valobj.Plane {
	r := m.rules
	xa, xb := max(int(from), 0), min(int(to), ink.Width)
	ya, yb := max(int(top), 0), min(int(text-0.5*scale), ink.Height)

	if xb <= xa || yb <= ya || (xb-xa)*(yb-ya) < r.NoiseMinPixels {
		return ink
	}

	sum, squares, n := float64(0), float64(0), float64((xb-xa)*(yb-ya))

	for y := ya; y < yb; y++ {
		row := ink.Pix[y*ink.Stride+xa : y*ink.Stride+xb]

		for x := range row {
			sum += float64(row[x])
			squares += float64(row[x]) * float64(row[x])
		}
	}

	mean := sum / n
	noise := min(max(mean+r.NoiseSpread*math.Sqrt(max(squares/n-mean*mean, 0)), 0), r.NoiseCap)

	ta, tb := max(int(text), 0), min(int(text+11*scale), ink.Height)
	if tb <= ta {
		return ink
	}

	values := make([]float32, 0, (xb-xa)*(tb-ta))

	for y := ta; y < tb; y++ {
		values = append(values, ink.Pix[y*ink.Stride+xa:y*ink.Stride+xb]...)
	}

	span := float32(max(pixel.Percentile(values, r.PeakShare)-noise, r.PeakFloor))
	low, cap := float32(noise), float32(r.CleanCap)

	for i := range ink.Pix {
		ink.Pix[i] = min(max((ink.Pix[i]-low)/span, 0), cap)
	}

	return ink
}

// spots is where the last digit's cell may be: a quick look at design size
// over the places it can be, the best first.
func (m *MesosBox) spots(ink valobj.Plane, scale, nomX, nomY float64) []mesosFit {
	small, ok := pixel.ShrinkPlane(ink, 1.0/scale, 1.0/scale)
	if !ok {
		return nil
	}

	gx, gy := nomX/scale, nomY/scale
	x0, y0 := max(int(gx)-4, 0), max(int(gy)-3, 0)
	x1, y1 := min(int(gx)+12, small.Width), min(int(gy)+14, small.Height)

	if x1 <= x0 || y1 <= y0 {
		return nil
	}

	band := valobj.Plane{Pix: small.Pix[y0*small.Stride+x0:], Stride: small.Stride, Width: x1 - x0, Height: y1 - y0}

	var out []mesosFit

	for _, ch := range mesosDigits {
		sheet, ok := m.pen.sheet(ch)
		if !ok {
			continue
		}

		// The digit's own pixels: the sheet without the spare pixel round
		// it.
		rows, wide := m.font.Rows(), sheet.width-2
		tpl := pixel.NewPlane(wide, rows)
		mass := float64(0)

		for y := range rows {
			copy(tpl.Pix[y*wide:(y+1)*wide], sheet.cover[(y+1)*sheet.width+1:(y+1)*sheet.width+1+wide])

			for x := range wide {
				mass += float64(tpl.Pix[y*wide+x])
			}
		}

		diff, ok := pixel.SquareDiff(band, tpl)
		if !ok || mass <= 0 {
			continue
		}

		at := 0

		for i := range diff.Pix {
			if diff.Pix[i] < diff.Pix[at] {
				at = i
			}
		}

		out = append(out, mesosFit{
			err: float64(diff.Pix[at]) / mass,
			ch:  ch,
			x:   float64(x0+at%diff.Width-1) * scale,
			y:   float64(y0+at/diff.Width-1) * scale,
		})
	}

	m.order(out)

	return out[:min(len(out), m.rules.Spots)]
}

// order sorts fits the best first; equal ones by character, then place.
func (m *MesosBox) order(fits []mesosFit) {
	sort.SliceStable(fits, func(i, j int) bool {
		a, b := fits[i], fits[j]

		switch {
		case a.err != b.err:
			return a.err < b.err
		case a.ch != b.ch:
			return a.ch < b.ch
		case a.x != b.x:
			return a.x < b.x
		default:
			return a.y < b.y
		}
	})
}

// window is the pixels that belong to the cell whose corner is (cx, cy): its
// fill and half a pixel around. A comma is only its two ink columns: the
// digit before it ends in the comma cell's first column.
func (m *MesosBox) window(ch rune, cx, cy, scale float64) valobj.Rect {
	if ch == ',' {
		return valobj.Rect{
			X: int(math.Floor(cx + 2.5*scale)),
			Y: int(math.Floor(cy + 6.5*scale)),
			W: int(math.Ceil(3.0*scale)) + 1,
			H: int(math.Ceil(5.0*scale)) + 1,
		}
	}

	return valobj.Rect{
		X: int(math.Floor(cx + 0.5*scale)),
		Y: int(math.Floor(cy + 0.5*scale)),
		W: int(math.Ceil(6.0*scale)) + 1,
		H: int(math.Ceil(11.0*scale)) + 1,
	}
}

// misfit is how badly character ch drawn with its cell's corner at (cx, cy)
// explains the ink picture: the share of its own ink that is missing or has
// something extra beside it, 0 for an exact match. It is false when the cell
// lies off the picture or the drawing is too light to judge.
func (m *MesosBox) misfit(ch rune, ink valobj.Plane, cx, cy, scale float64, block bool) (float64, bool) {
	if math.IsNaN(cx) || math.IsNaN(cy) || math.Abs(cx) > offPicture || math.Abs(cy) > offPicture {
		return 0, false
	}

	win := m.window(ch, cx, cy, scale)
	if win.X < 0 || win.Y < 0 || win.Y+win.H > ink.Height || win.X+win.W > ink.Width {
		return 0, false
	}

	sheet, ok := m.pen.sheet(ch)
	if !ok {
		return 0, false
	}

	if cap(m.across) < win.W {
		m.across = make([]glyphTap, win.W)
	}

	if cap(m.down) < win.H {
		m.down = make([]glyphTap, win.H)
	}

	if cap(m.drawn) < win.W*win.H {
		m.drawn = make([]float32, win.W*win.H)
	}

	across, down, drawn := m.across[:win.W], m.down[:win.H], m.drawn[:win.W*win.H]

	m.pen.taps(across, scale, cx-float64(win.X), sheet.width, block, false)
	m.pen.taps(down, scale, cy-float64(win.Y), sheet.height, block, false)
	m.pen.draw(drawn, sheet.cover, sheet, across, down)

	mass, real := float64(0), float64(0)

	for y := range win.H {
		row := ink.Pix[(win.Y+y)*ink.Stride+win.X : (win.Y+y)*ink.Stride+win.X+win.W]

		for x := range row {
			mass += float64(drawn[y*win.W+x])
			real += float64(row[x])
		}
	}

	least := m.rules.InkMin
	if ch == ',' {
		least = m.rules.CommaInkMin
	}

	if mass < least {
		return 0, false
	}

	// The picture's ink is brought to the drawing's mass, within limits:
	// on the see-through box the strokes are paler than drawn.
	gain := float32(min(max(mass/max(real, 1e-6), m.rules.MassMin), m.rules.MassMax))
	off := float64(0)

	for y := range win.H {
		row := ink.Pix[(win.Y+y)*ink.Stride+win.X : (win.Y+y)*ink.Stride+win.X+win.W]

		for x := range row {
			d := drawn[y*win.W+x] - row[x]*gain
			if d < 0 {
				d = -d
			}

			off += float64(d)
		}
	}

	return off / mass, true
}

// corner is where the k-th cell from the right (0 is the last digit) starts,
// given the last digit's cell corner: digits are mesosPitch design pixels
// apart and each comma slot, after every three digits, takes comma more.
func (m *MesosBox) corner(ox, scale float64, k int, comma float64) float64 {
	return ox - scale*(mesosPitch*float64(k)+comma*float64(k/mesosGroup))
}

// best is every character of chars that can be drawn at (cx, cy), the best
// fit first. near: the three best are each first moved a little, up to a
// design pixel, to where they fit best (the cells sit where the grid says to
// a fraction of a pixel), unless one is a clear fit as it stands.
func (m *MesosBox) best(chars string, ink valobj.Plane, cx, cy, scale float64, block, near bool) []mesosFit {
	out := make([]mesosFit, 0, len(chars))

	for _, ch := range chars {
		if e, ok := m.misfit(ch, ink, cx, cy, scale, block); ok {
			out = append(out, mesosFit{err: e, ch: ch, x: cx, y: cy})
		}
	}

	m.order(out)

	if !near || (len(out) > 1 && out[0].err <= m.rules.FitFirst && out[1].err-out[0].err >= m.rules.FitGap) {
		return out
	}

	moved := make([]mesosFit, 0, 3)

	for i := range min(len(out), 3) {
		if got, ok := m.refine(out[i].ch, ink, out[i].x, out[i].y, scale, block, m.rules.NearSteps); ok {
			moved = append(moved, got)
		}
	}

	m.order(moved)

	return moved
}

// sure is the one character that clearly fits.
func (m *MesosBox) sure(got []mesosFit) (rune, bool) {
	if len(got) == 0 || got[0].err > m.rules.FitOK || (len(got) > 1 && got[1].err-got[0].err < m.rules.FitGap) {
		return 0, false
	}

	return got[0].ch, true
}

// empty is true when the part of the ink picture from (x0, y0) to (x1, y1)
// holds no ink.
func (m *MesosBox) empty(ink valobj.Plane, x0, x1, y0, y1 float64) bool {
	xa, ya := max(m.whole64(x0), 0), max(m.whole64(y0), 0)
	xb, yb := min(m.whole64(x1), ink.Width), min(m.whole64(y1), ink.Height)

	if xb <= xa || yb <= ya {
		return false
	}

	sum := float64(0)

	for y := ya; y < yb; y++ {
		row := ink.Pix[y*ink.Stride+xa : y*ink.Stride+xb]

		for x := range row {
			if row[x] > float32(m.rules.Solid) {
				return false
			}

			sum += float64(row[x])
		}
	}

	return sum/float64((xb-xa)*(yb-ya)) < m.rules.Empty
}

// whole64 is v without its fraction, held to what an int can carry.
func (m *MesosBox) whole64(v float64) int {
	if math.IsNaN(v) {
		return 0
	}

	return int(min(max(v, -offPicture), offPicture))
}

// refine moves a cell's corner to where character ch fits best, to the
// smallest of steps (design pixels). It is false when the cell lies off the
// picture.
func (m *MesosBox) refine(ch rune, ink valobj.Plane, cx, cy, scale float64, block bool, steps []float64) (mesosFit, bool) {
	err, ok := m.misfit(ch, ink, cx, cy, scale, block)
	if !ok {
		return mesosFit{}, false
	}

	for i := range steps {
		st := steps[i] * scale

		for range m.rules.StepTries {
			moves := [4][2]float64{{st, 0}, {-st, 0}, {0, st}, {0, -st}}
			best, found := mesosFit{}, false

			for j := range moves {
				e, ok := m.misfit(ch, ink, cx+moves[j][0], cy+moves[j][1], scale, block)
				if ok && e < err-m.rules.StepGain && (!found || e < best.err) {
					best, found = mesosFit{err: e, x: moves[j][0], y: moves[j][1]}, true
				}
			}

			if !found {
				break
			}

			err, cx, cy = best.err, cx+best.x, cy+best.y
		}
	}

	return mesosFit{err: err, ch: ch, x: cx, y: cy}, true
}

// decode is the number whose last digit's cell has its corner at (ox, oy):
// one cell at a time to the left, each the single clear best fit, until the
// number ends (nothing where a digit or comma would be) and the rest of the
// box, up to left, holds no ink.
func (m *MesosBox) decode(ink valobj.Plane, scale float64, block bool, ox, oy, left, comma float64) mesosNumber {
	r := m.rules
	unsure := mesosNumber{why: mesosUnsure}
	out := mesosNumber{lead: math.Inf(1)}

	// chars is the number's characters, the last first.
	chars := make([]byte, 0, r.MaxDigits+r.MaxDigits/mesosGroup)
	ended := false

	for k := range r.MaxDigits {
		cx := m.corner(ox, scale, k, comma)
		top, bottom := oy+scale, oy+11*scale

		// A comma first: it sits one slot to the right of this digit's cell,
		// and ends where the digit on its right starts (with the font's room
		// of 4, that is commaX + 6 design pixels).
		if k > 0 && k%mesosGroup == 0 {
			commaX := cx + mesosCommaLead*scale
			right := m.corner(ox, scale, k-1, comma)
			got := m.best(",", ink, commaX, oy, scale, block, true)

			switch {
			case len(got) > 0 && got[0].err <= r.FitComma &&
				!m.empty(ink, commaX+2*scale, right, oy+6*scale, oy+12*scale):
				chars = append(chars, ',')
			case m.empty(ink, left, right, top, bottom):
				// (A digit gone faint is not an end: never a shorter
				// number.)
				if got := m.best(mesosDigits, ink, cx, oy, scale, block, true); len(got) > 0 && got[0].err < r.FitBlank {
					return unsure
				}

				// No comma: the number ended with k digits.
				ended = true
			default:
				return unsure
			}

			if ended {
				break
			}
		}

		got := m.best(mesosDigits, ink, cx, oy, scale, block, true)

		ch, ok := m.sure(got)
		if !ok {
			faint := len(got) > 0 && got[0].err < r.FitBlank

			// Nothing left: the number ended.
			if k > 0 && k%mesosGroup != 0 && m.empty(ink, left, cx+6*scale, top, bottom) && !faint {
				ended = true

				break
			}

			if len(chars) > 0 || faint {
				return unsure
			}

			return mesosNumber{why: mesosEmpty}
		}

		chars = append(chars, byte(ch))
		out.fit = max(out.fit, got[0].err)

		if len(got) > 1 {
			out.lead = min(out.lead, got[1].err-got[0].err)
		}
	}

	if !ended {
		return unsure
	}

	text := make([]byte, len(chars))
	digits := make([]byte, 0, len(chars))

	for i := range chars {
		text[len(chars)-1-i] = chars[i]
	}

	for i := range text {
		if text[i] != ',' {
			digits = append(digits, text[i])
		}
	}

	if len(digits) == 0 {
		return unsure
	}

	value, err := strconv.ParseInt(string(digits), 10, 64)
	if err != nil || m.grouped(value) != string(text) {
		return unsure
	}

	if math.IsInf(out.lead, 1) {
		out.lead = 0
	}

	out.value, out.ok = value, true

	return out
}

// grouped is n as the game writes a mesos count: its digits in groups of
// three with commas between.
func (m *MesosBox) grouped(n int64) string {
	digits := strconv.FormatInt(n, 10)
	out := make([]byte, 0, len(digits)+len(digits)/mesosGroup)

	for i := range len(digits) {
		if i > 0 && (len(digits)-i)%mesosGroup == 0 {
			out = append(out, ',')
		}

		out = append(out, digits[i])
	}

	return string(out)
}
