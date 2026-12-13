package domain

import (
	"math"
	"strings"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// The drawing geometry of the digit reader, in design pixels. These are the
// shape of the font and of the pictures compared, not thresholds: a digit is
// 5 wide in a cell of 6 and 7 tall, and each compared picture keeps half a
// design pixel of margin (a pixel and a half for whole lines) for the
// smoothing around the ink.
const (
	expDigits      string  = "0123456789"
	digitCellWidth int     = 6
	bankMargin     float64 = 0.5
	bankWidth      float64 = 5.5
	bankHeight     float64 = 7.5
	lineMargin     float64 = 1.5
	// blurReach is how many standard deviations of margin a blurred
	// drawing is given before the margin is cut off again.
	blurReach float64 = 3
	// quarter is the sub-pixel grid of the fit: positions are tried to a
	// quarter of a frame pixel.
	quarter int = 4
	// offPicture is a position or scale no picture reaches; beyond it a
	// placement is refused before any arithmetic on it can overflow.
	offPicture float64 = 1e6
)

// digitBank is the ten digits drawn at one scale step and one quarter-pixel
// phase, each a unit row cols x rows long, ready to be correlated with a
// window of the frame. mx and my are the margin left and above the cell.
type digitBank struct {
	rows  int
	cols  int
	mx    int
	my    int
	units [10][]float32
}

// bankKey names a digitBank: how it was drawn, the phase across and down in
// quarter pixels, and the extra smoothing.
type bankKey struct {
	pen  expPen
	qx   int
	qy   int
	blur float64
}

// expPen is one way of drawing the font at one size. Smoothed (block false),
// k is a step of the scale grid, Rules.Digits.ScaleStep to the power k, and
// the drawing is the game's bilinear one. Block for block (block true), k is
// the whole scale itself and every design pixel is a k x k square of frame
// pixels, which is how the game draws its interface at a whole scale.
type expPen struct {
	k     int
	block bool
}

// linePlan is the shape of the line "12,345 [67.89%]" for a given count of
// digits: the text with placeholder digits, the cell start of each digit,
// and where the ink of the line begins and ends, at design size.
type linePlan struct {
	text     string
	pens     []int
	inkLeft  int
	inkRight int
}

// digitFit is one candidate placement of the line and how well every digit
// position matches each of the ten digits there.
type digitFit struct {
	total  float64
	scores [][10]float32
	pen    expPen
	tx     float64
	ty     float64
	dx     float64
	dy     float64
}

// ExpDigits reads the EXP number and percentage by drawing the game's own
// font. It is the digit reader v2.
//
// The game paints the bar text in a 5 x 7 pixel font and smooths it up with
// plain bilinear filtering, so each digit is painted the same way at the
// frame's scale and compared with the real pixels. Nothing is rescaled, and
// the whole line is checked too: the digits must sit where the font puts
// them, and the commas, the dot, the percent sign and the brackets must
// match as well. Anything unclear gives no answer.
//
// The line is found by ExpFinder (a Layout: roughly where the digits are).
// Here only three numbers are fitted: the scale, in steps of half a percent,
// and the line's offset across and down, to a quarter of a pixel.
//
// At a whole scale (UI Size "Ideal" at 2x) the game does not smooth its
// interface: it copies every design pixel into a square of frame pixels. So
// when the fitted scale is within Rules.Digits.BlockNear of a whole number
// from Rules.Digits.BlockMinScale up, the line is also drawn that way, block
// for block, and judged by the very same thresholds. A drawing that passes
// them is an answer; when both pass they must say the same digits, and the
// one whose whole line matches better is reported.
//
// ExpDigits keeps the digits it has drawn (the bank) and a working window,
// so it belongs to one goroutine.
type ExpDigits struct {
	rules   ExpDigitsRules
	font    *entity.ExpFont
	painter expPainter
	cells   [10]valobj.Plane
	label   valobj.Plane
	banks   map[bankKey]*digitBank
	// window is score's picture of one digit's place, kept between calls.
	window []float32
}

// NewExpDigits builds the digit reader from rules.Digits and the injected
// font (entity.ParseExpFont over assets/exp_font.json in production).
func NewExpDigits(rules Rules, font *entity.ExpFont) *ExpDigits {
	d := &ExpDigits{
		rules:   rules.Digits,
		font:    font,
		painter: expPainter{font: font},
		banks:   make(map[bankKey]*digitBank),
	}

	for i, digit := range expDigits {
		d.cells[i] = d.painter.digitCell(digit)
	}

	d.label = d.painter.label()

	return d
}

// Read reads the line at lay: the number and the percentage, or only the
// percentage on a bar without a number. It is false when anything is
// unclear; the reading then holds the scores of the last try. If the exact
// font does not match, it tries again with a little extra smoothing (a
// picture that was resized or compressed on the way here), and the same
// checks apply.
func (d *ExpDigits) Read(frame *valobj.Frame, lay valobj.Layout) (valobj.ExpReading, bool) {
	if frame == nil {
		return valobj.ExpReading{}, false
	}

	pct := d.pctCells(lay)

	for i := range lay.Exp {
		if lay.Exp[i].Wide {
			return valobj.ExpReading{}, false
		}
	}

	for i := range pct {
		if pct[i].Wide {
			return valobj.ExpReading{}, false
		}
	}

	if len(pct) < d.rules.MinPctDigits || len(pct) > d.rules.MaxPctDigits || len(lay.Exp) > d.rules.MaxExpDigits {
		return valobj.ExpReading{}, false
	}

	var last valobj.ExpReading

	for i := range d.rules.Blurs {
		got, ok := d.read(frame, lay, len(lay.Exp), len(pct), d.rules.Blurs[i], &last)
		if ok {
			return got, true
		}
	}

	return last, false
}

// pctCells is the digits inside the brackets: it drops the percent sign
// right before the ']'.
func (d *ExpDigits) pctCells(lay valobj.Layout) []valobj.Cell {
	right := float64(lay.Box.X + lay.Box.W)
	out := make([]valobj.Cell, 0, len(lay.Pct))

	for i := range lay.Pct {
		if right-lay.Pct[i].CenterX > d.rules.PercentSignReach*lay.GlyphHeight {
			out = append(out, lay.Pct[i])
		}
	}

	return out
}

// read is one try at a given amount of extra smoothing. info gets the scores
// of the try whenever a fit was found.
func (d *ExpDigits) read(frame *valobj.Frame, lay valobj.Layout, nExp, nPct int, blur float64, info *valobj.ExpReading) (valobj.ExpReading, bool) {
	plan := d.plan(nExp, nPct)
	right := float64(lay.Box.X + lay.Box.W)
	logStep := math.Log(d.rules.ScaleStep)

	// Scale from the width of the whole line when there is a number; a
	// bar with only a percentage has little to measure, so the digit
	// height (a bit too large: it includes the smoothing) gives the start
	// there.
	var ks []int

	if nExp > 0 {
		ratio := float64(lay.Box.W) / float64(plan.inkRight-plan.inkLeft)
		if !(ratio > 0) || math.IsInf(ratio, 0) {
			return valobj.ExpReading{}, false
		}

		k0 := int(math.RoundToEven(math.Log(ratio) / logStep))
		for k := k0 - d.rules.NumberSpan; k <= k0+d.rules.NumberSpan; k += max(d.rules.NumberStride, 1) {
			ks = append(ks, k)
		}
	} else {
		ratio := lay.GlyphHeight / d.rules.GlyphHeightAtOne
		if !(ratio > 0) || math.IsInf(ratio, 0) {
			return valobj.ExpReading{}, false
		}

		k0 := int(math.RoundToEven(math.Log(ratio) / logStep))
		for k := k0 - d.rules.PercentSpan; k <= k0+d.rules.PercentSpan; k += max(d.rules.PercentStride, 1) {
			ks = append(ks, k)
		}
	}

	fit, ok := d.fit(frame, plan, right, lay.CenterY, ks, blur)
	if !ok {
		return valobj.ExpReading{}, false
	}

	smooth, ok := d.judge(frame, plan, fit, nExp, blur)

	whole, near := d.wholeScale(fit.pen.k)
	if !near {
		*info = smooth

		return smooth, ok
	}

	blockFit, fitted := d.fitBlock(frame, plan, whole, fit.tx, fit.ty, blur)
	if !fitted {
		*info = smooth

		return smooth, ok
	}

	block, blockOK := d.judge(frame, plan, blockFit, nExp, blur)

	switch {
	case ok && blockOK && smooth.Digits != block.Digits:
		// The two drawings both match, and say different things: neither
		// is an answer.
		if block.Score > smooth.Score {
			smooth = block
		}

		smooth.Exp, smooth.Percent = 0, 0
		*info = smooth

		return smooth, false
	case blockOK && (!ok || block.Score > smooth.Score):
		*info = block

		return block, true
	case ok:
		*info = smooth

		return smooth, true
	}

	// Neither read: the scores of the better line, for diagnosis.
	if block.Score > smooth.Score {
		smooth = block
	}

	*info = smooth

	return smooth, false
}

// wholeScale is the whole number the scale of step k lies within
// Rules.Digits.BlockNear of, as a share. It is false when there is none, or
// when it is below Rules.Digits.BlockMinScale (at 1x the two drawings are
// the same picture).
func (d *ExpDigits) wholeScale(k int) (int, bool) {
	s := d.scale(expPen{k: k})
	n := math.Round(s)

	if n < float64(d.rules.BlockMinScale) || n < 1 || n > offPicture || math.Abs(s-n)/n > d.rules.BlockNear {
		return 0, false
	}

	return int(n), true
}

// fitBlock places the line drawn block for block at the whole scale n: on
// whole frame pixels, starting from where the smoothed fit put it and
// moving a pixel at a time for as long as a move helps. It is false when the
// line runs off the picture there.
func (d *ExpDigits) fitBlock(frame *valobj.Frame, plan linePlan, n int, tx, ty, blur float64) (digitFit, bool) {
	pen := expPen{k: n, block: true}
	x, y := math.Round(tx), math.Round(ty)

	best, have := d.score(frame, pen, x, y, plan.pens, blur)
	if !have {
		return digitFit{}, false
	}

	// The smoothed fit is within a pixel or so of the truth; a design
	// pixel is n wide, so n moves either way is as far as it can be off.
	for range 2 * n {
		moved := false

		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				if dx == 0 && dy == 0 {
					continue
				}

				got, ok := d.score(frame, pen, x+float64(dx), y+float64(dy), plan.pens, blur)
				if ok && got.total > best.total+d.rules.MinGain {
					best, moved = got, true
				}
			}
		}

		if !moved {
			break
		}

		x, y = best.tx, best.ty
	}

	return best, true
}

