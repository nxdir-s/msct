package domain

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// unclearDigit stands in a badge's text for a tile whose digit is not
// certain.
const unclearDigit byte = '?'

// badgeRow is the level badge as found in a frame: the row of pixels kept
// around it (row, in frame pixels) and the orange box inside it (box, in
// the row's own pixels).
type badgeRow struct {
	row valobj.Rect
	box valobj.Rect
}

// letterSpan is where the white "LV" letters left of the badge start and
// end, in the row's pixels.
type letterSpan struct {
	left  int
	right int
}

// tileFit is one digit's error against a tile.
type tileFit struct {
	err   float64
	digit int
}

// LevelBadge reads the character's level from the status bar's "LV." badge:
// white digits on orange tiles, one tile per digit, far left of the EXP bar.
// It implements ports.LevelBadge.
//
// The level is only needed when the bar shows no EXP number, so that it
// cannot come from the number and the percentage (ExpTracker.ObservePercent).
// It is never guessed: the label "LV" has to be there, a complete box has to
// be found, and every digit is read by drawing the game's own badge digits
// at the window's UI scale and comparing them with the tile's pixels. A
// digit counts only when one digit fits the pixels and every other clearly
// does not; a box that is covered, cut off or blurred past that gives
// nothing.
//
// It also takes the picture of the name row under the class
// (valobj.NamePrint), by which another character is told from this one. The
// name is never read as text; the picture is only compared, and only held
// in memory.
//
// LevelBadge holds only its rules, the font and a conversion table, so it
// may be used from any goroutine.
type LevelBadge struct {
	rules BadgeRules
	names NameRules
	font  *entity.BadgeFont
	hsv   *pixel.HSVTable
	// masks is the font's digits as pictures.
	masks [10]valobj.Plane
}

// NewLevelBadge builds the badge reader from rules.Badge and rules.Name and
// the injected font (entity.ParseBadgeFont over assets/fonts_v2/badge.json
// in production).
func NewLevelBadge(rules Rules, font *entity.BadgeFont) *LevelBadge {
	b := &LevelBadge{rules: rules.Badge, names: rules.Name, font: font, hsv: pixel.NewHSVTable()}

	if font == nil {
		return b
	}

	for d := range font.Digits {
		mask := pixel.NewPlane(font.TileWidth, font.TileHeight)

		for y := range font.Digits[d] {
			copy(mask.Pix[y*mask.Stride:], font.Digits[d][y])
		}

		b.masks[d] = mask
	}

	return b
}

// Read reads the level, 1 to Rules.Badge.MaxLevel, off the badge. start is
// where the EXP number starts on the bar's centre line and glyphHeight the
// EXP digit height, both from the EXP line's layout; scales are the UI
// scales worth trying (UILayout.Candidates). filtered says the game's filter
// is known to be on: the digits are then drawn sharpened. It is false when
// no level is certain, and the look says why.
func (b *LevelBadge) Read(frame *valobj.Frame, start valobj.PointF, glyphHeight float64, scales []float64, filtered bool) (valobj.BadgeLook, bool) {
	if b.font == nil {
		return valobj.BadgeLook{Why: "no badge font"}, false
	}

	found, ok := b.find(frame, start, glyphHeight)
	if !ok {
		return valobj.BadgeLook{Why: "no complete level badge in sight"}, false
	}

	if !b.hasLabel(frame, found, glyphHeight) {
		return valobj.BadgeLook{Why: "the LV label wasn't there"}, false
	}

	// Each scale once, smallest first, to four decimals.
	tried := make([]float64, 0, len(scales))

	for i := range scales {
		k := math.Round(scales[i]*1e4) / 1e4
		if !(k > 0) || math.IsInf(k, 0) {
			continue
		}

		seen := false

		for j := range tried {
			seen = seen || tried[j] == k
		}

		if !seen {
			tried = append(tried, k)
		}
	}

	sort.Float64s(tried)

	text, any := "", false

	for i := range tried {
		got, fits := b.readDigits(frame, found, tried[i], glyphHeight, filtered)
		if !fits {
			continue
		}

		if any && got != text {
			return valobj.BadgeLook{Why: "the badge reads differently at different UI sizes"}, false
		}

		text, any = got, true
	}

	if !any {
		return valobj.BadgeLook{Why: "the level badge doesn't fit any UI size"}, false
	}

	if strings.IndexByte(text, unclearDigit) >= 0 {
		return valobj.BadgeLook{Why: "the badge's digits aren't clear enough"}, false
	}

	level, err := strconv.Atoi(text)
	if err != nil || text[0] == '0' || level < 1 || level > b.rules.MaxLevel {
		return valobj.BadgeLook{Why: "the badge doesn't show a level"}, false
	}

	return valobj.BadgeLook{Level: level}, true
}

