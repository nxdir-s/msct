package domain

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// Which way a bracket found by its shape faces.
const (
	// strokeOpen is a '[', strokeClose a ']', and strokeEither a stroke with
	// feet whose side cannot be told (a small or blurred bracket).
	strokeOpen uint8 = iota + 1
	strokeClose
	strokeEither
)

// shapeBracket is one bracket candidate of the shape finder: its blob and
// which way it faces.
type shapeBracket struct {
	blob pixel.Blob
	side uint8
}

// shapeMasks is the two text masks of one picture: text, the pixels clearly
// brighter than their surroundings, and faint, which also takes the paler
// ones (the brackets).
type shapeMasks struct {
	text  valobj.Gray
	faint valobj.Gray
}

// ExpShape locates the EXP text by shape and contrast instead of colour. It
// is finder v2.
//
// It works on brightness only (the brightest of blue, green and red), so a
// colour change, a paler bracket or a greyscale screen does not matter. Text
// is whatever is clearly brighter than its surroundings; a bracket is a
// stroke with two short feet; and the EXP block is the one with a "%" before
// its ']' (HP and MP have a "/"). On a bar that shows only the percentage
// the label's dot tells it, as for the colour finder.
//
// ExpShape holds only its rules and the "%" glyph, so it may be used from
// any goroutine.
type ExpShape struct {
	rules  ShapeRules
	colour *ExpFinder
	// percent is the font's "%" glyph, row by row, with its mean taken off,
	// and percentSide its width and height in design pixels.
	percent      []float32
	percentWidth int
	percentRows  int
}

// NewExpShape builds the shape finder from rules.Shape, with the colour
// finder's rules for what the two share, and the "%" of the injected font.
func NewExpShape(rules Rules, font *entity.ExpFont) *ExpShape {
	s := &ExpShape{rules: rules.Shape, colour: NewExpFinder(rules)}

	if font == nil {
		return s
	}

	glyph := font.Glyphs['%']
	s.percentWidth, s.percentRows = glyph.W, glyph.H

	for y := range glyph.Rows {
		for x := range glyph.Rows[y] {
			s.percent = append(s.percent, float32(glyph.Rows[y][x]))
		}
	}

	centre(s.percent)

	return s
}

// Find looks for the EXP text inside area of frame (clipped to the frame),
// or in the whole frame when area is empty. filtered says the game's filter
// is on: the bracket test then looks a little closer around the bracket. The
// layout is in frame pixels. It is false when no line is found, and for an
// area no larger than Rules.Shape.MinBox either way.
func (s *ExpShape) Find(frame *valobj.Frame, area valobj.Rect, filtered bool) (valobj.Layout, bool) {
	if frame == nil || frame.Width == 0 || frame.Height == 0 {
		return valobj.Layout{}, false
	}

	if area.W == 0 || area.H == 0 {
		// The whole picture: its own width sets the size of the blur.
		return s.find(pixel.Value(frame, valobj.Rect{W: frame.Width, H: frame.Height}), 0, filtered)
	}

	area = pixel.Clip(area, frame.Width, frame.Height)
	if area.W <= s.rules.MinBox || area.H <= s.rules.MinBox {
		return valobj.Layout{}, false
	}

	// A box of the picture: the whole picture's width sets the blur.
	lay, ok := s.find(pixel.Value(frame, area), frame.Width, filtered)
	if !ok {
		return valobj.Layout{}, false
	}

	return shiftLayout(lay, area.X, area.Y), true
}

// find runs the tries of one search: plain, then stretch by stretch, and on
// a very wide strip also with the smallest blur. width is the whole
// picture's width when value is a box of it, zero when it is the whole
// picture.
func (s *ExpShape) find(value valobj.Gray, width int, filtered bool) (valobj.Layout, bool) {
	if value.Width == 0 || value.Height == 0 {
		return valobj.Layout{}, false
	}

	across := width
	if across == 0 {
		across = value.Width
	}

	lay, ok := s.try(value, across, false, filtered)
	if ok {
		return lay, true
	}

	// Text that is a tiny share of the picture (the small UI on a big
	// screen: a very wide strip) is not what the percentile sees: look
	// again asking each stretch alone, and on a very wide strip also with
	// the small blur (the big one runs the text's soft edges together).
	lay, ok = s.try(value, across, true, filtered)
	if !ok && across >= s.rules.WideWidth {
		lay, ok = s.try(value, 1, true, filtered)
	}

	return lay, ok
}

