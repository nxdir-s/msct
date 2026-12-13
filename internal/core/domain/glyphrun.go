package domain

import (
	"math"
	"sort"

	"github.com/nxdir-s/msct/internal/core/entity"
	"github.com/nxdir-s/msct/internal/core/valobj"
	"github.com/nxdir-s/msct/internal/pixel"
)

// glyphCellKey names one drawn cell of the bank: a character at a scale, a
// way of scaling and a sub-pixel position, with or without the filter's
// sharpening.
type glyphCellKey struct {
	ch       rune
	scale    float64
	block    bool
	qx       int
	qy       int
	filtered bool
}

// glyphCell is one character's cell drawn ahead of time: the pixels that
// are entirely ink, and the colour each must have.
type glyphCell struct {
	// xs and ys are the sure-ink pixels on the cell's canvas, row by row.
	xs []int32
	ys []int32
	// colour holds blue, green and red for each of them.
	colour []float32
	// width and height are the canvas size.
	width  int
	height int
}

// glyphInk is what the cheap look needs of one character: its ink mask at
// design size, its grey ink centred on that mask, the mask's size and the
// centred ink's sum of squares.
type glyphInk struct {
	mask    valobj.Plane
	centred valobj.Plane
	n       float64
	energy  float64
}

// glyphEval is how well a character drawn at a place explains the picture.
type glyphEval struct {
	// agree of judged sure-ink pixels agree with the drawing; err is their
	// mean error.
	agree  int
	judged int
	err    float64
}

// glyphPeak is where the cheap look matched a character best, and how
// well (a correlation, -1 to 1).
type glyphPeak struct {
	value float64
	place glyphPlace
}

// glyphTop is the best value of a map within a window, and the column and
// row it is at, to a fraction of a pixel.
type glyphTop struct {
	value float64
	i     float64
	j     float64
}

// glyphText is what decode makes of the cells from one corner on: the
// text when status is RunOK, and otherwise why there is none.
type glyphText struct {
	text   string
	status valobj.RunStatus
}

// glyphPlace is a character with the corner of its cell, and how well it
// fits there.
type glyphPlace struct {
	ch  rune
	x   float64
	y   float64
	err float64
}

// GlyphRun reads a short run of characters the game draws in one of its
// small bitmap fonts, by drawing them the same way.
//
// The game paints some numbers with a pixel font on its 1024 x 768 design
// area and then scales the whole picture to the window: copied block for
// block at a whole step, smoothed between pixel centres at any other size.
// So a number on screen can be drawn exactly here and compared with the
// real pixels at any scale, with nothing learned from the player's screen:
//
//  1. A cheap look at design size suggests where the text starts.
//  2. Single characters drawn at the real scale (ahead of time, an eighth
//     of a pixel apart) are fitted there, to a fraction of a pixel.
//  3. The text is read cell by cell: a character is only accepted when it
//     is the single best explanation of its pixels, drawn in the right
//     colours, and the cell after the last one holds nothing that could be
//     more of the text.
//
// If the quick way reads nothing, every character is tried over a wider
// area. A spot that read before (the hint) is checked first and costs a
// fraction. Anything doubtful gives no text, never a guess.
//
// A GlyphRun keeps a bank of the cells it has drawn, held to a size, so one
// belongs to one goroutine.
type GlyphRun struct {
	rules GlyphRules
	font  *entity.GlyphFont
	pen   *glyphPen

	bank      map[glyphCellKey]*glyphCell
	bankBytes int
	inks      map[rune]*glyphInk
}

// NewGlyphRun builds the reader from rules for one font
// (entity.ParseGlyphFont of an asset under assets/fonts_v2).
func NewGlyphRun(rules Rules, font *entity.GlyphFont) *GlyphRun {
	return &GlyphRun{
		rules: rules.Glyph,
		font:  font,
		pen:   newGlyphPen(font),
		bank:  make(map[glyphCellKey]*glyphCell),
		inks:  make(map[rune]*glyphInk, len(font.Glyphs)),
	}
}