// find is the badge's row and the orange box in it. It is false when there
// is no complete box in sight.
func (b *LevelBadge) find(frame *valobj.Frame, start valobj.PointF, gh float64) (badgeRow, bool) {
	r := b.rules

	if frame == nil || frame.Width == 0 || frame.Height == 0 || !(gh >= r.MinGlyph) || gh > offPicture ||
		math.IsNaN(start.X) || math.IsNaN(start.Y) || math.Abs(start.X) > offPicture || math.Abs(start.Y) > offPicture {
		return badgeRow{}, false
	}

	// The badge sits a little lower than the EXP text, in the middle of
	// the status panel.
	left, top := max(0, int(start.X-r.AreaLeft*gh)), max(0, int(start.Y-r.AreaUp*gh))
	right := min(frame.Width, max(0, int(start.X-r.AreaRight*gh)))
	bottom := min(frame.Height, int(start.Y+r.AreaDown*gh))

	if right <= left || bottom <= top {
		return badgeRow{}, false
	}

	roi := valobj.Rect{X: left, Y: top, W: right - left, H: bottom - top}
	if float64(roi.H) < r.AreaMinHeight*gh || float64(roi.W) < r.AreaMinWidth*gh {
		return badgeRow{}, false
	}

	hsv := b.hsv.HSV(frame, roi)
	orange := pixel.NewGray(roi.W, roi.H)

	for i := range orange.Pix {
		if hsv.H.Pix[i] >= r.OrangeMinHue && hsv.H.Pix[i] <= r.OrangeMaxHue && hsv.S.Pix[i] >= r.OrangeMinSat && hsv.V.Pix[i] >= r.OrangeMinVal {
			orange.Pix[i] = 1
		}
	}

	// The digits' white strokes cut the box up: the gaps are closed, or it
	// falls apart into pieces.
	orange = pixel.Close(orange, max(r.CloseMin, int(math.RoundToEven(r.CloseShare*gh))))
	blobs := pixel.Label8(orange).Blobs
	pad := max(1, int(math.RoundToEven(r.RowPad*gh)))

	var rows []badgeRow

	for i := range blobs {
		x, y, w, h := blobs[i].X, blobs[i].Y, blobs[i].W, blobs[i].H

		if float64(h) < r.BoxMinHeight*gh || float64(h) > r.BoxMaxHeight*gh || float64(w) < r.BoxMinWidth*gh || float64(w) > r.BoxMaxWidth*gh ||
			float64(blobs[i].Area) < r.BoxFill*float64(w)*float64(h) {
			continue
		}

		// A box touching the edge of what was looked at is cut off
		// (covered by a window, or off the picture).
		if y <= 0 || y+h >= roi.H || x <= 0 || x+w >= roi.W {
			continue
		}

		lead := int(r.RowLeft * gh)
		x0, y0 := max(0, x-lead), max(0, y-pad)
		x1 := min(roi.W, x+w+max(pad, int(r.RowRight*gh)+1))
		y1 := min(roi.H, y+h+pad)

		rows = append(rows, badgeRow{
			row: valobj.Rect{X: roi.X + x0, Y: roi.Y + y0, W: x1 - x0, H: y1 - y0},
			box: valobj.Rect{X: min(x, lead), Y: min(y, pad), W: w, H: h},
		})
	}

	if len(rows) > 1 {
		// Another orange icon in reach: only the one with the "LV."
		// beside it can be the badge.
		labelled := rows[:0]

		for i := range rows {
			if b.hasLabel(frame, rows[i], gh) {
				labelled = append(labelled, rows[i])
			}
		}

		rows = labelled
	}

	if len(rows) != 1 {
		return badgeRow{}, false
	}

	return rows[0], true
}