// try is one search with one blur and one way of judging how bright text is.
func (s *ExpShape) try(value valobj.Gray, across int, tiled, filtered bool) (valobj.Layout, bool) {
	masks, ok := s.masks(value, across, tiled)
	if !ok {
		return valobj.Layout{}, false
	}

	side := s.rules.Side
	if filtered {
		side = s.rules.SideFiltered
	}

	brackets := s.brackets(masks.text, value, nil, side)

	lay, ok := s.pairUp(masks.text, brackets)
	if ok {
		return lay, true
	}

	// A blur can cut the paler brackets short: look again with the softer
	// mask.
	brackets = append(brackets, s.brackets(masks.faint, value, brackets, side)...)

	return s.pairUp(masks.text, brackets)
}

// masks is the text mask and the fainter one. It is false when nothing in
// the picture is bright enough to be text. The local average is taken over
// about three digit heights; "how bright text is" is a high percentile of
// the contrast, asked of every stretch alone when tiled.
func (s *ExpShape) masks(value valobj.Gray, across int, tiled bool) (shapeMasks, bool) {
	r := s.rules
	k := int(math.Min(float64(r.BlurMax), math.Max(float64(r.BlurMin), r.BlurShare*float64(across)))) | 1
	contrast := pixel.Contrast(value, k)

	top := 0

	if tiled {
		for x := 0; x < contrast.Width; x += max(r.Tile, 1) {
			top = max(top, pixel.ShareLevel(contrast, x, x+r.Tile, r.TopShare))
		}
	} else {
		top = pixel.ShareLevel(contrast, 0, contrast.Width, r.TopShare)
	}

	if top < r.MinTop {
		return shapeMasks{}, false
	}

	faintShare := r.FaintShare
	if tiled {
		faintShare /= 2
	}

	textMin, faintMin := r.TextShare*float64(top), faintShare*float64(top)
	out := shapeMasks{text: pixel.NewGray(value.Width, value.Height), faint: pixel.NewGray(value.Width, value.Height)}

	for i := range contrast.Pix {
		d := float64(contrast.Pix[i])

		if d >= textMin {
			out.text.Pix[i] = 1
		}

		if d >= faintMin {
			out.faint.Pix[i] = 1
		}
	}

	return out, true
}

// brackets is the brackets in a text mask: thin tall blobs that have a
// partner of the same height to their right on the same line, and whose feet
// and stroke look right. Those already in have are skipped.
func (s *ExpShape) brackets(mask, value valobj.Gray, have []shapeBracket, side int) []shapeBracket {
	r := s.rules
	parts := pixel.Label8(mask)

	var thin []int

	for i := range parts.Blobs {
		b := &parts.Blobs[i]
		if b.H >= r.BracketMinHeight && float64(b.W) <= r.BracketMaxWidth*float64(b.H) {
			thin = append(thin, i)
		}
	}

	if len(thin) < 2 {
		return nil
	}

	// Left to right, so a partner is found without holding every blob
	// against every other; which blobs are kept does not depend on the
	// order.
	order := make([]int, len(thin))
	copy(order, thin)
	sort.SliceStable(order, func(i, j int) bool { return parts.Blobs[order[i]].X < parts.Blobs[order[j]].X })

	paired := make(map[int]bool, len(thin))

	for i := range order {
		a := &parts.Blobs[order[i]]
		h := float64(a.H)

		for j := i + 1; j < len(order); j++ {
			c := &parts.Blobs[order[j]]
			dx := float64(c.X - a.X)

			if dx > r.PairMax*h {
				break
			}

			if dx >= r.PairMin*h && math.Abs(float64(c.Y-a.Y)) <= r.LineTolerance*h && math.Abs(float64(c.H-a.H)) <= r.PairHeightTolerance*h {
				paired[order[i]], paired[order[j]] = true, true
			}
		}
	}

	var out []shapeBracket

	for i := range thin {
		if !paired[thin[i]] {
			continue
		}

		b := parts.Blobs[thin[i]]
		known := false

		for k := range have {
			if absInt(have[k].blob.X-b.X) <= r.SameBracket && absInt(have[k].blob.Y-b.Y) <= r.SameBracket {
				known = true

				break
			}
		}

		if known {
			continue
		}

		if kind := s.bracketSide(parts, value, b, side); kind != 0 {
			out = append(out, shapeBracket{blob: b, side: kind})
		}
	}

	return out
}