// judge reads the digits off a fit and holds them against the thresholds:
// each digit's score and lead, the whole line drawn as read, and the label
// (or the opening bracket on a bar without a number). The reading carries
// the scores either way, and its numbers only when it is true (the second
// half of read).
func (d *ExpDigits) judge(frame *valobj.Frame, plan linePlan, fit digitFit, nExp int, blur float64) (valobj.ExpReading, bool) {
	// The digit each position reads as, its score, and its lead over the
	// runner-up.
	digits := make([]byte, len(fit.scores))
	worst, lead := math.Inf(1), math.Inf(1)

	for i := range fit.scores {
		first, second := 0, -1

		for j := 1; j < 10; j++ {
			switch {
			case fit.scores[i][j] > fit.scores[i][first]:
				first, second = j, first
			case second < 0 || fit.scores[i][j] > fit.scores[i][second]:
				second = j
			}
		}

		digits[i] = expDigits[first]
		worst = math.Min(worst, float64(fit.scores[i][first]))
		lead = math.Min(lead, float64(fit.scores[i][first])-float64(fit.scores[i][second]))
	}

	expS, pctS := string(digits[:nExp]), string(digits[nExp:])
	ok := worst >= d.rules.MinScore && lead >= d.rules.MinLead &&
		!(len(expS) > 1 && expS[0] == '0') && !(len(pctS) > 3 && pctS[0] == '0')

	// The line as read, drawn whole. Another count of characters (a number
	// with leading zeros) would move everything, so it is not compared.
	line := 0.0
	real := lineText(trimZeros(expS), pctS)

	if len(real) == len(plan.text) {
		line = d.lineScore(frame, real, fit.pen, fit.tx, fit.ty, blur)
	}

	label := 0.0
	need := d.rules.MinOpen

	if nExp > 0 {
		label = d.labelScore(frame, fit.pen, fit.tx, fit.ty, blur)
		need = d.rules.MinLabel
	} else {
		label = d.lineScore(frame, "[", fit.pen, fit.tx, fit.ty, blur)
	}

	reading := valobj.ExpReading{
		PercentOnly: nExp == 0,
		Digits:      string(digits),
		Scale:       d.scale(fit.pen),
		Block:       fit.pen.block,
		OriginX:     fit.tx,
		OriginY:     fit.ty,
		Score:       line,
		DigitScore:  worst,
		Lead:        lead,
		LabelScore:  label,
		Blur:        blur,
	}

	if !ok || line < d.rules.MinLine || label < need {
		return reading, false
	}

	if nExp > 0 {
		reading.Exp = parseDigits(expS)
	}

	reading.Percent = float64(parseDigits(pctS)) / 100

	return reading, true
}