// letters is where the white "LV" letters left of the box are, in the row's
// pixels: white blobs about as tall as the digits. It is false when there
// are none.
func (b *LevelBadge) letters(frame *valobj.Frame, found badgeRow, gh float64) (letterSpan, bool) {
	r := b.rules
	width := max(1, found.box.X-int(math.RoundToEven(r.LabelGap*gh)))
	area := valobj.Rect{X: found.row.X, Y: found.row.Y, W: min(width, found.row.W), H: found.row.H}
	hsv := b.hsv.HSV(frame, area)
	white := pixel.NewGray(hsv.S.Width, hsv.S.Height)

	for i := range white.Pix {
		if hsv.S.Pix[i] < r.LabelMaxSat && hsv.V.Pix[i] >= r.LabelMinVal {
			white.Pix[i] = 1
		}
	}

	blobs := pixel.Label8(pixel.Close(white, r.LabelClose)).Blobs
	span, any := letterSpan{}, false

	for i := range blobs {
		if float64(blobs[i].H) < r.LetterMinHeight*gh || float64(blobs[i].H) > r.LetterMaxHeight*gh || float64(blobs[i].W) > r.LetterMaxWidth*gh {
			continue
		}

		if !any || blobs[i].X < span.left {
			span.left = blobs[i].X
		}

		if !any || blobs[i].X+blobs[i].W > span.right {
			span.right = blobs[i].X + blobs[i].W
		}

		any = true
	}

	return span, any
}

// hasLabel is true when there is an "LV." left of the box. It is checked by
// shape, not by reading it: at small window sizes the letters are too few
// pixels to read, and touch each other. The game's letters span about 2.4
// digit heights; other orange icons with a mark beside them 1.3 to 1.7.
func (b *LevelBadge) hasLabel(frame *valobj.Frame, found badgeRow, gh float64) bool {
	span, ok := b.letters(frame, found, gh)

	return ok && float64(span.right-span.left)/gh >= b.rules.LabelMinSpan
}

// sidesClear is true when nothing covers a tile. A window or the cursor over
// the first or the last tile leaves the tiles still showing looking like a
// shorter badge ("3" for "32"). The badge is centred, so with n tiles the
// first starts a known distance from the "LV" letters; and the panel right
// of the last tile is plain.
func (b *LevelBadge) sidesClear(frame *valobj.Frame, found badgeRow, scale, gh float64, n int, filtered bool) bool {
	r := b.rules

	span, ok := b.letters(frame, found, gh)
	if !ok || math.Abs(float64(found.box.X-span.right)/scale-(r.GapTwo+r.TileShift*float64(2-n))) > r.GapTol {
		return false
	}

	x0 := found.box.X + found.box.W + 1
	x1 := min(found.row.W, x0+max(r.SideMin, int(math.RoundToEven(r.Side*scale))))

	if x1-x0 < 2 {
		return false
	}

	flat := r.SideFlat
	if filtered {
		flat = r.SideFlatFiltered
	}

	for y := found.box.Y; y < min(found.row.H, found.box.Y+found.box.H); y++ {
		src := frame.Pix[(found.row.Y+y)*frame.Stride+(found.row.X+x0)*4:]

		for c := range 3 {
			low, high := uint8(255), uint8(0)

			for x := range x1 - x0 {
				low, high = min(low, src[x*4+c]), max(high, src[x*4+c])
			}

			if float64(high-low) > flat {
				return false
			}
		}
	}

	return true
}