// Read is the run of characters whose first cell sits near spot.Origin in
// the frame. The run's Status says how it went: RunOK with the text, RunNone
// when there is no text there, RunUnsure when something is there that does
// not explain itself, RunEdge when the spot is cut off by the picture's
// edge.
func (g *GlyphRun) Read(frame *valobj.Frame, spot valobj.GlyphSpot) valobj.GlyphRun {
	edge := valobj.GlyphRun{Status: valobj.RunEdge}

	if frame == nil || frame.Width <= 0 || frame.Height <= 0 || !(spot.Scale > 0) || spot.Scale > offPicture || spot.MaxChars <= 0 ||
		!(spot.Spread >= 0) || spot.Spread > offPicture || !g.onPicture(spot.Origin.X, spot.Origin.Y) {
		return edge
	}

	chars := g.known(spot.Chars)
	if len(chars) == 0 {
		return valobj.GlyphRun{Status: valobj.RunNone}
	}

	scale, origin := spot.Scale, spot.Origin

	if hint := spot.Hint; hint != nil && hint.Status == valobj.RunOK && g.onPicture(hint.Corner.X, hint.Corner.Y) {
		if got := g.decode(frame, scale, hint.Block, hint.Corner.X, hint.Corner.Y, chars, spot.MaxChars, spot.Filtered); got.status == valobj.RunOK {
			return valobj.GlyphRun{Text: got.text, Status: valobj.RunOK, Corner: hint.Corner, Block: hint.Block}
		}
	}

	peaks, ok := g.firstLook(frame, spot, chars)
	if !ok {
		return edge
	}

	drawings := glyphDrawings(scale, g.rules.WholeScale)
	status := valobj.RunNone

	// The quick way first; if it reads nothing, every character round the
	// spot expected.
	for pass := range 2 {
		wide := pass == 1

		for d := range drawings {
			var (
				places []glyphPlace
				steps  = g.rules.Grid
			)

			if wide {
				steps = g.rules.WideGrid

				for c := range chars {
					places = append(places, glyphPlace{ch: chars[c], x: origin.X, y: origin.Y})
				}
			} else {
				for i := range peaks {
					places = append(places, peaks[i].place)
				}
			}

			// Per character: where round its place it fits best.
			best := make([]glyphPlace, 0, len(places))

			for i := range places {
				at := -1

				for j := range best {
					if best[j].ch == places[i].ch {
						at = j

						break
					}
				}

				for gy := range steps {
					for gx := range steps {
						x, y := places[i].x+steps[gx]*scale, places[i].y+steps[gy]*scale

						e, ok := g.eval(frame, places[i].ch, x, y, scale, drawings[d], spot.Filtered)
						if !ok {
							continue
						}

						if at < 0 {
							best = append(best, glyphPlace{ch: places[i].ch, x: x, y: y, err: e.err})
							at = len(best) - 1
						} else if e.err < best[at].err {
							best[at].x, best[at].y, best[at].err = x, y, e.err
						}
					}
				}
			}

			sort.SliceStable(best, func(a, b int) bool { return best[a].err < best[b].err })

			for i := range min(len(best), g.rules.Descents) {
				at, ok := g.descend(frame, best[i].ch, scale, drawings[d], best[i].x, best[i].y, spot.Filtered)
				if !ok {
					continue
				}

				got := g.decode(frame, scale, drawings[d], at.x, at.y, chars, spot.MaxChars, spot.Filtered)
				if got.status == valobj.RunOK {
					return valobj.GlyphRun{Text: got.text, Status: valobj.RunOK, Corner: valobj.PointF{X: at.x, Y: at.y}, Block: drawings[d]}
				}

				if got.status == valobj.RunUnsure {
					status = valobj.RunUnsure
				}
			}
		}
	}

	return valobj.GlyphRun{Status: status}
}