// scale is the UI scale a pen draws at: frame pixels per design pixel.
func (d *ExpDigits) scale(pen expPen) float64 {
	if pen.block {
		return float64(pen.k)
	}

	return math.Pow(d.rules.ScaleStep, float64(pen.k))
}

// draw is a design-size picture as the pen shows it, its top left corner at
// (tx, ty) on a frame crop w wide and h tall.
func (d *ExpDigits) draw(pic valobj.Plane, pen expPen, tx, ty float64, w, h int) valobj.Plane {
	if pen.block {
		return blockDesign(pic, pen.k, tx, ty, w, h)
	}

	return sampleDesign(pic, d.scale(pen), tx, ty, w, h)
}

// plan lays out the line for nExp digits of number and nPct of percentage.
func (d *ExpDigits) plan(nExp, nPct int) linePlan {
	text := lineText(strings.Repeat("8", nExp), strings.Repeat("8", nPct))
	items := d.painter.positions(text)
	plan := linePlan{text: text}

	for i := range items {
		if strings.ContainsRune(expDigits, items[i].char) {
			plan.pens = append(plan.pens, items[i].pen)
		}
	}

	if len(items) > 0 {
		lastItem := items[len(items)-1]
		plan.inkLeft = items[0].ink
		plan.inkRight = lastItem.ink + lastItem.glyph.W
	}

	return plan
}