// readDigits is the badge's digits at one scale, with unclearDigit where a
// tile's digit is not certain. It is false when the box does not fit that
// scale.
func (b *LevelBadge) readDigits(frame *valobj.Frame, found badgeRow, scale, gh float64, filtered bool) (string, bool) {
	r := b.rules
	box := found.box
	n := int(math.RoundToEven((float64(box.W)/scale + 1) / float64(r.TileStep)))

	if n < 1 || n > r.MaxTiles || math.Abs(float64(r.TileStep*n-1)*scale-float64(box.W)) > r.SizeTolerance ||
		math.Abs(float64(r.BoxHeight)*scale-float64(box.H)) > r.SizeTolerance {
		return "", false
	}

	// The box with one pixel around it, which the row must hold.
	if box.X < 1 || box.Y < 1 || box.X+box.W+1 > found.row.W || box.Y+box.H+1 > found.row.H {
		return "", false
	}

	unclear := strings.Repeat(string(unclearDigit), n)

	if !b.sidesClear(frame, found, scale, gh, n, filtered) {
		return unclear, true
	}

	// The blue channel: the orange tile is dark in it and the white digit
	// bright.
	pic := pixel.NewPlane(box.W+2, box.H+2)

	for y := range pic.Height {
		src := frame.Pix[(found.row.Y+box.Y-1+y)*frame.Stride+(found.row.X+box.X-1)*4:]
		dst := pic.Pix[y*pic.Stride:]

		for x := range pic.Width {
			dst[x] = float32(src[x*4])
		}
	}

	low, high := pixel.Percentile(pic.Pix, r.LowPercentile), pixel.Percentile(pic.Pix, r.HighPercentile)
	if high-low < r.MinRange {
		return unclear, true
	}

	lo, span := float32(low), float32(high-low)

	for i := range pic.Pix {
		pic.Pix[i] = min(max((pic.Pix[i]-lo)/span, 0), 1)
	}

	text := make([]byte, n)

	for i := range n {
		fits := make([]tileFit, len(b.masks))

		for d := range b.masks {
			fits[d] = tileFit{err: b.bestFit(b.masks[d], pic, scale, 1+float64(r.TileStep*i)*scale, filtered), digit: d}
		}

		// Smallest error first; equal errors by digit. An error that is
		// not a number (nothing to compare) goes last.
		sort.SliceStable(fits, func(a, c int) bool {
			if math.IsNaN(fits[a].err) != math.IsNaN(fits[c].err) {
				return math.IsNaN(fits[c].err)
			}

			return fits[a].err < fits[c].err
		})

		first, second := fits[0].err, fits[1].err
		text[i] = unclearDigit

		if first <= r.MaxError && second >= r.ErrorRatio*first && second-first >= r.ErrorGap {
			text[i] = byte('0' + fits[0].digit)
		}
	}

	return string(text), true
}

// whole is true when scale is, near enough, a whole number: the game then
// copies the badge block for block.
func (b *LevelBadge) whole(scale float64) bool {
	return math.Abs(scale-math.RoundToEven(scale)) < b.rules.WholeNear
}

// bestFit is the smallest tileError over where the tile may sit against the
// box found.
func (b *LevelBadge) bestFit(mask, pic valobj.Plane, scale, x0 float64, filtered bool) float64 {
	r := b.rules
	whole := b.whole(scale)

	coarse := r.Coarse
	if whole {
		coarse = r.CoarseWhole
	}

	best, bx, by, any := math.NaN(), 0.0, 0.0, false

	for i := range coarse {
		for j := range coarse {
			e := b.tileError(mask, pic, scale, x0, coarse[i], coarse[j], filtered)

			if !any || e < best || (math.IsNaN(best) && !math.IsNaN(e)) {
				best, bx, by, any = e, coarse[i], coarse[j], true
			}
		}
	}

	if whole || !any {
		return best
	}

	fine := math.NaN()

	for i := range r.Fine {
		for j := range r.Fine {
			e := b.tileError(mask, pic, scale, x0, bx+r.Fine[i], by+r.Fine[j], filtered)

			if math.IsNaN(fine) || e < fine {
				fine = e
			}
		}
	}

	return fine
}