// firstLook is the cheap look: the part of the picture the text can be in
// is shrunk to design size, and each character's ink is matched over the
// places its first cell can be. It returns the FirstTries characters that
// match best, each with where, the best first. It is false when the picture
// has no room for the text there.
func (g *GlyphRun) firstLook(frame *valobj.Frame, spot valobj.GlyphSpot, chars []rune) ([]glyphPeak, bool) {
	scale, origin := spot.Scale, spot.Origin
	pad := spot.Spread + 1.0
	maxAdv, height := float64(g.font.MaxAdvance()), float64(g.font.Height())
	x0 := max(int(math.Floor(origin.X-pad*scale)), 0)
	y0 := max(int(math.Floor(origin.Y-pad*scale)), 0)
	x1 := min(int(math.Ceil(origin.X+(pad+float64(spot.MaxChars)*maxAdv+1)*scale)), frame.Width)
	y1 := min(int(math.Ceil(origin.Y+(pad+height+1)*scale)), frame.Height)

	if x1 <= x0 || y1 <= y0 {
		return nil, false
	}

	dw, dh := int(math.RoundToEven(float64(x1-x0)/scale)), int(math.RoundToEven(float64(y1-y0)/scale))
	if float64(dw) < maxAdv+2 || float64(dh) < height+2 || dw > x1-x0 || dh > y1-y0 {
		return nil, false
	}

	small, ok := g.shrunk(frame, valobj.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, dw, dh)
	if !ok {
		return nil, false
	}

	fx, fy := float64(dw)/float64(x1-x0), float64(dh)/float64(y1-y0)
	ex, ey, reach := (origin.X-float64(x0))*fx, (origin.Y-float64(y0))*fy, spot.Spread+0.5
	peaks := make([]glyphPeak, 0, len(chars))

	for c := range chars {
		top := g.peak(g.coarse(small, chars[c]), ex-reach, ex+reach, ey-reach, ey+reach)
		peaks = append(peaks, glyphPeak{value: top.value, place: glyphPlace{ch: chars[c], x: float64(x0) + top.i/fx, y: float64(y0) + top.j/fy}})
	}

	// The best matches first; equal ones the later character first.
	sort.SliceStable(peaks, func(a, b int) bool {
		switch {
		case peaks[a].value != peaks[b].value:
			return peaks[a].value > peaks[b].value
		case peaks[a].place.ch != peaks[b].place.ch:
			return peaks[a].place.ch > peaks[b].place.ch
		case peaks[a].place.x != peaks[b].place.x:
			return peaks[a].place.x > peaks[b].place.x
		default:
			return peaks[a].place.y > peaks[b].place.y
		}
	})

	return peaks[:min(len(peaks), g.rules.FirstTries)], true
}

// Banked is how many drawn cells the bank holds and how many bytes they
// take, for the tests of its cap.
func (g *GlyphRun) Banked() valobj.Point {
	return valobj.Point{X: len(g.bank), Y: g.bankBytes}
}

// onPicture is false for a position no picture reaches.
func (g *GlyphRun) onPicture(x, y float64) bool {
	return !math.IsNaN(x) && !math.IsNaN(y) && math.Abs(x) <= offPicture && math.Abs(y) <= offPicture
}

// known is the characters of chars the font has; every character of the
// font when chars is empty.
func (g *GlyphRun) known(chars string) []rune {
	if len(chars) == 0 {
		return []rune(g.font.Chars())
	}

	out := make([]rune, 0, len(chars))

	for _, ch := range chars {
		if _, ok := g.font.Glyphs[ch]; ok {
			out = append(out, ch)
		}
	}

	return out
}

// shrunk is the part of the frame inside area as grey levels at w x h: each
// colour shrunk as cv2.resize(bgr, (w, h), interpolation=cv2.INTER_AREA)
// does, then the mean of the three.
func (g *GlyphRun) shrunk(frame *valobj.Frame, area valobj.Rect, w, h int) (valobj.Plane, bool) {
	out := pixel.NewPlane(w, h)
	one := pixel.NewGray(area.W, area.H)

	for c := range 3 {
		for y := range area.H {
			src := frame.Pix[(area.Y+y)*frame.Stride+area.X*4:]
			dst := one.Pix[y*one.Stride : y*one.Stride+area.W]

			for x := range dst {
				dst[x] = src[x*4+c]
			}
		}

		small, ok := pixel.ResizeAreaGray(one, w, h)
		if !ok {
			return valobj.Plane{}, false
		}

		for i := range out.Pix {
			out.Pix[i] += float32(small.Pix[i])
		}
	}

	for i := range out.Pix {
		out.Pix[i] = float32(float64(out.Pix[i]) / 3)
	}

	return out, true
}