// bank returns the ten digits drawn by pen, their cell starting a
// quarter-pixel phase (qx, qy) into the window, drawing them the first time.
func (d *ExpDigits) bank(pen expPen, qx, qy int, blur float64) *digitBank {
	key := bankKey{pen: pen, qx: qx, qy: qy, blur: blur}
	if got, ok := d.banks[key]; ok {
		return got
	}

	shape := d.bankShape(pen)
	bank := &shape
	pad := int(math.Ceil(blurReach * blur))

	for i := range d.cells {
		drawn := d.draw(d.cells[i], pen, float64(pad+bank.mx)+float64(qx)/float64(quarter),
			float64(pad+bank.my)+float64(qy)/float64(quarter), bank.cols+2*pad, bank.rows+2*pad)
		drawn = soften(drawn, blur)

		unit := make([]float32, 0, bank.rows*bank.cols)

		for y := range bank.rows {
			at := (y+pad)*drawn.Stride + pad
			unit = append(unit, drawn.Pix[at:at+bank.cols]...)
		}

		pixel.Unit(unit)
		bank.units[i] = unit
	}

	if len(d.banks) > d.rules.MaxBanks {
		clear(d.banks)
	}

	d.banks[key] = bank

	return bank
}

// bankShape is the size of a pen's pictures, with no digit drawn yet: a cell
// and a margin for the smoothing around the digit.
func (d *ExpDigits) bankShape(pen expPen) digitBank {
	s := d.scale(pen)
	margin := int(math.Ceil(bankMargin * s))

	return digitBank{
		rows: margin + int(math.Ceil(bankHeight*s)),
		cols: margin + int(math.Ceil(bankWidth*s)),
		mx:   margin,
		my:   margin,
	}
}