// tileError is how far the drawn tile is from pic (white coverage, 0 to 1)
// over the tile's inside, as a mean squared error. Only the inside counts:
// the digit never comes near the edge, and what is outside the tile is not
// the same everywhere. It is not a number when the inside lies off the
// picture (pic's first row and column are the pixel around the box, so the
// tile's top sits at row 1).
func (b *LevelBadge) tileError(mask, pic valobj.Plane, scale, x0, ox, oy float64, filtered bool) float64 {
	r := b.rules
	y0 := 1.0

	c0, c1 := max(0, int(x0+scale)), min(pic.Width, int(x0+float64(b.font.TileWidth-1)*scale))
	r0, r1 := max(0, int(y0+float64(r.TileTop)*scale)), min(pic.Height, int(y0+float64(r.BoxHeight-1)*scale))

	if c1 <= c0 || r1 <= r0 {
		return math.NaN()
	}

	inside := valobj.Rect{X: c0, Y: r0, W: c1 - c0, H: r1 - r0}

	var drawn valobj.Plane

	if filtered {
		// The sharpening reaches across the whole tile: it is drawn
		// whole, then cut.
		full := b.sharpen(b.render(mask, scale, x0+ox, y0+oy, valobj.Rect{W: pic.Width, H: pic.Height}), scale)
		drawn = pixel.NewPlane(inside.W, inside.H)

		for y := range inside.H {
			copy(drawn.Pix[y*drawn.Stride:(y+1)*drawn.Stride], full.Pix[(inside.Y+y)*full.Stride+inside.X:])
		}
	} else {
		drawn = b.render(mask, scale, x0+ox, y0+oy, inside)
	}

	// Each difference is squared in single precision; the squares are added
	// up in double, so the order they come in does not matter.
	sum := 0.0

	for y := range inside.H {
		got := drawn.Pix[y*drawn.Stride : y*drawn.Stride+inside.W]
		want := pic.Pix[(inside.Y+y)*pic.Stride+inside.X:]

		for x := range got {
			d := got[x] - want[x]
			sum += float64(d * d)
		}
	}

	return sum / float64(inside.W*inside.H)
}

// render is the part inside area of the tile's white drawn at scale with its
// top left corner at (tx, ty): copied block for block at a whole scale (the
// game does that at 1x and at Ideal's 2x), smoothed at any other.
func (b *LevelBadge) render(mask valobj.Plane, scale, tx, ty float64, area valobj.Rect) valobj.Plane {
	if !b.whole(scale) {
		return pixel.DrawScaledPart(mask, scale, tx, ty, area)
	}

	k := int(math.RoundToEven(scale))
	px, py := int(math.RoundToEven(tx)), int(math.RoundToEven(ty))
	out := pixel.NewPlane(area.W, area.H)

	if k <= 0 {
		return out
	}

	for y := range area.H {
		sy := area.Y + y - py
		if sy < 0 || sy/k >= mask.Height {
			continue
		}

		src := mask.Pix[(sy/k)*mask.Stride:]
		dst := out.Pix[y*out.Stride : y*out.Stride+area.W]

		for x := range dst {
			sx := area.X + x - px
			if sx >= 0 && sx/k < mask.Width {
				dst[x] = src[sx/k]
			}
		}
	}

	return out
}

// sharpen is the game's "Default Ratio (Filter Applied)" on a drawn tile:
// the picture plus Rules.Badge.SharpAmount times its difference from a copy
// blurred by SharpSigma UI scales, kept in 0 to 1 like the picture it is
// compared with.
func (b *LevelBadge) sharpen(drawn valobj.Plane, scale float64) valobj.Plane {
	blur := pixel.GaussianBlur(drawn, b.rules.SharpSigma*scale, pixel.BorderReplicate)
	amount := float32(b.rules.SharpAmount)
	out := pixel.NewPlane(drawn.Width, drawn.Height)

	for y := range drawn.Height {
		src := drawn.Pix[y*drawn.Stride : y*drawn.Stride+drawn.Width]
		soft := blur.Pix[y*blur.Stride:]
		dst := out.Pix[y*out.Stride:]

		for x := range src {
			dst[x] = min(max(src[x]+amount*(src[x]-soft[x]), 0), 1)
		}
	}

	return out
}