// ink is what the cheap look needs of one character.
func (g *GlyphRun) ink(ch rune) (*glyphInk, bool) {
	if got, ok := g.inks[ch]; ok {
		return got, true
	}

	sheet, ok := g.pen.sheet(ch)
	if !ok {
		return nil, false
	}

	ink := &glyphInk{mask: pixel.NewPlane(sheet.width, sheet.height), centred: pixel.NewPlane(sheet.width, sheet.height)}
	grey := make([]float64, len(sheet.cover))
	sum := float64(0)

	for i := range sheet.cover {
		grey[i] = float64(sheet.colour[0][i]+sheet.colour[1][i]+sheet.colour[2][i])/3 - 128
		ink.mask.Pix[i] = sheet.cover[i]
		ink.n += float64(sheet.cover[i])
		sum += float64(sheet.cover[i]) * grey[i]
	}

	if ink.n > 0 {
		for i := range grey {
			ink.centred.Pix[i] = float32((grey[i] - sum/ink.n) * float64(sheet.cover[i]))
			ink.energy += float64(ink.centred.Pix[i]) * float64(ink.centred.Pix[i])
		}
	}

	g.inks[ch] = ink

	return ink, true
}

// coarse is how well character ch's ink matches every position of gray, the
// picture at design size: a map of correlations. Only the ink counts,
// because what lies behind a character differs from item to item.
//
// A font whose ink is one flat colour has nothing to correlate, and the map
// is all zeros: the slow way then finds its text.
func (g *GlyphRun) coarse(gray valobj.Plane, ch rune) valobj.Plane {
	ink, ok := g.ink(ch)
	if !ok || ink.mask.Width > gray.Width || ink.mask.Height > gray.Height {
		return valobj.Plane{}
	}

	img := pixel.NewPlane(gray.Width, gray.Height)
	squares := pixel.NewPlane(gray.Width, gray.Height)

	for y := range gray.Height {
		src := gray.Pix[y*gray.Stride : y*gray.Stride+gray.Width]

		for x := range src {
			v := src[x] - 128
			img.Pix[y*img.Stride+x] = v
			squares.Pix[y*squares.Stride+x] = v * v
		}
	}

	s1, _ := pixel.CrossCorr(img, ink.mask)
	s2, _ := pixel.CrossCorr(squares, ink.mask)
	num, _ := pixel.CrossCorr(img, ink.centred)
	out := pixel.NewPlane(s1.Width, s1.Height)

	if !(ink.energy > 0) {
		return out
	}

	for i := range out.Pix {
		variance := float64(s2.Pix[i]) - float64(s1.Pix[i])*float64(s1.Pix[i])/ink.n
		if variance < g.rules.FlatVariance*ink.n {
			continue
		}

		out.Pix[i] = float32(min(max(float64(num.Pix[i])/math.Sqrt(max(variance, 1.0)*ink.energy), -1), 1))
	}

	return out
}

// peak is the best value of map m within columns i0 to i1 and rows j0 to j1
// (inclusive, clipped), and where it is, refined to a fraction of a pixel.
// The value is -1 when the window is empty.
func (g *GlyphRun) peak(m valobj.Plane, i0, i1, j0, j1 float64) glyphTop {
	ia, ja := max(int(i0), 0), max(int(j0), 0)
	ib, jb := min(int(i1), m.Width-1), min(int(j1), m.Height-1)

	if ib < ia || jb < ja {
		return glyphTop{value: -1}
	}

	bi, bj := ia, ja

	for j := ja; j <= jb; j++ {
		for i := ia; i <= ib; i++ {
			if m.Pix[j*m.Stride+i] > m.Pix[bj*m.Stride+bi] {
				bi, bj = i, j
			}
		}
	}

	refine := func(a, b, c float32) float64 {
		den := float64(a) - 2*float64(b) + float64(c)
		if den >= -1e-6 {
			return 0
		}

		return min(max(0.5*(float64(a)-float64(c))/den, -0.5), 0.5)
	}

	at := func(i, j int) float32 { return m.Pix[j*m.Stride+i] }
	di, dj := 0.0, 0.0

	if bi > 0 && bi < m.Width-1 {
		di = refine(at(bi-1, bj), at(bi, bj), at(bi+1, bj))
	}

	if bj > 0 && bj < m.Height-1 {
		dj = refine(at(bi, bj-1), at(bi, bj), at(bi, bj+1))
	}

	return glyphTop{value: float64(at(bi, bj)), i: float64(bi) + di, j: float64(bj) + dj}
}