// bracketSide is strokeOpen or strokeClose when the blob is a thin vertical
// stroke with feet at the top and the bottom pointing inwards, strokeEither
// when the feet are there but the side cannot be told, and zero for anything
// else.
func (s *ExpShape) bracketSide(parts pixel.Components, value valobj.Gray, b pixel.Blob, side int) uint8 {
	r := s.rules
	h, w := float64(b.H), b.W

	if b.H < r.BracketMinHeight || w < 2 || float64(w) > r.BracketMaxWidth*h {
		return 0
	}

	// The tallest column of the blob in its left half and in its right.
	half := max(1, (w+1)/2)
	left, right := 0, 0

	for x := range w {
		n := 0

		for y := range b.H {
			if parts.Labels[(b.Y+y)*parts.Width+b.X+x] == b.Label {
				n++
			}
		}

		if x < half {
			left = max(left, n)
		}

		if x >= w-half {
			right = max(right, n)
		}
	}

	if float64(max(left, right)) < r.StrokeMin*h || !s.hasFeet(value, b, side) {
		return 0
	}

	switch {
	case float64(left) >= r.StrokeMin*h && float64(right) <= r.StrokeOther*h:
		return strokeOpen
	case float64(right) >= r.StrokeMin*h && float64(left) <= r.StrokeOther*h:
		return strokeClose
	default:
		return strokeEither
	}
}

// hasFeet is true when the stroke at blob b has short feet: more brightness
// in its top and bottom fifth than in its middle (a digit "1" or a letter
// "l" has a plain end). side pixels to each side of it are looked at: the
// digit next to a bracket must not reach in and fill its middle.
func (s *ExpShape) hasFeet(value valobj.Gray, b pixel.Blob, side int) bool {
	r := s.rules
	x0, x1 := max(0, b.X-side), min(value.Width, b.X+b.W+side)
	y0, y1 := max(0, b.Y-1), min(value.Height, b.Y+b.H+1)

	// Each row's brightness above its darkest pixel, added up; the first
	// and the last row looked at are left out.
	var rows []float32

	for y := y0 + 1; y < y1-1; y++ {
		row := value.Pix[y*value.Stride+x0 : y*value.Stride+x1]
		low := uint8(255)

		for x := range row {
			low = min(low, row[x])
		}

		sum := 0

		for x := range row {
			sum += int(row[x] - low)
		}

		rows = append(rows, float32(sum))
	}

	z := max(r.FeetMinRows, int(math.RoundToEven(r.FeetShare*float64(len(rows)))))
	if len(rows) < 2*z+1 {
		return false
	}

	top, bottom := meanOf(rows[:z]), meanOf(rows[len(rows)-z:])
	middle := math.Max(medianOf(rows[z:len(rows)-z]), 1.0)

	return float64(min(top, bottom)) >= r.FeetRatio*middle
}