// NamePrint is a small picture of the character's name: the white text under
// the class, shrunk. start and glyphHeight are as for Read. It is false when
// there is no text to see (covered, or off the picture). The picture is only
// ever compared with another of this run: it is not saved, shown or sent,
// and the name is not read.
//
// Rules.Name.Left and BadgePad say where the row is taken from.
func (b *LevelBadge) NamePrint(frame *valobj.Frame, start valobj.PointF, glyphHeight float64) (*valobj.NamePrint, bool) {
	r := b.names
	gh := glyphHeight

	if frame == nil || frame.Width == 0 || frame.Height == 0 || !(gh >= r.MinGlyph) || gh > offPicture ||
		math.IsNaN(start.X) || math.IsNaN(start.Y) || math.Abs(start.X) > offPicture || math.Abs(start.Y) > offPicture {
		return nil, false
	}

	left, right := int(start.X-r.Left*gh), int(start.X-r.Right*gh)
	top, bottom := int(start.Y+r.Top*gh), int(start.Y+r.Bottom*gh)

	if left < 0 || top < 0 || right > frame.Width || bottom > frame.Height || float64(right-left) < r.MinWidth*gh || bottom <= top {
		return nil, false
	}

	hsv := b.hsv.HSV(frame, valobj.Rect{X: left, Y: top, W: right - left, H: bottom - top})
	white := pixel.NewPlane(hsv.S.Width, hsv.S.Height)

	// Where the name starts: right of the level badge when the badge lies
	// in the row (msct's own; see Rules.Name.BadgePad).
	from := 0

	if r.BadgePad >= 0 {
		need := max(1, int(r.BadgeMin*gh))

		for x := range hsv.S.Width / 2 {
			orange := 0

			for y := range hsv.S.Height {
				at := y*hsv.S.Stride + x

				if hsv.H.Pix[at] >= b.rules.OrangeMinHue && hsv.H.Pix[at] <= b.rules.OrangeMaxHue &&
					hsv.S.Pix[at] >= b.rules.OrangeMinSat && hsv.V.Pix[at] >= b.rules.OrangeMinVal {
					orange++
				}
			}

			if orange >= need {
				from = x + 1 + int(math.RoundToEven(r.BadgePad*gh))
			}
		}
	}

	for y := range white.Height {
		for x := from; x < white.Width; x++ {
			at := y*hsv.S.Stride + x

			if hsv.S.Pix[at] < r.MaxSat && hsv.V.Pix[at] >= r.MinVal {
				white.Pix[y*white.Stride+x] = 1
			}
		}
	}

	small, ok := pixel.ResizeAreaAny(white, r.Width, r.Height)
	if !ok {
		return nil, false
	}

	out := &valobj.NamePrint{Pix: make([]float32, 0, r.Width*r.Height), Width: r.Width, Height: r.Height}
	gain, ink := float32(r.Gain), float32(0)

	for y := range small.Height {
		row := small.Pix[y*small.Stride : y*small.Stride+small.Width]

		for x := range row {
			out.Pix = append(out.Pix, row[x]*gain)
			ink += row[x] * gain
		}
	}

	if float64(ink) < r.MinInk {
		return nil, false
	}

	return out, true
}

// namePart is how one part of two name prints compares: its match when the
// new print has text there, hidden when only the old one has, and empty
// when neither has.
type namePart struct {
	match  float64
	hidden bool
	empty  bool
}

// nameParts cuts two prints, the second moved shift columns against the
// first, into parts of Rules.Name.Chunk columns that overlap by half, and
// compares each.
func nameParts(r NameRules, old, cur *valobj.NamePrint, shift int) []namePart {
	width := min(old.Width, cur.Width) - absInt(shift)
	rows := min(old.Height, cur.Height)
	oldFrom, curFrom := max(shift, 0), max(-shift, 0)

	var parts []namePart

	for c := 0; c+r.Chunk <= width; c += max(r.Chunk/2, 1) {
		var dot, a, b float64

		for y := range rows {
			x := old.Pix[y*old.Width+oldFrom+c : y*old.Width+oldFrom+c+r.Chunk]
			z := cur.Pix[y*cur.Width+curFrom+c : y*cur.Width+curFrom+c+r.Chunk]

			for i := range x {
				dot += float64(x[i]) * float64(z[i])
				a += float64(x[i]) * float64(x[i])
				b += float64(z[i]) * float64(z[i])
			}
		}

		na, nb := math.Sqrt(a), math.Sqrt(b)

		switch {
		case nb >= r.PartInk:
			parts = append(parts, namePart{match: dot / (math.Max(na, 1e-6) * nb)})
		case na >= r.PartInk:
			parts = append(parts, namePart{hidden: true})
		default:
			parts = append(parts, namePart{empty: true})
		}
	}

	return parts
}