// cell is character ch drawn at the sub-pixel position (qx, qy) of SubPixels
// to a pixel, from the bank or drawn now.
func (g *GlyphRun) cell(ch rune, scale float64, block bool, qx, qy int, filtered bool) (*glyphCell, bool) {
	key := glyphCellKey{ch: ch, scale: math.Round(scale*1e4) / 1e4, block: block, qx: qx, qy: qy, filtered: filtered}
	if got, ok := g.bank[key]; ok {
		return got, true
	}

	sheet, ok := g.pen.sheet(ch)
	if !ok {
		return nil, false
	}

	// Every window height is a new scale and a cell on a 5K screen is
	// tens of kilobytes, so the bank starts again when it has grown past
	// either limit.
	if len(g.bank) > g.rules.BankCells || g.bankBytes > g.rules.BankBytes {
		clear(g.bank)
		g.bankBytes = 0
	}

	pad := g.rules.Pad
	h := int(math.Ceil(float64(sheet.height)*scale)) + 2*pad + 2
	w := int(math.Ceil(float64(sheet.width)*scale)) + 2*pad + 2
	across, down := make([]glyphTap, w), make([]glyphTap, h)

	g.pen.taps(across, scale, float64(pad)+float64(qx)/float64(g.rules.SubPixels), sheet.width, block, true)
	g.pen.taps(down, scale, float64(pad)+float64(qy)/float64(g.rules.SubPixels), sheet.height, block, true)

	cover := pixel.NewPlane(w, h)
	g.pen.draw(cover.Pix, sheet.cover, sheet, across, down)

	var colour [3]valobj.Plane

	for c := range colour {
		colour[c] = pixel.NewPlane(w, h)
		g.pen.draw(colour[c].Pix, sheet.colour[c], sheet, across, down)
	}

	var around [3]valobj.Plane

	blurred := valobj.Plane{}

	if filtered {
		// The filter's sharpening on the drawn colours: each pixel's ink
		// colour plus SharpAmount times its difference from the ink colour
		// around it, blurred over the ink only (what lies behind the text is
		// not known).
		sigma := g.rules.SharpSigma * scale
		blurred = pixel.GaussianBlurOpen(cover, sigma)

		for c := range around {
			around[c] = pixel.GaussianBlurOpen(colour[c], sigma)
		}
	}

	out := &glyphCell{width: w, height: h}
	sure := float32(g.rules.SureInk)
	amount := float32(g.rules.SharpAmount)

	for i := range cover.Pix {
		if cover.Pix[i] < sure {
			continue
		}

		out.xs = append(out.xs, int32(i%w))
		out.ys = append(out.ys, int32(i/w))

		for c := range colour {
			if !filtered {
				out.colour = append(out.colour, colour[c].Pix[i]/cover.Pix[i])

				continue
			}

			own := colour[c].Pix[i] / max(cover.Pix[i], 1e-6)
			near := around[c].Pix[i] / max(blurred.Pix[i], 1e-6)
			out.colour = append(out.colour, min(max(own+amount*(own-near), 0), 255))
		}
	}

	g.bank[key] = out
	g.bankBytes += 4*len(out.xs) + 4*len(out.ys) + 4*len(out.colour)

	return out, true
}

// eval is how well character ch drawn with its cell's corner at (ox, oy)
// explains the frame: over the cell's sure-ink pixels, how many agree, how
// many were judged, and the mean error. It is false when the cell lies off
// the picture or too little of it is sure.
func (g *GlyphRun) eval(frame *valobj.Frame, ch rune, ox, oy, scale float64, block, filtered bool) (glyphEval, bool) {
	if !g.onPicture(ox, oy) {
		return glyphEval{}, false
	}

	fx, fy := math.Floor(ox), math.Floor(oy)
	q := float64(g.rules.SubPixels)

	cell, ok := g.cell(ch, scale, block, int(math.RoundToEven((ox-fx)*q)), int(math.RoundToEven((oy-fy)*q)), filtered)
	if !ok {
		return glyphEval{}, false
	}

	x, y := int(fx)-g.rules.Pad, int(fy)-g.rules.Pad
	if x < 0 || y < 0 || y+cell.height > frame.Height || x+cell.width > frame.Width || len(cell.xs) < g.rules.MinSure {
		return glyphEval{}, false
	}

	tol, limit := float32(g.rules.Tolerance), float32(g.rules.ErrorCap)
	out := glyphEval{judged: len(cell.xs)}
	sum := float64(0)

	for i := range cell.xs {
		at := (y+int(cell.ys[i]))*frame.Stride + (x+int(cell.xs[i]))*4
		worst := float32(0)

		for c := range 3 {
			d := float32(frame.Pix[at+c]) - cell.colour[i*3+c]
			if d < 0 {
				d = -d
			}

			worst = max(worst, d)
		}

		if worst <= tol {
			out.agree++
		}

		sum += float64(min(worst, limit))
	}

	out.err = sum / float64(out.judged)

	return out, true
}