// score matches every digit position against all ten digits, for the line
// drawn by pen with its first cell at (tx, ty). It is false when the line
// runs off the picture.
func (d *ExpDigits) score(frame *valobj.Frame, pen expPen, tx, ty float64, pens []int, blur float64) (digitFit, bool) {
	s := d.scale(pen)

	// A placement that is not a number, or a digit larger than the whole
	// picture, runs off it; say so before anything is drawn.
	if math.IsNaN(tx) || math.IsNaN(ty) || math.Abs(tx) > offPicture || math.Abs(ty) > offPicture || !(s > 0) || s > offPicture {
		return digitFit{}, false
	}

	if shape := d.bankShape(pen); shape.rows > frame.Height || shape.cols > frame.Width {
		return digitFit{}, false
	}

	iy := int(math.Floor(ty))
	qy := int(math.RoundToEven((ty - float64(iy)) * float64(quarter)))

	if qy == quarter {
		iy, qy = iy+1, 0
	}

	fit := digitFit{scores: make([][10]float32, len(pens)), pen: pen, tx: tx, ty: ty}

	window := d.window[:0]

	defer func() { d.window = window[:0] }()

	for p := range pens {
		x := tx + s*float64(pens[p])
		ix := int(math.Floor(x))
		qx := int(math.RoundToEven((x - float64(ix)) * float64(quarter)))

		if qx == quarter {
			ix, qx = ix+1, 0
		}

		bank := d.bank(pen, qx, qy, blur)
		x0, y0 := ix-bank.mx, iy-bank.my

		if y0 < 0 || x0 < 0 || y0+bank.rows > frame.Height || x0+bank.cols > frame.Width {
			return digitFit{}, false
		}

		window = valueWindow(window[:0], frame, x0, y0, bank.cols, bank.rows)
		pixel.Unit(window)

		best := float32(math.Inf(-1))

		for digit := range bank.units {
			fit.scores[p][digit] = pixel.Dot(window, bank.units[digit])
			best = max(best, fit.scores[p][digit])
		}

		fit.total += float64(best)
	}

	return fit, true
}

// fit searches the scale step and the line's offset across (dx) and down
// (dy) for the best total score: the given steps first, then one move at a
// time for as long as a move helps, first by half pixels and then by
// quarters.
func (d *ExpDigits) fit(frame *valobj.Frame, plan linePlan, right, cy float64, ks []int, blur float64) (digitFit, bool) {
	var best digitFit

	have := false
	half := float64(d.font.DigitHeight) / 2

	try := func(k int, dx, dy float64) {
		s := d.scale(expPen{k: k})
		got, ok := d.score(frame, expPen{k: k}, right-s*float64(plan.inkRight)+dx, cy-half*s+dy, plan.pens, blur)

		if ok && (!have || got.total > best.total) {
			got.dx, got.dy = dx, dy
			best, have = got, true
		}
	}

	for i := range ks {
		try(ks[i], 0, 0)
	}

	if !have {
		return digitFit{}, false
	}

	step := d.rules.FirstShift

	for {
		k, dx, dy, before := best.pen.k, best.dx, best.dy, best.total

		try(k+1, dx, dy)
		try(k-1, dx, dy)
		try(k, dx+step, dy)
		try(k, dx-step, dy)
		try(k, dx, dy+step)
		try(k, dx, dy-step)

		if best.total > before+d.rules.MinGain {
			continue
		}

		if step > d.rules.FinestShift {
			step = d.rules.FinestShift

			continue
		}

		break
	}

	return best, true
}

// lineScore is how well text, drawn whole with its first cell at (tx, ty),
// matches the real pixels: the digits, the commas, the dot, the percent
// sign and the brackets. Zero when the drawing would run off the picture.
//
// With text "[" it is how well the opening bracket sits where the line puts
// it. On a bar with only a percentage the digits are placed from the
// right-hand "]", so a lost first digit ("36.62" read as "6.62") moves the
// "[" one slot away from where the real one is: this is the only thing that
// tells.
func (d *ExpDigits) lineScore(frame *valobj.Frame, text string, pen expPen, tx, ty, blur float64) float64 {
	s := d.scale(pen)
	pic := d.painter.canvas(text)

	x0, y0 := int(math.Floor(tx-lineMargin*s)), int(math.Floor(ty-lineMargin*s))
	w := int(math.Ceil(float64(pic.Width)*s+2*lineMargin*s)) + 1
	h := int(math.Ceil(float64(pic.Height)*s+2*lineMargin*s)) + 1

	if x0 < 0 || y0 < 0 || y0+h > frame.Height || x0+w > frame.Width {
		return 0
	}

	drawn := soften(d.draw(pic, pen, tx-float64(x0), ty-float64(y0), w, h), blur)

	return correlate(drawn, frame, x0, y0)
}