// pairUp is the layout of the EXP block among the bracket candidates. The
// layout is in the mask's own pixels.
func (s *ExpShape) pairUp(text valobj.Gray, brackets []shapeBracket) (valobj.Layout, bool) {
	r := s.rules

	// Only the rows where two brackets could pair up are looked at
	// closely.
	y0, y1, any := 0, 0, false

	for i := range brackets {
		a := &brackets[i].blob
		h := float64(a.H)

		for j := range brackets {
			c := &brackets[j].blob
			dx := float64(c.X - a.X)

			if dx < r.PairMin*h || dx > r.PairMax*h || math.Abs(float64(a.Y-c.Y)) > r.LineTolerance*h {
				continue
			}

			if !any || a.Y-a.H < y0 {
				y0 = a.Y - a.H
			}

			if !any || a.Y+2*a.H > y1 {
				y1 = a.Y + 2*a.H
			}

			any = true
		}
	}

	if !any {
		return valobj.Layout{}, false
	}

	y0, y1 = max(0, y0), min(text.Height, y1)
	if y1 <= y0 {
		return valobj.Layout{}, false
	}

	band := pixel.NewGray(text.Width, y1-y0)

	for y := range band.Height {
		copy(band.Pix[y*band.Stride:(y+1)*band.Stride], text.Pix[(y0+y)*text.Stride:(y0+y)*text.Stride+text.Width])
	}

	// A bracket's pixels are never part of a digit.
	for i := range brackets {
		b := &brackets[i].blob

		for y := max(0, b.Y-y0); y < min(band.Height, max(0, b.Y+b.H-y0)); y++ {
			for x := max(0, b.X); x < min(band.Width, b.X+b.W); x++ {
				band.Pix[y*band.Stride+x] = 0
			}
		}
	}

	wblobs := pixel.Label8(band).Blobs

	for i := range wblobs {
		wblobs[i].Y += y0
	}

	var opens, closes, strokes []pixel.Blob

	for i := range brackets {
		strokes = append(strokes, brackets[i].blob)

		if brackets[i].side != strokeClose {
			opens = append(opens, brackets[i].blob)
		}

		if brackets[i].side != strokeOpen {
			closes = append(closes, brackets[i].blob)
		}
	}

	sort.SliceStable(opens, func(i, j int) bool { return opens[i].X < opens[j].X })
	sort.SliceStable(closes, func(i, j int) bool { return closes[i].X < closes[j].X })

	var found []valobj.Layout

	for i := range opens {
		if lay, ok := s.lineAt(text, wblobs, strokes, closes, opens[i]); ok {
			found = append(found, lay)
		}
	}

	if len(found) == 0 {
		return valobj.Layout{}, false
	}

	low := found[0].CenterY

	for i := range found {
		low = math.Max(low, found[i].CenterY)
	}

	// The lowest line; if a digit "1" passed for the '[', the real '['
	// (further left) gives the longer number.
	best := -1

	for i := range found {
		if found[i].CenterY < low-r.LowestLine*found[i].GlyphHeight {
			continue
		}

		if best < 0 || found[i].Box.X < found[best].Box.X {
			best = i
		}
	}

	return found[best], true
}