// matchNames is how a new print of the name row compares with the one kept:
// NameSame when every part matches; NameAlike when what shows in the new one
// matches but some of the old one's text does not show (something covers
// part of the name); NameDifferent when something that shows does not match;
// and NameHidden when there is no new print, or so little of the name shows
// that it cannot be told, with nothing that shows saying otherwise. The text
// may sit a pixel or so to either side, so the prints are tried a few
// columns apart.
func matchNames(r NameRules, old, cur *valobj.NamePrint) valobj.NameMatch {
	if cur == nil {
		return valobj.NameHidden
	}

	if old == nil {
		return valobj.NameDifferent
	}

	best, few := valobj.NameMatch(0), false

	for shift := -r.MaxShift; shift <= r.MaxShift; shift++ {
		parts := nameParts(r, old, cur, shift)
		good, wrong, missing := 0, 0, 0
		contradicted := false

		for i := range parts {
			switch {
			case parts[i].hidden:
				missing++
			case parts[i].empty:
			case parts[i].match >= r.Same:
				good++
			case parts[i].match >= 0:
				wrong++

				// A part cut through by the cover only half matches:
				// it is let off when it sits right next to a hidden
				// one.
				excused := false

				for j := max(0, i-r.CoverReach); j <= min(len(parts)-1, i+r.CoverReach); j++ {
					excused = excused || parts[j].hidden
				}

				contradicted = contradicted || !excused
			}
		}

		if contradicted {
			// Something that shows does not match.
			continue
		}

		if good < r.MinParts {
			// Almost nothing shows: it cannot be told.
			few = few || (missing > 0 && good+wrong < r.MinParts)

			continue
		}

		found := valobj.NameSame
		if missing > 0 {
			found = valobj.NameAlike
		}

		if found == valobj.NameSame || best == 0 {
			best = found
		}
	}

	switch {
	case best != 0:
		return best
	case few:
		return valobj.NameHidden
	default:
		return valobj.NameDifferent
	}
}

// sameName is true when two prints are of the same name; false for any print
// that is not there. It is strict on purpose: a wrong "same" would carry one
// character's level over to another, a wrong "different" only asks again.
// Every part of the row has to match, so two names that differ in one letter
// differ.
func sameName(r NameRules, a, b *valobj.NamePrint) bool {
	if a == nil || b == nil {
		return false
	}

	best := 0.0

	for shift := -r.MaxShift; shift <= r.MaxShift; shift++ {
		width := min(a.Width, b.Width) - absInt(shift)
		rows := min(a.Height, b.Height)
		aFrom, bFrom := max(shift, 0), max(-shift, 0)
		worst := 1.0

		for c := 0; c+r.Chunk <= width; c += max(r.Chunk/2, 1) {
			var dot, na, nb float64

			for y := range rows {
				x := a.Pix[y*a.Width+aFrom+c : y*a.Width+aFrom+c+r.Chunk]
				z := b.Pix[y*b.Width+bFrom+c : y*b.Width+bFrom+c+r.Chunk]

				for i := range x {
					dot += float64(x[i]) * float64(z[i])
					na += float64(x[i]) * float64(x[i])
					nb += float64(z[i]) * float64(z[i])
				}
			}

			na, nb = math.Sqrt(na), math.Sqrt(nb)

			// Nothing to compare where neither has any text.
			if na >= r.PartInk || nb >= r.PartInk {
				worst = math.Min(worst, dot/(math.Max(na, 1e-6)*math.Max(nb, 1e-6)))
			}
		}

		best = math.Max(best, worst)
	}

	return best >= r.Same
}