// labelScore is how well the label "EXP." just before the first digit
// matches. The layout can lose the first digit(s); the rest still looks like
// a clean line, but then the label is not where it should be (it sits a
// fixed distance before the first digit), so this tells. Zero when the label
// would lie off the picture.
func (d *ExpDigits) labelScore(frame *valobj.Frame, pen expPen, tx, ty, blur float64) float64 {
	s := d.scale(pen)
	lab := d.font.Label
	left, top := tx+float64(lab.DX)*s, ty+float64(lab.DY)*s

	x0, x1 := int(math.Ceil(left+0.5*s)), int(math.Floor(left+(float64(lab.W)-0.5)*s))
	y0, y1 := int(math.Ceil(top+0.5*s)), int(math.Floor(top+(float64(lab.H)-0.5)*s))

	if x0 < 0 || y0 < 0 || x1 <= x0 || y1 <= y0 || y1 > frame.Height || x1 > frame.Width {
		return 0
	}

	drawn := soften(d.draw(d.label, pen, left-float64(x0), top-float64(y0), x1-x0, y1-y0), blur)

	return correlate(drawn, frame, x0, y0)
}

// soften is a drawn picture with the extra smoothing of a picture that was
// resized or recompressed on the way here: blur is the smoothing in frame
// pixels, zero for none.
func soften(pic valobj.Plane, blur float64) valobj.Plane {
	if blur <= 0 {
		return pic
	}

	return pixel.GaussianBlur(pic, blur, pixel.BorderReplicate)
}

// correlate is the correlation of the drawn picture with the brightness of
// the frame under it, the drawing's top left corner at (x0, y0): both made
// zero-mean and unit length, then multiplied. The caller has checked that it
// lies inside the frame.
func correlate(drawn valobj.Plane, frame *valobj.Frame, x0, y0 int) float64 {
	a := make([]float32, 0, drawn.Width*drawn.Height)

	for y := range drawn.Height {
		a = append(a, drawn.Pix[y*drawn.Stride:y*drawn.Stride+drawn.Width]...)
	}

	b := valueWindow(nil, frame, x0, y0, drawn.Width, drawn.Height)

	pixel.Unit(a)
	pixel.Unit(b)

	return float64(pixel.Dot(a, b))
}

// valueWindow appends the brightness (the brightest of blue, green and red:
// HSV's value) of the cols x rows pixels of frame at (x0, y0), row by row.
// The caller has checked that the window lies inside the frame.
func valueWindow(dst []float32, frame *valobj.Frame, x0, y0, cols, rows int) []float32 {
	for y := range rows {
		src := frame.Pix[(y0+y)*frame.Stride+x0*4:]

		for x := range cols {
			dst = append(dst, float32(max(src[x*4], src[x*4+1], src[x*4+2])))
		}
	}

	return dst
}

// lineText is the line as the game writes it: the number with its commas and
// a space, when there is one, then the percentage in brackets with two
// decimals: "12,345 [67.89%]" or "[67.89%]". pct holds the percentage's
// digits without the dot, at least two of them.
func lineText(exp, pct string) string {
	var b strings.Builder

	if len(exp) > 0 {
		lead := len(exp) % 3

		if lead > 0 {
			b.WriteString(exp[:lead])
		}

		for i := lead; i < len(exp); i += 3 {
			if i > 0 {
				b.WriteByte(',')
			}

			b.WriteString(exp[i : i+3])
		}

		b.WriteByte(' ')
	}

	whole := max(len(pct)-2, 0)

	b.WriteByte('[')
	b.WriteString(pct[:whole])
	b.WriteByte('.')
	b.WriteString(pct[whole:])
	b.WriteString("%]")

	return b.String()
}

// trimZeros drops the zeros a number starts with, down to its last digit,
// as reading it as a number and writing it again does.
func trimZeros(digits string) string {
	for len(digits) > 1 && digits[0] == '0' {
		digits = digits[1:]
	}

	return digits
}

// parseDigits is the number a run of digits spells. The digit reader reads
// at most twelve of them, so it cannot overflow.
func parseDigits(digits string) int64 {
	n := int64(0)

	for i := range len(digits) {
		n = n*10 + int64(digits[i]-'0')
	}

	return n
}