// lineAt tries the stroke open as the '[' of an EXP line: the body of the
// loop over opens in pairUp.
func (s *ExpShape) lineAt(text valobj.Gray, wblobs, strokes, closes []pixel.Blob, open pixel.Blob) (valobj.Layout, bool) {
	r := s.rules
	bh := float64(open.H)
	cy := float64(open.Y) + bh/2

	onLine := func(b pixel.Blob) bool {
		return math.Abs(float64(b.Y)+float64(b.H)/2-cy) <= r.LineTolerance*bh
	}

	closing := -1

	for i := range closes {
		c := closes[i]
		if c.X > open.X+open.W && float64(c.X-open.X) <= r.PairMax*bh && onLine(c) && math.Abs(float64(c.H)-bh) <= r.PairHeightTolerance*bh {
			closing = i

			break
		}
	}

	if closing < 0 {
		return valobj.Layout{}, false
	}

	closeB := closes[closing]

	// What lies near the line; the pieces of one glyph are joined.
	var small, tall []pixel.Blob

	for i := range wblobs {
		b := wblobs[i]
		if math.Abs(float64(b.Y)+float64(b.H)/2-cy) > r.NearLine*bh || float64(b.X) < float64(open.X)-r.NearLeft*bh || b.X > closeB.X+closeB.W {
			continue
		}

		if float64(b.H) <= r.PieceMaxHeight*bh {
			small = append(small, b)
		} else {
			tall = append(tall, b)
		}
	}

	near := append(s.mergePieces(small, bh), tall...)

	var line []pixel.Blob

	for i := range near {
		if onLine(near[i]) && float64(near[i].H) >= r.TextMinHeight*bh {
			line = append(line, near[i])
		}
	}

	var inside []pixel.Blob

	for i := range line {
		if line[i].X >= open.X+open.W && line[i].X+line[i].W <= closeB.X {
			inside = append(inside, line[i])
		}
	}

	sort.SliceStable(inside, func(i, j int) bool { return inside[i].X < inside[j].X })

	if len(inside) < r.InsideMin {
		return valobj.Layout{}, false
	}

	for i := range inside {
		if float64(inside[i].H) > r.TextMaxHeight*bh {
			return valobj.Layout{}, false
		}
	}

	// The "%" right before the ']': that is what tells EXP from HP and MP.
	last := inside[len(inside)-1]
	if float64(last.W) < r.PercentMinWidth*bh || float64(last.W) > r.PercentMaxWidth*bh || !s.isPercent(text, last) {
		return valobj.Layout{}, false
	}

	dh := medianHeight(inside)

	var before []pixel.Blob

	for i := range line {
		if line[i].X+line[i].W <= open.X {
			before = append(before, line[i])
		}
	}

	sort.SliceStable(before, func(i, j int) bool { return before[i].X > before[j].X })

	var run []pixel.Blob

	edge := open.X

	for i := range before {
		b := before[i]

		// A sliver is a piece of the label's thick letters, not a digit.
		if float64(edge-(b.X+b.W)) > r.NumberMaxGap*bh || float64(b.H) > r.TextMaxHeight*bh || float64(b.H) > r.NumberMaxHeight*dh ||
			float64(b.W) < r.SliverWidth*dh {
			break
		}

		// Another bracket in the way: the number stops here.
		blocked := false

		for k := range strokes {
			if b.X+b.W <= strokes[k].X && strokes[k].X+strokes[k].W <= edge && onLine(strokes[k]) {
				blocked = true

				break
			}
		}

		if blocked {
			break
		}

		run = append(run, b)
		edge = b.X
	}

	top, bottom := int(cy-bh), int(cy+bh)
	right := closeB.X + closeB.W
	c := s.colour

	if len(run) == 0 {
		// No number: only "EXP. [58.47%]" is left once the EXP is big.
		// The label's dot says it is EXP.
		dot, ok := c.labelDot(wblobs, open, bh)
		if !ok {
			return valobj.Layout{}, false
		}

		gh := c.glyphHeight(inside, bh)
		left := int(float64(dot.X) + c.rules.LabelLead*gh)

		return valobj.Layout{
			GlyphHeight: gh,
			CenterY:     cy,
			Pct:         c.cells(inside, gh),
			Box:         valobj.Rect{X: left, Y: top, W: right - left, H: bottom - top},
			PercentOnly: true,
		}, true
	}

	// Left to right again.
	for i, j := 0, len(run)-1; i < j; i, j = i+1, j-1 {
		run[i], run[j] = run[j], run[i]
	}

	gh := c.glyphHeight(append(append([]pixel.Blob{}, run...), inside...), bh)
	if gh < r.MinGlyph || gh > r.MaxGlyph {
		return valobj.Layout{}, false
	}

	return valobj.Layout{
		GlyphHeight: gh,
		CenterY:     cy,
		Exp:         c.cells(run, gh),
		Pct:         c.cells(inside, gh),
		Box:         valobj.Rect{X: run[0].X, Y: top, W: right - run[0].X, H: bottom - top},
	}, true
}