// descend moves the corner of a single cell to where character ch fits best,
// to about one sub-pixel position. It is false when the cell cannot be
// judged where it starts.
func (g *GlyphRun) descend(frame *valobj.Frame, ch rune, scale float64, block bool, tx, ty float64, filtered bool) (glyphPlace, bool) {
	r := g.rules

	cur, ok := g.eval(frame, ch, tx, ty, scale, block, filtered)
	if !ok {
		return glyphPlace{}, false
	}

	err := cur.err
	steps := [3]float64{max(r.DescentCoarse*scale, r.DescentCoarseMin), max(r.DescentFine*scale, r.DescentFineMin), 1.0 / float64(r.SubPixels)}

	for i := range steps {
		st := steps[i]

		for range r.DescentTries {
			moves := [4][2]float64{{st, 0}, {-st, 0}, {0, st}, {0, -st}}
			best, found := glyphPlace{}, false

			for j := range moves {
				e, ok := g.eval(frame, ch, tx+moves[j][0], ty+moves[j][1], scale, block, filtered)
				if ok && e.err < err-r.DescentGain && (!found || e.err < best.err) {
					best, found = glyphPlace{x: moves[j][0], y: moves[j][1], err: e.err}, true
				}
			}

			if !found {
				break
			}

			err, tx, ty = best.err, tx+best.x, ty+best.y
		}
	}

	return glyphPlace{ch: ch, x: tx, y: ty, err: err}, true
}

// decode reads the text whose first cell's corner is at (tx, ty): one cell
// at a time, each must be the single best explanation of its pixels, and
// then the next one is looked for.
func (g *GlyphRun) decode(frame *valobj.Frame, scale float64, block bool, tx, ty float64, chars []rune, maxChars int, filtered bool) glyphText {
	type fit struct {
		agree int
		share float64
		ch    rune
	}

	var text []rune

	pen := 0.0
	fits := make([]fit, 0, len(chars))

	for k := 0; k <= maxChars; k++ {
		fits = fits[:0]
		judged, strongest := 0, 0.0

		for c := range chars {
			ch := chars[c]

			e, ok := g.eval(frame, ch, tx+pen*scale, ty, scale, block, filtered)
			if !ok {
				continue
			}

			judged++

			share := float64(e.agree) / float64(e.judged)
			strongest = max(strongest, share)

			if share >= g.rules.Agree {
				fits = append(fits, fit{agree: e.agree, share: share, ch: ch})
			}
		}

		if judged == 0 {
			if len(text) == 0 {
				return glyphText{status: valobj.RunEdge}
			}

			return glyphText{status: valobj.RunUnsure}
		}

		if len(fits) == 0 {
			// Something is there that does not read.
			if strongest >= g.rules.Weak {
				return glyphText{status: valobj.RunUnsure}
			}

			if len(text) == 0 {
				return glyphText{status: valobj.RunNone}
			}

			return glyphText{text: string(text), status: valobj.RunOK}
		}

		sort.SliceStable(fits, func(a, b int) bool {
			switch {
			case fits[a].agree != fits[b].agree:
				return fits[a].agree > fits[b].agree
			case fits[a].share != fits[b].share:
				return fits[a].share > fits[b].share
			default:
				return fits[a].ch > fits[b].ch
			}
		})

		if k == maxChars || (len(fits) > 1 && fits[0].agree-fits[1].agree < g.rules.Margin) {
			return glyphText{status: valobj.RunUnsure}
		}

		text = append(text, fits[0].ch)
		pen += float64(g.font.Glyphs[fits[0].ch].Advance)
	}

	return glyphText{status: valobj.RunUnsure}
}