// mergePieces joins the pieces of one glyph into one blob (a "%" often
// breaks into its two circles and the slash, or into a left and a right
// half), as long as the whole is no bigger than a glyph.
func (s *ExpShape) mergePieces(blobs []pixel.Blob, bh float64) []pixel.Blob {
	r := s.rules
	sorted := make([]pixel.Blob, len(blobs))
	copy(sorted, blobs)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].X < sorted[j].X })

	out := make([]pixel.Blob, 0, len(sorted))

	for i := range sorted {
		b := sorted[i]
		merged := false

		for k := range out {
			o := out[k]
			x, y := min(o.X, b.X), min(o.Y, b.Y)
			w, h := max(o.X+o.W, b.X+b.W)-x, max(o.Y+o.H, b.Y+b.H)-y
			overlap := float64(min(o.X+o.W, b.X+b.W) - max(o.X, b.X))
			tall := float64(min(o.H, b.H)) >= r.MergeTall*bh

			if (overlap >= r.MergeOverlap*float64(min(o.W, b.W)) || (overlap >= 1 && tall)) &&
				float64(h) <= r.MergeMaxHeight*bh && float64(w) <= r.MergeMaxWidth*bh {
				out[k] = pixel.Blob{Label: o.Label, X: x, Y: y, W: w, H: h, Area: o.Area + b.Area}
				merged = true

				break
			}
		}

		if !merged {
			out = append(out, b)
		}
	}

	return out
}

// isPercent is true when the blob looks like "%": its text mask, squeezed to
// the glyph's size, matches the game's own "%" (a digit, a "/" or a letter
// at that spot is far off).
func (s *ExpShape) isPercent(text valobj.Gray, b pixel.Blob) bool {
	if b.W <= 0 || b.H <= 0 || len(s.percent) == 0 {
		return false
	}

	sub := pixel.NewPlane(b.W, b.H)

	for y := range b.H {
		for x := range b.W {
			if text.Pix[(b.Y+y)*text.Stride+b.X+x] != 0 {
				sub.Pix[y*sub.Stride+x] = 1
			}
		}
	}

	small, ok := pixel.ResizeAreaAny(sub, s.percentWidth, s.percentRows)
	if !ok {
		return false
	}

	got := make([]float32, 0, len(s.percent))

	for y := range small.Height {
		got = append(got, small.Pix[y*small.Stride:y*small.Stride+small.Width]...)
	}

	centre(got)

	var dot, a, b2 float64

	for i := range got {
		dot += float64(got[i]) * float64(s.percent[i])
		a += float64(got[i]) * float64(got[i])
		b2 += float64(s.percent[i]) * float64(s.percent[i])
	}

	return dot >= s.rules.PercentMatch*math.Max(math.Sqrt(a)*math.Sqrt(b2), 1e-6)
}

// Spots is where the EXP line should be in a frame of this size: one box for
// each UI scale the game might be drawing at, the most likely first. The
// boxes are generous, because the first digit moves with the number's
// length. They are hints: a search starts there instead of over the whole
// strip.
func (s *ExpShape) Spots(layout *UILayout, font *entity.ExpFont, width, height int) []valobj.Rect {
	if font == nil || width <= 0 || height <= 0 {
		return nil
	}

	r := s.rules
	scales := layout.Candidates(height)
	out := make([]valobj.Rect, 0, len(scales))

	for i := range scales {
		k := scales[i].Scale
		at := layout.ToWindow(valobj.PointF{X: font.OriginX, Y: font.OriginY}, width, height, k)
		x0, y0 := int(at.X-r.SpotLeft*k), int(at.Y-r.SpotUp*k)
		x1, y1 := int(at.X+r.SpotRight*k), int(at.Y+r.SpotDown*k)

		out = append(out, valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0})
	}

	return out
}

// centre takes the mean off values, in place.
func centre(values []float32) {
	if len(values) == 0 {
		return
	}

	sum := float32(0)

	for i := range values {
		sum += values[i]
	}

	mean := sum / float32(len(values))

	for i := range values {
		values[i] -= mean
	}
}

// meanOf is the mean of values in single precision: a float32 sum over a
// float32 row.
func meanOf(values []float32) float32 {
	sum := float32(0)

	for i := range values {
		sum += values[i]
	}

	return sum / float32(len(values))
}

// medianOf is the median of values (the mean of the middle two for an even
// count), zero for none.
func medianOf(values []float32) float64 {
	if len(values) == 0 {
		return 0
	}

	sorted := make([]float32, len(values))
	copy(sorted, values)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })

	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return float64(sorted[mid])
	}

	return (float64(sorted[mid-1]) + float64(sorted[mid])) / 2
}

// absInt is the size of n.
func absInt(n int) int {
	if n < 0 {
		return -n
	}

	return n
}
